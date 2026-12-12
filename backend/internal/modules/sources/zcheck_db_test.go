package sources_test

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	periodsrepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/repository"
	periodsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/sources"
)

func sourceZ(id, number string, day int, subtotal, tax, total string) sources.ZReport {
	return sources.ZReport{
		SourceID: id, Date: time.Date(2026, 10, day, 0, 0, 0, 0, time.UTC), Period: "2026-10",
		ZReportNumber: number, OKCSerialNumber: "TEST01",
		Subtotal: decimal.RequireFromString(subtotal), Tax: decimal.RequireFromString(tax), Total: decimal.RequireFromString(total),
		Raw: map[string]any{"id": id}, Hash: id + "-v1",
	}
}

// openWarnings counts the taxpayer's open warnings with code on a Z report.
func (e writerEnv) openWarnings(t *testing.T, code string) int {
	t.Helper()
	return e.count(t, `SELECT count(*) FROM data_warnings WHERE taxpayer_id = $1 AND entity_type = 'retail_sale'
		AND code = $2 AND status = 'open'`, code)
}

// #1167: a Z report a source program sends goes through the receipt flow's
// Z checks: ÖKC continuity, the taxpayer's high amount limit and the kuruş
// farkı eşiği (header totals against the grand total). A held report gets
// them when the office applies its change request.
func TestWriteZReportsRunTheZChecks(t *testing.T) {
	ctx := context.Background()
	e := setupWriter(t)
	// The taxpayer's own high amount limit.
	if _, err := e.d.Pool.Exec(ctx, `INSERT INTO warning_rule_configs (organization_id, engagement_id, code, params)
		VALUES ($1, $2, 'HIGH_AMOUNT', '{"amount_limit": "1000"}')`, e.sub.OrganizationID, e.sub.EngagementID); err != nil {
		t.Fatal(err)
	}

	rep := e.writeBatch(t, sources.Batch{ZReports: []sources.ZReport{
		sourceZ("z:1", "0101", 1, "100.00", "20.00", "120.00"),
		// Number 0102 and 0103 are missing; the header misses the total by 5 TL.
		sourceZ("z:2", "0104", 2, "100.00", "20.00", "125.00"),
		sourceZ("z:3", "0105", 3, "1000.00", "200.00", "1200.00"),
	}})
	if rep.ZReportsCreated != 3 {
		t.Fatalf("report %+v", rep)
	}
	for code, want := range map[string]int{"Z_NUMBER_GAP": 1, "ROUNDING_DIFFERENCE": 1, "HIGH_AMOUNT": 1} {
		if n := e.openWarnings(t, code); n != want {
			t.Errorf("%s warnings = %d, want %d", code, n, want)
		}
	}

	// The program fixes the report: the next sync resolves its warning.
	fixed := sourceZ("z:2", "0104", 2, "100.00", "20.00", "120.00")
	fixed.Hash = "z:2-v2"
	if rep = e.writeBatch(t, sources.Batch{ZReports: []sources.ZReport{fixed}}); rep.ZReportsUpdated != 1 {
		t.Fatalf("second report %+v", rep)
	}
	if n := e.openWarnings(t, "ROUNDING_DIFFERENCE"); n != 0 {
		t.Errorf("ROUNDING_DIFFERENCE after the fix = %d, want 0", n)
	}

	// A report of a locked month waits in a change request; applying it
	// runs the same checks.
	e.lock(t, "2026-09")
	late := sourceZ("z:4", "0100", 30, "2000.00", "400.00", "2400.00")
	late.Date, late.Period = time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC), "2026-09"
	if rep = e.writeBatch(t, sources.Batch{ZReports: []sources.ZReport{late}}); rep.ZReportsHeld != 1 {
		t.Fatalf("held report %+v", rep)
	}
	if n := e.openWarnings(t, "HIGH_AMOUNT"); n != 1 {
		t.Fatalf("HIGH_AMOUNT before the apply = %d, want 1", n)
	}
	svc := periodsusecase.New(periodsrepository.New(e.d.Pool).WithAppliers(sources.HeldAppliers()))
	if _, err := svc.Apply(ctx, e.sub, e.request(t, periodsrepository.EntityRetailSale), e.user); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if n := e.openWarnings(t, "HIGH_AMOUNT"); n != 2 {
		t.Errorf("HIGH_AMOUNT after the apply = %d, want 2", n)
	}
}
