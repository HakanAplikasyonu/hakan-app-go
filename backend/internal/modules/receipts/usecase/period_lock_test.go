package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/sheet"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

func TestPeriodLockedErrorNamesThePeriod(t *testing.T) {
	err := fmt.Errorf("wrapped: %w", &PeriodLockedError{Period: "2026-10"})
	var pl *PeriodLockedError
	if !errors.Is(err, ErrPeriodLocked) || !errors.As(err, &pl) || pl.Period != "2026-10" {
		t.Fatalf("%v", err)
	}
	if errors.Is(err, ErrState) || errors.Is(err, ErrInvalid) {
		t.Fatal("a locked period is not a state or input error")
	}
}

// Without a period (a record with no date) nothing is checked, so no
// transaction is needed.
func TestCheckOpenPeriodsSkipsEmptyPeriods(t *testing.T) {
	if err := checkOpenPeriods(context.Background(), nil, 1, "", ""); err != nil {
		t.Fatal(err)
	}
}

// Only the office's direct upload refuses locked rows; the plain import
// (the common Excel import, demo seed) is not touched by the rule here.
// Neither case reaches the database when the rule is off or the date does
// not read (tx is nil).
func TestLockedSheetRowOnlyForDirectUpload(t *testing.T) {
	sc := engagementctx.Scope{TaxpayerID: 1}
	row := sheet.Parsed{Line: 2, Row: sheet.Row{"date": "03.10.2026", "total": "10"}}
	msg, err := lockedSheetRow(context.Background(), nil, sc, row)
	if err != nil || msg != "" {
		t.Fatalf("plain import: %q %v", msg, err)
	}
	direct := context.WithValue(context.Background(), refuseLockedRowsKey{}, true)
	bad := sheet.Parsed{Line: 3, Row: sheet.Row{"date": "not a date"}}
	if msg, err := lockedSheetRow(direct, nil, sc, bad); err != nil || msg != "" {
		t.Fatalf("unreadable date is left to the row checks: %q %v", msg, err)
	}
}

func TestLockedRowMessage(t *testing.T) {
	m := lockedRowMessage("2026-10")
	if !strings.Contains(m, "2026-10") || !strings.Contains(m, "kilitli") {
		t.Fatal(m)
	}
}
