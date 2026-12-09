package invoicecheck

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/catalog"
)

// The reverse check raises the same warning as the upload: a catalog code
// allowed on an expense, with the invoice it points at.
func TestFinding(t *testing.T) {
	id := uuid.MustParse("6a2c1d2e-3f40-4b51-8c62-7d8e9fa0b1c2")
	f := Finding(id, "GIB2026000000001", "2026-03")
	if f.Code != Code || f.Params["invoice_uuid"] != id.String() || f.Params["invoice_number"] != "GIB2026000000001" || f.Params["invoice_period"] != "2026-03" {
		t.Fatalf("finding %+v", f)
	}
	c, ok := catalog.Lookup(Code)
	if !ok || !c.Allows(catalog.EntityExpense) {
		t.Fatalf("catalog %+v %v", c, ok)
	}
}

// Without a transaction or ids nothing runs (and nothing panics).
func TestRecheckWithoutTransaction(t *testing.T) {
	if n := Recheck(context.Background(), nil, 1, 1); n != 0 {
		t.Fatalf("recheck %d", n)
	}
}
