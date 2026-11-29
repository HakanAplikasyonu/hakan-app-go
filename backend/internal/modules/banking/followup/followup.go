// Package followup runs the server-side steps after bank movements arrive
// outside the panel upload (#780): the WhatsApp extension's statement and
// the bank web service's "şimdi çek". The panel upload matches on the server
// and asks for account suggestions from the browser (its toast offers the
// bulk approval); the other channels had neither, so their lines reached the
// office without invoice matches or account codes.
package followup

import (
	"context"
	"errors"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/posting"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/ledger"
)

// Matcher matches a period's movements to invoices (banking/matching).
type Matcher interface {
	MatchPeriod(ctx context.Context, scope engagementctx.Scope, period string) error
}

// Poster proposes counter accounts for a period (banking/posting.Workflow).
type Poster interface {
	Run(ctx context.Context, sub posting.Subject, period string) (posting.RunResult, error)
}

// Runner is nil-safe: a missing step is skipped.
type Runner struct {
	Match Matcher
	Post  Poster
}

// MaxPeriods caps the months one arrival touches.
const MaxPeriods = 12

// AfterImport matches, then suggests accounts for each period (the account
// suggestion uses the matched invoice). Both are best effort: the movements
// are stored either way and the office can run either step again from the
// movement screen. Single-entry books get no account suggestions.
func (r *Runner) AfterImport(ctx context.Context, scope engagementctx.Scope, periods []string) {
	if r == nil {
		return
	}
	if len(periods) > MaxPeriods {
		periods = periods[len(periods)-MaxPeriods:]
	}
	sub := posting.Subject{OrganizationID: scope.OrganizationID, EngagementID: scope.ID, TaxpayerID: scope.TaxpayerID}
	for _, p := range periods {
		if r.Match != nil {
			_ = database.BestEffort(ctx, "bank_followup_match", func(ctx context.Context) error {
				return r.Match.MatchPeriod(ctx, scope, p)
			})
		}
		if r.Post != nil {
			_ = database.BestEffort(ctx, "bank_followup_postings", func(ctx context.Context) error {
				_, err := r.Post.Run(ctx, sub, p)
				if errors.Is(err, ledger.ErrNotBalanceSheet) || errors.Is(err, posting.ErrNoReview) {
					return nil
				}
				return err
			})
		}
	}
}

// Months lists the months (YYYY-MM) from from to to, oldest first, at most
// MaxPeriods (the newest ones).
func Months(from, to time.Time) []string {
	if to.Before(from) {
		return nil
	}
	m := time.Date(from.Year(), from.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(to.Year(), to.Month(), 1, 0, 0, 0, 0, time.UTC)
	var out []string
	for !m.After(end) {
		out = append(out, m.Format("2006-01"))
		m = m.AddDate(0, 1, 0)
	}
	if len(out) > MaxPeriods {
		out = out[len(out)-MaxPeriods:]
	}
	return out
}
