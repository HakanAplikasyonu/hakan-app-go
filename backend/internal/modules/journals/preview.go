package journals

// Luca önizleme: a taxpayer's vouchers of one period with their lines, in
// the column order of Luca's fiş screen and fiş Excel (Fiş No, Tarih,
// Açıklama, Hesap Kodu, Evrak No / Tarih, Borç, Alacak, Belge Türü, TC/Vergi
// No …), every problem found before the transfer, and the counterparties
// (cari) of the period. It only reads: nothing goes to Luca from here, the
// transfer stays in the export flow.

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// Preview document kinds (the screen's filter).
const (
	PreviewPurchaseInvoice = "purchase_invoice"
	PreviewSalesInvoice    = "sales_invoice"
	PreviewExpense         = "expense"
	PreviewZReport         = "z_report"
	PreviewBank            = "bank"
	PreviewOther           = "other"
)

// PreviewKinds lists the kinds in the order the screen shows them.
var PreviewKinds = []string{PreviewPurchaseInvoice, PreviewSalesInvoice, PreviewExpense, PreviewZReport, PreviewBank, PreviewOther}

// Preview-only issue codes (the draft check's codes come along too).
const (
	// IssueCariMissing: the invoice's counterparty (VKN + 120 / 320) is not
	// in the cari hafızası. Detail "needs_code": the line posts to the main
	// account (no sub account yet); "not_in_memory": a sub account found by
	// name, not confirmed. The helper looks the cari up / opens it in Luca
	// in the transfer's cari step.
	IssueCariMissing = "cari_missing"
	// IssueCariConflict: the cari hafızası has another code for the VKN, or
	// the period's vouchers use more than one code for it.
	IssueCariConflict = "cari_conflict"
	// IssueVATMismatch: the KDV lines differ from the invoice's KDV, or the
	// invoice's KDV does not match its rate and base.
	IssueVATMismatch = "vat_mismatch"
	// IssueAlreadyExported: a source document of the voucher already went
	// to Luca in another, live export.
	IssueAlreadyExported = "already_exported"
)

// previewMaxDrafts bounds one period's preview (a period has far fewer).
const previewMaxDrafts = 5000

// PreviewMaxPage is the most vouchers one page answers.
const PreviewMaxPage = 500

// vatTolerance: rounding allowed between the KDV lines and the invoice.
var vatTolerance = decimal.RequireFromString("0.01")

// rateTolerance: rounding allowed between base × rate and the KDV of a rate.
var rateTolerance = decimal.RequireFromString("0.10")

// PreviewFilter narrows the preview.
type PreviewFilter struct {
	Period string
	// Kind: one of PreviewKinds; "" = all.
	Kind string
	// Problems: only vouchers with an issue.
	Problems bool
	Limit    int32
	Offset   int32
}

// PreviewIssue is one problem of a voucher or of one of its lines.
type PreviewIssue struct {
	Code     string `json:"code"`
	Blocking bool   `json:"blocking"`
	LineNo   int32  `json:"line_no,omitempty"`
	Account  string `json:"account,omitempty"`
	// Difference: debit minus credit (unbalanced).
	Difference *decimal.Decimal `json:"difference,omitempty"`
	// Expected / Actual: vat_mismatch amounts (invoice / voucher, or
	// base × rate / invoice KDV with Rate).
	Expected *decimal.Decimal `json:"expected,omitempty"`
	Actual   *decimal.Decimal `json:"actual,omitempty"`
	Rate     *decimal.Decimal `json:"rate,omitempty"`
	// Code: the cari hafızası's code (cari_conflict).
	Expect string `json:"expected_account,omitempty"`
	// Detail: cari_missing needs_code / not_in_memory.
	Detail string `json:"detail,omitempty"`
	// Previous: the earlier voucher (period / no) of already_exported and
	// when it went.
	Previous   string     `json:"previous,omitempty"`
	PreviousAt *time.Time `json:"previous_at,omitempty"`
}

