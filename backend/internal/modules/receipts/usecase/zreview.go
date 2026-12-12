package usecase

import (
	"context"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/posting"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/catalog"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warningsrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/rules"
)

// reviewZReports runs the office's document review checks on every Z report
// of one ÖKC ("" = the reports without a serial number, #1167): HIGH_AMOUNT
// when the grand total is above the high amount limit (the taxpayer's own
// limit when set, else the office's) and ROUNDING_DIFFERENCE when the VAT
// rate lines or the header totals miss the grand total by more than the
// kuruş farkı eşiği. A rejected report's warnings resolve. It returns the
// ids of the reports with a finding.
func reviewZReports(ctx context.Context, q *db.Queries, w WarningEngine, subj engine.Subject, okc string) (map[int64]bool, error) {
	rows, err := q.ListRetailSalesForReview(ctx, db.ListRetailSalesForReviewParams{TaxpayerID: subj.TaxpayerID, Okc: okc})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	cfg, err := warningsrepo.NewConfig(q).Resolve(ctx, subj, []string{rules.CodeHighAmount, rules.CodeRounding})
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	vat, err := q.ListRetailSaleVatLines(ctx, db.ListRetailSaleVatLinesParams{TaxpayerID: subj.TaxpayerID, Ids: ids})
	if err != nil {
		return nil, err
	}
	lines := map[int64][]posting.ZVatLine{}
	for _, l := range vat {
		lines[l.RetailSaleID] = append(lines[l.RetailSaleID], posting.ZVatLine{Rate: dec(l.TaxRate), Base: dec(l.TaxBase), Tax: dec(l.TaxAmount)})
	}
	found := map[int64]bool{}
	for _, r := range rows {
		if !r.Period.Valid {
			continue // no period, no warning (the report is incomplete anyway)
		}
		in := rules.ZReportInput{EntityID: r.ID, Period: r.Period.String, Rejected: r.ApprovalStatus == "rejected", Total: dec(r.TotalAmount)}
		if d, ok := posting.ZBreakdownDifference(in.Total, decPtr(r.SubtotalAmount), decPtr(r.TaxAmount), lines[r.ID]); ok {
			in.Difference = &d
		}
		high, rounding, err := rules.ZReport(in, cfg)
		if err != nil {
			return found, err
		}
		if len(high)+len(rounding) > 0 {
			found[r.ID] = true
		}
		id := r.ID
		ent := engine.Entity{Type: catalog.EntityRetailSale, ID: &id, Period: r.Period.String}
		if _, err := w.Apply(ctx, subj, rules.DocumentProducer, ent, rules.ZReportHighCodes, high); err != nil {
			return found, err
		}
		if _, err := w.Apply(ctx, subj, rules.RoundingProducer, ent, rules.ZReportRoundingCodes, rounding); err != nil {
			return found, err
		}
	}
	return found, nil
}
