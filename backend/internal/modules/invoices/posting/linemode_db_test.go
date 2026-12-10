package posting

import (
	"context"
	"errors"
	"testing"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
)

// requestCtx is what the posting routes' middleware chain leaves on the
// context: the caller, the office (read_all) and the engagement.
func (e env) requestCtx() context.Context {
	ctx := authctx.WithPrincipal(context.Background(), authctx.Principal{UserInternal: e.actor})
	ctx = orgctx.WithScope(ctx, orgctx.Scope{ID: e.scope.OrganizationID, Permissions: []string{rbac.PermTenantEngagementsReadAll}})
	return engagementctx.WithScope(ctx, e.scope)
}

// "Faturaları Luca'ya aktarma düzeni" (#1160): vat_rate until the taxpayer
// chooses; an unknown value is refused; saving the other export settings
// without the field keeps it; the posting reads it in its own row level
// security scope and builds the draft in that layout (Miktar on the base
// lines).
func TestLucaInvoiceLineModeSetting(t *testing.T) {
	e := setup(t)
	ctx := e.requestCtx()

	st, err := e.j.GetSettings(ctx, e.scope)
	if err != nil || st.LucaInvoiceLineMode != ae.InvoiceLinesByVATRate {
		t.Fatalf("default: %+v %v", st, err)
	}
	if m, err := e.j.InvoiceLineMode(ctx, e.scope); err != nil || m != ae.InvoiceLinesByVATRate {
		t.Fatalf("default mode: %q %v", m, err)
	}
	bad := ae.InvoiceLineMode("satir")
	if _, err := e.j.SaveSettings(ctx, e.scope, e.actor, journals.SettingsInput{BlockOnUnknownAccount: true, LucaInvoiceLineMode: &bad}); !errors.Is(err, journals.ErrInvalidLineMode) {
		t.Fatalf("bad mode: %v", err)
	}

	sale := e.invoice(t, "outgoing", "SAT2026000000020", "2026-10-03", "",
		line{"1200", "240", "20", "600.01"}, line{"800", "160", "20", "600.01"}, line{"500", "50", "10", "600.01"})
	res, err := e.svc.Post(ctx, e.scope, e.actor, sale)
	if err != nil || res.Outcome != OutcomeCreated {
		t.Fatalf("post vat_rate: %+v %v", res, err)
	}
	got := e.lines(t, res.Draft.UUID, sale, []lineWant{
		{"120", "2950", "0"}, {"600.01", "0", "2000"}, {"600.01", "0", "500"}, {"391", "0", "400"}, {"391", "0", "50"},
	})
	for i, l := range got.Items {
		base := i == 1 || i == 2
		if base != (l.Quantity != nil) || (base && !l.Quantity.Equal(d("1"))) {
			t.Fatalf("vat_rate line %d quantity %v", i+1, l.Quantity)
		}
	}

	item := ae.InvoiceLinesByItem
	st, err = e.j.SaveSettings(ctx, e.scope, e.actor, journals.SettingsInput{BlockOnUnknownAccount: true, LucaInvoiceLineMode: &item})
	if err != nil || st.LucaInvoiceLineMode != ae.InvoiceLinesByItem || !st.BlockOnUnknownAccount {
		t.Fatalf("save item: %+v %v", st, err)
	}
	// Omitted keeps the saved layout.
	st, err = e.j.SaveSettings(ctx, e.scope, e.actor, journals.SettingsInput{BlockOnUnknownAccount: false})
	if err != nil || st.LucaInvoiceLineMode != ae.InvoiceLinesByItem || st.BlockOnUnknownAccount {
		t.Fatalf("omitted: %+v %v", st, err)
	}
	if m, err := e.j.InvoiceLineMode(ctx, e.scope); err != nil || m != ae.InvoiceLinesByItem {
		t.Fatalf("saved mode: %q %v", m, err)
	}

	second := e.invoice(t, "outgoing", "SAT2026000000021", "2026-10-04", "",
		line{"1200", "240", "20", "600.01"}, line{"800", "160", "20", "600.01"}, line{"500", "50", "10", "600.01"})
	if _, err := e.d.Pool.Exec(context.Background(),
		`UPDATE invoice_items SET quantity = line_no * 2, unit_code = 'C62', unit_price = tax_exclusive_amount / (line_no * 2) WHERE invoice_id = $1`,
		second.ID); err != nil {
		t.Fatal(err)
	}
	res, err = e.svc.Post(ctx, e.scope, e.actor, second)
	if err != nil || res.Outcome != OutcomeCreated {
		t.Fatalf("post item: %+v %v", res, err)
	}
	got = e.lines(t, res.Draft.UUID, second, []lineWant{
		{"120", "2950", "0"}, {"600.01", "0", "1200"}, {"600.01", "0", "800"}, {"600.01", "0", "500"}, {"391", "0", "400"}, {"391", "0", "50"},
	})
	for i, want := range []string{"2", "4", "6"} {
		l := got.Items[i+1]
		if l.Quantity == nil || !l.Quantity.Equal(d(want)) {
			t.Fatalf("item line %d quantity %v, want %s", i+1, l.Quantity, want)
		}
	}
	if got.Items[1].Description != "Kalem 2 adet x 600,00" {
		t.Fatalf("item description %q", got.Items[1].Description)
	}
}
