package journals

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

// #574: içe aktarılan dönemin mizan durumu.
func TestTransferCheck(t *testing.T) {
	imported := time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)
	before, after := imported.Add(-time.Hour), imported.Add(time.Hour)
	cases := []struct {
		name    string
		checked bool
		runAt   *time.Time
		issues  int64
		want    string
	}{
		{"never compared", false, nil, 0, CheckNone},
		{"compared before import", true, &before, 0, CheckStale},
		{"stale even with differences", true, &before, 4, CheckStale},
		{"matches", true, &after, 0, CheckOK},
		{"differences", true, &after, 3, CheckDifferences},
	}
	for _, c := range cases {
		got := transferCheck(c.checked, c.runAt, c.issues, &imported)
		if got.Status != c.want {
			t.Errorf("%s: %s, want %s", c.name, got.Status, c.want)
		}
		if c.want == CheckDifferences && got.Issues != c.issues {
			t.Errorf("%s: issues %d", c.name, got.Issues)
		}
	}
	if got := transferCheck(true, &before, 0, nil); got.Status != CheckOK {
		t.Errorf("no import time: %s", got.Status)
	}
}

// #1167 Aktarımlar özeti: kaynak satırları mükellef ve tür başına toplanır.
func TestMonthKindCounts(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	rows := []db.ListOfficeDraftKindCountsRow{
		{EngagementUuid: a, Source: "bank_transactions", Status: "draft", N: 2},
		{EngagementUuid: a, Source: "bank_transactions", Status: "exported", N: 3},
		{EngagementUuid: a, Source: "invoice", DocumentType: "invoice_purchase", Status: "approved", N: 1},
		{EngagementUuid: a, DocumentType: "invoice_purchase", Status: "exported", N: 1},
		{EngagementUuid: b, Source: "receipt", TargetType: "retail_sale", Status: "approved", N: 4},
		{EngagementUuid: b, Status: "draft", N: 1},
	}
	got := monthKindCounts(rows)
	want := []MonthKindCount{
		{EngagementUUID: a, Kind: PreviewPurchaseInvoice, Total: 2, Approved: 1, Exported: 1},
		{EngagementUUID: a, Kind: PreviewBank, Total: 5, Exported: 3},
		{EngagementUUID: b, Kind: PreviewZReport, Total: 4, Approved: 4},
		{EngagementUUID: b, Kind: PreviewOther, Total: 1},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}
