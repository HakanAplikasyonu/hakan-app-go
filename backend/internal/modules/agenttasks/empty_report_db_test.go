package agenttasks

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	receiptsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
)

// Masrafı olan ama hiçbiri dosyaya girmeyen aktarım (uydurma veriler):
// görev "Aktarılacak belge yoktu" ile sessizce kapanmaz; sunucu raporu
// hangi belgenin neden girmediğini taşır, satır kontrol ister.
func TestEmptyTransferCarriesTheReasons(t *testing.T) {
	e := setup(t)
	e.enable(t)
	ctx := context.Background()
	exp := &fakeExpenses{err: receiptsusecase.ErrNothingToExport, file: receiptsusecase.LucaFile{Report: receiptsusecase.LucaReport{
		Skipped: []receiptsusecase.LucaRow{
			{DocumentNo: "ORN-1", Date: "2026-10-03", Reason: receiptsusecase.LucaSkipNoAccount},
			{DocumentNo: "ORN-2", Date: "2026-10-04", Reason: "ACCOUNT_IS_GROUP", Account: "770"},
		},
		AlreadyExported: []receiptsusecase.LucaRow{{DocumentNo: "ORN-3", Reason: "DOCUMENT_ALREADY_EXPORTED", ExportedAt: "2026-10-20T08:00:00Z"}},
	}}}
	e.svc.builder = &Builder{Lists: e.lists, Expenses: exp, Store: e.store}

	run, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-10", Kinds: []string{FileExpenses}})
	if err != nil || len(run.Items) != 1 {
		t.Fatalf("run %+v %v", run, err)
	}
	if _, err := e.svc.Claim(ctx, e.sc, run.Items[0].UUID, e.agent(t, "machine-empty-1")); err != nil {
		t.Fatal(err)
	}
	task, err := e.svc.Get(ctx, e.sc, run.Items[0].UUID)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != StatusDone || task.ErrorCode != "NOTHING_TO_EXPORT" || len(task.Files) != 0 {
		t.Fatalf("task = %s %s, %d files", task.Status, task.ErrorCode, len(task.Files))
	}
	rep := task.ServerReport
	if rep == nil || len(rep.Skipped) != 2 || len(rep.AlreadyExported) != 1 {
		t.Fatalf("server report = %+v", rep)
	}
	if len(rep.Counts) != 1 || rep.Counts[0] != (KindCount{Kind: FileExpenses, Total: 3, Going: 0}) {
		t.Fatalf("counts = %+v", rep.Counts)
	}
	if r := rep.Skipped[1]; r.Kind != FileExpenses || r.DocumentNo != "ORN-2" || r.Account != "770" || r.Hint == nil ||
		!strings.Contains(r.Hint.TR, "Alt hesap değil: 770") {
		t.Fatalf("skipped row = %+v", r)
	}
	if r := rep.AlreadyExported[0]; r.Hint == nil || !strings.Contains(r.Hint.TR, "20.10.2026") {
		t.Fatalf("already exported row = %+v", r)
	}
	if task.DisplayStatus != DisplayNeedsCheck ||
		!strings.HasPrefix(task.DisplayReason, "Dosyaya giren belge olmadı: hesap kodu yok (1), alt hesap değil: 770 (1), daha önce aktarıldı (1, son 20.10.2026).") ||
		!strings.HasPrefix(task.DisplayReasonEN, "No document went into a file:") {
		t.Fatalf("display = %s %q / %q", task.DisplayStatus, task.DisplayReason, task.DisplayReasonEN)
	}
}

// Aynı mükellef + dönem için açık aktarım varken ön kontrol bunu kırmızı
// satırla söyler ve başlatmaz (hata Başlat'tan sonra 409 olarak çıkmaz).
func TestPreflightShowsOpenTransfer(t *testing.T) {
	e := setup(t)
	e.enable(t)
	ctx := context.Background()
	in := PreflightInput{Period: "2026-10", EngagementUUIDs: []uuid.UUID{e.engID}, Kinds: []string{FileBank}}
	pf, err := e.svc.Preflight(ctx, e.sc, in)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range pf.Checks {
		if c.Key == CheckOpenTask {
			t.Fatalf("open_task row without a task: %+v", c)
		}
	}
	// The fake bank list answers one document that goes.
	if c := checkOf(t, pf, CheckDocCount); c.Status != CheckOK || len(c.Counts) != 1 || c.Counts[0] != (KindCount{Kind: FileBank, Total: 1, Going: 1}) {
		t.Fatalf("doc_count row %+v", c)
	}
	if e.lists.calls != 0 {
		t.Fatalf("the pre-check built %d files", e.lists.calls)
	}
	if _, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: in.EngagementUUIDs, Period: in.Period, Kinds: in.Kinds}); err != nil {
		t.Fatal(err)
	}
	pf, err = e.svc.Preflight(ctx, e.sc, in)
	if err != nil {
		t.Fatal(err)
	}
	c := checkOf(t, pf, CheckOpenTask)
	if c.Status != CheckError || c.EngagementUUID == nil || *c.EngagementUUID != e.engID || !strings.Contains(c.Message.TR, "açık bir aktarımı var") || c.Message.EN == "" {
		t.Fatalf("open_task row %+v", c)
	}
	if pf.CanStart {
		t.Fatal("can_start with an open transfer of the only taxpayer")
	}
	// Another period of the same taxpayer is not held.
	other, err := e.svc.Preflight(ctx, e.sc, PreflightInput{Period: "2026-09", EngagementUUIDs: in.EngagementUUIDs, Kinds: in.Kinds})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range other.Checks {
		if c.Key == CheckOpenTask {
			t.Fatalf("open_task row for another period: %+v", c)
		}
	}
}
