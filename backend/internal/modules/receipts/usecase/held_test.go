package usecase

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
)

func heldExpenseFixture() heldExpense {
	return heldExpense{
		Params: db.InsertImportedExpenseParams{
			TaxpayerID: 7, SourceID: "xlsx:abc", ExpenseDate: pgtype.Date{Time: time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC), Valid: true},
			Period: text("2026-10"), Amount: toNumeric(decimal.RequireFromString("120.00")), Description: "kırtasiye",
			ReceiptType: "okc_receipt", VendorName: text("Örnek Market"), ReceiptNumber: text("0042"), ContentHash: text("abc"),
			TaxRate: toNumeric(decimal.RequireFromString("20")), TaxAmount: toNumeric(decimal.RequireFromString("20.00")),
			TaxExclusiveAmount: toNumeric(decimal.RequireFromString("100.00")),
		},
		Posting: &db.UpsertReceiptPostingParams{OrganizationID: 1, EngagementID: 2, TaxpayerID: 7, TargetType: TargetExpense,
			AccountCode: text("770"), AccountSource: text("manual"), Confidence: toNumeric(decimal.RequireFromString("1"))},
		UserID: 3,
	}
}

// #1130: the held content is what the import would have written; it comes
// back unchanged from the change request.
func TestHeldExpenseContentRoundTrips(t *testing.T) {
	h := heldExpenseFixture()
	c := expenseChange(h)
	if c.EntityType != periodsrepository.EntityExpense || c.Applier != ApplierExcelExpense || c.Hash != "abc" ||
		len(c.Periods) != 1 || c.Periods[0] != "2026-10" || c.TaxpayerID != 7 {
		t.Fatalf("change %+v", c)
	}
	if c.Diff.Summary.PayableAmount != "120" || c.Diff.Fields["expense_date"].New != "2026-10-03" || c.Diff.Fields["vendor_name"].New != "Örnek Market" {
		t.Fatalf("diff %+v", c.Diff)
	}
	b, err := json.Marshal(c.Content)
	if err != nil {
		t.Fatal(err)
	}
	var back heldExpense
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if !dec(back.Params.Amount).Equal(dec(h.Params.Amount)) || !dec(back.Params.TaxRate).Equal(dec(h.Params.TaxRate)) ||
		!back.Params.ExpenseDate.Time.Equal(h.Params.ExpenseDate.Time) || back.Params.Period != h.Params.Period ||
		back.Params.VendorName != h.Params.VendorName || back.Params.SourceID != h.Params.SourceID || back.UserID != 3 ||
		back.Posting == nil || back.Posting.AccountCode != h.Posting.AccountCode || back.Posting.EngagementID != 2 {
		t.Fatalf("round trip %+v", back)
	}
}

func TestHeldRetailSaleContentRoundTrips(t *testing.T) {
	h := heldRetailSale{
		Params: db.InsertImportedRetailSaleParams{
			TaxpayerID: 7, SourceID: "xlsx:z", SaleDate: pgtype.Date{Time: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), Valid: true},
			Period: text("2026-10"), ZReportNumber: text("0101"), OkcSerialNumber: text("TEST01"),
			TotalAmount: toNumeric(decimal.RequireFromString("1200.00")), ReceiptCount: pgtype.Int4{Int32: 12, Valid: true}, ContentHash: text("z"),
		},
		VatLines: []VatLine{{Rate: decimal.RequireFromString("20"), Base: decimal.RequireFromString("1000"), Tax: decimal.RequireFromString("200")}},
	}
	c := retailSaleChange(h)
	if c.EntityType != periodsrepository.EntityRetailSale || c.Applier != ApplierExcelRetailSale || c.Periods[0] != "2026-10" {
		t.Fatalf("change %+v", c)
	}
	b, err := json.Marshal(c.Content)
	if err != nil {
		t.Fatal(err)
	}
	var back heldRetailSale
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if !dec(back.Params.TotalAmount).Equal(dec(h.Params.TotalAmount)) || back.Params.ReceiptCount != h.Params.ReceiptCount ||
		back.Params.OkcSerialNumber != h.Params.OkcSerialNumber || len(back.VatLines) != 1 || !back.VatLines[0].Tax.Equal(h.VatLines[0].Tax) {
		t.Fatalf("round trip %+v", back)
	}
}

// #1130: held rows stop an unconfirmed import; confirmed, the periods are
// reported sorted. An unguarded import (nil) never stops.
func TestLockedRowsStop(t *testing.T) {
	var none *lockedRows
	if err := none.stop(&ImportResult{}); err != nil {
		t.Fatal(err)
	}
	l := &lockedRows{}
	res := ImportResult{}
	l.count(&res, "2026-10")
	l.count(&res, "2026-09")
	l.count(&res, "2026-10")
	var locked *LockedRowsError
	if err := l.stop(&res); !errors.As(err, &locked) || locked.Rows != 3 || !reflect.DeepEqual(locked.Periods, []string{"2026-09", "2026-10"}) {
		t.Fatalf("unconfirmed: %v", err)
	}
	c := &lockedRows{confirm: true}
	res = ImportResult{}
	c.count(&res, "2026-10")
	if err := c.stop(&res); err != nil || res.Held != 1 || !reflect.DeepEqual(res.HeldPeriods, []string{"2026-10"}) {
		t.Fatalf("confirmed: %+v %v", res, err)
	}
}
