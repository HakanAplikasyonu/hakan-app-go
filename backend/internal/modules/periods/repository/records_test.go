package repository

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/usecase"
)

func recordRequest(t *testing.T, applier string, content any) db.ChangeRequest {
	t.Helper()
	c, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	pl, err := json.Marshal(RecordPayload{Applier: applier, Content: c})
	if err != nil {
		t.Fatal(err)
	}
	return db.ChangeRequest{TaxpayerID: 7, EntityType: EntityExpense, Period: "2026-10", NewPayload: pl}
}

// #1130: applying a held record runs its module's write with the stored
// content; a write that changes nothing, an unknown writer, a payload that
// cannot be read or another target month cannot be applied.
func TestApplyRecordDispatchesToTheModuleWrite(t *testing.T) {
	ctx := context.Background()
	var got json.RawMessage
	written := true
	p := (&Postgres{}).WithAppliers(map[string]RecordApplier{
		"test.expense": func(_ context.Context, _ pgx.Tx, cr db.ChangeRequest, content json.RawMessage) (bool, error) {
			if cr.TaxpayerID != 7 {
				t.Fatalf("taxpayer %d", cr.TaxpayerID)
			}
			got = content
			return written, nil
		},
	})
	if err := p.applyRecord(ctx, nil, recordRequest(t, "test.expense", map[string]string{"amount": "1.00"}), ""); err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"amount":"1.00"}` {
		t.Fatalf("content %s", got)
	}

	written = false
	if err := p.applyRecord(ctx, nil, recordRequest(t, "test.expense", 1), ""); !errors.Is(err, usecase.ErrNotApplicable) {
		t.Fatalf("unchanged: %v", err)
	}
	if err := p.applyRecord(ctx, nil, recordRequest(t, "test.other", 1), ""); !errors.Is(err, usecase.ErrNotApplicable) {
		t.Fatalf("unknown applier: %v", err)
	}
	if err := p.applyRecord(ctx, nil, db.ChangeRequest{EntityType: EntityExpense, NewPayload: []byte(`{"invoice":{}}`)}, ""); !errors.Is(err, usecase.ErrInvalidPayload) {
		t.Fatalf("invoice payload: %v", err)
	}
	if err := p.applyRecord(ctx, nil, recordRequest(t, "test.expense", 1), "2026-11"); !errors.Is(err, usecase.ErrInvalid) {
		t.Fatalf("target period: %v", err)
	}
}

func TestApplyUnknownEntityTypeIsNotApplicable(t *testing.T) {
	err := (&Postgres{}).apply(context.Background(), nil, nil, db.ChangeRequest{EntityType: "payroll"}, "", 0)
	if !errors.Is(err, usecase.ErrNotApplicable) {
		t.Fatalf("err %v", err)
	}
}

func TestHeldEntityTypesAreWarningEntities(t *testing.T) {
	want := map[string]bool{"invoice": true, "expense": true, "retail_sale": true, "financial_transaction": true, "bank_transaction": true}
	if len(HeldEntityTypes) != len(want) {
		t.Fatalf("types %v", HeldEntityTypes)
	}
	for _, e := range HeldEntityTypes {
		if !want[e] {
			t.Fatalf("unexpected %s", e)
		}
	}
}
