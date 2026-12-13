package journals

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

func TestPreviewKind(t *testing.T) {
	cases := []struct {
		docType, origin, want string
	}{
		{"invoice_purchase", `{"source":"invoice"}`, PreviewPurchaseInvoice},
		{"invoice_sales", `{"source":"invoice"}`, PreviewSalesInvoice},
		// A purchase invoice entered as an expense is an expense voucher.
		{"invoice_purchase", `{"source":"receipt","target_type":"expense"}`, PreviewExpense},
		{"z_report", `{"source":"receipt","target_type":"retail_sale"}`, PreviewZReport},
		{"bank_transaction", `{"source":"bank_transactions"}`, PreviewBank},
		{"", `{"source":"bank_ledger_difference"}`, PreviewBank},
		{"bordro", `{"source":"payroll"}`, PreviewOther},
		{"", `{}`, PreviewOther},
		{"z_report", ``, PreviewZReport},
	}
	for _, c := range cases {
		if got := previewKind(c.docType, []byte(c.origin)); got != c.want {
			t.Errorf("previewKind(%q, %s) = %s, want %s", c.docType, c.origin, got, c.want)
		}
	}
}

func TestCariIssues(t *testing.T) {
	line := func(acc string) []PreviewLine {
		return []PreviewLine{{LineNo: 1, Account: "153", Debit: dec("100")}, {LineNo: 3, Account: acc, Role: "cari", Credit: dec("120")}}
	}
	if is := cariIssues(line("320"), "320", ""); len(is) != 1 || is[0].Code != IssueCariMissing || is[0].Detail != "needs_code" || is[0].LineNo != 3 {
		t.Fatalf("main account without memory: %+v", is)
	}
	if is := cariIssues(line("320.01.007"), "320", ""); len(is) != 1 || is[0].Detail != "not_in_memory" {
		t.Fatalf("sub account without memory: %+v", is)
	}
	if is := cariIssues(line("320.01.007"), "320", "320.01.009"); len(is) != 1 || is[0].Code != IssueCariConflict || is[0].Expect != "320.01.009" {
		t.Fatalf("memory disagrees: %+v", is)
	}
	if is := cariIssues(line("320.01.007"), "320", "320.01.007"); len(is) != 0 {
		t.Fatalf("memory agrees: %+v", is)
	}
}

func TestCariStatus(t *testing.T) {
	cases := []struct {
		memory string
		used   []string
		want   string
	}{
		{"320.01.001", []string{"320.01.001"}, "known"},
		{"320.01.001", []string{"320.01.002"}, "conflict"},
		{"", []string{"320"}, "will_open"},
		{"", []string{"320.01.004"}, "will_open"},
		{"", []string{"320.01.004", "320.01.005"}, "conflict"},
		{"", []string{"320", "320.01.005"}, "will_open"},
	}
	for _, c := range cases {
		if got := cariStatus(c.memory, c.used, "320"); got != c.want {
			t.Errorf("cariStatus(%q, %v) = %s, want %s", c.memory, c.used, got, c.want)
		}
	}
}

