package banking

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

func heldSample() HeldMovement {
	booked := time.Date(2026, 9, 30, 0, 0, 0, 0, istanbul)
	p := db.InsertBankTransactionParams{
		TaxpayerID: 7, CashBoxID: 3, SourceSystem: "bank_file", SourceID: "sha256:abc", CaptureMethod: CaptureMT940,
		BookedAt: pgtype.Timestamptz{Time: booked, Valid: true}, TransactionDate: pgtype.Date{Time: time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC), Valid: true},
		DebitCredit: string(DirIn), Amount: numeric(decimal.RequireFromString("100.50")), Currency: "TRY",
		Description: "FAST GELEN", BalanceAfter: numeric(decimal.RequireFromString("1100.50")),
		BankSequence: pgtype.Int4{Int32: 4, Valid: true}, Period: "2026-09", RawPayload: []byte(`{"sealed":"x"}`),
	}
	return HeldMovement{Params: p, Source: db.InsertBankTransactionSourceParams{
		TaxpayerID: 7, CashBoxID: 3, SourceSystem: "bank_file", CaptureMethod: CaptureMT940, SourceID: "sha256:abc",
		RawPayload: []byte(`{"sealed":"x"}`),
	}}
}

// #1130: the change request of a held movement is found again by its
// channel key, whatever the upload or the sealed raw row.
func TestHeldMovementHash(t *testing.T) {
	a := heldSample()
	b := heldSample()
	b.Source.ImportID = pgtype.UUID{Bytes: uuid.New(), Valid: true}
	b.Params.RawPayload = []byte(`{"sealed":"y"}`)
	if a.Hash() != b.Hash() || len(a.Hash()) != 64 {
		t.Fatalf("same movement, other upload: %s vs %s", a.Hash(), b.Hash())
	}
	c := heldSample()
	c.Params.CashBoxID = 4
	d := heldSample()
	d.Params.SourceID = "sha256:abd"
	e := heldSample()
	e.Params.SourceSystem = "bank_ziraat"
	for _, o := range []HeldMovement{c, d, e} {
		if o.Hash() == a.Hash() {
			t.Fatalf("another movement has the same hash: %+v", o.Params)
		}
	}
}

// The held content survives the change request's JSON (new_payload).
func TestHeldMovementJSONRoundTrip(t *testing.T) {
	a := heldSample()
	b, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	var got HeldMovement
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	dec := func(n pgtype.Numeric) string {
		v, _ := n.Value()
		return decimal.RequireFromString(v.(string)).String()
	}
	p := got.Params
	if dec(p.Amount) != "100.5" || dec(p.BalanceAfter) != "1100.5" || !p.BookedAt.Time.Equal(a.Params.BookedAt.Time) ||
		p.TransactionDate.Time.Format("2006-01-02") != "2026-09-30" || p.BankSequence.Int32 != 4 || p.Period != "2026-09" ||
		string(p.RawPayload) != `{"sealed":"x"}` || got.Source.SourceID != "sha256:abc" || got.Hash() != a.Hash() {
		t.Fatalf("round trip: %+v", got)
	}
}

func TestCountHeld(t *testing.T) {
	var r IngestResult
	r.countHeld(HoldOutcome{Held: true, ChangeRequestUUID: uuid.New(), Period: "2026-09"})
	r.countHeld(HoldOutcome{Held: true, ChangeRequestUUID: uuid.New(), Period: "2026-08"})
	r.countHeld(HoldOutcome{Held: true, ChangeRequestUUID: uuid.New(), Period: "2026-09"})
	r.countHeld(HoldOutcome{Held: true, Period: "2026-09"}) // rejected before (recurring)
	if r.Held != 3 || r.LockedRejected != 1 || len(r.HeldPeriods) != 2 || r.HeldPeriods[0] != "2026-08" || r.HeldPeriods[1] != "2026-09" {
		t.Fatalf("%+v", r)
	}
}

func TestPeriodLockedError(t *testing.T) {
	var err error = &PeriodLockedError{Period: "2026-09"}
	if !errors.Is(err, ErrPeriodLocked) || err.Error() != "banking: the period 2026-09 is locked" {
		t.Fatal(err)
	}
}
