package lucalists

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/periodq"
)

// GroupListSummary counts one invoice list of the grouped preview.
type GroupListSummary struct {
	List List `json:"list"`
	// Invoices: the invoices that would go; Entries: the grouped fişler
	// they make.
	Invoices int `json:"invoices"`
	Entries  int `json:"entries"`
	// Skipped: invoices (or whole groups) left out; Check: lines written
	// with a fallback account; AlreadyExported: invoices already in Luca.
	Skipped         int `json:"skipped"`
	Check           int `json:"check"`
	AlreadyExported int `json:"already_exported"`
}

// GroupPreview is "Aylık toplu fiş önizlemesi" (#1167): the grouped fişler
// the period's invoices would go to Luca as. It is a dry run of the Luca
// transfer: nothing is written, recorded or sent.
type GroupPreview struct {
	Period string `json:"period"`
	// Mode is the taxpayer's saved setting (luca_invoice_line_mode); the
	// preview shows the groups whatever it is.
	Mode ae.InvoiceLineMode `json:"mode"`
	// Date: the grouped fişler's date, the month's last day.
	Date   string             `json:"date"`
	Groups []GroupView        `json:"groups"`
	Lists  []GroupListSummary `json:"lists"`
}

// InvoiceGroups previews the period's grouped invoice fişler, purchases
// then sales. İşletme defteri / serbest meslek has no account codes:
// ErrInvalid.
func (s *Service) InvoiceGroups(ctx context.Context, sc engagementctx.Scope, period string) (GroupPreview, error) {
	period = strings.TrimSpace(period)
	if !periodq.Valid(period) {
		return GroupPreview{}, fmt.Errorf("%w: period must be YYYY-MM", ErrInvalid)
	}
	m, err := s.q.GetLucaInvoiceLineMode(ctx, db.GetLucaInvoiceLineModeParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID})
	if err != nil {
		return GroupPreview{}, err
	}
	out := GroupPreview{Period: period, Mode: ae.InvoiceLineMode(m).OrDefault(), Date: MonthEnd(period).Format(time.DateOnly),
		Groups: []GroupView{}, Lists: []GroupListSummary{}}
	for _, list := range []List{IncomingInvoices, OutgoingInvoices} {
		res, err := s.Export(ctx, sc, 0, list, Input{Period: period, DryRun: true, Groups: true})
		if err != nil && !errors.Is(err, ErrNothingToExport) {
			return GroupPreview{}, err
		}
		rep := res.Report
		out.Groups = append(out.Groups, res.Groups...)
		out.Lists = append(out.Lists, GroupListSummary{List: list, Invoices: rep.Exported, Entries: rep.Entries,
			Skipped: len(rep.Skipped), Check: len(rep.Check), AlreadyExported: len(rep.AlreadyExported)})
	}
	return out, nil
}
