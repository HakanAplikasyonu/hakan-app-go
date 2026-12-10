package posting

import (
	"context"
	"errors"
	"fmt"

	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// MaxRebuildDrafts bounds one rebuild call; a period with more invoice
// fişleri is rebuilt in more calls (the rebuilt ones are then unchanged).
const MaxRebuildDrafts = 2000

// Outcome of one draft in a rebuild.
const (
	RebuildRebuilt   = "rebuilt"
	RebuildUnchanged = "unchanged"
	RebuildSkipped   = "skipped"
)

// Why a draft is skipped, besides journals.SkipApproved / SkipExported /
// SkipEdited.
const (
	// SkipChanged: the draft's lines no longer look like a build of its
	// invoice (other accounts, totals or descriptions): it was changed after
	// it was built, by hand before #1160 left a mark, or the invoice changed.
	SkipChanged = "changed"
	// SkipRefused: the invoice cannot be booked any more (Detail: the code).
	SkipRefused = "refused"
)

// RebuildItem is what happens to one invoice fiş.
type RebuildItem struct {
	DraftUUID     string `json:"draft_uuid"`
	EntryNo       int32  `json:"entry_no"`
	InvoiceUUID   string `json:"invoice_uuid"`
	InvoiceNumber string `json:"invoice_number"`
	// Outcome: rebuilt (in a dry run: would be), unchanged (already in the
	// layout) or skipped (Reason).
	Outcome     string `json:"outcome"`
	Reason      string `json:"reason,omitempty"`
	Detail      string `json:"detail,omitempty"`
	LinesBefore int    `json:"lines_before"`
	LinesAfter  int    `json:"lines_after"`
}

// RebuildResult is the outcome of rebuilding a period's invoice fişleri.
type RebuildResult struct {
	Period string `json:"period"`
	Mode   string `json:"mode"`
	DryRun bool   `json:"dry_run"`
	// Rebuilt: fişler rebuilt (in a dry run: to be rebuilt).
	Rebuilt   int `json:"rebuilt"`
	Unchanged int `json:"unchanged"`
	Skipped   int `json:"skipped"`
	// Truncated: the period has more than MaxRebuildDrafts invoice fişleri;
	// the first ones by number were handled.
	Truncated bool          `json:"truncated"`
	Items     []RebuildItem `json:"items"`
}

// RebuildPeriod rebuilds the period's invoice fişleri with the taxpayer's
// current invoice line layout (#1160). Only drafts that were never
// exported and not edited by hand change; their totals stay, only the
// lines change. A dry run says what would happen and writes nothing.
// Nothing is sent to Luca.
func (s *Service) RebuildPeriod(ctx context.Context, sc engagementctx.Scope, period string, dryRun bool) (RebuildResult, error) {
	res := RebuildResult{Period: period, DryRun: dryRun, Items: []RebuildItem{}}
	if locked, err := s.journals.PeriodLocked(ctx, sc, period); err != nil {
		return res, err
	} else if locked {
		return res, journals.ErrPeriodLocked
	}
	mode, err := s.lineMode(ctx, sc)
	if err != nil {
		return res, err
	}
	res.Mode = string(mode)
	rows, err := s.q.ListInvoiceDraftsForRebuild(ctx, db.ListInvoiceDraftsForRebuildParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID,
		Period: period, MaxRows: MaxRebuildDrafts + 1,
	})
	if err != nil {
		return res, err
	}
	if len(rows) > MaxRebuildDrafts {
		rows, res.Truncated = rows[:MaxRebuildDrafts], true
	}
	var reps []journals.LineReplacement
	at := map[int64]int{} // draft id → index in res.Items
	for _, r := range rows {
		item := RebuildItem{
			DraftUUID: r.Uuid.String(), EntryNo: r.EntryNo,
			InvoiceUUID: r.InvoiceUuid.String(), InvoiceNumber: r.InvoiceNumber,
		}
		lines, err := s.q.ListJournalDraftLines(ctx, db.ListJournalDraftLinesParams{
			OrganizationID: sc.OrganizationID, EngagementID: sc.ID, JournalDraftID: r.ID,
		})
		if err != nil {
			return res, err
		}
		item.LinesBefore, item.LinesAfter = len(lines), len(lines)
		if reason := journals.SkipReason(r.Status, r.ExportedBefore, r.LinesEditedAt.Valid); reason != "" {
			item.Outcome, item.Reason = RebuildSkipped, reason
			res.Items = append(res.Items, item)
			continue
		}
		inv, err := s.Invoice(ctx, sc, r.InvoiceUuid)
		if errors.Is(err, ErrNotFound) {
			item.Outcome, item.Reason = RebuildSkipped, SkipRefused
			res.Items = append(res.Items, item)
			continue
		}
		if err != nil {
			return res, err
		}
		in, err := s.input(ctx, sc, inv)
		if err != nil {
			return res, err
		}
		in.Mode = mode
		entry, err := Build(in)
		var refusal *Refusal
		if errors.As(err, &refusal) {
			item.Outcome, item.Reason, item.Detail = RebuildSkipped, SkipRefused, refusal.Code
			res.Items = append(res.Items, item)
			continue
		}
		if err != nil {
			return res, fmt.Errorf("posting: rebuild %s: %w", inv.InvoiceNumber, err)
		}
		if entry.Date.Format("2006-01") != period || !builtFromInvoice(lines, in) {
			item.Outcome, item.Reason = RebuildSkipped, SkipChanged
			res.Items = append(res.Items, item)
			continue
		}
		item.LinesAfter = len(entry.Lines)
		if sameLines(lines, entry.Lines) {
			item.Outcome = RebuildUnchanged
			res.Items = append(res.Items, item)
			continue
		}
		item.Outcome = RebuildRebuilt
		at[r.ID] = len(res.Items)
		res.Items = append(res.Items, item)
		reps = append(reps, journals.LineReplacement{DraftID: r.ID, Lines: draftInput(inv, entry).Lines})
	}
	if !dryRun && len(reps) > 0 {
		skipped, err := s.journals.ReplaceDraftLines(ctx, sc, period, reps)
		if err != nil {
			return res, err
		}
		for id, reason := range skipped {
			it := &res.Items[at[id]]
			it.Outcome, it.Reason, it.LinesAfter = RebuildSkipped, reason, it.LinesBefore
		}
	}
	for _, it := range res.Items {
		switch it.Outcome {
		case RebuildRebuilt:
			res.Rebuilt++
		case RebuildUnchanged:
			res.Unchanged++
		default:
			res.Skipped++
		}
	}
	return res, nil
}

