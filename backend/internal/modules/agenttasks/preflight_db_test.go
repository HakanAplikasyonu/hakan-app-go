package agenttasks

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/lucalists"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

func checkOf(t *testing.T, pf Preflight, key string) PreflightCheck {
	t.Helper()
	for _, c := range pf.Checks {
		if c.Key == key {
			return c
		}
	}
	t.Fatalf("no %s row in %+v", key, pf.Checks)
	return PreflightCheck{}
}

// The pre-check rows on fake data: no helper and no document stop the run;
// with a polling helper, a Z report and its belge türü code it starts; an
// unreadable account plan is a warning that leaves the invoices out.
func TestPreflightAndCheckedStart(t *testing.T) {
	e := setup(t)
	e.svc.candidates = nil
	// The real list writer: the pre-check counts with its dry run.
	e.svc.builder = &Builder{Lists: lucalists.New(e.d.Pool), Store: e.store}
	e.svc.accountsKnown = func() bool { return false }
	e.enable(t)
	ctx := context.Background()
	in := PreflightInput{Period: "2026-10", EngagementUUIDs: []uuid.UUID{e.engID}, Kinds: []string{FileZ, FileIncoming}}

	pf, err := e.svc.Preflight(ctx, e.sc, in)
	if err != nil {
		t.Fatal(err)
	}
	if c := checkOf(t, pf, CheckHelper); c.Status != CheckError || c.Action != ActionOpenHelper || c.Message.TR == "" || c.Message.EN == "" {
		t.Fatalf("helper row %+v", c)
	}
	if c := checkOf(t, pf, CheckAccounts); c.Status != CheckWarn || !pf.SkipInvoices {
		t.Fatalf("accounts row %+v skip=%v", c, pf.SkipInvoices)
	}
	if c := checkOf(t, pf, CheckDocCount); c.Status != CheckError || c.EngagementUUID == nil || *c.EngagementUUID != e.engID {
		t.Fatalf("doc_count row %+v", c)
	}
	if c := checkOf(t, pf, CheckFirm); c.Status != CheckWarn {
		t.Fatalf("firm row without a company list %+v", c)
	}
	if pf.CanStart {
		t.Fatal("can_start without a helper")
	}
	var pre *PrecheckError
	if _, err := e.svc.StartCheckedExport(ctx, e.sc, ExportInput{EngagementUUIDs: in.EngagementUUIDs, Period: in.Period, Kinds: in.Kinds}); !errors.As(err, &pre) ||
		len(pre.Checks) != 1 || pre.Checks[0].Key != CheckHelper {
		t.Fatalf("start without a helper = %v", err)
	}

	// A polling helper (fake agent), a fake Z report.
	ag := e.agent(t, "machine-m-preflight")
	if err := rls.System(ctx, e.d.Pool, "test: helper poll", func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE desktop_agents SET helper_seen_at = NOW(), last_heartbeat = '{}' WHERE organization_id = $1 AND uuid = $2`, e.sc.OrganizationID, ag)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.Pool.Exec(ctx, `
		INSERT INTO retail_sales (taxpayer_id, source_system, source_id, capture_method, sale_date, period, total_amount, approval_status)
		VALUES ($1, 'test', 'ORN-Z-PF', 'manual', '2026-10-05', '2026-10', 118, 'approved')`, e.taxpID); err != nil {
		t.Fatal(err)
	}
	pf, err = e.svc.Preflight(ctx, e.sc, in)
	if err != nil {
		t.Fatal(err)
	}
	if c := checkOf(t, pf, CheckHelper); c.Status != CheckOK {
		t.Fatalf("helper row %+v", c)
	}
	if c := checkOf(t, pf, CheckDocCount); c.Status != CheckOK || !strings.Contains(c.Message.TR, "1 Z raporu") {
		t.Fatalf("doc_count row %+v", c)
	}
	// Z reports have no Luca belge türü code by default (FT and MK only).
	if c := checkOf(t, pf, CheckDocTypes); c.Status != CheckError || c.Action != ActionDocTypes {
		t.Fatalf("doc_types row %+v", c)
	}
	if err := rls.System(ctx, e.d.Pool, "test: office belge türü codes", func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE organizations SET settings = settings || '{"luca_document_type_codes":{"z_raporu":"ZR"}}'::jsonb WHERE id = $1`, e.sc.OrganizationID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	pf, err = e.svc.Preflight(ctx, e.sc, in)
	if err != nil || !pf.CanStart || checkOf(t, pf, CheckDocTypes).Status != CheckOK {
		t.Fatalf("preflight %+v %v", pf, err)
	}
	// The account plan warning starts the run without the invoices.
	run, err := e.svc.StartCheckedExport(ctx, e.sc, ExportInput{EngagementUUIDs: in.EngagementUUIDs, Period: in.Period, Kinds: in.Kinds})
	if err != nil || len(run.Items) == 0 {
		t.Fatalf("checked start %+v %v", run, err)
	}
	bulk := run.Items[len(run.Items)-1]
	if bulk.Kind != KindBulkExport || len(bulk.Kinds) != 1 || bulk.Kinds[0] != FileZ {
		t.Fatalf("bulk kinds %+v", bulk.Kinds)
	}
}

func TestFirmCheck(t *testing.T) {
	row := func(key, status, action string, m LocalText) PreflightCheck {
		return PreflightCheck{Key: key, Status: status, Action: action, Message: m}
	}
	cases := []struct {
		label    string
		names    []string
		verified bool
		want     string
	}{
		{"ORNEK FIRMA", nil, true, CheckOK},
		{"", nil, false, CheckWarn},
		{"", []string{"ORNEK FIRMA LTD. ŞTİ.", "BASKA ŞİRKET A.Ş."}, false, CheckWarn},
		{"", []string{"ORNEK FIRMA LTD. ŞTİ.", "BASKA ŞİRKET A.Ş."}, true, CheckOK},
		{"", []string{"BASKA ŞİRKET A.Ş."}, false, CheckError},
	}
	for _, c := range cases {
		if got := firmCheck(row, "Ornek Firma Ltd. Şti.", c.label, c.names, c.verified); got.Status != c.want {
			t.Errorf("firm(%q, %v, %v) = %+v, want %s", c.label, c.names, c.verified, got, c.want)
		}
	}
}