func TestVATIssuesAndRates(t *testing.T) {
	inv := invoiceVAT{Tax: dec("30"), Rates: []vatRate{
		{Rate: dec("20"), Base: dec("100"), VAT: dec("20")},
		{Rate: dec("10"), Base: dec("100"), VAT: dec("10")},
	}}
	lines := []PreviewLine{
		{LineNo: 1, Account: "153", Debit: dec("200")},
		{LineNo: 2, Account: "191.10", Role: "vat", Debit: dec("10")},
		{LineNo: 3, Account: "191.20", Role: "vat", Debit: dec("20")},
		{LineNo: 4, Account: "320.01", Role: "cari", Credit: dec("230")},
	}
	if is := vatIssues(lines, inv); len(is) != 0 {
		t.Fatalf("matching KDV: %+v", is)
	}
	assignVATRates(lines, inv)
	if lines[1].VATRate == nil || !lines[1].VATRate.Equal(dec("10")) || lines[2].VATRate == nil || !lines[2].VATRate.Equal(dec("20")) {
		t.Fatalf("rates: %+v %+v", lines[1].VATRate, lines[2].VATRate)
	}
	// The voucher's KDV lines differ from the invoice.
	lines[2].Debit = dec("18")
	is := vatIssues(lines, inv)
	if len(is) != 1 || is[0].Code != IssueVATMismatch || !is[0].Expected.Equal(dec("30")) || !is[0].Actual.Equal(dec("28")) {
		t.Fatalf("lines differ: %+v", is)
	}
	// The invoice's own KDV does not match base × rate.
	bad := invoiceVAT{Tax: dec("18"), Rates: []vatRate{{Rate: dec("20"), Base: dec("100"), VAT: dec("18")}}}
	one := []PreviewLine{{LineNo: 1, Account: "191", Role: "vat", Debit: dec("18")}}
	is = vatIssues(one, bad)
	if len(is) != 1 || is[0].Rate == nil || !is[0].Expected.Equal(dec("20")) || !is[0].Actual.Equal(dec("18")) {
		t.Fatalf("rate mismatch: %+v", is)
	}
	// One-rate invoice: its rate goes to the KDV line even off by rounding.
	assignVATRates(one, bad)
	if one[0].VATRate == nil || !one[0].VATRate.Equal(dec("20")) {
		t.Fatalf("single rate: %+v", one[0].VATRate)
	}
}

// previewFixture: three vouchers of 2026-10: a purchase invoice whose
// counterparty has no cari yet, an unbalanced expense draft and an
// exported bank voucher.
func previewFixture() previewData {
	day := pgtype.Date{Time: time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC), Valid: true}
	num := func(s string) pgtype.Numeric {
		var n pgtype.Numeric
		_ = n.Scan(s)
		return n
	}
	text := func(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }
	ids := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	drafts := []db.JournalDraft{
		{ID: 1, Uuid: ids[0], Period: "2026-10", EntryNo: 1, EntryType: "mahsup", EntryDate: day, Status: "draft",
			Description: "Alış faturası A1", DocumentType: text("invoice_purchase"), Origin: []byte(`{"source":"invoice"}`)},
		{ID: 2, Uuid: ids[1], Period: "2026-10", EntryNo: 2, EntryType: "mahsup", EntryDate: day, Status: "draft",
			Description: "Masraf", DocumentType: text("receipt"), Origin: []byte(`{"source":"receipt","target_type":"expense"}`)},
		{ID: 3, Uuid: ids[2], Period: "2026-10", EntryNo: 3, EntryType: "mahsup", EntryDate: day, Status: "exported",
			Description: "Banka", DocumentType: text("bank_transaction"), Origin: []byte(`{"source":"bank_transactions"}`)},
	}
	line := func(draft int64, no int32, acc, debit, credit, kind, src string) db.JournalDraftLine {
		return db.JournalDraftLine{JournalDraftID: draft, LineNo: no, AccountCode: acc, Debit: num(debit), Credit: num(credit),
			SourceKind: text(kind), SourceID: text(src)}
	}
	lines := map[int64][]db.JournalDraftLine{
		1: {line(1, 1, "153", "100", "0", "invoice", "77"), line(1, 2, "191.20", "20", "0", "invoice", "77"), line(1, 3, "320", "0", "120", "invoice", "77")},
		2: {line(2, 1, "770.01", "50", "0", "", ""), line(2, 2, "100", "0", "40", "", "")},
		3: {line(3, 1, "102.01", "10", "0", "", ""), line(3, 2, "780", "0", "10", "", "")},
	}
	var entries []accountingexport.Entry
	for _, r := range drafts {
		e := entryOf(r, lines[r.ID])
		if r.ID == 1 {
			for i := range e.Lines {
				e.Lines[i].TaxID = "1234567890"
				e.Lines[i].DocNo = "A1"
			}
		}
		entries = append(entries, e)
	}
	diff := dec("10")
	return previewData{
		drafts: drafts, lines: lines, entries: entries,
		docs: map[string][]docRef{ids[0].String(): {{Kind: "invoice", Key: "ettn-1", TaxID: "1234567890"}}},
		issues: map[int64][]DraftIssue{
			2: {{Code: IssueUnbalanced, Blocking: true, Difference: &diff}, {Code: IssueUnknownAccount, LineNo: 1, Account: "770.01"}},
		},
		exports: map[int64]*DraftExport{3: {Driver: "luca"}},
		names:   map[string]string{"153": "Ticari mallar"},
		prior:   map[string][]priorExport{"ettn-1": {{Draft: uuid.New(), Entry: "2026-09/4", At: day.Time}}},
		cari:    map[cariKey]string{},
		vat:     map[int64]invoiceVAT{77: {Name: "Örnek Tedarik A.Ş.", Tax: dec("20"), Rates: []vatRate{{Rate: dec("20"), Base: dec("100"), VAT: dec("20")}}}},
		codes:   map[string]string{"fatura": "FT"},
		hasPlan: true,
	}
}

