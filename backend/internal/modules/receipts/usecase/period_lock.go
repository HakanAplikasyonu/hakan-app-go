package usecase

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"

	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/sheet"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// ErrPeriodLocked: an office write (a manual expense, an expense or Z
// report edit) would change a locked period (#1130). Wrapped in
// *PeriodLockedError, which names the period.
var ErrPeriodLocked = errors.New("receipts: the period is locked")

// PeriodLockedError names the locked period an office write was refused for.
type PeriodLockedError struct{ Period string }

func (e *PeriodLockedError) Error() string { return "receipts: the period " + e.Period + " is locked" }

// Unwrap makes errors.Is(err, ErrPeriodLocked) hold.
func (e *PeriodLockedError) Unwrap() error { return ErrPeriodLocked }

// checkOpenPeriods refuses an office write that touches a locked period:
// the record's current period and, for an edit that moves it, the new one.
// It runs in the write's transaction: Guard.Check takes the shared advisory
// lock of (taxpayer, period) first, so a period locked meanwhile waits for
// the write to end and a write cannot land in a period that got locked
// after the check. Empty periods (a record without a date) are skipped.
func checkOpenPeriods(ctx context.Context, tx pgx.Tx, taxpayerID int64, periods ...string) error {
	seen := map[string]bool{}
	var list []string
	for _, p := range periods {
		if p != "" && !seen[p] {
			seen[p] = true
			list = append(list, p)
		}
	}
	sort.Strings(list) // a fixed order across concurrent writes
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

// refuseLockedRowsKey marks the office's direct sheet upload (see
// ImportExpensesDirect).
type refuseLockedRowsKey struct{}

// ImportExpensesDirect is the office's own expense sheet upload (POST
// .../expenses/import, #1130): ImportExpenses, but a row of a locked period
// is not written and is listed in ImportResult.Errors with its line, like
// any other refused row; the other rows are written. (The common Excel
// import holds such rows in change requests instead; this upload is a
// manual write, so the office is told to unlock the period first.)
func (s *Service) ImportExpensesDirect(ctx context.Context, sc engagementctx.Scope, userID int64, name string, data []byte) (ImportResult, error) {
	return s.ImportExpenses(context.WithValue(ctx, refuseLockedRowsKey{}, true), sc, userID, name, data)
}

// ImportRetailSalesDirect is the office's own Z report sheet upload (POST
// .../retail-sales/import), with the locked-period rule of
// ImportExpensesDirect.
func (s *Service) ImportRetailSalesDirect(ctx context.Context, sc engagementctx.Scope, name string, data []byte) (ImportResult, error) {
	return s.ImportRetailSales(context.WithValue(ctx, refuseLockedRowsKey{}, true), sc, name, data)
}

// lockedSheetRow reports why a sheet row is refused for its locked period
// (an empty message when it is not, or when the upload is not the office's
// direct one). A row whose date does not read is left to the row's own
// checks. The period's advisory lock is held until tx ends.
func lockedSheetRow(ctx context.Context, tx pgx.Tx, sc engagementctx.Scope, pr sheet.Parsed) (string, error) {
	if on, _ := ctx.Value(refuseLockedRowsKey{}).(bool); !on {
		return "", nil
	}
	date, ok := sheet.Date(pr.Row["date"])
	if !ok {
		return "", nil
	}
	err := checkOpenPeriods(ctx, tx, sc.TaxpayerID, date.Format("2006-01"))
	var locked *PeriodLockedError
	if errors.As(err, &locked) {
		return lockedRowMessage(locked.Period), nil
	}
	return "", err
}

// lockedRowMessage is the row error of a locked period (Turkish, like the
// other row errors of the sheet upload).
func lockedRowMessage(period string) string {
	return fmt.Sprintf("%s dönemi kilitli; satır alınmadı. Bu satırı eklemek için önce dönemi açın.", period)
}