// PreviewLine is one voucher line as Luca's fiş Excel writes it.
type PreviewLine struct {
	LineNo        int32            `json:"line_no"`
	Account       string           `json:"account"`
	AccountName   string           `json:"account_name,omitempty"`
	Description   string           `json:"description"`
	Debit         decimal.Decimal  `json:"debit"`
	Credit        decimal.Decimal  `json:"credit"`
	Quantity      *decimal.Decimal `json:"quantity,omitempty"`
	Currency      string           `json:"currency,omitempty"`
	ExchangeRate  *decimal.Decimal `json:"exchange_rate,omitempty"`
	ForeignAmount *decimal.Decimal `json:"foreign_amount,omitempty"`
	DocumentNo    string           `json:"document_no,omitempty"`
	DocumentDate  *time.Time       `json:"document_date,omitempty"`
	// TaxID: the counterparty's VKN / TCKN (Luca: TC/Vergi No).
	TaxID string `json:"tax_id,omitempty"`
	// Role: "cari" (the counterparty's 120 / 320 line of an invoice),
	// "vat" (191 / 391) or "".
	Role string `json:"role,omitempty"`
	// VATRate: the KDV rate of a KDV line, when the invoice tells it.
	VATRate    *decimal.Decimal `json:"vat_rate,omitempty"`
	SourceKind string           `json:"source_kind,omitempty"`
}

// PreviewParty is the counterparty of an invoice voucher.
type PreviewParty struct {
	TaxID    string `json:"tax_id"`
	Name     string `json:"name"`
	MainCode string `json:"main_code"`
}

// PreviewEntry is one voucher (fiş).
type PreviewEntry struct {
	UUID         uuid.UUID `json:"uuid"`
	Period       string    `json:"period"`
	EntryNo      int32     `json:"entry_no"`
	Date         time.Time `json:"entry_date"`
	Type         string    `json:"entry_type"`
	Description  string    `json:"description"`
	DocumentType string    `json:"document_type,omitempty"`
	// LucaDocType: the office's Luca belge türü code (Belge Türü).
	LucaDocType string `json:"luca_document_type,omitempty"`
	Kind        string `json:"kind"`
	Status      string `json:"status"`
	// Editable: a draft (not approved / exported) in an open period: its
	// account codes may change here.
	Editable     bool            `json:"editable"`
	Debit        decimal.Decimal `json:"debit"`
	Credit       decimal.Decimal `json:"credit"`
	Lines        []PreviewLine   `json:"lines"`
	Issues       []PreviewIssue  `json:"issues"`
	Export       *DraftExport    `json:"export,omitempty"`
	Counterparty *PreviewParty   `json:"counterparty,omitempty"`
	// Sources: the records the voucher was built from (invoice, expense,
	// Z report, bank movement), so the month screen shows the voucher's
	// status and issues on the record (#1167).
	Sources []PreviewSource `json:"sources"`
}

// PreviewSource is one source record of a voucher.
type PreviewSource struct {
	// Kind: invoice, expense, retail_sale or bank_transaction.
	Kind string    `json:"kind"`
	UUID uuid.UUID `json:"uuid"`
}

// entrySources lists the voucher's source records once each, in line order.
func entrySources(docs []docRef) []PreviewSource {
	out := []PreviewSource{}
	seen := map[PreviewSource]bool{}
	for _, d := range docs {
		var src PreviewSource
		switch d.Kind {
		case "invoice":
			src = PreviewSource{Kind: "invoice", UUID: d.InvoiceUUID}
		case "expense":
			src = PreviewSource{Kind: "expense", UUID: d.ExpenseUUID}
		case "retail_sale", BankSourceKind:
			src = PreviewSource{Kind: d.Kind, UUID: d.RecordUUID}
		default:
			continue
		}
		if src.UUID == uuid.Nil || seen[src] {
			continue
		}
		seen[src] = true
		out = append(out, src)
	}
	return out
}

// PreviewCari is one counterparty of the period's invoice vouchers.
type PreviewCari struct {
	TaxID    string `json:"tax_id"`
	Name     string `json:"name"`
	MainCode string `json:"main_code"`
	// Account: the cari hafızası's code ("" = none yet).
	Account string `json:"account,omitempty"`
	// Used: the codes the period's vouchers post the counterparty to.
	Used    []string `json:"used"`
	Entries int      `json:"entries"`
	// Status: known (in the memory, vouchers agree), will_open (not in the
	// memory: the helper looks it up / opens it in the transfer's cari
	// step) or conflict (the memory and the vouchers disagree, or the
	// vouchers use more than one code).
	Status string `json:"status"`
}

