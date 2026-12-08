package agenttasks

import (
	"context"
	"testing"
)

// Luca'nın "<kod> alt hesap değildir" yanıtı yalnız kodun Luca'da var olan
// bir alt hesap olmadığını söyler (hesap hiç yok da olabilir); altında
// hesap olduğunu kanıtlamaz. Bu yanıttan plana "grup hesabı" işlenmez:
// Luca'da ne olduğu hesap planı okunarak öğrenilir (lucaplan.go).
func TestReportFileDoesNotLearnGroupAccount(t *testing.T) {
	e := setup(t)
	e.enable(t)
	e.importedBefore(t)
	ctx := context.Background()
	var imp int64
	if err := e.d.Pool.QueryRow(ctx, `INSERT INTO account_plan_imports (organization_id, engagement_id, source_format, source_kind, sha256)
		VALUES ($1, $2, 'xlsx', 'account_plan', repeat('e', 64)) RETURNING id`, e.sc.OrganizationID, e.eng.ID).Scan(&imp); err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.Pool.Exec(ctx, `INSERT INTO account_plan_accounts (organization_id, engagement_id, import_id, code, name, main_code, level, is_leaf) VALUES
		($1, $2, $3, '780.01', 'BANKA MASRAFLARI', '780', 2, true),
		($1, $2, $3, '102.01', 'BANKA', '102', 2, true)`, e.sc.OrganizationID, e.eng.ID, imp); err != nil {
		t.Fatal(err)
	}
	task, ag := e.bankTask(t, "machine-g-1", "2026-10")
	if _, err := e.svc.ReportFile(ctx, e.sc, task.UUID, task.Files[0].UUID, FileResultInput{AgentUUID: ag, Status: FileFailed,
		LucaMessage: "1 adet fiş kesilirken hata alındı",
		Entries:     []EntryResult{{Row: 1, Status: "failed", Reason: "780.01 alt hesap değildir."}}}); err != nil {
		t.Fatal(err)
	}
	leaf := map[string]bool{}
	rows, err := e.d.Pool.Query(ctx, `SELECT code, is_leaf FROM account_plan_accounts WHERE engagement_id = $1`, e.eng.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var c string
		var l bool
		if err := rows.Scan(&c, &l); err != nil {
			t.Fatal(err)
		}
		leaf[c] = l
	}
	if !leaf["780.01"] || !leaf["102.01"] {
		t.Fatalf("plan = %v", leaf)
	}
}
