package usecase

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/posting"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warningsrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/rules"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// AccountSettingsView is the taxpayer's receipt account settings (#1167)
// with the placeholders the description format takes.
type AccountSettingsView struct {
	posting.AccountSettings
	Placeholders []string `json:"description_placeholders"`
}

func accountSettingsView(s posting.AccountSettings) AccountSettingsView {
	return AccountSettingsView{AccountSettings: s, Placeholders: posting.DescriptionPlaceholders}
}

// AccountSettings returns the taxpayer's receipt account settings; none
// saved: every field empty (the plan decides, today's behaviour).
func (s *Service) AccountSettings(ctx context.Context, sc engagementctx.Scope) (AccountSettingsView, error) {
	st, err := receiptAccounts(ctx, s.q, sc)
	if err != nil {
		return AccountSettingsView{}, err
	}
	return accountSettingsView(st), nil
}

// SaveAccountSettings stores the taxpayer's receipt account settings. The
// other export settings of the taxpayer are kept. Postings made before keep
// their accounts; the settings apply to the next approval and Luca file.
func (s *Service) SaveAccountSettings(ctx context.Context, sc engagementctx.Scope, actorID int64, in posting.AccountSettings) (AccountSettingsView, error) {
	n, err := in.Normalize()
	if err != nil {
		return AccountSettingsView{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	raw, err := json.Marshal(n)
	if err != nil {
		return AccountSettingsView{}, err
	}
	saved, err := s.q.UpsertReceiptAccountSettings(ctx, db.UpsertReceiptAccountSettingsParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, ReceiptAccounts: raw, UpdatedBy: optID(actorID),
	})
	if err != nil {
		return AccountSettingsView{}, fmt.Errorf("save receipt account settings: %w", err)
	}
	return accountSettingsView(posting.ParseAccountSettings(saved)), nil
}

// RoundingTolerance is the office's kuruş farkı eşiği (#1167, warning
// rule ROUNDING_DIFFERENCE's tolerance; 0,10 TL when not set): the most a
// fiş's VAT breakdown may miss its total by, absorbed by the largest base.
func RoundingTolerance(ctx context.Context, q *db.Queries, sc engagementctx.Scope) *decimal.Decimal {
	t := rules.ResolveRoundingTolerance(ctx, warningsrepo.NewConfig(q),
		engine.Subject{OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID})
	return &t
}

// receiptAccounts reads the settings (export_settings is read inside the
// request's row level security scope, as the other receipt queries).
func receiptAccounts(ctx context.Context, q *db.Queries, sc engagementctx.Scope) (posting.AccountSettings, error) {
	raw, err := q.GetReceiptAccountSettings(ctx, db.GetReceiptAccountSettingsParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID})
	if err != nil {
		return posting.AccountSettings{}, fmt.Errorf("receipt account settings: %w", err)
	}
	return posting.ParseAccountSettings(raw), nil
}

// autoAccount reports whether an expense's account was not chosen by a
// person, an accepted rule or a memory: only then do the taxpayer's matrah
// accounts by rate (#1167) replace it.
func autoAccount(source string) bool {
	return source == posting.SourceCategory || source == posting.SourcePlan
}
