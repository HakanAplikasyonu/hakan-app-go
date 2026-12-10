package posting

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
)

// Rebuilding the period's invoice fişleri with the new layout (#1160): the
// untouched draft changes its lines (more lines, Miktar from the items,
// the same totals) and back; a draft edited by hand, an approved one and
// one whose lines no longer look like a build of the invoice are skipped
// with their reason and stay as they are; a dry run writes nothing; a
// locked period is refused.
func TestRebuildPeriodInvoiceEntries(t *testing.T) {
	e := setup(t)
	ctx := e.requestCtx()
	const period = "2026-10"
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.d.Pool.Exec(context.Background(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	post := func(number string) (draft uuid.UUID, id int64) {
		t.Helper()
		inv := e.invoice(t, "outgoing", number, "2026-10-05", "",
			line{"1200", "240", "20", "600.01"}, line{"800", "160", "20", "600.01"}, line{"500", "50", "10", "600.01"})
		exec(`UPDATE invoice_items SET quantity = line_no * 2, unit_code = 'C62', unit_price = tax_exclusive_amount / (line_no * 2) WHERE invoice_id = $1`, inv.ID)
		res, err := e.svc.Post(ctx, e.scope, e.actor, inv)
		if err != nil || res.Outcome != OutcomeCreated {
			t.Fatalf("post %s: %+v %v", number, res, err)
		}
		if err := e.d.Pool.QueryRow(context.Background(), `SELECT id FROM journal_drafts WHERE uuid = $1`, res.Draft.UUID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return res.Draft.UUID, id
	}
	detail := func(d uuid.UUID) journals.DraftDetail {
		t.Helper()
		got, err := e.j.GetDraft(context.Background(), e.scope, d)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	totals := func(d journals.DraftDetail) (debit, credit decimal.Decimal) {
		for _, l := range d.Items {
			debit, credit = debit.Add(l.Debit), credit.Add(l.Credit)
		}
		return debit, credit
	}
	setMode := func(m ae.InvoiceLineMode) {
		t.Helper()
		if err := e.settings(t, func(ctx context.Context) error {
			_, err := e.j.SaveSettings(ctx, e.scope, e.actor, journals.SettingsInput{LucaInvoiceLineMode: &m})
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	rebuild := func(dry bool) RebuildResult {
		t.Helper()
		res, err := e.svc.RebuildPeriod(ctx, e.scope, period, dry)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	outcome := func(res RebuildResult, d uuid.UUID) RebuildItem {
		t.Helper()
		for _, it := range res.Items {
			if it.DraftUUID == d.String() {
				return it
			}
		}
		t.Fatalf("draft %s not in %+v", d, res.Items)
		return RebuildItem{}
	}

	plain, _ := post("RBL2026000000001")
	edited, _ := post("RBL2026000000002")
	approved, _ := post("RBL2026000000003")
	changed, changedID := post("RBL2026000000004")

	// Edited in the Excel view: marked on the draft.
	if err := e.j.SetLineDescription(context.Background(), e.scope, edited, 2, "Elle yazılan açıklama"); err != nil {
		t.Fatal(err)
	}
	var mark bool
	if err := e.d.Pool.QueryRow(context.Background(), `SELECT lines_edited_at IS NOT NULL FROM journal_drafts WHERE uuid = $1`, edited).Scan(&mark); err != nil || !mark {
		t.Fatalf("edit mark: %v %v", mark, err)
	}
	// The four fişler look alike (same counterparty and amounts): the
	// duplicate check is passed on purpose.
	if err := e.j.ApproveWith(context.Background(), e.scope, e.actor, approved,
		journals.Confirmation{Confirmed: true, SendDuplicate: true, Reason: "deneme"}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	// Changed with no mark (as before #1160): another account on a line.
	exec(`UPDATE journal_draft_lines SET account_code = '600.02' WHERE journal_draft_id = $1 AND line_no = 2`, changedID)

	before := detail(plain)
	if len(before.Items) != 5 {
		t.Fatalf("vat_rate lines: %+v", before.Items)
	}
	bd, bc := totals(before)

	// Same layout: nothing to rebuild.
	res := rebuild(false)
	if res.Mode != "vat_rate" || res.Rebuilt != 0 || res.Unchanged != 1 || res.Skipped != 3 || len(res.Items) != 4 {
		t.Fatalf("same layout: %+v", res)
	}
	for dr, reason := range map[uuid.UUID]string{edited: journals.SkipEdited, approved: journals.SkipApproved, changed: SkipChanged} {
		if it := outcome(res, dr); it.Outcome != RebuildSkipped || it.Reason != reason {
			t.Fatalf("%s: %+v, want %s", dr, it, reason)
		}
	}

	setMode(ae.InvoiceLinesByItem)
	// Dry run: counts only.
	res = rebuild(true)
	if !res.DryRun || res.Mode != "item" || res.Rebuilt != 1 || res.Skipped != 3 {
		t.Fatalf("dry run: %+v", res)
	}
	if it := outcome(res, plain); it.LinesBefore != 5 || it.LinesAfter != 6 {
		t.Fatalf("dry run item: %+v", it)
	}
	if got := detail(plain); len(got.Items) != 5 {
		t.Fatalf("dry run wrote: %+v", got.Items)
	}

	res = rebuild(false)
	if res.Rebuilt != 1 || res.Skipped != 3 {
		t.Fatalf("rebuild: %+v", res)
	}
	after := detail(plain)
	if len(after.Items) != 6 || after.EntryNo != before.EntryNo || after.Description != before.Description {
		t.Fatalf("rebuilt: %+v", after)
	}
	if ad, ac := totals(after); !ad.Equal(bd) || !ac.Equal(bc) {
		t.Fatalf("totals %s / %s, were %s / %s", ad, ac, bd, bc)
	}
	for i, want := range []string{"2", "4", "6"} {
		if q := after.Items[i+1].Quantity; q == nil || !q.Equal(d(want)) {
			t.Fatalf("line %d quantity %v, want %s", i+2, q, want)
		}
	}
	for _, dr := range []uuid.UUID{edited, approved, changed} {
		if got := detail(dr); len(got.Items) != 5 {
			t.Fatalf("skipped draft changed: %+v", got.Items)
		}
	}
	if got := detail(edited); got.Items[1].Description != "Elle yazılan açıklama" {
		t.Fatalf("edited description lost: %q", got.Items[1].Description)
	}

	// Again: already in the layout.
	if res = rebuild(false); res.Rebuilt != 0 || res.Unchanged != 1 {
		t.Fatalf("again: %+v", res)
	}

	// Back to one line per rate.
	setMode(ae.InvoiceLinesByVATRate)
	if res = rebuild(false); res.Rebuilt != 1 {
		t.Fatalf("back: %+v", res)
	}
	back := detail(plain)
	if len(back.Items) != 5 {
		t.Fatalf("back lines: %+v", back.Items)
	}
	for i := range back.Items {
		if back.Items[i].Account != before.Items[i].Account || !back.Items[i].Credit.Equal(before.Items[i].Credit) ||
			back.Items[i].Description != before.Items[i].Description {
			t.Fatalf("back line %d = %+v, was %+v", i+1, back.Items[i], before.Items[i])
		}
	}

	exec(`INSERT INTO period_locks (organization_id, engagement_id, taxpayer_id, period) VALUES ($1, $2, $3, $4)`,
		e.scope.OrganizationID, e.scope.ID, e.scope.TaxpayerID, period)
	if _, err := e.svc.RebuildPeriod(ctx, e.scope, period, true); !errors.Is(err, journals.ErrPeriodLocked) {
		t.Fatalf("locked: %v", err)
	}
}
