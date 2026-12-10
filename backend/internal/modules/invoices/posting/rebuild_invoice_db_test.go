package posting

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
)

// One invoice's fiş rebuilt with its changed account (#1167, "Fiş oluştur"
// in the multi-invoice editor): the untouched draft takes the new line
// account and keeps its number; asked again it is unchanged; a draft
// edited by hand is skipped and stays as it is.
func TestRebuildInvoiceWithChangedAccount(t *testing.T) {
	e := setup(t)
	ctx := e.requestCtx()
	accounts := func(d uuid.UUID) map[string]bool {
		t.Helper()
		got, err := e.j.GetDraft(context.Background(), e.scope, d)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, l := range got.Items {
			out[l.Account] = true
		}
		return out
	}

	plain := e.invoice(t, "outgoing", "RBI2026000000001", "2026-10-05", "", line{"1000", "200", "20", "600.01"})
	edited := e.invoice(t, "outgoing", "RBI2026000000002", "2026-10-06", "", line{"1000", "200", "20", "600.01"})
	refs := map[int64]DraftRef{}
	for _, inv := range []db.Invoice{plain, edited} {
		res, err := e.svc.Post(ctx, e.scope, e.actor, inv)
		if err != nil || res.Outcome != OutcomeCreated {
			t.Fatalf("post: %+v %v", res, err)
		}
		refs[inv.ID] = *res.Draft
	}
	if err := e.j.SetLineDescription(context.Background(), e.scope, refs[edited.ID].UUID, 1, "Elle yazılan açıklama"); err != nil {
		t.Fatal(err)
	}
	// The accountant changes the line account of both invoices.
	if _, err := e.d.Pool.Exec(context.Background(), `UPDATE account_assignments SET account_code = '600.03'
	      WHERE target_type = 'invoice_item' AND field = 'account_code'
	        AND target_id IN (SELECT id FROM invoice_items WHERE invoice_id = ANY($1))`,
		[]int64{plain.ID, edited.ID}); err != nil {
		t.Fatal(err)
	}

	item, found, err := e.svc.RebuildInvoice(ctx, e.scope, plain, refs[plain.ID])
	if err != nil || !found || item.Outcome != RebuildRebuilt || item.EntryNo != refs[plain.ID].EntryNo {
		t.Fatalf("plain: %+v %v %v", item, found, err)
	}
	if acc := accounts(refs[plain.ID].UUID); !acc["600.03"] || acc["600.01"] {
		t.Fatalf("plain accounts: %v", acc)
	}
	item, _, err = e.svc.RebuildInvoice(ctx, e.scope, plain, refs[plain.ID])
	if err != nil || item.Outcome != RebuildUnchanged {
		t.Fatalf("again: %+v %v", item, err)
	}

	item, found, err = e.svc.RebuildInvoice(ctx, e.scope, edited, refs[edited.ID])
	if err != nil || !found || item.Outcome != RebuildSkipped || item.Reason != journals.SkipEdited {
		t.Fatalf("edited: %+v %v %v", item, found, err)
	}
	if acc := accounts(refs[edited.ID].UUID); !acc["600.01"] || acc["600.03"] {
		t.Fatalf("edited accounts changed: %v", acc)
	}
}
