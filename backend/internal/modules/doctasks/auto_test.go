package doctasks

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/doctasks/missingdocs"
)

func TestAutoKinds(t *testing.T) {
	cases := []struct {
		row  db.ListAutoMonthlyDocumentCandidatesRow
		want []string
	}{
		{db.ListAutoMonthlyDocumentCandidatesRow{}, nil},
		{db.ListAutoMonthlyDocumentCandidatesRow{ZReports: true}, []string{missingdocs.KindZReports}},
		{db.ListAutoMonthlyDocumentCandidatesRow{ZReports: true, Expenses: true, PurchaseInvoices: true},
			[]string{missingdocs.KindZReports, missingdocs.KindExpenses, missingdocs.KindPurchaseInvoices}},
		{db.ListAutoMonthlyDocumentCandidatesRow{PurchaseInvoices: true}, []string{missingdocs.KindPurchaseInvoices}},
	}
	for _, c := range cases {
		if got := AutoKinds(c.row); !slices.Equal(got, c.want) {
			t.Errorf("%+v: got %v, want %v", c.row, got, c.want)
		}
	}
}

// After day 5 (Türkiye time) the run returns before touching the database.
func TestAutoRequestMonthlyOutsideWindow(t *testing.T) {
	sixth := time.Date(2026, 11, 6, 9, 0, 0, 0, istanbul)
	s := &Service{now: func() time.Time { return sixth }}
	if n, err := s.AutoRequestMonthly(context.Background()); n != 0 || err != nil {
		t.Fatalf("day 6: %d %v", n, err)
	}
}

func TestAutoRequestSettings(t *testing.T) {
	want := []string{"z_reports_auto_request", "expenses_auto_request", "purchase_invoices_auto_request"}
	if !slices.Equal(missingdocs.AutoRequestSettings, want) {
		t.Fatalf("settings keys changed: %v (the frontend switches use these keys)", missingdocs.AutoRequestSettings)
	}
}