// PreviewSummary counts the whole filtered period (not one page).
type PreviewSummary struct {
	Entries  int             `json:"entries"`
	Lines    int             `json:"lines"`
	Problems int             `json:"problems"`
	Issues   int             `json:"issues"`
	Debit    decimal.Decimal `json:"debit"`
	Credit   decimal.Decimal `json:"credit"`
	// Drafts / Approved / Exported: vouchers by status.
	Drafts   int `json:"drafts"`
	Approved int `json:"approved"`
	Exported int `json:"exported"`
	// Kinds: vouchers per kind of the whole period (the filter's counts).
	Kinds map[string]int `json:"kinds"`
	// KindProblems: vouchers with at least one issue per kind of the whole
	// period (the month screen's "Masraf 2 · 1 sorunlu").
	KindProblems map[string]int `json:"kind_problems"`
}

// Preview is the period's vouchers.
type Preview struct {
	Period  string         `json:"period"`
	Items   []PreviewEntry `json:"items"`
	Total   int            `json:"total"`
	Limit   int32          `json:"limit"`
	Offset  int32          `json:"offset"`
	Summary PreviewSummary `json:"summary"`
	Cari    []PreviewCari  `json:"cari"`
	// HasPlan: the taxpayer's account plan is loaded (codes are checked).
	HasPlan bool `json:"has_plan"`
	// Truncated: the period has more vouchers than one preview reads.
	Truncated bool `json:"truncated,omitempty"`
}

// priorExport is a live export a document already went in.
type priorExport struct {
	Draft uuid.UUID
	Entry string
	At    time.Time
}

// invoiceVAT is what the invoice says about its KDV.
type invoiceVAT struct {
	Direction string
	Name      string
	Tax       decimal.Decimal
	Rates     []vatRate
}

type vatRate struct {
	Rate, Base, VAT decimal.Decimal
}

type cariKey struct{ taxID, main string }

// previewData is what assemblePreview needs, loaded by Preview.
type previewData struct {
	drafts  []db.JournalDraft
	lines   map[int64][]db.JournalDraftLine
	entries []accountingexport.Entry // drafts order, documents resolved
	docs    map[string][]docRef      // by entry ID
	issues  map[int64][]DraftIssue
	exports map[int64]*DraftExport
	names   map[string]string
	prior   map[string][]priorExport // by document key
	cari    map[cariKey]string       // the memory's code
	vat     map[int64]invoiceVAT     // by invoice id
	codes   map[string]string        // Luca belge türü codes
	hasPlan bool
}

// previewKind is a voucher's kind by its origin and document type.
func previewKind(documentType string, origin []byte) string {
	var o struct {
		Source     string `json:"source"`
		TargetType string `json:"target_type"`
	}
	_ = json.Unmarshal(origin, &o)
	return previewKindOf(documentType, o.Source, o.TargetType)
}

// previewKindOf is previewKind with the origin's source and target type
// already read (the office month overview groups on them in SQL).
func previewKindOf(documentType, source, targetType string) string {
	switch source {
	case "receipt":
		if targetType == "retail_sale" {
			return PreviewZReport
		}
		return PreviewExpense
	case "bank_transactions", "bank_ledger_difference":
		return PreviewBank
	case "invoice":
		if documentType == "invoice_sales" {
			return PreviewSalesInvoice
		}
		return PreviewPurchaseInvoice
	}
	switch strings.ToLower(strings.TrimSpace(documentType)) {
	case "invoice_sales":
		return PreviewSalesInvoice
	case "invoice_purchase", "purchase_invoice":
		return PreviewPurchaseInvoice
	case "z_report", "z_raporu":
		return PreviewZReport
	case "bank_transaction", "bank_fee", "dekont":
		return PreviewBank
	case "receipt", "okc_receipt", "fuel_receipt", "smm", "expense_voucher":
		return PreviewExpense
	}
	return PreviewOther
}

// mainOf is the code's main account (the first three characters).
func mainOf(code string) string {
	code = strings.TrimSpace(code)
	if len(code) < 3 {
		return code
	}
	return code[:3]
}

// underMain: code is main or one of its sub accounts.
func underMain(code, main string) bool {
	return code == main || strings.HasPrefix(code, main+".")
}

