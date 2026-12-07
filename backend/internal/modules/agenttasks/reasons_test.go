package agenttasks

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/lucalists"
	receiptsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// Rapor satırı sade sözle: hangi hesap, ne yapılmalı; "daha önce
// aktarıldı" satırı tarihiyle (uydurma veriler).
func TestRowHint(t *testing.T) {
	h := rowHint(ReportRow{Kind: FileBank, DocumentNo: "BNK-1", Reason: lucalists.SkipGroupAccount, Account: "780"})
	if h == nil || !strings.HasPrefix(h.TR, "Alt hesap değil: 780.") || !strings.Contains(h.TR, "alt hesabı seçin") || !strings.Contains(h.EN, "780") {
		t.Fatalf("group account hint = %+v", h)
	}
	h = rowHint(ReportRow{Kind: FileExpenses, Reason: "DOCUMENT_ALREADY_EXPORTED", ExportedAt: "2026-12-07T21:30:00Z"})
	// 21:30 UTC is the next day in Turkey.
	if h == nil || !strings.Contains(h.TR, "Daha önce aktarıldı (08.12.2026).") {
		t.Fatalf("already exported hint = %+v", h)
	}
	if h = rowHint(ReportRow{Reason: receiptsusecase.LucaSkipNoAccount}); h == nil || !strings.Contains(h.TR, "Hesap kodu yok. Belgeye hesap kodu seçin.") {
		t.Fatalf("no account hint = %+v", h)
	}
	if h = rowHint(ReportRow{Reason: "INVOICE_POSTING_CODE"}); h != nil {
		t.Fatalf("unknown reason got a hint: %+v", h)
	}
}

func TestSummarize(t *testing.T) {
	got := summarize([]ReportRow{
		{Kind: FileExpenses, DocumentNo: "ORN-1", Reason: receiptsusecase.LucaSkipNoAccount},
		{Kind: FileExpenses, DocumentNo: "ORN-2", Reason: receiptsusecase.LucaSkipNoAccount},
		{Kind: FileBank, DocumentNo: "BNK-1", Reason: lucalists.SkipGroupAccount, Account: "780"},
		{Kind: FileBank, DocumentNo: "BNK-2", Reason: lucalists.SkipGroupAccount, Account: "780, 653"},
		{Kind: FileZ, DocumentNo: "Z-1", Reason: "DOCUMENT_ALREADY_EXPORTED", ExportedAt: "2026-12-05T08:00:00Z"},
		{Kind: FileZ, DocumentNo: "Z-2", Reason: "DOCUMENT_ALREADY_EXPORTED", ExportedAt: "2026-12-07T08:00:00Z"},
		{Kind: FileIncoming, Reason: ReasonCariStepPending},
		{Kind: FileBank, DocumentNo: "BNK-3", Reason: "SOME_NEW_CODE"},
	})
	want := "hesap kodu yok (2), alt hesap değil: 653, 780 (2), daha önce aktarıldı (2, son 07.12.2026), yeni cariler Luca'da açılmadı, SOME_NEW_CODE (1)"
	if got.TR != want {
		t.Fatalf("summary TR = %q\nwant        %q", got.TR, want)
	}
	if !strings.Contains(got.EN, "no account code (2)") || !strings.Contains(got.EN, "latest 07.12.2026") {
		t.Fatalf("summary EN = %q", got.EN)
	}
}

// Belgesi olduğu halde dosyaya hiçbiri girmeyen aktarım "Aktarılacak belge
// yoktu" diye sessizce kapanmaz: neden görünür ve satır kontrol ister.
func TestDisplayOfEmptyTransferSaysWhy(t *testing.T) {
	empty := Task{Status: StatusDone, ErrorCode: "NOTHING_TO_EXPORT", ServerReport: &ServerReport{}}
	if st, why := displayOf(empty); st != DisplayDone || why != "Aktarılacak belge yoktu." {
		t.Fatalf("empty period = %s %q", st, why)
	}
	already := Task{Status: StatusDone, ErrorCode: "NOTHING_TO_EXPORT", ServerReport: &ServerReport{
		AlreadyExported: []ReportRow{{Kind: FileZ, DocumentNo: "Z-1", Reason: "DOCUMENT_ALREADY_EXPORTED", ExportedAt: "2026-12-07T08:00:00Z"}},
	}}
	if st, why := displayOf(already); st != DisplayDone || why != "Aktarılacak yeni belge yoktu: daha önce aktarıldı (1, son 07.12.2026)." {
		t.Fatalf("already exported = %s %q", st, why)
	}
	left := Task{Status: StatusDone, ErrorCode: "NOTHING_TO_EXPORT", ServerReport: &ServerReport{
		Skipped: []ReportRow{
			{Kind: FileExpenses, DocumentNo: "ORN-1", Reason: receiptsusecase.LucaSkipNoAccount},
			{Kind: FileExpenses, DocumentNo: "ORN-2", Reason: lucalists.SkipGroupAccount, Account: "770"},
		},
		AlreadyExported: []ReportRow{{Kind: FileExpenses, DocumentNo: "ORN-3", Reason: "DOCUMENT_ALREADY_EXPORTED"}},
	}}
	st, why := displayOf(left)
	if st != DisplayNeedsCheck || !strings.HasPrefix(why, "Dosyaya giren belge olmadı: hesap kodu yok (1), alt hesap değil: 770 (1), daha önce aktarıldı (1).") {
		t.Fatalf("left out = %s %q", st, why)
	}
	if _, en := emptyReason(left.ServerReport); !strings.HasPrefix(en.EN, "No document went into a file: no account code (1)") {
		t.Fatalf("left out EN = %q", en.EN)
	}
}

