package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
)

type flagQueries struct {
	id   int64
	err  error
	last db.ResolveRelatedSourceParams
}

func (q *flagQueries) ResolveRelatedSource(_ context.Context, arg db.ResolveRelatedSourceParams) (int64, error) {
	q.last = arg
	return q.id, q.err
}

type flagEngine struct {
	producer string
	ent      engine.Entity
	owned    []string
	findings []engine.Finding
	calls    int
}

func (e *flagEngine) Apply(_ context.Context, _ engine.Subject, producer string, ent engine.Entity, owned []string, findings []engine.Finding) (engine.Report, error) {
	e.calls++
	e.producer, e.ent, e.owned, e.findings = producer, ent, owned, findings
	return engine.Report{}, nil
}

func TestFlagsSet(t *testing.T) {
	ctx := context.Background()
	sub := engine.Subject{OrganizationID: 1, EngagementID: 2, TaxpayerID: 3}
	rec := uuid.New()
	q, e := &flagQueries{id: 42}, &flagEngine{}
	f := NewFlags(q, e)

	res, err := f.Set(ctx, sub, FlagInput{EntityType: "expense", EntityUUID: rec, Period: "2026-10", Flagged: true, Note: "  fiş okunmuyor "})
	if err != nil || !res.Flagged {
		t.Fatalf("flag = %+v, %v", res, err)
	}
	if q.last.Kind != "expense" || q.last.Uuid != rec || q.last.TaxpayerID != 3 || q.last.EngagementID != 2 || q.last.OrganizationID != 1 {
		t.Fatalf("resolve params = %+v", q.last)
	}
	if e.producer != FlagProducer || e.ent.Type != "expense" || e.ent.ID == nil || *e.ent.ID != 42 || e.ent.Period != "2026-10" {
		t.Fatalf("entity = %s %+v", e.producer, e.ent)
	}
	if len(e.owned) != 1 || e.owned[0] != FlagCode || len(e.findings) != 1 || e.findings[0].Params["note"] != "fiş okunmuyor" {
		t.Fatalf("owned %v findings %+v", e.owned, e.findings)
	}

	// Unflag: the code is owned with no finding, so the open flag auto-resolves.
	if res, err := f.Set(ctx, sub, FlagInput{EntityType: "invoice", EntityUUID: rec, Period: "2026-10"}); err != nil || res.Flagged {
		t.Fatalf("unflag = %+v, %v", res, err)
	}
	if len(e.findings) != 0 || len(e.owned) != 1 {
		t.Fatalf("unflag findings %+v owned %v", e.findings, e.owned)
	}

	calls := e.calls
	for _, in := range []FlagInput{
		{EntityType: "journal_draft", EntityUUID: rec, Period: "2026-10"},
		{EntityType: "expense", Period: "2026-10"},
		{EntityType: "expense", EntityUUID: rec, Period: "2026-13"},
		{EntityType: "expense", EntityUUID: rec, Period: "2026-10", Note: strings.Repeat("x", 501)},
	} {
		if _, err := f.Set(ctx, sub, in); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: err = %v, want ErrInvalid", in, err)
		}
	}
	q.err = pgx.ErrNoRows
	if _, err := f.Set(ctx, sub, FlagInput{EntityType: "bank_transaction", EntityUUID: rec, Period: "2026-10", Flagged: true}); !errors.Is(err, ErrFlagRecord) {
		t.Fatalf("unknown record: %v", err)
	}
	if e.calls != calls {
		t.Fatalf("engine called for a refused flag")
	}
}