// cariMain is the counterparty's main account of an invoice voucher.
func cariMain(kind string) string {
	switch kind {
	case PreviewPurchaseInvoice:
		return "320"
	case PreviewSalesInvoice:
		return "120"
	}
	return ""
}

// invoiceOf is the invoice id behind the voucher's lines (0 = none).
func invoiceOf(lines []db.JournalDraftLine) int64 {
	for _, l := range lines {
		if l.SourceKind.String == "invoice" {
			if id, err := strconv.ParseInt(l.SourceID.String, 10, 64); err == nil {
				return id
			}
		}
	}
	return 0
}

// assemblePreview builds the preview from the loaded data: lines, roles,
// issues, the cari list and the summary; then filters and pages.
func assemblePreview(d previewData, f PreviewFilter) Preview {
	out := Preview{Period: f.Period, HasPlan: d.hasPlan, Limit: f.Limit, Offset: f.Offset,
		Items: []PreviewEntry{}, Cari: []PreviewCari{}, Truncated: len(d.drafts) >= previewMaxDrafts}
	out.Summary.Kinds = map[string]int{}
	out.Summary.KindProblems = map[string]int{}
	for _, k := range PreviewKinds {
		out.Summary.Kinds[k] = 0
		out.Summary.KindProblems[k] = 0
	}
	type cariAgg struct {
		PreviewCari
		used map[string]bool
	}
	cari := map[cariKey]*cariAgg{}
	var cariOrder []cariKey
	all := make([]PreviewEntry, 0, len(d.drafts))
	for i, r := range d.drafts {
		e := d.entries[i]
		lines := d.lines[r.ID]
		kind := previewKind(r.DocumentType.String, r.Origin)
		pe := PreviewEntry{
			UUID: r.Uuid, Period: r.Period, EntryNo: r.EntryNo, Date: r.EntryDate.Time, Type: r.EntryType,
			Description: r.Description, DocumentType: e.DocumentType, LucaDocType: accountingexport.LucaDocType(e.DocumentType, d.codes),
			Kind: kind, Status: r.Status, Lines: make([]PreviewLine, 0, len(lines)), Issues: []PreviewIssue{},
			Sources: entrySources(d.docs[e.ID]),
		}
		if r.Status == "exported" {
			pe.Export = d.exports[r.ID]
		}
		main := cariMain(kind)
		for li, l := range lines {
			pl := PreviewLine{LineNo: l.LineNo, Account: l.AccountCode, AccountName: d.names[l.AccountCode],
				Description: l.Description, Debit: repository.Dec(l.Debit), Credit: repository.Dec(l.Credit),
				SourceKind: l.SourceKind.String}
			if li < len(e.Lines) {
				el := e.Lines[li]
				pl.Quantity, pl.Currency, pl.ExchangeRate, pl.ForeignAmount = el.Quantity, el.Currency, el.ExchangeRate, el.ForeignAmount
				pl.DocumentNo, pl.DocumentDate, pl.TaxID = el.DocNo, el.DocDate, el.TaxID
			}
			switch m := mainOf(l.AccountCode); {
			case main != "" && underMain(l.AccountCode, main):
				pl.Role = "cari"
			case m == "191" || m == "391":
				pl.Role = "vat"
			}
			pe.Debit, pe.Credit = pe.Debit.Add(pl.Debit), pe.Credit.Add(pl.Credit)
			pe.Lines = append(pe.Lines, pl)
		}
		// The draft check's issues (unbalanced, plan, locked period,
		// missing document, possible duplicate): not for an exported voucher.
		locked := false
		if r.Status != "exported" {
			for _, is := range d.issues[r.ID] {
				if is.Code == IssuePeriodLocked {
					locked = true
				}
				pe.Issues = append(pe.Issues, PreviewIssue{Code: is.Code, Blocking: is.Blocking, LineNo: is.LineNo,
					Account: is.Account, Difference: is.Difference})
			}
		}
		pe.Editable = r.Status == "draft" && !locked
		// Invoice vouchers: counterparty, cari and KDV.
		invID := invoiceOf(lines)
		inv, hasInv := d.vat[invID]
		if main != "" {
			taxID := ""
			for _, pl := range pe.Lines {
				if pl.TaxID != "" {
					taxID = pl.TaxID
					break
				}
			}
			if taxID != "" {
				pe.Counterparty = &PreviewParty{TaxID: taxID, Name: inv.Name, MainCode: main}
				key := cariKey{taxID, main}
				agg, ok := cari[key]
				if !ok {
					agg = &cariAgg{PreviewCari: PreviewCari{TaxID: taxID, Name: inv.Name, MainCode: main, Account: d.cari[key]}, used: map[string]bool{}}
					cari[key] = agg
					cariOrder = append(cariOrder, key)
				}
				if agg.Name == "" {
					agg.Name = inv.Name
				}
				agg.Entries++
				for _, pl := range pe.Lines {
					if pl.Role == "cari" {
						agg.used[pl.Account] = true
					}
				}
				if r.Status != "exported" {
					pe.Issues = append(pe.Issues, cariIssues(pe.Lines, main, d.cari[key])...)
				}
			}
		}
		if hasInv && r.Status != "exported" {
			pe.Issues = append(pe.Issues, vatIssues(pe.Lines, inv)...)
		}
		if hasInv {
			assignVATRates(pe.Lines, inv)
		}
		// Documents already in another live Luca export.
		if r.Status != "exported" {
			seen := map[string]bool{}
			for _, doc := range d.docs[e.ID] {
				if seen[doc.Key] {
					continue
				}
				seen[doc.Key] = true
				for _, p := range d.prior[doc.Key] {
					if p.Draft == r.Uuid {
						continue
					}
					at := p.At
					pe.Issues = append(pe.Issues, PreviewIssue{Code: IssueAlreadyExported, Previous: p.Entry, PreviousAt: &at})
					break
				}
			}
		}
		all = append(all, pe)
	}
	// Cari list and the period-wide conflicts (one VKN, several codes).
	for _, key := range cariOrder {
		agg := cari[key]
		agg.Used = make([]string, 0, len(agg.used))
		for c := range agg.used {
			agg.Used = append(agg.Used, c)
		}
		sort.Strings(agg.Used)
		agg.Status = cariStatus(agg.Account, agg.Used, key.main)
		out.Cari = append(out.Cari, agg.PreviewCari)
	}
	sort.SliceStable(out.Cari, func(i, j int) bool {
		ri, rj := cariRank(out.Cari[i].Status), cariRank(out.Cari[j].Status)
		if ri != rj {
			return ri < rj
		}
		return out.Cari[i].Name < out.Cari[j].Name
	})
	conflicted := map[cariKey]bool{}
	for _, c := range out.Cari {
		if c.Status == "conflict" && c.Account == "" {
			conflicted[cariKey{c.TaxID, c.MainCode}] = true
		}
	}
	for i := range all {
		pe := &all[i]
		if pe.Counterparty == nil || pe.Status == "exported" {
			continue
		}
		if conflicted[cariKey{pe.Counterparty.TaxID, pe.Counterparty.MainCode}] {
			pe.Issues = append(pe.Issues, PreviewIssue{Code: IssueCariConflict, Detail: "several_codes"})
		}
	}
	// Summary of the whole period (kind counts) and of the kind filter.
	filtered := all[:0:0]
	for _, pe := range all {
		out.Summary.Kinds[pe.Kind]++
		if len(pe.Issues) > 0 {
			out.Summary.KindProblems[pe.Kind]++
		}
		if f.Kind != "" && pe.Kind != f.Kind {
			continue
		}
		out.Summary.Entries++
		out.Summary.Lines += len(pe.Lines)
		out.Summary.Debit, out.Summary.Credit = out.Summary.Debit.Add(pe.Debit), out.Summary.Credit.Add(pe.Credit)
		out.Summary.Issues += len(pe.Issues)
		if len(pe.Issues) > 0 {
			out.Summary.Problems++
		}
		switch pe.Status {
		case "draft":
			out.Summary.Drafts++
		case "approved":
			out.Summary.Approved++
		case "exported":
			out.Summary.Exported++
		}
		if f.Problems && len(pe.Issues) == 0 {
			continue
		}
		filtered = append(filtered, pe)
	}
	out.Total = len(filtered)
	start := min(int(f.Offset), len(filtered))
	end := min(start+int(f.Limit), len(filtered))
	out.Items = append(out.Items, filtered[start:end]...)
	return out
}

