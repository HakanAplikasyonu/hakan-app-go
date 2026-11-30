package usecase

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
)

// Toplu onay (#780): her koşul belgeyi tek başına dışarıda bırakır.
func TestCleanReasonsEachCondition(t *testing.T) {
	today := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	clean := cleanInput{HasDate: true, Date: today, Today: today, AmountOK: true, AccountOK: true}
	if got := cleanReasons(clean); len(got) != 0 {
		t.Fatalf("clean document has reasons %v", got)
	}
	cases := map[string]func(c *cleanInput){
		SkipPeriodLocked:  func(c *cleanInput) { c.PeriodLocked = true },
		SkipOpenWarning:   func(c *cleanInput) { c.Warnings = []string{"ANY_NEW_CODE"} },
		SkipDuplicate:     func(c *cleanInput) { c.Duplicate = true },
		SkipNeedsReview:   func(c *cleanInput) { c.Review = []string{extract.FieldVendorTaxNumber} },
		SkipLowConfidence: func(c *cleanInput) { c.Low = []string{extract.FieldTotal} },
		SkipAccount:       func(c *cleanInput) { c.AccountOK = false },
		SkipFutureDate:    func(c *cleanInput) { c.Date = today.AddDate(0, 0, 1) },
		SkipIncomplete:    func(c *cleanInput) { c.AmountOK = false },
	}
	for want, mod := range cases {
		c := clean
		mod(&c)
		if got := cleanReasons(c); !slices.Equal(got, []string{want}) {
			t.Errorf("%s: got %v", want, got)
		}
	}
	c := clean
	c.HasDate = false
	if got := cleanReasons(c); !slices.Equal(got, []string{SkipIncomplete}) {
		t.Errorf("no date: %v", got)
	}
	// Bütün nedenler SkipReasons sırasında.
	all := cleanInput{HasDate: true, Date: today.AddDate(0, 0, 3), Today: today, PeriodLocked: true,
		Warnings: []string{"X"}, Duplicate: true, Review: []string{"x"}, Low: []string{"y"}}
	if got := cleanReasons(all); !slices.Equal(got, SkipReasons) {
		t.Errorf("order %v", got)
	}
}

// Eşik sınırı: eşiğe eşit güven geçer, altı kalır; düzeltilen ve
// incelenmiş alan sayılmaz.
func TestLowConfidenceFieldsThreshold(t *testing.T) {
	fields := map[string]extract.Value{
		extract.FieldTotal:      {Raw: "1.200,00", Value: "1200.00", Confidence: 0.85, Valid: true},
		extract.FieldVendorName: {Raw: "Petrol", Value: "Petrol", Confidence: 0.95, Valid: true},
	}
	cur := map[string]string{extract.FieldTotal: "1200", extract.FieldVendorName: "Petrol"}
	if got := lowConfidenceFields(fields, cur, 0.85); len(got) != 0 {
		t.Fatalf("at the threshold: %v", got)
	}
	if got := lowConfidenceFields(fields, cur, 0.86); !slices.Equal(got, []string{extract.FieldTotal}) {
		t.Fatalf("under the threshold: %v", got)
	}
	corrected := map[string]string{extract.FieldTotal: "1250", extract.FieldVendorName: "Petrol"}
	if got := lowConfidenceFields(fields, corrected, 0.99); !slices.Equal(got, []string{extract.FieldVendorName}) {
		t.Fatalf("corrected field still listed: %v", got)
	}
	v := fields[extract.FieldVendorName]
	v.Reviewed = true
	fields[extract.FieldVendorName] = v
	if got := lowConfidenceFields(fields, corrected, 0.99); len(got) != 0 {
		t.Fatalf("reviewed field still listed: %v", got)
	}
}

func TestCheckBulkThreshold(t *testing.T) {
	for _, ok := range []string{"0.80", "0.85", "0.99"} {
		if err := CheckBulkThreshold(decimal.RequireFromString(ok)); err != nil {
			t.Errorf("%s refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"0.79", "1", "0.995", "0.5"} {
		if err := CheckBulkThreshold(decimal.RequireFromString(bad)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestBlockedJournals(t *testing.T) {
	rows := []db.ListBulkApprovalJournalsRow{
		{EntryNo: 1, Status: "draft"},
		{EntryNo: 2, Status: "approved"},
		{EntryNo: 3, Status: "draft", Exported: true},
	}
	if got := blockedJournals(rows); !slices.Equal(got, []string{"#2", "#3"}) {
		t.Fatalf("blocked %v", got)
	}
}
