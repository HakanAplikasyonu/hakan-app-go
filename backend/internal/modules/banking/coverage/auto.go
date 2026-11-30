package coverage

import (
	"context"
	"errors"
	"fmt"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// Ay başı otomatik ekstre talebi (#780): with the office setting
// bank_statement_auto_request on, the missing statements of last month are
// requested from every taxpayer on days 1–5 of the month, without anyone
// pressing "İste". It is the same request the office opens by hand (title
// "Akbank TRY hesabı – Ekim 2026 ekstresi", five days, push notification to
// the mükellef app; no SMS). A request already open is not opened again and
// a statement that arrived is no longer missing, so the daily run is safe to
// repeat; the import closes the request (CloseArrived).

// AutoRequestLastDay: the automatic request runs on days 1..5 (Türkiye time),
// the document collection week.
const AutoRequestLastDay = 5

// AutoQueries lists the engagements of the offices that turned it on.
type AutoQueries interface {
	ListAutoStatementRequestEngagements(ctx context.Context) ([]db.ListAutoStatementRequestEngagementsRow, error)
}

// AutoRequest opens last month's missing statement requests for every
// engagement of an office with the setting on and returns how many requests
// it opened. Outside days 1–5 it does nothing. An engagement that fails does
// not stop the others; the errors are returned together.
func (s *Service) AutoRequest(ctx context.Context, list AutoQueries) (int, error) {
	now := s.now().In(istanbul)
	if now.Day() > AutoRequestLastDay {
		return 0, nil
	}
	rows, err := list.ListAutoStatementRequestEngagements(ctx)
	if err != nil {
		return 0, fmt.Errorf("coverage: auto request engagements: %w", err)
	}
	periods := Periods(now)
	last := periods[len(periods)-1]
	created := 0
	var errs []error
	for _, r := range rows {
		scope := engagementctx.Scope{ID: r.ID, UUID: r.Uuid, OrganizationID: r.OrganizationID,
			TaxpayerID: r.TaxpayerID, TaxpayerUUID: r.TaxpayerUuid, Status: "active"}
		n, err := s.requestMonth(ctx, scope, last)
		created += n
		if err != nil {
			errs = append(errs, fmt.Errorf("engagement %d: %w", r.ID, err))
		}
	}
	return created, errors.Join(errs...)
}

// requestMonth requests the engagement's missing statements of period.
func (s *Service) requestMonth(ctx context.Context, scope engagementctx.Scope, period string) (int, error) {
	st, err := s.Status(ctx, scope)
	if err != nil || !st.Enabled {
		return 0, err
	}
	var items []RequestItem
	for _, a := range st.Items {
		for _, m := range a.Months {
			if m.Period == period && m.Status == StatusMissing && !m.Requested {
				items = append(items, RequestItem{CashBoxUUID: a.CashBoxUUID, Period: period})
			}
		}
	}
	if len(items) == 0 {
		return 0, nil
	}
	if len(items) > MaxRequestItems {
		items = items[:MaxRequestItems]
	}
	res, err := s.Request(ctx, scope, 0, RequestInput{Items: items})
	return len(res.Created), err
}
