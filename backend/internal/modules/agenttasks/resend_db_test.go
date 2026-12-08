package agenttasks

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

// "Yine de aktar" görevde durur: dosyalar görev alınınca kurulduğu için
// seçim görev satırıyla taşınır ve yazıcılara o an verilir. Seçilmeyen
// aktarım (ve otomatik aktarım) çift aktarım korumasıyla çalışır.
func TestIncludeExportedTravelsWithTask(t *testing.T) {
	e := setup(t)
	e.enable(t)
	ctx := context.Background()
	ag := e.agent(t, "machine-m-resend")

	run, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-10", Kinds: []string{FileBank}})
	if err != nil || len(run.Items) != 1 {
		t.Fatalf("start %+v %v", run, err)
	}
	if _, err := e.svc.Claim(ctx, e.sc, run.Items[0].UUID, ag); err != nil {
		t.Fatal(err)
	}
	if e.lists.calls != 1 || e.lists.resent != 0 {
		t.Fatalf("guarded export: calls %d resent %d", e.lists.calls, e.lists.resent)
	}

	// The auto export never re-sends, whatever the input says.
	auto, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-11", Kinds: []string{FileBank}, IncludeExported: true, auto: true})
	if err != nil || len(auto.Items) != 1 {
		t.Fatalf("auto start %+v %v", auto, err)
	}
	stored := func(id uuid.UUID) bool {
		t.Helper()
		var on bool
		if err := rls.System(ctx, e.d.Pool, "test: read include_exported", func(ctx context.Context, tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT include_exported FROM agent_tasks WHERE organization_id = $1 AND uuid = $2`, e.sc.OrganizationID, id).Scan(&on)
		}); err != nil {
			t.Fatal(err)
		}
		return on
	}
	if stored(run.Items[0].UUID) || stored(auto.Items[0].UUID) {
		t.Fatal("guarded or auto export stored include_exported")
	}

	again, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-12", Kinds: []string{FileBank}, IncludeExported: true})
	if err != nil || len(again.Items) != 1 {
		t.Fatalf("resend start %+v %v", again, err)
	}
	if !stored(again.Items[0].UUID) {
		t.Fatal("resend export did not store include_exported")
	}
	// Another computer takes it: the choice reaches the file writers.
	other := e.agent(t, "machine-m-resend-2")
	if _, err := e.svc.Claim(ctx, e.sc, again.Items[0].UUID, other); err != nil {
		t.Fatal(err)
	}
	if e.lists.resent != 1 {
		t.Fatalf("resend claim: resent %d", e.lists.resent)
	}
}
