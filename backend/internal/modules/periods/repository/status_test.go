package repository

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/usecase"
)

// #1130: a status change is its own payload kind, read back as such; the
// same status has the same hash and another status another one.
func TestStatusPayloadRoundTrip(t *testing.T) {
	raw, err := json.Marshal(Payload{Status: &StatusChange{Status: "cancelled", SourceSystem: "entegrator_fake"}})
	if err != nil {
		t.Fatal(err)
	}
	var pl Payload
	if err := json.Unmarshal(raw, &pl); err != nil {
		t.Fatal(err)
	}
	if pl.Status == nil || pl.Status.Status != "cancelled" || pl.Exclusion != nil || pl.Invoice.UUID != "" {
		t.Fatalf("payload %s → %+v", raw, pl)
	}
	// The held-document lookups read new_payload->'invoice'->>'uuid': a
	// status request must not look like the content of an invoice.
	var probe struct {
		Invoice map[string]any `json:"invoice"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		t.Fatal(err)
	}
	if _, ok := probe.Invoice["uuid"]; ok {
		t.Fatalf("status payload carries an invoice uuid: %s", raw)
	}
	again := "cancelled"
	if statusHash("cancelled") != statusHash(again) || statusHash("cancelled") == statusHash("active") {
		t.Fatal("status hash is not per status")
	}
}

// #1130: a status change is applied to its own invoice and period only,
// with a known status.
func TestApplyStatusRefusesWhatItCannotApply(t *testing.T) {
	ctx := context.Background()
	inv := db.ChangeRequest{TaxpayerID: 7, EntityType: EntityInvoice, Period: "2026-10", EntityID: pgtype.Int8{Int64: 3, Valid: true}}
	if err := applyStatus(ctx, nil, inv, StatusChange{Status: "cancelled"}, "2026-11"); !errors.Is(err, usecase.ErrInvalid) {
		t.Fatalf("target period: %v", err)
	}
	noInvoice := inv
	noInvoice.EntityID = pgtype.Int8{}
	if err := applyStatus(ctx, nil, noInvoice, StatusChange{Status: "cancelled"}, ""); !errors.Is(err, usecase.ErrInvalidPayload) {
		t.Fatalf("no invoice: %v", err)
	}
	if err := applyStatus(ctx, nil, inv, StatusChange{Status: "gone"}, ""); !errors.Is(err, usecase.ErrInvalidPayload) {
		t.Fatalf("unknown status: %v", err)
	}
}
