package journals

import (
	"context"
	"fmt"
	"strings"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// Why a draft is not rebuilt with the taxpayer's new invoice line layout
// (#1160). Only drafts change; a voucher that was approved, exported (even
// once) or edited by hand stays as it is.
const (
	SkipApproved = "approved"
	SkipExported = "exported"
	SkipEdited   = "edited"
)

// LineReplacement is the new set of lines of one draft.
type LineReplacement struct {
	DraftID int64
	Lines   []LineInput
}

// SkipReason is why a locked draft cannot be rebuilt now ("" = it can):
// approved, exported (now or before) or edited by hand.
func SkipReason(status string, exportedBefore, edited bool) string {
	switch {
	case status == "approved":
		return SkipApproved
	case status != "draft" || exportedBefore:
		return SkipExported
	case edited:
		return SkipEdited
	}
	return ""
}

// PeriodLocked reports whether the engagement's period is locked.
func (s *Service) PeriodLocked(ctx context.Context, scope engagementctx.Scope, period string) (bool, error) {
	return lockedPeriod(ctx, s.q, scope, period)
}

// ReplaceDraftLines writes new lines to the drafts in one transaction (the
// invoice fişleri rebuilt with the new layout, #1160). Each draft is locked
// and read again first: one approved, exported or edited by hand in the
// meantime is left as it is and returned with its reason. The draft keeps
// its number, date, description and links; only its lines change.
func (s *Service) ReplaceDraftLines(ctx context.Context, scope engagementctx.Scope, period string, reps []LineReplacement) (map[int64]string, error) {
	skipped := map[int64]string{}
	if len(reps) == 0 {
		return skipped, nil
	}
	ids := make([]int64, 0, len(reps))
	for _, r := range reps {
		if len(r.Lines) == 0 {
			return nil, fmt.Errorf("%w: draft %d has no lines", ErrInvalid, r.DraftID)
		}
		for i, l := range r.Lines {
			if strings.TrimSpace(l.Account) == "" || l.Debit.IsNegative() || l.Credit.IsNegative() ||
				(l.Debit.IsZero() == l.Credit.IsZero()) || (l.SourceKind == "") != (l.SourceID == "") {
				return nil, fmt.Errorf("%w: draft %d line %d needs an account and exactly one of debit / credit", ErrInvalid, r.DraftID, i+1)
			}
		}
		ids = append(ids, r.DraftID)
	}
	tx, err := database.Begin(ctx, s.db)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	if locked, err := lockedPeriod(ctx, q, scope, period); err != nil {
		return nil, err
	} else if locked {
		return nil, ErrPeriodLocked
	}
	rows, err := q.LockJournalDraftsForRebuild(ctx, db.LockJournalDraftsForRebuildParams{
		OrganizationID: scope.OrganizationID, EngagementID: scope.ID, Ids: ids,
	})
	if err != nil {
		return nil, err
	}
	state := make(map[int64]string, len(rows))
	for _, r := range rows {
		state[r.ID] = SkipReason(r.Status, r.ExportedBefore, r.LinesEditedAt.Valid)
	}
	for _, r := range reps {
		reason, ok := state[r.DraftID]
		if !ok {
			return nil, ErrNotFound
		}
		if reason != "" {
			skipped[r.DraftID] = reason
			continue
		}
		if _, err := q.DeleteJournalDraftLines(ctx, db.DeleteJournalDraftLinesParams{
			OrganizationID: scope.OrganizationID, EngagementID: scope.ID, DraftID: r.DraftID,
		}); err != nil {
			return nil, err
		}
		for i, l := range r.Lines {
			if err := q.InsertJournalDraftLine(ctx, db.InsertJournalDraftLineParams{
				OrganizationID: scope.OrganizationID, EngagementID: scope.ID, JournalDraftID: r.DraftID, LineNo: int32(i + 1), //nolint:gosec // line count is small
				AccountCode: strings.TrimSpace(l.Account), Description: l.Description,
				Debit: repository.Num(l.Debit), Credit: repository.Num(l.Credit),
				Quantity: repository.NumPtr(l.Quantity), Currency: repository.Text(l.Currency),
				ExchangeRate: repository.NumPtr(l.ExchangeRate), ForeignAmount: repository.NumPtr(l.ForeignAmount),
				DocumentNo: repository.Text(l.DocumentNo), DocumentDate: repository.Date(l.DocumentDate),
				SourceKind: repository.Text(l.SourceKind), SourceID: repository.Text(l.SourceID), Confidence: repository.NumPtr(l.Confidence),
			}); err != nil {
				return nil, fmt.Errorf("journals: draft %d line %d: %w", r.DraftID, i+1, err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return skipped, nil
}