// cariIssues: the invoice voucher's cari line against the cari hafızası.
func cariIssues(lines []PreviewLine, main, memory string) []PreviewIssue {
	for _, l := range lines {
		if l.Role != "cari" {
			continue
		}
		switch {
		case memory == "":
			detail := "not_in_memory"
			if l.Account == main {
				detail = "needs_code"
			}
			return []PreviewIssue{{Code: IssueCariMissing, LineNo: l.LineNo, Account: l.Account, Detail: detail}}
		case l.Account != memory:
			return []PreviewIssue{{Code: IssueCariConflict, LineNo: l.LineNo, Account: l.Account, Expect: memory}}
		}
		return nil
	}
	return nil
}

// cariStatus of one counterparty of the period.
func cariStatus(memory string, used []string, main string) string {
	switch {
	case memory != "" && (len(used) == 0 || (len(used) == 1 && used[0] == memory)):
		return "known"
	case memory != "":
		return "conflict"
	}
	var subs []string
	for _, u := range used {
		if u != main {
			subs = append(subs, u)
		}
	}
	if len(subs) > 1 {
		return "conflict"
	}
	return "will_open"
}

func cariRank(status string) int {
	switch status {
	case "conflict":
		return 0
	case "will_open":
		return 1
	}
	return 2
}

