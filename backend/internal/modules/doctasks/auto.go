package doctasks

import (
	"context"
	"errors"
	"fmt"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/doctasks/missingdocs"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// Ay başı otomatik belge talebi (#780, the bank statement's sibling in
// banking/coverage): with the office settings z_reports_auto_request,
// expenses_auto_request and purchase_invoices_auto_request (each on its own)
// last month's missing Z reports, expense receipts and paper purchase
// invoices are requested from every taxpayer on days 1–5 of the month. The
// request is the one "Eksik belgeleri iste" opens by hand (same title, note
// and five days), so a request opened by hand is not opened again. A kind is
// asked at most once per taxpayer and period: a request with the same title
// for that month (open, submitted, done or cancelled), a document of the
// month already in, or an upload waiting to be processed skips it. The
// daily runs and restarts are therefore safe to repeat.

// AutoRequestLastDay: the automatic requests run on days 1..5 (Türkiye
// time), the document collection week.
const AutoRequestLastDay = 5

// AutoKinds lists the kinds a candidate row asks for, in display order.
func AutoKinds(r db.ListAutoMonthlyDocumentCandidatesRow) []string {
	var out []string
	if r.ZReports {
		out = append(out, missingdocs.KindZReports)
	}
	if r.Expenses {
		out = append(out, missingdocs.KindExpenses)
	}
	if r.PurchaseInvoices {
		out = append(out, missingdocs.KindPurchaseInvoices)
	}
	return out
}

// AutoRequestMonthly opens last month's missing Z report, expense and
// purchase invoice requests for every engagement of an office with the
// matching setting on and returns how many it opened. Outside days 1–5 it
// does nothing. An engagement that fails does not stop the others; the
// errors are returned together.
func (s *Service) AutoRequestMonthly(ctx context.Context) (int, error) {
	if s.now().In(istanbul).Day() > AutoRequestLastDay {
		return 0, nil
	}
	period := s.previousPeriod()
	rows, err := s.q.ListAutoMonthlyDocumentCandidates(ctx, db.ListAutoMonthlyDocumentCandidatesParams{
		Period:         period,
		ZTitle:         missingdocs.Title(missingdocs.KindZReports, period, ""),
		ExpensesTitle:  missingdocs.Title(missingdocs.KindExpenses, period, ""),
		PurchasesTitle: missingdocs.Title(missingdocs.KindPurchaseInvoices, period, ""),
	})
	if err != nil {
		return 0, fmt.Errorf("doctasks: auto request candidates: %w", err)
	}
	created := 0
	var errs []error
	for _, r := range rows {
		scope := engagementctx.Scope{ID: r.ID, UUID: r.Uuid, OrganizationID: r.OrganizationID,
			TaxpayerID: r.TaxpayerID, TaxpayerUUID: r.TaxpayerUuid, Status: engagementctx.StatusActive}
		var opened []Task
		for _, kind := range AutoKinds(r) {
			t, err := s.CreateRequest(ctx, scope, 0, RequestInput{
				Title: missingdocs.Title(kind, period, ""), Note: missingdocs.Note(kind),
				DueDays: defaultMissingDueDays, Period: period, silent: true,
			})
			switch {
			case err == nil:
				created++
				opened = append(opened, t)
			case errors.Is(err, ErrRequestExists):
			default:
				errs = append(errs, fmt.Errorf("engagement %d %s: %w", r.ID, kind, err))
			}
		}
		// One message per taxpayer however many requests were opened.
		switch len(opened) {
		case 0:
		case 1:
			s.notifyRequested(ctx, scope, opened[0])
		default:
			s.notifyRequested(ctx, scope, combineTasks(opened))
		}
	}
	return created, errors.Join(errs...)
}