// fakeExpenses answers the expense file from a canned result.
type fakeExpenses struct {
	file receiptsusecase.LucaFile
	err  error
	dry  []bool
}

func (f *fakeExpenses) ExportExpensesLuca(_ context.Context, _ engagementctx.Scope, _ int64, in receiptsusecase.LucaExportInput) (receiptsusecase.LucaFile, error) {
	f.dry = append(f.dry, in.DryRun)
	return f.file, f.err
}

// fakeBank answers the bank list from a canned report.
type fakeBank struct {
	rep lucalists.Report
	err error
}

func (f fakeBank) Export(_ context.Context, _ engagementctx.Scope, _ int64, list lucalists.List, _ lucalists.Input) (lucalists.Result, error) {
	if list != lucalists.BankTransactions {
		return lucalists.Result{}, lucalists.ErrNothingToExport
	}
	return lucalists.Result{Report: f.rep, Export: uuid.New()}, f.err
}

// Kuru çalıştırma (ön kontrolün sayımı) dosya kurucunun kendisidir: masrafın
// elenme nedenleri ve banka dosyasının plan satırları aynı rapora girer,
// tür başına "N belge, M tanesi dosyada" sayılır, hiçbir şey saklanmaz.
func TestBuildDryRunCountsAndReasons(t *testing.T) {
	exp := &fakeExpenses{err: receiptsusecase.ErrNothingToExport, file: receiptsusecase.LucaFile{Report: receiptsusecase.LucaReport{
		Skipped:         []receiptsusecase.LucaRow{{DocumentNo: "ORN-1", Date: "2026-11-03", Reason: receiptsusecase.LucaSkipNoAccount}},
		AlreadyExported: []receiptsusecase.LucaRow{{DocumentNo: "ORN-2", Reason: "DOCUMENT_ALREADY_EXPORTED", ExportedAt: "2026-12-07T08:00:00Z"}},
	}}}
	bank := fakeBank{rep: lucalists.Report{
		Exported:    3,
		PlanUnknown: true,
		Skipped:     []lucalists.Row{{DocumentNo: "BNK-1", Reason: lucalists.SkipGroupAccount, Account: "780"}},
	}}
	b := &Builder{Lists: bank, Expenses: exp}
	built, err := b.Build(context.Background(), nil, BuildInput{Period: "2026-11", Kinds: []string{FileBank, FileZ, FileExpenses}, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if built.Files != 0 || len(exp.dry) != 1 || !exp.dry[0] {
		t.Fatalf("dry run built %d files, expenses dry = %v", built.Files, exp.dry)
	}
	rep := built.Report
	want := []KindCount{{Kind: FileBank, Total: 4, Going: 3}, {Kind: FileExpenses, Total: 2, Going: 0}}
	if len(rep.Counts) != len(want) || rep.Counts[0] != want[0] || rep.Counts[1] != want[1] {
		t.Fatalf("counts = %+v", rep.Counts)
	}
	if len(rep.Skipped) != 2 || rep.Skipped[0] != (ReportRow{Kind: FileBank, DocumentNo: "BNK-1", Reason: lucalists.SkipGroupAccount, Account: "780"}) ||
		rep.Skipped[1].Kind != FileExpenses || rep.Skipped[1].Reason != receiptsusecase.LucaSkipNoAccount {
		t.Fatalf("skipped = %+v", rep.Skipped)
	}
	if len(rep.AlreadyExported) != 1 || rep.AlreadyExported[0].ExportedAt == "" {
		t.Fatalf("already exported = %+v", rep.AlreadyExported)
	}
	// Plan yüklü değil: dosya yazılır, rapor "plan bilinmiyor" der.
	if !planUnknown(rep) || len(rep.Check) != 1 || rep.Check[0].Kind != FileBank {
		t.Fatalf("check = %+v", rep.Check)
	}
}
