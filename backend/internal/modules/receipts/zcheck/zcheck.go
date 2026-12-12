// Package zcheck owns the checks run on a taxpayer's Z reports, one ÖKC at a
// time: the Z number / day continuity (Z_NUMBER_GAP, Z_NUMBER_DUPLICATE,
// Z_DAY_GAP) and the office's review checks (#1167: HIGH_AMOUNT and
// ROUNDING_DIFFERENCE).
//
// Every path that writes a Z report runs them: the receipt upload and the
// Excel import (receipts/usecase, Device) and the pre-accounting source
// sync with its held records (sources, Recheck). The same producers raise
// the same warnings, so a report is checked the same way wherever it came
// from.
package zcheck

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/posting"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/catalog"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warningsrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/rules"
)

// ContinuityProducer is the data_warning producer of the Z continuity check.
const ContinuityProducer = "control:z_continuity"

// Engine records a producer's findings on an entity (warnings/engine).
type Engine interface {
	Apply(ctx context.Context, s engine.Subject, producer string, ent engine.Entity, owned []string, findings []engine.Finding) (engine.Report, error)
}

// Device runs the continuity check (when okc is a serial number) and the
// review checks on one ÖKC's Z reports (okc "" = the reports without a
// serial number); it returns the ids of the reports with a finding.
func Device(ctx context.Context, q *db.Queries, w Engine, subj engine.Subject, okc string) (map[int64]bool, error) {
	okc = strings.TrimSpace(okc)
	found := map[int64]bool{}
	if okc != "" {
		ids, err := continuity(ctx, q, w, subj, okc)
		if err != nil {
			return found, err
		}
		for id := range ids {
			found[id] = true
		}
	}
	ids, err := review(ctx, q, w, subj, okc)
	for id := range ids {
		found[id] = true
	}
	return found, err
}

// Recheck runs Device for each ÖKC in okcs ("" = the reports without a
// serial number) for the office that serves the taxpayer. It is a side
// effect of writing the Z reports: it runs in a savepoint on tx and a
// failure is only logged, the reports are written anyway. Without an
// active engagement there is no office to warn and nothing runs. It
// returns the number of reports with a finding.
func Recheck(ctx context.Context, tx pgx.Tx, taxpayerID int64, okcs []string) int {
	if tx == nil || taxpayerID <= 0 || len(okcs) == 0 {
		return 0
	}
	eng, err := db.New(tx).GetActiveEngagementForTaxpayer(ctx, taxpayerID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			slog.WarnContext(ctx, "side_effect_failed", "name", "receipt_z_continuity", "error", err)
		}
		return 0
	}
	return RecheckFor(ctx, tx, engine.Subject{OrganizationID: eng.OrganizationID, EngagementID: eng.ID, TaxpayerID: taxpayerID}, okcs)
}

// RecheckFor is Recheck for a known office (an applied change request
// carries it).
func RecheckFor(ctx context.Context, tx pgx.Tx, subj engine.Subject, okcs []string) int {
	if tx == nil || subj.TaxpayerID <= 0 {
		return 0
	}
	seen := map[string]bool{}
	found := map[int64]bool{}
	for _, okc := range okcs {
		okc = strings.TrimSpace(okc)
		if seen[okc] {
			continue
		}
		seen[okc] = true
		ids, err := inSavepoint(ctx, tx, subj, okc)
		if err != nil {
			slog.WarnContext(ctx, "side_effect_failed", "name", "receipt_z_continuity", "error", err)
			continue
		}
		for id := range ids {
			found[id] = true
		}
	}
	return len(found)
}

func inSavepoint(ctx context.Context, tx pgx.Tx, subj engine.Subject, okc string) (map[int64]bool, error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	q := db.New(sp)
	ids, err := Device(ctx, q, engine.New(warningsrepo.NewWarnings(q), warningsrepo.NewConfig(q)), subj, okc)
	if err != nil {
		_ = sp.Rollback(ctx)
		return nil, err
	}
	return ids, sp.Commit(ctx)
}

// continuity is the continuity check of one ÖKC (okc trimmed, not empty);
// it returns the ids of the reports with a finding.
func continuity(ctx context.Context, q *db.Queries, w Engine, subj engine.Subject, okc string) (map[int64]bool, error) {
	rows, err := q.ListRetailSalesForContinuity(ctx, db.ListRetailSalesForContinuityParams{TaxpayerID: subj.TaxpayerID, OkcSerialNumber: pgtype.Text{String: okc, Valid: true}})
	if err != nil {
		return nil, err
	}
	days := make([]posting.ZDay, 0, len(rows))
	for _, r := range rows {
		days = append(days, posting.ZDay{ID: r.ID, Date: r.SaleDate.Time, Number: r.ZReportNumber.String})
	}
	found := posting.Continuity(days, posting.MaxGapDays)
	out := map[int64]bool{}
	for _, r := range rows {
		id := r.ID
		var findings []engine.Finding
		for _, f := range found[r.ID] {
			f.Params["okc_serial_number"] = okc
			findings = append(findings, engine.Finding{Code: f.Code, Params: f.Params})
		}
		if len(findings) > 0 {
			out[id] = true
		}
		if _, err := w.Apply(ctx, subj, ContinuityProducer,
			engine.Entity{Type: catalog.EntityRetailSale, ID: &id, Period: r.Period.String}, posting.ZCodes, findings); err != nil {
			return out, err
		}
	}
	return out, nil
}

// review runs the office's document review checks on every Z report of one
// ÖKC ("" = the reports without a serial number, #1167): HIGH_AMOUNT when
// the grand total is above the high amount limit (the taxpayer's own limit
// when set, else the office's) and ROUNDING_DIFFERENCE when the VAT rate
// lines or the header totals miss the grand total by more than the kuruş
// farkı eşiği. A rejected report's warnings resolve. It returns the ids of
// the reports with a finding.
func review(ctx context.Context, q *db.Queries, w Engine, subj engine.Subject, okc string) (map[int64]bool, error) {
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

func dec(n pgtype.Numeric) decimal.Decimal {
	if !n.Valid || n.Int == nil {
		return decimal.Zero
	}
	return decimal.NewFromBigInt(n.Int, n.Exp)
}

func decPtr(n pgtype.Numeric) *decimal.Decimal {
	if !n.Valid || n.Int == nil {
		return nil
	}
	d := decimal.NewFromBigInt(n.Int, n.Exp)
	return &d
}
