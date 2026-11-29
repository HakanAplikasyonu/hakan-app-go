package usecase

import (
	"slices"
	"testing"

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
	v := RetailSaleView{
		Total: dp("221.00"), TaxAmount: dp("21.00"), Cash: dp("100.00"), Card: dp("100.00"),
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
