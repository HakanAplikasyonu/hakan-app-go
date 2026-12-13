package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/catalog"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
)

// Review flag (#1167, month screen): the accountant marks a record "needs
// attention" ("İncelemeye işaretle"). It is a data warning of its own code
// on the record, so it shows wherever the record's warnings show (month
// screen, warnings list, related records) and is cleared by unflagging or
// by resolving the warning.
const (
	FlagCode     = "REVIEW_FLAGGED"
	FlagProducer = "control:review_flag"
	maxFlagNote  = 500
)

// ErrFlagRecord: the record is not one of the engagement's.
var ErrFlagRecord = errors.New("record not found")

// FlagKinds are the record kinds a flag can be put on (related-record kinds
// and warning entity types are the same names).
var FlagKinds = []string{catalog.EntityInvoice, catalog.EntityExpense, catalog.EntityRetailSale, catalog.EntityBankTransaction}

// FlagQueries resolves a record of the engagement (related records query).
type FlagQueries interface {
	ResolveRelatedSource(ctx context.Context, arg db.ResolveRelatedSourceParams) (int64, error)
}

// FlagEngine records findings (warnings/engine).
type FlagEngine interface {
	Apply(ctx context.Context, s engine.Subject, producer string, ent engine.Entity, owned []string, findings []engine.Finding) (engine.Report, error)
}

// Flags raises and clears review flags.
type Flags struct {
	q FlagQueries
	e FlagEngine
}

// NewFlags builds the service.
func NewFlags(q FlagQueries, e FlagEngine) *Flags { return &Flags{q: q, e: e} }

// FlagInput is one flag change.
type FlagInput struct {
	EntityType string    `json:"entity_type"`
	EntityUUID uuid.UUID `json:"entity_uuid"`
	// Period: the month the record belongs to (the month screen's period),
	// so the flag is listed with that month's warnings.
	Period  string `json:"period"`
	Flagged bool   `json:"flagged"`
	Note    string `json:"note"`
}

// FlagResult answers the change.
type FlagResult struct {
	Flagged bool `json:"flagged"`
}

// Set flags (Flagged) or unflags the record. A record that is not the
// engagement's is ErrFlagRecord.
func (f *Flags) Set(ctx context.Context, s engine.Subject, in FlagInput) (FlagResult, error) {
	in.Note = strings.TrimSpace(in.Note)
	switch {
	case !validFlagKind(in.EntityType):
		return FlagResult{}, fmt.Errorf("%w: entity_type must be one of %s", ErrInvalid, strings.Join(FlagKinds, ", "))
	case in.EntityUUID == uuid.Nil:
		return FlagResult{}, fmt.Errorf("%w: entity_uuid is required", ErrInvalid)
	case !periodRe.MatchString(in.Period):
		return FlagResult{}, fmt.Errorf("%w: period must be YYYY-MM", ErrInvalid)
	case utf8.RuneCountInString(in.Note) > maxFlagNote:
		return FlagResult{}, fmt.Errorf("%w: note is too long", ErrInvalid)
	}
	id, err := f.q.ResolveRelatedSource(ctx, db.ResolveRelatedSourceParams{
		Kind: in.EntityType, TaxpayerID: s.TaxpayerID, Uuid: in.EntityUUID,
		EngagementID: s.EngagementID, OrganizationID: s.OrganizationID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return FlagResult{}, ErrFlagRecord
	}
	if err != nil {
		return FlagResult{}, fmt.Errorf("resolve flagged record: %w", err)
	}
	var findings []engine.Finding
	if in.Flagged {
		params := map[string]any{}
		if in.Note != "" {
			params["note"] = in.Note
		}
		findings = []engine.Finding{{Code: FlagCode, Params: params}}
	}
	ent := engine.Entity{Type: in.EntityType, ID: &id, Period: in.Period}
	if _, err := f.e.Apply(ctx, s, FlagProducer, ent, []string{FlagCode}, findings); err != nil {
		return FlagResult{}, fmt.Errorf("apply review flag: %w", err)
	}
	return FlagResult{Flagged: in.Flagged}, nil
}

func validFlagKind(k string) bool {
	for _, x := range FlagKinds {
		if x == k {
			return true
		}
	}
	return false
}