func codesOf(is []PreviewIssue) map[string]bool {
	out := map[string]bool{}
	for _, i := range is {
		out[i.Code] = true
	}
	return out
}

func TestAssemblePreview(t *testing.T) {
	d := previewFixture()
	p := assemblePreview(d, PreviewFilter{Period: "2026-10", Limit: 500})
	if p.Total != 3 || len(p.Items) != 3 || p.Summary.Entries != 3 || p.Summary.Lines != 7 {
		t.Fatalf("counts: total %d items %d summary %+v", p.Total, len(p.Items), p.Summary)
	}
	if !p.Summary.Debit.Equal(dec("180")) || !p.Summary.Credit.Equal(dec("170")) {
		t.Fatalf("totals: %s / %s", p.Summary.Debit, p.Summary.Credit)
	}
	if p.Summary.Problems != 2 || p.Summary.Drafts != 2 || p.Summary.Exported != 1 {
		t.Fatalf("summary: %+v", p.Summary)
	}
	if p.Summary.Kinds[PreviewPurchaseInvoice] != 1 || p.Summary.Kinds[PreviewExpense] != 1 || p.Summary.Kinds[PreviewBank] != 1 {
		t.Fatalf("kinds: %+v", p.Summary.Kinds)
	}
	// Problem vouchers per kind: the invoice and the expense, not the exported bank voucher.
	if p.Summary.KindProblems[PreviewPurchaseInvoice] != 1 || p.Summary.KindProblems[PreviewExpense] != 1 ||
		p.Summary.KindProblems[PreviewBank] != 0 || len(p.Summary.KindProblems) != len(PreviewKinds) {
		t.Fatalf("kind problems: %+v", p.Summary.KindProblems)
	}
	inv := p.Items[0]
	if inv.Kind != PreviewPurchaseInvoice || inv.LucaDocType != "FT" || !inv.Editable || inv.Counterparty == nil ||
		inv.Counterparty.Name != "Örnek Tedarik A.Ş." || inv.Counterparty.MainCode != "320" {
		t.Fatalf("invoice voucher: %+v", inv)
	}
	if inv.Lines[0].AccountName != "Ticari mallar" || inv.Lines[0].TaxID != "1234567890" || inv.Lines[0].DocumentNo != "A1" {
		t.Fatalf("invoice line: %+v", inv.Lines[0])
	}
	if inv.Lines[1].Role != "vat" || inv.Lines[1].VATRate == nil || !inv.Lines[1].VATRate.Equal(dec("20")) || inv.Lines[2].Role != "cari" {
		t.Fatalf("roles: %+v", inv.Lines)
	}
	got := codesOf(inv.Issues)
	if !got[IssueCariMissing] || !got[IssueAlreadyExported] || got[IssueVATMismatch] || len(inv.Issues) != 2 {
		t.Fatalf("invoice issues: %+v", inv.Issues)
	}
	if exp := p.Items[1]; exp.Kind != PreviewExpense || !codesOf(exp.Issues)[IssueUnbalanced] || len(exp.Issues) != 2 {
		t.Fatalf("expense voucher: %+v", exp)
	}
	if bank := p.Items[2]; bank.Editable || bank.Export == nil || len(bank.Issues) != 0 {
		t.Fatalf("exported voucher: %+v", bank)
	}
	if len(p.Cari) != 1 || p.Cari[0].Status != "will_open" || p.Cari[0].Entries != 1 || p.Cari[0].Used[0] != "320" {
		t.Fatalf("cari: %+v", p.Cari)
	}

	// The kind filter keeps the period's kind counts; problems and paging.
	p = assemblePreview(d, PreviewFilter{Period: "2026-10", Kind: PreviewBank, Limit: 500})
	if p.Total != 1 || p.Summary.Entries != 1 || p.Summary.Kinds[PreviewExpense] != 1 || p.Summary.KindProblems[PreviewExpense] != 1 {
		t.Fatalf("kind filter: %+v", p)
	}
	p = assemblePreview(d, PreviewFilter{Period: "2026-10", Problems: true, Limit: 1, Offset: 1})
	if p.Total != 2 || len(p.Items) != 1 || p.Items[0].EntryNo != 2 || p.Summary.Entries != 3 {
		t.Fatalf("problems page: total %d items %+v", p.Total, p.Items)
	}

	// The memory knows the counterparty under another code: conflict.
	d.cari[cariKey{"1234567890", "320"}] = "320.01.009"
	p = assemblePreview(d, PreviewFilter{Period: "2026-10", Limit: 500})
	if is := p.Items[0].Issues; !codesOf(is)[IssueCariConflict] || p.Cari[0].Status != "conflict" || p.Cari[0].Account != "320.01.009" {
		t.Fatalf("conflict: %+v %+v", is, p.Cari)
	}
	// Its own export is not "already exported".
	d.prior["ettn-1"][0].Draft = d.drafts[0].Uuid
	p = assemblePreview(d, PreviewFilter{Period: "2026-10", Limit: 500})
	if codesOf(p.Items[0].Issues)[IssueAlreadyExported] {
		t.Fatalf("own export flagged: %+v", p.Items[0].Issues)
	}
}