// vatIssues: the KDV lines against the invoice's KDV, and the invoice's
// KDV of each rate against its base.
func vatIssues(lines []PreviewLine, inv invoiceVAT) []PreviewIssue {
	var out []PreviewIssue
	actual := decimal.Zero
	vatLines := 0
	for _, l := range lines {
		if l.Role == "vat" {
			actual = actual.Add(l.Debit).Add(l.Credit)
			vatLines++
		}
	}
	if (vatLines > 0 || inv.Tax.IsPositive()) && actual.Sub(inv.Tax).Abs().GreaterThan(vatTolerance) {
		exp, act := inv.Tax.Round(2), actual.Round(2)
		out = append(out, PreviewIssue{Code: IssueVATMismatch, Expected: &exp, Actual: &act})
	}
	hundred := decimal.NewFromInt(100)
	for _, r := range inv.Rates {
		if !r.Rate.IsPositive() || !r.Base.IsPositive() {
			continue
		}
		calc := r.Base.Mul(r.Rate).Div(hundred).Round(2)
		if calc.Sub(r.VAT).Abs().GreaterThan(rateTolerance) {
			rate, act := r.Rate, r.VAT.Round(2)
			out = append(out, PreviewIssue{Code: IssueVATMismatch, Rate: &rate, Expected: &calc, Actual: &act})
		}
	}
	return out
}

// assignVATRates names each KDV line's rate: the rate whose KDV is the
// line's amount, or the only rate of a one-rate invoice.
func assignVATRates(lines []PreviewLine, inv invoiceVAT) {
	var rates []vatRate
	for _, r := range inv.Rates {
		if r.Rate.IsPositive() {
			rates = append(rates, r)
		}
	}
	if len(rates) == 0 {
		return
	}
	used := make([]bool, len(rates))
	for i := range lines {
		l := &lines[i]
		if l.Role != "vat" {
			continue
		}
		amount := l.Debit.Add(l.Credit)
		for j, r := range rates {
			if !used[j] && r.VAT.Sub(amount).Abs().LessThanOrEqual(vatTolerance) {
				rate := r.Rate
				l.VATRate, used[j] = &rate, true
				break
			}
		}
		if l.VATRate == nil && len(rates) == 1 {
			rate := rates[0].Rate
			l.VATRate = &rate
		}
	}
}

