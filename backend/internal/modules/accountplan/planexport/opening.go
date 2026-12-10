package planexport

import (
	"context"
	"fmt"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport/luca"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// OpeningSetting is how a new cari sub account under one main account is
// coded when the counterparty has none (#1167, "cari bulunamazsa açılış
// yöntemi").
type OpeningSetting struct {
	MainCode string `json:"main_code"`
	luca.CariOpening
	// Example is a code the first counterparty would get ("120.10.A.01").
	Example   string     `json:"example"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
}

// OpeningSettings are the taxpayer's two settings: customers (120, sales)
// and suppliers (320, purchases).
type OpeningSettings struct {
	Customer OpeningSetting `json:"customer"`
	Supplier OpeningSetting `json:"supplier"`
}

// OpeningSettingsInput replaces both settings.
type OpeningSettingsInput struct {
	Customer luca.CariOpening `json:"customer"`
	Supplier luca.CariOpening `json:"supplier"`
}

func openingView(main string, o luca.CariOpening, updated *time.Time) OpeningSetting {
	o = o.Normalize()
	return OpeningSetting{MainCode: main, CariOpening: o, Example: luca.CariExample(main, o), UpdatedAt: updated}
}

// openingFor is the setting of main (only 120 and 320 have one; other main
// accounts and taxpayers without a row keep the sequential default).
func openingFor(ctx context.Context, q *db.Queries, scope engagementctx.Scope, main string) (luca.CariOpening, error) {
	if main != MainCustomers && main != MainSuppliers {
		return luca.CariOpening{}, nil
	}
	rows, err := q.ListCounterpartyOpeningSettings(ctx, db.ListCounterpartyOpeningSettingsParams{OrganizationID: scope.OrganizationID, EngagementID: scope.ID})
	if err != nil {
		return luca.CariOpening{}, err
	}
	for _, r := range rows {
		if r.MainCode == main {
			return luca.CariOpening{Method: luca.CariMethod(r.Method), Prefix: r.Prefix, FixedCode: r.FixedCode}.Normalize(), nil
		}
	}
	return luca.CariOpening{}.Normalize(), nil
}

// OpeningFor is the cari opening setting of main for the engagement, read
// with q (the account rule suggestions use it for a new cari, #1167).
func OpeningFor(ctx context.Context, q *db.Queries, scope engagementctx.Scope, main string) (luca.CariOpening, error) {
	return openingFor(ctx, q, scope, main)
}

// OpeningSettings returns the taxpayer's settings (defaults when unset).
func (s *Service) OpeningSettings(ctx context.Context, scope engagementctx.Scope) (OpeningSettings, error) {
	rows, err := s.q.ListCounterpartyOpeningSettings(ctx, db.ListCounterpartyOpeningSettingsParams{OrganizationID: scope.OrganizationID, EngagementID: scope.ID})
	if err != nil {
		return OpeningSettings{}, err
	}
	out := OpeningSettings{
		Customer: openingView(MainCustomers, luca.CariOpening{}, nil),
		Supplier: openingView(MainSuppliers, luca.CariOpening{}, nil),
	}
	for _, r := range rows {
		t := r.UpdatedAt.Time
		v := openingView(r.MainCode, luca.CariOpening{Method: luca.CariMethod(r.Method), Prefix: r.Prefix, FixedCode: r.FixedCode}, &t)
		switch r.MainCode {
		case MainCustomers:
			out.Customer = v
		case MainSuppliers:
			out.Supplier = v
		}
	}
	return out, nil
}

// SaveOpeningSettings stores both settings.
func (s *Service) SaveOpeningSettings(ctx context.Context, scope engagementctx.Scope, actorID int64, in OpeningSettingsInput) (OpeningSettings, error) {
	in.Customer, in.Supplier = in.Customer.Normalize(), in.Supplier.Normalize()
	for main, o := range map[string]luca.CariOpening{MainCustomers: in.Customer, MainSuppliers: in.Supplier} {
		if err := o.Validate(main); err != nil {
			return OpeningSettings{}, fmt.Errorf("%w: %s: %s", ErrInvalid, main, err.Error())
		}
	}
	tx, err := database.Begin(ctx, s.db)
	if err != nil {
		return OpeningSettings{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	for _, it := range []struct {
		main string
		o    luca.CariOpening
	}{{MainCustomers, in.Customer}, {MainSuppliers, in.Supplier}} {
		if _, err := q.UpsertCounterpartyOpeningSetting(ctx, db.UpsertCounterpartyOpeningSettingParams{
			OrganizationID: scope.OrganizationID, EngagementID: scope.ID, MainCode: it.main,
			Method: string(it.o.Method), Prefix: it.o.Prefix, FixedCode: it.o.FixedCode, UpdatedBy: actor(actorID),
		}); err != nil {
			return OpeningSettings{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return OpeningSettings{}, err
	}
	return s.OpeningSettings(ctx, scope)
}