func TestAssemblePreviewEmpty(t *testing.T) {
	p := assemblePreview(previewData{}, PreviewFilter{Period: "2026-10", Limit: 500})
	if p.Items == nil || p.Cari == nil || p.Total != 0 || len(p.Summary.Kinds) != len(PreviewKinds) {
		t.Fatalf("empty: %+v", p)
	}
}

func TestEntrySources(t *testing.T) {
	inv, exp, z, bank := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	got := entrySources([]docRef{
		{Kind: "invoice", InvoiceUUID: inv, Key: "a"},
		{Kind: "invoice", InvoiceUUID: inv, Key: "a"}, // once
		{Kind: "expense", ExpenseUUID: exp},
		{Kind: "retail_sale", RecordUUID: z},
		{Kind: BankSourceKind, RecordUUID: bank},
		{Kind: "retail_sale"}, // no uuid: left out
		{Kind: "payroll_run"},
	})
	want := []PreviewSource{
		{Kind: "invoice", UUID: inv}, {Kind: "expense", UUID: exp},
		{Kind: "retail_sale", UUID: z}, {Kind: BankSourceKind, UUID: bank},
	}
	if len(got) != len(want) {
		t.Fatalf("sources = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("source %d = %v, want %v", i, got[i], want[i])
		}
	}
	if s := entrySources(nil); s == nil || len(s) != 0 {
		t.Errorf("no documents: %v, want an empty list", s)
	}
}
