package sgknotices

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
)

// maxLookbackDays bounds the exits read for SGK_EXIT_NOTICE_MISSING; the
// rule narrows them to the configured lookback_days.
const maxLookbackDays = 366

// CheckQueries is the db subset the checker uses.
type CheckQueries interface {
	ListUnfiledSgkNotices(ctx context.Context, taxpayerID int64) ([]db.ListUnfiledSgkNoticesRow, error)
	ListExitsWithoutNotice(ctx context.Context, arg db.ListExitsWithoutNoticeParams) ([]db.ListExitsWithoutNoticeRow, error)
	ListSgkNoticeWarningSubjects(ctx context.Context, since pgtype.Date) ([]db.ListSgkNoticeWarningSubjectsRow, error)
	AutoResolveOtherSgkNoticeWarnings(ctx context.Context, arg db.AutoResolveOtherSgkNoticeWarningsParams) (int64, error)
}

// Checker raises the notice warnings of an engagement: on every notice
// write (API) and periodically across offices (worker), since a deadline
// comes closer without any write.
type Checker struct {
	q      CheckQueries
	engine *engine.Engine
	now    func() time.Time
}

// NewChecker builds a checker.
func NewChecker(q CheckQueries, e *engine.Engine) *Checker {
	return &Checker{q: q, engine: e, now: time.Now}
}

// WithClock overrides the clock (tests).
func (c *Checker) WithClock(now func() time.Time) *Checker { c.now = now; return c }

func (c *Checker) since(today time.Time) pgtype.Date {
	return pgtype.Date{Time: today.AddDate(0, 0, -maxLookbackDays), Valid: true}
}

// Check refreshes the warnings of one engagement. Warnings of notices that
// were filed, and of exits that got a notice record, are closed.
func (c *Checker) Check(ctx context.Context, s engine.Subject) (engine.Report, error) {
	today := Today(c.now())
	open, err := c.q.ListUnfiledSgkNotices(ctx, s.TaxpayerID)
	if err != nil {
		return engine.Report{}, fmt.Errorf("sgknotices: open notices: %w", err)
	}
	exits, err := c.q.ListExitsWithoutNotice(ctx, db.ListExitsWithoutNoticeParams{TaxpayerID: s.TaxpayerID, Since: c.since(today)})
	if err != nil {
		return engine.Report{}, fmt.Errorf("sgknotices: exits: %w", err)
	}
	in := RuleInput{Today: today, Notices: make([]OpenNotice, 0, len(open)), Exits: make([]MissingExit, 0, len(exits))}
	noticeIDs := make([]int64, 0, len(open))
	for _, n := range open {
		in.Notices = append(in.Notices, OpenNotice{
			ID: n.ID, Kind: n.Kind, Employee: n.EmployeeName, EventDate: n.EventDate.Time, Due: n.DueDate.Time,
		})
		noticeIDs = append(noticeIDs, n.ID)
	}
	employeeIDs := make([]int64, 0, len(exits))
	for _, x := range exits {
		in.Exits = append(in.Exits, MissingExit{EmployeeID: x.ID, Employee: x.FullName, ExitDate: x.ExitDate.Time})
		employeeIDs = append(employeeIDs, x.ID)
	}
	rep, err := engine.Run(ctx, c.engine, s, Rule{}, in)
	if err != nil {
		return rep, err
	}
	n, err := c.q.AutoResolveOtherSgkNoticeWarnings(ctx, db.AutoResolveOtherSgkNoticeWarningsParams{
		OrganizationID: s.OrganizationID, EngagementID: s.EngagementID, NoticeIds: noticeIDs, EmployeeIds: employeeIDs,
	})
	if err != nil {
		return rep, fmt.Errorf("sgknotices: resolve others: %w", err)
	}
	rep.AutoResolved += int(n)
	return rep, nil
}

// Sweep checks every active engagement whose taxpayer has an open notice, a
// recent exit or an open notice warning, across offices; the caller runs it
// with the row level security bypass (rls.System). Returns how many
// warnings were opened. One engagement's failure does not stop the others.
func (c *Checker) Sweep(ctx context.Context) (int, error) {
	subjects, err := c.q.ListSgkNoticeWarningSubjects(ctx, c.since(Today(c.now())))
	if err != nil {
		return 0, fmt.Errorf("sgknotices: subjects: %w", err)
	}
	created := 0
	var firstErr error
	for _, s := range subjects {
		rep, err := c.Check(ctx, engine.Subject{OrganizationID: s.OrganizationID, EngagementID: s.EngagementID, TaxpayerID: s.TaxpayerID})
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
