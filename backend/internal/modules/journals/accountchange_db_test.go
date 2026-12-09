package journals

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

// #1154: a proposal changes nothing; applying it changes only the matching
// draft lines in one go; only the latest applied change is undone; the
// target code is checked against the plan; another engagement reaches
// nothing; a locked period is refused.
func TestAccountChangeProposeApplyUndo(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if err := rls.System(ctx, e.pool, "test: account change", func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, sql, args...)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	err := rls.System(ctx, e.pool, "test: account plan", func(ctx context.Context, tx pgx.Tx) error {
		var imp int64
		if err := tx.QueryRow(ctx, `INSERT INTO account_plan_imports (organization_id, engagement_id, source_format, source_kind, sha256)
			VALUES ($1, $2, 'xlsx', 'account_plan', repeat('b', 64)) RETURNING id`, e.scope.OrganizationID, e.scope.ID).Scan(&imp); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO account_plan_accounts (organization_id, engagement_id, import_id, code, name, main_code, level, is_leaf)
			VALUES ($1, $2, $3, '770', 'GENEL YÖNETİM GİDERLERİ', '770', 1, false),
			       ($1, $2, $3, '770.01', 'GİDER A', '770', 2, true),
			       ($1, $2, $3, '770.02', 'GİDER B', '770', 2, true),
			       ($1, $2, $3, '100', 'KASA', '100', 1, true)`, e.scope.OrganizationID, e.scope.ID, imp)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	expense := func(desc string) Draft {
		t.Helper()
		d, err := e.svc.CreateDraft(ctx, e.scope, e.actor, DraftInput{Date: oct, Description: desc, DocumentType: "fuel_receipt",
			Lines: []LineInput{debit("770.01", "10"), credit("100", "10")}})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	fuel := expense("akaryakıt")
	approved := expense("akaryakıt")
	if err := e.svc.ApproveWith(ctx, e.scope, e.actor, approved.UUID, Confirmation{Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	stationery := expense("kırtasiye")
	code := func(d Draft) string {
		t.Helper()
		got, err := e.svc.GetDraft(ctx, e.scope, d.UUID)
		if err != nil {
			t.Fatal(err)
		}
		return got.Items[0].Account
	}

	in := AccountChangeInput{AccountChangeFilter: AccountChangeFilter{Period: "2026-10", Kind: PreviewExpense, AccountPrefix: "770", Text: "AKARYAKIT"}, TargetAccount: "770.02"}
	// The target must be a leaf account of the plan.
	bad := in
	bad.TargetAccount = "770"
	if _, err := e.svc.ProposeAccountChange(ctx, e.scope, e.actor, bad); !errors.Is(err, ErrAccountIsParent) {
		t.Fatalf("parent target: %v", err)
	}
	bad.TargetAccount = "770.99"
	if _, err := e.svc.ProposeAccountChange(ctx, e.scope, e.actor, bad); !errors.Is(err, ErrAccountNotInPlan) {
		t.Fatalf("unknown target: %v", err)
	}
	// The current code's prefix is required: cash, bank and VAT lines of a
	// matching voucher never change by mistake.
	bad = in
	bad.AccountPrefix = ""
	if _, err := e.svc.ProposeAccountChange(ctx, e.scope, e.actor, bad); !errors.Is(err, ErrPrefixRequired) {
		t.Fatalf("no prefix: %v", err)
	}
	bad = in
	bad.Text = "yok böyle"
	if _, err := e.svc.ProposeAccountChange(ctx, e.scope, e.actor, bad); !errors.Is(err, ErrNoMatchingLines) {
		t.Fatalf("nothing matches: %v", err)
	}

	first, err := e.svc.ProposeAccountChange(ctx, e.scope, e.actor, in)
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != AccountChangeProposed || first.LineCount != 1 || first.SkippedCount != 1 || len(first.Lines) != 1 ||
		first.Lines[0].DraftUUID != fuel.UUID || first.Lines[0].Before != "770.01" || first.Lines[0].After != "770.02" ||
		first.Lines[0].BeforeName != "GİDER A" || first.TargetName != "GİDER B" || len(first.Warnings) != 0 {
		t.Fatalf("proposal: %+v", first)
	}
	if code(fuel) != "770.01" {
		t.Fatal("a proposal must not change anything")
	}

	// Another engagement of the office reaches nothing.
	foreign := engagementctx.Scope{ID: e.scope.ID + 100000, OrganizationID: e.scope.OrganizationID, TaxpayerID: e.scope.TaxpayerID}
	if _, err := e.svc.ApplyAccountChange(ctx, foreign, e.actor, first.UUID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other engagement: %v", err)
	}

	applied, err := e.svc.ApplyAccountChange(ctx, e.scope, e.actor, first.UUID)
	if err != nil {
		t.Fatal(err)
	}
	if applied.Status != AccountChangeApplied || applied.AppliedCount != 1 || !applied.Undoable || !applied.Lines[0].Applied {
		t.Fatalf("applied: %+v", applied)
	}
	if code(fuel) != "770.02" || code(approved) != "770.01" || code(stationery) != "770.01" {
		t.Fatalf("codes after apply: %s %s %s", code(fuel), code(approved), code(stationery))
	}
	if _, err := e.svc.ApplyAccountChange(ctx, e.scope, e.actor, first.UUID); !errors.Is(err, ErrChangeState) {
		t.Fatalf("applied twice: %v", err)
	}

	// A second change; the first can be undone only after it. The text is
	// only in the voucher's description: with the prefix it takes the 770
	// line, not the voucher's cash line.
	in2 := AccountChangeInput{AccountChangeFilter: AccountChangeFilter{Period: "2026-10", AccountPrefix: "770", Text: "kırtasiye"}, TargetAccount: "770.02"}
	second, err := e.svc.ProposeAccountChange(ctx, e.scope, e.actor, in2)
	if err != nil {
		t.Fatal(err)
	}
	if second.LineCount != 1 || second.Lines[0].Before != "770.01" {
		t.Fatalf("second proposal: %+v", second)
	}
	if _, err := e.svc.ApplyAccountChange(ctx, e.scope, e.actor, second.UUID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.UndoAccountChange(ctx, e.scope, e.actor, first.UUID); !errors.Is(err, ErrChangeNotLatest) {
		t.Fatalf("undo an older change: %v", err)
	}
	list, err := e.svc.AccountChanges(ctx, e.scope, "2026-10")
	if err != nil || len(list) != 2 || list[0].UUID != second.UUID || !list[0].Undoable || list[1].Undoable || list[0].Lines != nil {
		t.Fatalf("list: %v %+v", err, list)
	}
	if v, err := e.svc.UndoAccountChange(ctx, e.scope, e.actor, second.UUID); err != nil || v.Status != AccountChangeUndone || v.UndoneCount != 1 {
		t.Fatalf("undo second: %v %+v", err, v)
	}
	if v, err := e.svc.UndoAccountChange(ctx, e.scope, e.actor, first.UUID); err != nil || v.UndoneCount != 1 {
		t.Fatalf("undo first: %v %+v", err, v)
	}
	if code(fuel) != "770.01" || code(stationery) != "770.01" {
		t.Fatalf("codes after undo: %s %s", code(fuel), code(stationery))
	}
	if _, err := e.svc.UndoAccountChange(ctx, e.scope, e.actor, first.UUID); !errors.Is(err, ErrChangeState) {
		t.Fatalf("undo twice: %v", err)
	}
	if _, err := e.svc.AccountChangeDetail(ctx, e.scope, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown change: %v", err)
	}

	// A locked period is not changed.
	third, err := e.svc.ProposeAccountChange(ctx, e.scope, e.actor, in)
	if err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO period_locks (organization_id, engagement_id, taxpayer_id, period) VALUES ($1, $2, $3, '2026-10')`,
		e.scope.OrganizationID, e.scope.ID, e.scope.TaxpayerID)
	if _, err := e.svc.ApplyAccountChange(ctx, e.scope, e.actor, third.UUID); !errors.Is(err, ErrPeriodLocked) {
		t.Fatalf("locked period: %v", err)
	}
	if code(fuel) != "770.01" {
		t.Fatal("a locked period must not change")
	}
}
