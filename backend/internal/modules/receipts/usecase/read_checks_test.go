package usecase

import (
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
)

func dp(s string) *decimal.Decimal {
	d := decimal.RequireFromString(s)
	return &d
}

// The office's Z report screen shows "okuma kontrol edilmeli" from the
// report's current amounts (invented values), only on a pending photo Z
// report; a correction clears it.
func TestRetailReadChecks(t *testing.T) {
	serial := "JH20099999"
	v := RetailSaleView{
		OKCSerial: &serial,
		Total:     dp("221.00"), TaxAmount: dp("21.00"), Cash: dp("100.00"), Card: dp("100.00"),
		VatLines: []VatLine{
			{Rate: decimal.RequireFromString("1"), Base: decimal.RequireFromString("100.00"), Tax: decimal.RequireFromString("1.00")},
			{Rate: decimal.RequireFromString("20.00"), Base: decimal.RequireFromString("100.00"), Tax: decimal.RequireFromString("24.00")},
		},
	}
	row := db.ListEngagementRetailSalesRow{ApprovalStatus: "pending", CaptureMethod: "ocr"}
	got := retailReadChecks(v, row)
	want := []string{extract.CheckVatSum, extract.CheckVatTotal, extract.CheckVatRate, extract.CheckPayment}
	if !slices.Equal(got, want) {
		t.Fatalf("checks = %v, want %v", got, want)
	}

	fixed := v
	fixed.Card = dp("121.00")
	fixed.VatLines = []VatLine{v.VatLines[0], {Rate: decimal.RequireFromString("20.00"), Base: decimal.RequireFromString("100.00"), Tax: decimal.RequireFromString("20.00")}}
	if got := retailReadChecks(fixed, row); len(got) != 0 {
		t.Fatalf("corrected report: %v", got)
	}
	for _, r := range []db.ListEngagementRetailSalesRow{{ApprovalStatus: "approved", CaptureMethod: "ocr"}, {ApprovalStatus: "pending", CaptureMethod: "manual"}} {
		if got := retailReadChecks(v, r); got == nil || len(got) != 0 {
			t.Fatalf("%s/%s: %v", r.ApprovalStatus, r.CaptureMethod, got)
		}
	}
}

func sp(s string) *string { return &s }

// Field checks on the Z report screen (#780 denetim): ÖKC serial missing
// (any status), a rate not in force on the report's date, a future date.
func TestRetailFieldChecks(t *testing.T) {
	prev := extract.Today
	extract.Today = func() time.Time { return time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { extract.Today = prev })
	ok := RetailSaleView{
		OKCSerial: sp("JH20099999"), Date: sp("2026-11-28"),
		Total: dp("120.00"), TaxAmount: dp("20.00"), Cash: dp("120.00"), Card: dp("0.00"),
		VatLines: []VatLine{{Rate: decimal.RequireFromString("20"), Base: decimal.RequireFromString("100.00"), Tax: decimal.RequireFromString("20.00")}},
	}
	pending := db.ListEngagementRetailSalesRow{ApprovalStatus: "pending", CaptureMethod: "ocr"}
	if got := retailReadChecks(ok, pending); len(got) != 0 {
		t.Fatalf("clean report: %v", got)
	}

	noSerial := ok
	noSerial.OKCSerial = sp(" ")
	for _, r := range []db.ListEngagementRetailSalesRow{pending, {ApprovalStatus: "approved", CaptureMethod: "manual"}} {
		if got := retailReadChecks(noSerial, r); !slices.Equal(got, []string{extract.CheckOKCSerial}) {
			t.Fatalf("%s/%s without serial: %v", r.ApprovalStatus, r.CaptureMethod, got)
		}
	}
	noSerial.OKCSerial = nil
	if got := retailReadChecks(noSerial, pending); !slices.Equal(got, []string{extract.CheckOKCSerial}) {
		t.Fatalf("nil serial: %v", got)
	}

	old := ok
	old.VatLines = []VatLine{{Rate: decimal.RequireFromString("18"), Base: decimal.RequireFromString("100.00"), Tax: decimal.RequireFromString("18.00")}}
	old.Total, old.TaxAmount, old.Cash = dp("118.00"), dp("18.00"), dp("118.00")
	if got := retailReadChecks(old, pending); !slices.Equal(got, []string{extract.CheckRateLegal}) {
		t.Fatalf("%%18 in 2026: %v", got)
	}
	old.Date = sp("2023-07-09")
	if got := retailReadChecks(old, pending); len(got) != 0 {
		t.Fatalf("%%18 before 10.07.2023: %v", got)
	}

	future := ok
	future.Date = sp("2026-11-30")
	if got := retailReadChecks(future, pending); !slices.Equal(got, []string{extract.CheckFutureDate}) {
		t.Fatalf("future date: %v", got)
	}
}

// Field checks on the expense list: invalid vendor VKN, illegal rate, a
// future date; only on a pending photo / imported expense.
func TestExpenseReadChecks(t *testing.T) {
	prev := extract.Today
	extract.Today = func() time.Time { return time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { extract.Today = prev })
	row := func(vkn, date, rate string) db.ListEngagementExpensesRow {
		r := db.ListEngagementExpensesRow{ApprovalStatus: "pending", CaptureMethod: "ocr",
			VendorTaxNumber: pgtype.Text{String: vkn, Valid: vkn != ""}}
		if date != "" {
			d, _ := time.Parse(time.DateOnly, date)
			r.ExpenseDate = pgtype.Date{Time: d, Valid: true}
		}
		if rate != "" {
			_ = r.TaxRate.Scan(rate)
		}
		return r
	}
	if got := expenseReadChecks(row("1234567890", "2026-11-28", "20"), nil); len(got) != 0 {
		t.Fatalf("clean expense: %v", got)
	}
	got := expenseReadChecks(row("1234567891", "2026-12-01", "18"), nil)
	if !slices.Equal(got, []string{extract.CheckTaxID, extract.CheckRateLegal, extract.CheckFutureDate}) {
		t.Fatalf("checks = %v", got)
	}
	lines := []VatLine{{Rate: decimal.RequireFromString("8"), Base: decimal.RequireFromString("100"), Tax: decimal.RequireFromString("8")}}
	if got := expenseReadChecks(row("1234567890", "2026-11-28", ""), lines); !slices.Equal(got, []string{extract.CheckRateLegal}) {
		t.Fatalf("%%8 line in 2026: %v", got)
	}
	approved := row("1234567891", "2026-12-01", "18")
	approved.ApprovalStatus = "approved"
	if got := expenseReadChecks(approved, nil); got == nil || len(got) != 0 {
		t.Fatalf("approved: %v", got)
	}
}
