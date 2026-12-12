package statement

import (
	"errors"
	"testing"
)

// burstPage1 is revPage1 without running balances: alone it cannot be
// checked; with revPage2 (carry-over and closing) everything adds up.
func burstPage1() [][]string {
	p := clonePages(revPage1)[0]
	p[3][4], p[4][4] = "", ""
	return p
}

// Why read pages wait for the office (#1167).
func TestReviewReason(t *testing.T) {
	r, err := ReviewPhotoPages([][][]string{burstPage1()}, nil)
	if err != nil || reviewReason(r) != ReasonNoBalance {
		t.Fatalf("first page alone: %v %q", err, reviewReason(r))
	}
	r, err = ReviewPhotoPages([][][]string{burstPage1(), clonePages(revPage2)[0]}, nil)
	if err != nil || reviewReason(r) != "" || r.Lines != 3 {
		t.Fatalf("both pages: %v %q %d", err, reviewReason(r), r.Lines)
	}
	broken := clonePages(revPage1, revPage2)
	broken[1][2][2] = "80,00"
	if r, err = ReviewPhotoPages(broken, nil); err != nil || reviewReason(r) != ReasonBalanceBreak {
		t.Fatalf("broken: %v %q", err, reviewReason(r))
	}
	one := append(append([][]string{}, broken[0]...), broken[1][1:]...)
	if r, err = ReviewPhotoPages([][][]string{one}, nil); err != nil || reviewReason(r) != ReasonBalanceBreak {
		t.Fatalf("broken in one photo: %v %q", err, reviewReason(r))
	}
	noAccount := clonePages(revPage1)[0][1:]
	if r, err = ReviewPhotoPages([][][]string{noAccount}, nil); err != nil || reviewReason(r) != "" || r.IBAN != "" {
		t.Fatalf("no account row: %v %q %q", err, reviewReason(r), r.IBAN)
	}
	if reviewReason(PhotoReview{Balanced: true, HasBalance: true, RowErrors: []PhotoRowError{{Row: 2}}}) != ReasonRowErrors {
		t.Fatal("row errors must wait")
	}
}

func TestNeedsOffice(t *testing.T) {
	for err, want := range map[error]string{
		&BalanceBreakError{}:             ReasonBalanceBreak,
		ErrPDFBalance:                    ReasonNoBalance,
		ErrAccountRequired:               ReasonNoAccount,
		&AccountRequiredError{}:          ReasonNoAccount,
		&UnknownAccountError{}:           ReasonNoAccount,
		ErrLayoutUnknown:                 "",
		errors.New("statement: unknown"): "",
	} {
		if got, ok := needsOffice(err); got != want || ok != (want != "") {
			t.Errorf("%v: %q %v, want %q", err, got, ok, want)
		}
	}
}
