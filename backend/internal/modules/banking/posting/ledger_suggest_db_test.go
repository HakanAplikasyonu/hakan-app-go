package posting

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// #780: a bank account without a saved code shows the mizan's 102 leaf
// that names it, and the journal draft books that leaf instead of the bare
// 102; a saved code still wins.
func TestLedgerSuggestionDB(t *testing.T) {
	f := setupFlow(t) // "Ziraat TL" bank account, no saved code
	ctx := context.Background()
	scope := engagementctx.Scope{ID: f.sub.EngagementID, OrganizationID: f.sub.OrganizationID, TaxpayerID: f.sub.TaxpayerID}

	// Without a mizan: bare 102 and the warning flag.
	acc, err := f.flow.LedgerAccounts(ctx, f.sub)
	if err != nil || len(acc) != 1 || acc[0].AccountCode != "102" || !acc[0].Bare || acc[0].Suggestion != nil {
		t.Fatalf("no plan: %+v %v", acc, err)
	}

	var imp int64
	if err := f.d.Pool.QueryRow(ctx, `INSERT INTO account_plan_imports (organization_id, engagement_id, source_format, source_kind, sha256)
		VALUES ($1, $2, 'xlsx', 'trial_balance', repeat('c', 64)) RETURNING id`, f.sub.OrganizationID, f.sub.EngagementID).Scan(&imp); err != nil {
		t.Fatal(err)
	}
	if _, err := f.d.Pool.Exec(ctx, `INSERT INTO account_plan_accounts (organization_id, engagement_id, import_id, code, name, main_code, level, is_leaf) VALUES
		($1, $2, $3, '102', 'BANKALAR', '102', 1, false),
		($1, $2, $3, '102.01', 'BANKALAR TL', '102', 2, false),
		($1, $2, $3, '102.01.001', 'AKBANK TL', '102', 3, true),
		($1, $2, $3, '102.01.002', 'T.C. ZİRAAT BANKASI TL', '102', 3, true)`, f.sub.OrganizationID, f.sub.EngagementID, imp); err != nil {
		t.Fatal(err)
	}
	acc, err = f.flow.LedgerAccounts(ctx, f.sub)
	if err != nil || len(acc) != 1 || acc[0].Suggestion == nil || acc[0].Suggestion.Code != "102.01.002" ||
		acc[0].Suggestion.Reason != LedgerByBank || acc[0].AccountCode != "102.01.002" || acc[0].Bare || !acc[0].Default {
		t.Fatalf("suggestion: %+v %v", acc, err)
	}

	day := time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC)
	f.ingest(t, mv("k1", day, banking.DirOut, "1500", "KREDI KARTI ODEME", "", "", ""))
	if _, err := f.flow.Run(ctx, f.sub, "2026-10"); err != nil {
		t.Fatal(err)
	}
	card := f.item(t, "2026-10", "KREDI KARTI ODEME")
	if ap, err := f.flow.Approve(ctx, f.sub, f.user, []uuid.UUID{card.UUID}); err != nil || ap.Approved != 1 {
		t.Fatalf("approve %+v %v", ap, err)
	}
	dr, err := f.flow.CreateDrafts(ctx, scope, f.user, "2026-10")
	if err != nil || len(dr.Drafts) != 1 {
		t.Fatalf("drafts %+v %v", dr, err)
	}
	var bankSide string
	if err := f.d.Pool.QueryRow(ctx, `SELECT max(account_code) FILTER (WHERE credit > 0)
		FROM journal_draft_lines l JOIN journal_drafts j ON j.id = l.journal_draft_id
		WHERE j.uuid = $1 AND l.source_kind = 'bank_transaction'`, dr.Drafts[0].UUID).Scan(&bankSide); err != nil {
		t.Fatal(err)
	}
	if bankSide != "102.01.002" {
		t.Fatalf("bank side = %s, want the suggested leaf", bankSide)
	}

	// A saved code wins over the suggestion.
	if err := f.flow.SetLedgerAccount(ctx, f.sub, f.user, f.box.Uuid, "102.01.001"); err != nil {
		t.Fatal(err)
	}
	acc, err = f.flow.LedgerAccounts(ctx, f.sub)
	if err != nil || acc[0].AccountCode != "102.01.001" || acc[0].Suggestion != nil || acc[0].Default {
		t.Fatalf("saved code: %+v %v", acc, err)
	}
	codes, err := LedgerCodes(ctx, f.q, f.sub)
	if err != nil || len(codes) != 0 {
		t.Fatalf("saved code must not be overridden: %v %v", codes, err)
	}
}
