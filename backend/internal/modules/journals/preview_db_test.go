package journals

import (
	"context"
	"errors"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// Luca önizleme: the period's vouchers with their lines and issues in one
// answer; the bulk account fix changes only drafts of the caller's
// engagement.
func TestPreviewAndBulkLineAccounts(t *testing.T) {
	d := testdb.Open(t)
	org := d.Organization(t)
	user := d.User(t)
	tp := d.Taxpayer(t, "legal", "1288331521")
	eng := d.Engagement(t, org, tp)
	other := d.Engagement(t, d.Organization(t), d.Taxpayer(t, "legal", "9876543210"))
	store := storage.NewMemory()
	e := env{pool: d.Pool, svc: New(d.Pool, store), store: store, scope: engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp}, actor: user}
	ctx := context.Background()

	balanced := e.draft(t, oct, debit("770.01", "100"), credit("320.01", "100"))
	unbalanced := e.draft(t, oct.AddDate(0, 0, 1), debit("770.01", "50"), credit("100", "40"))
	e.draft(t, oct.AddDate(0, 1, 0), debit("770", "1"), credit("100", "1")) // next period

	p, err := e.svc.Preview(ctx, e.scope, PreviewFilter{Period: "2026-10"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Total != 2 || len(p.Items) != 2 || p.Summary.Lines != 4 || p.Limit != PreviewMaxPage {
		t.Fatalf("preview: total %d items %d summary %+v", p.Total, len(p.Items), p.Summary)
	}
	if p.Items[0].UUID != balanced.UUID || p.Items[0].Lines[0].AccountName == "" || !p.Items[0].Editable {
		t.Fatalf("first voucher: %+v", p.Items[0])
	}
	if !codesOf(p.Items[1].Issues)[IssueUnbalanced] || p.Summary.Problems != 1 {
		t.Fatalf("unbalanced voucher: %+v", p.Items[1].Issues)
	}
	if p, err = e.svc.Preview(ctx, e.scope, PreviewFilter{Period: "2026-10", Problems: true}); err != nil || p.Total != 1 {
		t.Fatalf("problems only: %v %+v", err, p)
	}

	e.approve(t, balanced)
	refs := []LineRef{{Draft: balanced.UUID, LineNo: 1}, {Draft: unbalanced.UUID, LineNo: 1}}
	res, err := e.svc.SetLineAccounts(ctx, e.scope, refs, "770.02")
	if err != nil {
		t.Fatal(err)
	}
	// The approved voucher is not changed.
	if res.Updated != 1 || len(res.Skipped) != 1 || res.Skipped[0].Draft != balanced.UUID {
		t.Fatalf("bulk: %+v", res)
	}
	got, err := e.svc.GetDraft(ctx, e.scope, unbalanced.UUID)
	if err != nil || got.Items[0].Account != "770.02" {
		t.Fatalf("changed line: %v %+v", err, got.Items)
	}
	// Another engagement's scope reaches nothing.
	foreign := engagementctx.Scope{ID: other, OrganizationID: org, TaxpayerID: tp}
	if res, err := e.svc.SetLineAccounts(ctx, foreign, refs, "770.03"); err != nil || res.Updated != 0 || len(res.Skipped) != 2 {
		t.Fatalf("other engagement: %v %+v", err, res)
	}
	if _, err := e.svc.SetLineAccounts(ctx, e.scope, refs, "yedi yüz"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad code: %v", err)
	}
	if _, err := e.svc.SetLineAccounts(ctx, e.scope, nil, "770.02"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("no lines: %v", err)
	}
}
