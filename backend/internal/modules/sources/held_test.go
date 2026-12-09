package sources

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
)

// #1130: the change request keeps the mapped record and the sealed raw
// payload, never the raw payload in the clear.
func TestHeldRecordKeepsRawSealed(t *testing.T) {
	e := Expense{SourceID: "E-1", Date: time.Date(2026, 10, 5, 0, 0, 0, 0, time.UTC), Period: "2026-10",
		Amount: decimal.RequireFromString("120.00"), TaxAmount: decimal.RequireFromString("20.00"), Currency: "TRY",
		VatLines: []ExpenseVatLine{{Rate: decimal.RequireFromString("20"), Base: decimal.RequireFromString("100"), Tax: decimal.RequireFromString("20")}},
		Raw:      map[string]any{"secret": "clear"}, Hash: "h1"}
	rec := e
	rec.Raw = nil
	h := heldRecord[Expense]{SourceSystem: "parasut", Record: rec, SealedRaw: []byte("sealed")}
	b, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("clear")) {
		t.Fatalf("raw payload in the clear: %s", b)
	}
	var back heldRecord[Expense]
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.SourceSystem != "parasut" || string(back.SealedRaw) != "sealed" || back.Record.SourceID != "E-1" ||
		!back.Record.Amount.Equal(e.Amount) || !back.Record.Date.Equal(e.Date) || len(back.Record.VatLines) != 1 ||
		!back.Record.VatLines[0].Base.Equal(e.VatLines[0].Base) || back.Record.Hash != "h1" {
		t.Fatalf("round trip %+v", back)
	}
}

func TestContentHash(t *testing.T) {
	if contentHash("given", nil) != "given" {
		t.Fatal("source hash not kept")
	}
	a := Expense{SourceID: "E-1", Raw: map[string]any{"b": 1, "a": 2}}
	b := Expense{SourceID: "E-1", Raw: map[string]any{"a": 2, "b": 1}}
	if contentHash("", a) == "" || contentHash("", a) != contentHash("", b) {
		t.Fatal("hash of the same content differs")
	}
	b.Raw["a"] = 3
	if contentHash("", a) == contentHash("", b) {
		t.Fatal("hash of changed content is the same")
	}
}

func TestRecordResultCounts(t *testing.T) {
	rep := Report{Excluded: Excluded{}}
	var created, updated, unchanged, held int
	for _, c := range []struct {
		out      periodsrepository.RecordResult
		inserted bool
	}{
		{periodsrepository.RecordResult{Written: true}, true},
		{periodsrepository.RecordResult{Written: true}, false},
		{periodsrepository.RecordResult{}, false},
		{periodsrepository.RecordResult{Held: true, ChangeRequestUUID: uuid.New()}, false},
		{periodsrepository.RecordResult{Held: true}, false},
	} {
		recordResult(&rep, c.out, c.inserted, &created, &updated, &unchanged, &held)
	}
	if created != 1 || updated != 1 || unchanged != 1 || held != 1 || rep.Excluded[ExcludedLockedRejected] != 1 {
		t.Fatalf("created %d updated %d unchanged %d held %d excluded %v", created, updated, unchanged, held, rep.Excluded)
	}
}
