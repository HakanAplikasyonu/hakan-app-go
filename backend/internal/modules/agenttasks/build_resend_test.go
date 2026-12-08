package agenttasks

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/lucalists"
	receiptsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// resendLists stands for the list writer's double export guard: a document
// that went before stays out unless the input asks for it again.
type resendLists struct{ asked []bool }

func (f *resendLists) Export(_ context.Context, _ engagementctx.Scope, _ int64, _ lucalists.List, in lucalists.Input) (lucalists.Result, error) {
	f.asked = append(f.asked, in.IncludeExported)
	if in.IncludeExported {
		return lucalists.Result{Report: lucalists.Report{Exported: 2}, Export: uuid.New()}, nil
	}
	return lucalists.Result{Report: lucalists.Report{AlreadyExported: []lucalists.Row{
		{DocumentNo: "BNK-1", Reason: "DOCUMENT_ALREADY_EXPORTED"}, {DocumentNo: "BNK-2", Reason: "DOCUMENT_ALREADY_EXPORTED"},
	}}}, lucalists.ErrNothingToExport
}

type resendExpenses struct{ asked []bool }

func (f *resendExpenses) ExportExpensesLuca(_ context.Context, _ engagementctx.Scope, _ int64, in receiptsusecase.LucaExportInput) (receiptsusecase.LucaFile, error) {
	f.asked = append(f.asked, in.IncludeExported)
	if in.IncludeExported {
		return receiptsusecase.LucaFile{Exported: 1}, nil
	}
	return receiptsusecase.LucaFile{Report: receiptsusecase.LucaReport{
		AlreadyExported: []receiptsusecase.LucaRow{{DocumentNo: "ORN-1", Reason: "DOCUMENT_ALREADY_EXPORTED"}},
	}}, receiptsusecase.ErrNothingToExport
}

// "Yine de aktar": seçilmezse daha önce aktarılan belgeler dışarıda kalır ve
// dönemden hiçbir şey gitmez; seçilirse aynı belgeler gidecek sayılır. Seçim
// banka, Z, fatura ve masraf yazıcılarının hepsine taşınır.
func TestBuildIncludeExported(t *testing.T) {
	kinds := []string{FileBank, FileZ, FileExpenses}
	lists, exp := &resendLists{}, &resendExpenses{}
	b := &Builder{Lists: lists, Expenses: exp}

	off, err := b.Build(context.Background(), nil, BuildInput{Period: "2026-10", Kinds: kinds, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(off.Report.AlreadyExported) != 5 {
		t.Fatalf("already exported = %+v", off.Report.AlreadyExported)
	}
	for _, c := range off.Report.Counts {
		if c.Going != 0 {
			t.Fatalf("guard on: %+v goes", c)
		}
	}
	row := func(key, status, action string, m LocalText) PreflightCheck {
		return PreflightCheck{Key: key, Status: status, Message: m}
	}
	if ck := docCountCheck(row, kinds, off.Report); ck.Status != CheckError {
		t.Fatalf("guard on: doc_count = %+v", ck)
	}

	on, err := b.Build(context.Background(), nil, BuildInput{Period: "2026-10", Kinds: kinds, DryRun: true, IncludeExported: true})
	if err != nil {
		t.Fatal(err)
	}
	want := []KindCount{{Kind: FileBank, Total: 2, Going: 2}, {Kind: FileZ, Total: 2, Going: 2}, {Kind: FileExpenses, Total: 1, Going: 1}}
	if len(on.Report.Counts) != len(want) {
		t.Fatalf("counts = %+v", on.Report.Counts)
	}
	for i, c := range on.Report.Counts {
		if c != want[i] {
			t.Fatalf("counts[%d] = %+v, want %+v", i, c, want[i])
		}
	}
	if len(on.Report.AlreadyExported) != 0 {
		t.Fatalf("resend: already exported = %+v", on.Report.AlreadyExported)
	}
	if ck := docCountCheck(row, kinds, on.Report); ck.Status != CheckOK {
		t.Fatalf("resend: doc_count = %+v", ck)
	}
	if got := append(append([]bool{}, lists.asked...), exp.asked...); len(got) != 6 || got[0] || got[1] || !got[2] || !got[3] || got[4] || !got[5] {
		t.Fatalf("include_exported passed = lists %v, expenses %v", lists.asked, exp.asked)
	}
}
