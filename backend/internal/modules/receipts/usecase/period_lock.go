package usecase

import (
	"context"
	"errors"
	"sort"

	"github.com/jackc/pgx/v5"

	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
)

// ErrPeriodLocked: an office edit of an existing expense or Z report would
// change a locked period (#1130). Wrapped in *PeriodLockedError, which names
// the period. New records of a locked period (a manual expense, an upload)
// are not refused: they are written and the late document tracking
// (latedocs, #780 C) asks the office what to do with them.
var ErrPeriodLocked = errors.New("receipts: the period is locked")

// PeriodLockedError names the locked period an office edit was refused for.
type PeriodLockedError struct{ Period string }

func (e *PeriodLockedError) Error() string { return "receipts: the period " + e.Period + " is locked" }

// Unwrap makes errors.Is(err, ErrPeriodLocked) hold.
func (e *PeriodLockedError) Unwrap() error { return ErrPeriodLocked }

// checkOpenPeriods refuses an office edit that touches a locked period: the
// record's current period and, for an edit that moves it, the new one. It
// runs in the edit's transaction: Guard.Check takes the shared advisory lock
// of (taxpayer, period) first, so a period locked meanwhile waits for the
// edit to end and an edit cannot land in a period that got locked after the
// check. Empty periods (a record without a date) are skipped.
func checkOpenPeriods(ctx context.Context, tx pgx.Tx, taxpayerID int64, periods ...string) error {
	seen := map[string]bool{}
	var list []string
	for _, p := range periods {
		if p != "" && !seen[p] {
			seen[p] = true
			list = append(list, p)
		}
	}
	sort.Strings(list) // a fixed order across concurrent edits
	g := periodsrepository.NewGuard()
	for _, p := range list {
		lock, err := g.Check(ctx, tx, taxpayerID, p)
		if err != nil {
			return err
		}
		if lock != nil {
			return &PeriodLockedError{Period: p}
		}
	}
	return nil
}
