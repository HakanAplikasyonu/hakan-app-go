package agenttasks

import (
	"context"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/lucalists"
	receiptsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// #1165: "Luca'ya aktar" türe göre ayrı gönderilir. Faturalar sayfasından
// yalnız alış, Banka sayfasından yalnız banka gider; seçilmeyen türün
// belgesine dokunulmaz, sonraki gönderimde gider.

// kindLists records which lists the builder asked for, each with one
// document to send.
type kindLists struct{ asked []lucalists.List }

func (f *kindLists) Export(_ context.Context, _ engagementctx.Scope, _ int64, l lucalists.List, _ lucalists.Input) (lucalists.Result, error) {
	f.asked = append(f.asked, l)
	return lucalists.Result{Report: lucalists.Report{Exported: 1}, Export: uuid.New()}, nil
}

type kindExpenses struct{ asked int }

func (f *kindExpenses) ExportExpensesLuca(context.Context, engagementctx.Scope, int64, receiptsusecase.LucaExportInput) (receiptsusecase.LucaFile, error) {
	f.asked++
	return receiptsusecase.LucaFile{Exported: 1}, nil
}

func TestBuildSendsOnlyChosenKinds(t *testing.T) {
	for _, tc := range []struct {
		name     string
		kinds    []string
		lists    []lucalists.List
		expenses int
	}{
		{"purchase invoices alone", []string{FileIncoming}, []lucalists.List{lucalists.IncomingInvoices}, 0},
		{"sales invoices alone", []string{FileOutgoing}, []lucalists.List{lucalists.OutgoingInvoices}, 0},
		{"bank alone", []string{FileBank}, []lucalists.List{lucalists.BankTransactions}, 0},
		{"Z alone", []string{FileZ}, []lucalists.List{lucalists.ZReports}, 0},
		{"expenses alone", []string{FileExpenses}, nil, 1},
		{"both invoice directions", []string{FileOutgoing, FileIncoming},
			[]lucalists.List{lucalists.IncomingInvoices, lucalists.OutgoingInvoices}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kinds, err := NormalizeKinds(tc.kinds)
			if err != nil {
				t.Fatal(err)
			}
			lists, exp := &kindLists{}, &kindExpenses{}
			b := &Builder{Lists: lists, Expenses: exp}
			built, err := b.Build(context.Background(), nil, BuildInput{Period: "2026-11", Kinds: kinds, DryRun: true})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(lists.asked, tc.lists) || exp.asked != tc.expenses {
				t.Fatalf("asked lists %v, expenses %d; want %v, %d", lists.asked, exp.asked, tc.lists, tc.expenses)
			}
			// Every kind is counted on its own; no other kind shows up.
			if len(built.Report.Counts) != len(kinds) {
				t.Fatalf("counts %+v for %v", built.Report.Counts, kinds)
			}
			for i, c := range built.Report.Counts {
				if c.Kind != kinds[i] || c.Total != 1 || c.Going != 1 {
					t.Fatalf("counts[%d] = %+v", i, c)
				}
			}
		})
	}
}

// Each kind is its own list (its own file, its own fişler): no two kinds
// share a list writer.
func TestKindsWriteSeparateLists(t *testing.T) {
	seen := map[lucalists.List]string{}
	for kind, l := range listOf {
		if other, dup := seen[l]; dup {
			t.Fatalf("%s and %s share the list %s", kind, other, l)
		}
		seen[l] = kind
	}
	if listOf[FileIncoming] == listOf[FileOutgoing] {
		t.Fatal("purchase and sales invoices share a file")
	}
}

// The pre-check shows each chosen kind on its own row: a kind without
// documents is a 0 row, a kind with documents left out says why.
func TestKindRows(t *testing.T) {
	rep := ServerReport{
		Counts:          []KindCount{{Kind: FileIncoming, Total: 3, Going: 2}},
		AlreadyExported: []ReportRow{{Kind: FileIncoming, DocumentNo: "A-1", Reason: "DOCUMENT_ALREADY_EXPORTED"}},
	}
	got := kindRows([]string{FileIncoming, FileOutgoing}, rep)
	if len(got) != 2 || got[0].Kind != FileIncoming || got[1].Kind != FileOutgoing {
		t.Fatalf("rows %+v", got)
	}
	if got[0].Total != 3 || got[0].Going != 2 || got[0].Why == nil || got[0].Why.TR == "" {
		t.Fatalf("purchase row %+v", got[0])
	}
	if got[1].Total != 0 || got[1].Going != 0 || got[1].Why != nil {
		t.Fatalf("sales row %+v", got[1])
	}
	// All of a kind goes: no reason.
	all := kindRows([]string{FileBank}, ServerReport{Counts: []KindCount{{Kind: FileBank, Total: 4, Going: 4}}})
	if len(all) != 1 || all[0].Why != nil {
		t.Fatalf("bank row %+v", all)
	}
}