// Preview loads the period's vouchers and builds the preview.
func (s *Service) Preview(ctx context.Context, scope engagementctx.Scope, f PreviewFilter) (Preview, error) {
	if f.Limit <= 0 || f.Limit > PreviewMaxPage {
		f.Limit = PreviewMaxPage
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	d, err := s.loadPreview(ctx, scope, f.Period)
	if err != nil {
		return Preview{}, err
	}
	return assemblePreview(d, f), nil
}

// loadPreview reads what the preview of a period needs.
func (s *Service) loadPreview(ctx context.Context, scope engagementctx.Scope, period string) (previewData, error) {
	org, eng := scope.OrganizationID, scope.ID
	d := previewData{lines: map[int64][]db.JournalDraftLine{}, prior: map[string][]priorExport{},
		cari: map[cariKey]string{}, vat: map[int64]invoiceVAT{}}
	var err error
	if d.drafts, err = s.q.ListJournalPreviewDrafts(ctx, db.ListJournalPreviewDraftsParams{
		OrganizationID: org, EngagementID: eng, Period: period, Lim: previewMaxDrafts,
	}); err != nil {
		return previewData{}, fmt.Errorf("preview drafts: %w", err)
	}
	if d.hasPlan, err = s.q.JournalPreviewHasPlan(ctx, db.JournalPreviewHasPlanParams{OrganizationID: org, EngagementID: eng}); err != nil {
		return previewData{}, err
	}
	o, err := s.q.GetOrganizationByID(ctx, org)
	if err != nil {
		return previewData{}, err
	}
	d.codes = accountingexport.LucaDocTypes(o.Settings)
	if len(d.drafts) == 0 {
		return d, nil
	}
	ids := make([]int64, 0, len(d.drafts))
	var open, exported []int64
	for _, r := range d.drafts {
		ids = append(ids, r.ID)
		if r.Status == "exported" {
			exported = append(exported, r.ID)
		} else {
			open = append(open, r.ID)
		}
	}
	rows, err := s.q.ListJournalPreviewLines(ctx, db.ListJournalPreviewLinesParams{OrganizationID: org, EngagementID: eng, DraftIds: ids})
	if err != nil {
		return previewData{}, fmt.Errorf("preview lines: %w", err)
	}
	codeSet := map[string]bool{}
	var codes []string
	for _, l := range rows {
		d.lines[l.JournalDraftID] = append(d.lines[l.JournalDraftID], l)
		if !codeSet[l.AccountCode] {
			codeSet[l.AccountCode] = true
			codes = append(codes, l.AccountCode)
		}
	}
	// The same entries the export writes, documents resolved (TC/Vergi No,
	// evrak no / tarih, document keys).
	batch := accountingexport.Batch{Period: period}
	for _, r := range d.drafts {
		batch.Entries = append(batch.Entries, entryOf(r, d.lines[r.ID]))
	}
	if d.docs, err = s.resolveDocuments(ctx, scope, &batch); err != nil {
		return previewData{}, fmt.Errorf("preview documents: %w", err)
	}
	d.entries = batch.Entries
	if d.issues, err = s.draftIssues(ctx, scope, open); err != nil {
		return previewData{}, err
	}
	if d.exports, err = s.draftExports(ctx, scope, exported); err != nil {
		return previewData{}, err
	}
	if d.names, err = s.accountNames(ctx, scope, codes); err != nil {
		return previewData{}, err
	}
	// Documents of the open vouchers already in a live Luca export.
	openSet := map[string]bool{}
	for _, r := range d.drafts {
		if r.Status != "exported" {
			openSet[r.Uuid.String()] = true
		}
	}
	var keys []string
	taxSet := map[string]bool{}
	var taxIDs []string
	var invIDs []int64
	for _, e := range d.entries {
		for _, doc := range d.docs[e.ID] {
			if openSet[e.ID] && doc.Key != "" {
				keys = append(keys, doc.Key)
			}
			if doc.Kind == "invoice" && doc.TaxID != "" && !taxSet[doc.TaxID] {
				taxSet[doc.TaxID] = true
				taxIDs = append(taxIDs, doc.TaxID)
			}
		}
	}
	for _, r := range d.drafts {
		if id := invoiceOf(d.lines[r.ID]); id > 0 {
			invIDs = append(invIDs, id)
		}
	}
	if len(keys) > 0 {
		prior, err := s.q.ListLiveDocumentExports(ctx, db.ListLiveDocumentExportsParams{
			OrganizationID: org, EngagementID: eng, Driver: lucaDriver, DocumentKeys: keys,
		})
		if err != nil {
			return previewData{}, err
		}
		for _, p := range prior {
			d.prior[p.DocumentKey] = append(d.prior[p.DocumentKey], priorExport{
				Draft: p.JournalDraftUuid, Entry: fmt.Sprintf("%s/%d", p.Period, p.EntryNo), At: p.CreatedAt.Time,
			})
		}
	}
	if len(taxIDs) > 0 {
		mem, err := s.q.ListPreviewCounterpartyAccounts(ctx, db.ListPreviewCounterpartyAccountsParams{
			OrganizationID: org, EngagementID: eng, TaxIds: taxIDs,
		})
		if err != nil {
			return previewData{}, err
		}
		for _, m := range mem {
			d.cari[cariKey{m.TaxID, m.MainCode}] = m.AccountCode
		}
	}
	if len(invIDs) > 0 {
		vat, err := s.q.ListPreviewInvoiceVAT(ctx, db.ListPreviewInvoiceVATParams{TaxpayerID: scope.TaxpayerID, InvoiceIds: invIDs})
		if err != nil {
			return previewData{}, err
		}
		for _, v := range vat {
			iv := d.vat[v.InvoiceID]
			iv.Direction, iv.Name, iv.Tax = v.Direction, v.CounterpartyName, repository.Dec(v.TaxAmount)
			if v.TaxRate.Valid {
				iv.Rates = append(iv.Rates, vatRate{Rate: repository.Dec(v.TaxRate), Base: repository.Dec(v.Base), VAT: repository.Dec(v.Vat)})
			}
			d.vat[v.InvoiceID] = iv
		}
	}
	return d, nil
}

// LineRef is one draft line.
type LineRef struct {
	Draft  uuid.UUID `json:"draft"`
	LineNo int32     `json:"line_no"`
}

// MaxLineAccountChanges bounds one bulk account change.
const MaxLineAccountChanges = 2000

// LineAccountsResult says how many lines changed and which were skipped
// (not a draft any more, or gone).
type LineAccountsResult struct {
	Updated int       `json:"updated"`
	Skipped []LineRef `json:"skipped"`
}

// SetLineAccounts changes the account code of many draft lines at once (the
// Luca önizleme's "same kind of lines" fix), in one transaction. Like
// SetLineAccount it changes only drafts; lines of approved or exported
// vouchers are skipped and listed.
func (s *Service) SetLineAccounts(ctx context.Context, scope engagementctx.Scope, refs []LineRef, account string) (LineAccountsResult, error) {
	account = strings.TrimSpace(account)
	if !accountCodeRe.MatchString(account) {
		return LineAccountsResult{}, fmt.Errorf("%w: account must be a dotted account code (e.g. 770.01)", ErrInvalid)
	}
	if len(refs) == 0 || len(refs) > MaxLineAccountChanges {
		return LineAccountsResult{}, fmt.Errorf("%w: 1 to %d lines", ErrInvalid, MaxLineAccountChanges)
	}
	uuids := make([]uuid.UUID, 0, len(refs))
	seen := map[uuid.UUID]bool{}
	for _, r := range refs {
		if r.LineNo < 1 {
			return LineAccountsResult{}, fmt.Errorf("%w: line_no must be positive", ErrInvalid)
		}
		if !seen[r.Draft] {
			seen[r.Draft] = true
			uuids = append(uuids, r.Draft)
		}
	}
	tx, err := database.Begin(ctx, s.db)
	if err != nil {
		return LineAccountsResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := db.New(tx)
	rows, err := q.ListJournalDraftsByUUID(ctx, db.ListJournalDraftsByUUIDParams{
		OrganizationID: scope.OrganizationID, EngagementID: scope.ID, Uuids: uuids,
	})
	if err != nil {
		return LineAccountsResult{}, err
	}
	ids := make(map[uuid.UUID]int64, len(rows))
	for _, r := range rows {
		if r.Status == "draft" {
			ids[r.Uuid] = r.ID
		}
	}
	res := LineAccountsResult{Skipped: []LineRef{}}
	for _, r := range refs {
		id, ok := ids[r.Draft]
		if !ok {
			res.Skipped = append(res.Skipped, r)
			continue
		}
		n, err := q.SetJournalDraftLineAccount(ctx, db.SetJournalDraftLineAccountParams{
			AccountCode: account, OrganizationID: scope.OrganizationID, EngagementID: scope.ID, DraftID: id, LineNo: r.LineNo,
		})
		if err != nil {
			return LineAccountsResult{}, err
		}
		if n == 0 {
			res.Skipped = append(res.Skipped, r)
			continue
		}
		res.Updated++
	}
	if err := tx.Commit(ctx); err != nil {
		return LineAccountsResult{}, err
	}
	return res, nil
}
