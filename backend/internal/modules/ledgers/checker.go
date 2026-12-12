package ledgers

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/catalog"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
)

// Producer of the e-defter berat warning (05 §1: control:<rule>).
const Producer = "control:edefter_berat"

// CodeBeratMissing: the berats of a period were not kept by its deadline
// (seed 000303_edefter_archive).
const CodeBeratMissing = "EDEFTER_BERAT_MISSING"

// CheckQueries is the db subset the checker uses besides Queries.
type CheckQueries interface {
	ListEDefterWarningSubjects(ctx context.Context) ([]db.ListEDefterWarningSubjectsRow, error)
	AutoResolveOtherEDefterWarnings(ctx context.Context, arg db.AutoResolveOtherEDefterWarningsParams) (int64, error)
}

// BeratInput is one taxpayer's e-defter periods on one day.
type BeratInput struct {
	Periods []EDefterPeriod
}

// BeratRule raises EDEFTER_BERAT_MISSING on every overdue period
// (engine.Rule[BeratInput]). Params are stable (an acknowledged warning
// stays acknowledged until they change): the deadline and what is missing.
type BeratRule struct{}

var _ engine.Rule[BeratInput] = BeratRule{}

// Producer implements engine.Rule.
func (BeratRule) Producer() string { return Producer }

// Codes implements engine.Rule.
func (BeratRule) Codes() []string { return []string{CodeBeratMissing} }

// Check implements engine.Rule: every period is an outcome, so a period
// that got its berats closes its warning.
func (BeratRule) Check(in BeratInput, _ map[string]engine.Effective) ([]engine.Outcome, error) {
	out := make([]engine.Outcome, 0, len(in.Periods))
	for _, p := range in.Periods {
		o := engine.Outcome{
			Entity: engine.Entity{Type: catalog.EntityPeriod, Period: p.Period},
			Owned:  []string{CodeBeratMissing},
		}
		if p.Status == EDefterOverdue {
			o.Findings = []engine.Finding{{Code: CodeBeratMissing, Params: map[string]any{
				"period": p.Period, "due_date": p.DueDate, "missing": strings.Join(p.MissingParts(), ","),
			}}}
		}
		out = append(out, o)
	}
	return out, nil
}

// Checker refreshes the berat warnings: after an upload (API) and
// periodically across offices (worker), since a deadline passes without
// any write.
type Checker struct {
	svc    *Service
	q      CheckQueries
	engine *engine.Engine
}

// NewChecker builds a checker over the service's queries.
func NewChecker(svc *Service, q CheckQueries, e *engine.Engine) *Checker {
	return &Checker{svc: svc, q: q, engine: e}
}

// WithWarnings refreshes the berat warnings after every change (best
// effort: a failure is logged, the upload stands).
func (s *Service) WithWarnings(c *Checker) *Service {
	s.afterChange = func(ctx context.Context, sub Subject) {
		if sub.TaxpayerID <= 0 {
			return
		}
		if _, err := c.Check(ctx, engine.Subject{OrganizationID: sub.OrganizationID, EngagementID: sub.EngagementID, TaxpayerID: sub.TaxpayerID}, sub.StartedAt); err != nil {
			s.log.WarnContext(ctx, "ledgers: berat warnings", "engagement", sub.EngagementID, "error", err)
		}
	}
	return s
}

// Periods are the e-defter periods the warning looks at: the expected
// periods (engagement start or the earliest book, at most three years) of
// a taxpayer that keeps an e-defter; none otherwise.
func (c *Checker) periods(ctx context.Context, s engine.Subject, started time.Time) ([]EDefterPeriod, error) {
	sub := Subject{OrganizationID: s.OrganizationID, EngagementID: s.EngagementID, TaxpayerID: s.TaxpayerID, StartedAt: started}
	set, err := c.svc.settings(ctx, sub)
	if err != nil {
		return nil, err
	}
	items, err := c.svc.items(ctx, sub)
	if err != nil {
		return nil, err
	}
	files := make([]EDefterFile, 0, len(items))
	edefter := set.EDefter
	for _, it := range items {
		switch it.Kind {
		case "e_defter_yevmiye", "e_defter_kebir", "berat":
			edefter = true
			files = append(files, EDefterFile{Kind: it.Kind, Period: it.Period, BeratOf: it.BeratOf})
		}
	}
	if !edefter {
		return nil, nil
	}
	tp, err := c.svc.q.GetLedgerTaxpayer(ctx, db.GetLedgerTaxpayerParams{OrganizationID: s.OrganizationID, EngagementID: s.EngagementID})
	if err != nil {
		return nil, fmt.Errorf("ledgers: taxpayer: %w", err)
	}
	rule, err := c.svc.dueRule(ctx, s.OrganizationID, tp.Kind == "legal")
	if err != nil {
		return nil, err
	}
	now := c.svc.now()
	kind := set.PeriodKind
	expected := ExpectedPeriods(kind, startOf(started, items), now)
	return BuildEDefterPeriods(kind, expected, files, rule, lastCompletedBucket(kind, now), "", todayIn(now)), nil
}

// Check refreshes the berat warnings of one engagement; warnings of
// periods no longer looked at close.
func (c *Checker) Check(ctx context.Context, s engine.Subject, started time.Time) (engine.Report, error) {
	periods, err := c.periods(ctx, s, started)
	if err != nil {
		return engine.Report{}, err
	}
	rep, err := engine.Run(ctx, c.engine, s, BeratRule{}, BeratInput{Periods: periods})
	if err != nil {
		return rep, err
	}
	keys := make([]string, 0, len(periods))
	for _, p := range periods {
		keys = append(keys, p.Period)
	}
	n, err := c.q.AutoResolveOtherEDefterWarnings(ctx, db.AutoResolveOtherEDefterWarningsParams{
		OrganizationID: s.OrganizationID, EngagementID: s.EngagementID, Periods: keys,
	})
	if err != nil {
		return rep, fmt.Errorf("ledgers: resolve others: %w", err)
	}
	rep.AutoResolved += int(n)
	return rep, nil
}

// Sweep checks every active engagement that keeps an e-defter (or still
// has an open berat warning) across offices; the caller runs it with the
// row level security bypass (rls.System). Returns how many warnings were
// opened. One engagement's failure does not stop the others.
func (c *Checker) Sweep(ctx context.Context) (int, error) {
	subjects, err := c.q.ListEDefterWarningSubjects(ctx)
	if err != nil {
		return 0, fmt.Errorf("ledgers: warning subjects: %w", err)
	}
	created := 0
	var firstErr error
	for _, s := range subjects {
		var started time.Time
		if s.StartedAt.Valid {
			started = s.StartedAt.Time
		}
		rep, err := c.Check(ctx, engine.Subject{OrganizationID: s.OrganizationID, EngagementID: s.EngagementID, TaxpayerID: s.TaxpayerID}, started)
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("engagement %d: %w", s.EngagementID, err)
			}
			continue
		}
		created += rep.Created
	}
	return created, firstErr
}
