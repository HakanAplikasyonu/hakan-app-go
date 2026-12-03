package taxreturns

import "testing"

// Beyan dışı bırakılan fatura kontrol listesinde bilgi olarak görünür (#546).
func TestExcludedInvoicesOnTheChecklist(t *testing.T) {
	if got := excludedInvoices(InvoiceStats{}); len(got) != 0 {
		t.Fatalf("nothing excluded: %+v", got)
	}
	got := excludedInvoices(InvoiceStats{Excluded: 2})
	if len(got) != 1 || got[0].Code != "EXCLUDED_INVOICES" || got[0].Severity != SeverityInfo {
		t.Fatalf("checklist %+v", got)
	}
	if open := applyAcks(got, nil); len(open) != 0 {
		t.Fatalf("an information line asks for an acknowledgement: %v", open)
	}
}
