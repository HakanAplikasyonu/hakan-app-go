package statement

import (
	"context"
	"errors"
	"testing"
)

// intakePhoto is a distinct fake JPEG per n (the file's SHA differs).
func intakePhoto(n byte) []byte {
	return append(append([]byte(nil), jpegPhoto...), n)
}

func (f fixture) reviewCount(t *testing.T, status string) int {
	t.Helper()
	var n int
	if err := f.d.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM bank_statement_reviews WHERE engagement_id = $1 AND status = $2`, f.eng, status).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// WhatsApp intake (#1167) with a fake reader: a statement whose balances
// add up is imported at once; a broken one waits and writes nothing; the
// same file again does nothing.
func TestIntakePhotoStatement(t *testing.T) {
	f := setupImport(t)
	ctx := context.Background()
	pr := &pageReader{}
	f.im.WithPhotoReader(pr)
	req := func(data []byte, chat string) IntakeRequest {
		return IntakeRequest{Request: Request{TaxpayerID: f.tp, OrganizationID: f.org, EngagementID: f.eng, FileName: "ekstre.jpg", Data: data},
			Source: SourceWhatsApp, ChatKey: chat}
	}
	withIBAN := func(pages [][][]string) [][][]string {
		pages[0][0][1] = ibanZiraat
		return pages
	}

	// 1. Balances add up, the account is found: imported at once.
	pr.pages = append(pr.pages, withIBAN(clonePages(revPage1))[0])
	res, err := f.im.Intake(ctx, req(intakePhoto(1), ""))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != IntakeImported || res.Report == nil || res.Report.Accounts[0].Inserted != 2 || f.count(t, f.box) != 2 {
		t.Fatalf("reconciled: %+v rows=%d", res, f.count(t, f.box))
	}
	if res.Review == nil || res.Review.Status != ReviewImported || res.Review.ImportID == nil || *res.Review.ImportID != res.Report.ImportID {
		t.Fatalf("reconciled record: %+v", res.Review)
	}

	// 2. The same file again: not read, not imported.
	read := pr.n
	res, err = f.im.Intake(ctx, req(intakePhoto(1), ""))
	if err != nil || res.Status != IntakeReplayed || res.Report != nil || pr.n != read || f.count(t, f.box) != 2 {
		t.Fatalf("duplicate: %+v %v read=%d rows=%d", res, err, pr.n-read, f.count(t, f.box))
	}

	// 3. A balance breaks: nothing written, the statement waits.
	broken := withIBAN(clonePages(revPage1, revPage2))
	broken[1][2][2] = "80,00"
	// One photo is one table: both pages as read in one.
	pr.pages = append(pr.pages, append(append([][]string{}, broken[0]...), broken[1][1:]...))
	res, err = f.im.Intake(ctx, req(intakePhoto(2), ""))
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != IntakePending || res.Review == nil || res.Review.Reason != ReasonBalanceBreak || f.count(t, f.box) != 2 {
		t.Fatalf("broken: %+v rows=%d", res.Review, f.count(t, f.box))
	}
	waiting, err := f.im.PendingReviews(ctx, f.org, f.eng)
	if err != nil || len(waiting) != 1 || waiting[0].UUID != res.Review.UUID || waiting[0].Review == nil || waiting[0].Review.Issue == nil {
		t.Fatalf("waiting list: %+v %v", waiting, err)
	}
	// Sent again while it waits: still one, still waiting.
	if res, err = f.im.Intake(ctx, req(intakePhoto(2), "")); err != nil || res.Status != IntakeReplayed || res.Review.Status != ReviewPending {
		t.Fatalf("broken again: %+v %v", res, err)
	}
	if err := f.im.CloseReview(ctx, f.org, f.eng, waiting[0].UUID, ReviewDismissed, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.im.CloseReview(ctx, f.org, f.eng, waiting[0].UUID, ReviewDismissed, nil); err != ErrReviewNotFound {
		t.Fatalf("closed twice: %v", err)
	}

	// 4. No account found: waits too.
	noAccount := clonePages(revPage1)[0][1:]
	pr.pages = append(pr.pages, noAccount)
	if res, err = f.im.Intake(ctx, req(intakePhoto(3), "")); err != nil || res.Status != IntakePending || res.Review.Reason != ReasonNoAccount {
		t.Fatalf("no account: %+v %v", res, err)
	}

	// 5. Two photos of one chat, one after the other: one statement in
	// arrival order. The first page alone cannot be checked and waits; with
	// the second everything adds up and it is imported.
	p1 := burstPage1()
	p1[0][1] = ibanZiraat
	p1[3][0], p1[4][0] = "11.10.2026", "12.10.2026"
	p2 := clonePages(revPage2)[0]
	p2[2][0] = "13.10.2026"
	pr.pages = append(pr.pages, p1, p2)
	before := f.count(t, f.box)
	res, err = f.im.Intake(ctx, req(intakePhoto(4), "905550000001"))
	if err != nil || res.Status != IntakePending || res.Review.Reason != ReasonNoBalance || f.count(t, f.box) != before {
		t.Fatalf("first page: %+v %v", res, err)
	}
	first := res.Review.UUID
	res, err = f.im.Intake(ctx, req(intakePhoto(5), "905550000001"))
	if err != nil || res.Status != IntakeImported || res.Review.UUID != first || res.Review.Pages != 2 || f.count(t, f.box) != before+3 {
		t.Fatalf("second page: %+v %v rows=%d", res, err, f.count(t, f.box)-before)
	}

	// 6. A photo that cannot be read at all: never lost, it waits with its
	// file kept.
	f.im.WithPhotoReader(&fakePhoto{err: errors.New("okunamadı")})
	res, err = f.im.Intake(ctx, req(intakePhoto(6), ""))
	if err != nil || res.Status != IntakePending || res.Review.Reason != ReasonUnreadable || !res.Review.HasFile || res.Review.Pages != 0 {
		t.Fatalf("unreadable: %+v %v", res, err)
	}
	kept, err := f.im.ReviewFileOf(ctx, f.org, f.eng, res.Review.UUID)
	if err != nil || string(kept.Data) != string(intakePhoto(6)) || kept.ContentType != "image/jpeg" {
		t.Fatalf("kept file: %v %q", err, kept.ContentType)
	}
	if f.reviewCount(t, ReviewPending) != 2 || f.reviewCount(t, ReviewImported) != 2 || f.reviewCount(t, ReviewDismissed) != 1 {
		t.Fatalf("records: pending=%d imported=%d dismissed=%d", f.reviewCount(t, ReviewPending), f.reviewCount(t, ReviewImported), f.reviewCount(t, ReviewDismissed))
	}
}
