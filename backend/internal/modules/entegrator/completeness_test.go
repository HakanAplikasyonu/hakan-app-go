package entegrator

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

func TestGapFindings(t *testing.T) {
	scan := time.Date(2026, 11, 15, 3, 0, 0, 0, time.UTC)
	codes := func(r db.ListEntegratorDocumentGapsRow, from time.Time) []string {
		var out []string
		for _, f := range GapFindings(r, from) {
			out = append(out, f.Code)
		}
		return out
	}
	base := db.ListEntegratorDocumentGapsRow{ID: 1, Ettn: "e", Direction: "incoming", DocKind: "e_invoice", Period: "2026-11"}

	r := base
	r.UblStatus, r.UblMissing, r.UblError = "failed", true, []byte(`{"code":"MAPPING_FAILED","message":"x"}`)
	f := GapFindings(r, time.Time{})
	if len(f) != 1 || f[0].Code != CodeUBLMissing || f[0].Params["reason"] != "mapping_failed" {
		t.Fatalf("exhausted: %+v", f)
	}

	r = base
	r.UblStatus = "failed" // attempts left, no warning yet
	if got := codes(r, time.Time{}); len(got) != 0 {
		t.Fatalf("attempts left: %v", got)
	}
	r.UblWarned = true // retried after the warning: stays open
	if got := codes(r, time.Time{}); len(got) != 1 || got[0] != CodeUBLMissing {
		t.Fatalf("retrying with a warning: %v", got)
	}
	r.UblStatus = "ok" // came in: closes
	if got := codes(r, time.Time{}); len(got) != 0 {
		t.Fatalf("came in: %v", got)
	}

	r = base
	r.UblStatus = "ok"
	r.MissingSince = pgtype.Timestamptz{Time: scan.Add(time.Minute), Valid: true}
	if got := codes(r, scan); len(got) != 0 {
		t.Fatalf("first missed in this scan: %v", got)
	}
	r.MissingSince.Time = scan.Add(-24 * time.Hour)
	if got := codes(r, scan); len(got) != 1 || got[0] != CodeMissingAtSource {
		t.Fatalf("second full scan: %v", got)
	}
	if got := codes(r, time.Time{}); len(got) != 0 {
		t.Fatalf("not a full scan, no warning yet: %v", got)
	}
	r.MissingWarned = true
	if got := codes(r, time.Time{}); len(got) != 1 {
		t.Fatalf("open warning kept: %v", got)
	}
	r.MissingSince = pgtype.Timestamptz{}
	if got := codes(r, time.Time{}); len(got) != 0 {
		t.Fatalf("listed again: %v", got)
	}
}

func TestGapReason(t *testing.T) {
	if r := gapReason("not_available", nil); r != "not_available" {
		t.Fatal(r)
	}
	if r := gapReason("failed", []byte(`{"code":"FETCH_FAILED"}`)); r != "fetch_failed" {
		t.Fatal(r)
	}
	if r := gapReason("failed", []byte(`not json`)); r != "" {
		t.Fatal(r)
	}
}

func TestCounterpartyView(t *testing.T) {
	if id, name := CounterpartyView(" 4840847211 ", "Tedarikçi A.Ş."); id != "4840847211" || name != "Tedarikçi A.Ş." {
		t.Fatalf("company: %q %q", id, name)
	}
	if id, name := CounterpartyView("12345678901", "Ali Veli"); id != "12*******01" || name != "" {
		t.Fatalf("person: %q %q", id, name)
	}
}