// builtFromInvoice reports whether a draft's lines still look like a build
// of the invoice in some layout: the same accounts, the same totals, and
// every description one the builder writes (in either layout, or the
// descriptions before #1160). It catches hand edits made before edits
// were marked on the draft.
func builtFromInvoice(lines []db.JournalDraftLine, in Input) bool {
	descs := map[string]bool{}
	accounts := map[string]bool{}
	var debit, credit decimal.Decimal
	for i, m := range accountingexport.InvoiceLineModes {
		alt := in
		alt.Mode = m
		e, err := Build(alt)
		if err != nil {
			return false
		}
		descs[e.Description] = true
		for _, l := range e.Lines {
			descs[l.Description] = true
			if i == 0 {
				accounts[l.Account] = true
				debit, credit = debit.Add(l.Debit), credit.Add(l.Credit)
			}
		}
	}
	purchase := in.Invoice.Direction == string(model.DirectionIncoming)
	descs[vatText(purchase)+" "+in.Invoice.Number] = true

	seen := map[string]bool{}
	var d, c decimal.Decimal
	for _, l := range lines {
		if !accounts[l.AccountCode] || !descs[l.Description] {
			return false
		}
		seen[l.AccountCode] = true
		d, c = d.Add(repository.Dec(l.Debit)), c.Add(repository.Dec(l.Credit))
	}
	return len(seen) == len(accounts) && d.Equal(debit) && c.Equal(credit)
}

// sameLines: the draft already has exactly the built lines (account,
// description, amounts and quantity, in order).
func sameLines(lines []db.JournalDraftLine, built []Line) bool {
	if len(lines) != len(built) {
		return false
	}
	for i, l := range lines {
		b := built[i]
		if l.AccountCode != b.Account || l.Description != b.Description ||
			!repository.Dec(l.Debit).Equal(b.Debit) || !repository.Dec(l.Credit).Equal(b.Credit) {
			return false
		}
		if l.Quantity.Valid != (b.Quantity != nil) {
			return false
		}
		if b.Quantity != nil && !repository.Dec(l.Quantity).Equal(*b.Quantity) {
			return false
		}
	}
	return true
}
