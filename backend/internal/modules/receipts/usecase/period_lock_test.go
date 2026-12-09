package usecase

import (
	"context"
	"errors"
	"fmt"
	"testing"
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
