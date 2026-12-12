package lucalists

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport/luca"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/engine"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
	bankposting "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/posting"
	invoiceposting "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/posting"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	receiptposting "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/posting"
	warnengine "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warningsrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/rules"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/ledger"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/periodq"
)

// Input is one "Luca'ya aktar (Excel)" request.
type Input struct {
	Period string `json:"period"`
	// ConfirmDocuments are document keys of documents that already went to
	// Luca and go again in this export ("yeniden dahil et").
	ConfirmDocuments []string `json:"confirm_documents,omitempty"`
	// IncludeExported re-includes every already exported document of the
	// period in this export.
	IncludeExported bool `json:"include_exported,omitempty"`
	// AllowMissingDocType writes the file although some vouchers have no
	// Luca belge türü code (the accountant saw the warning).
	AllowMissingDocType bool `json:"allow_missing_doc_type,omitempty"`
	// DryRun runs the export up to the file: Result.Report says what would
	// go and what would not, nothing is written or recorded (the transfer
	// pre-check counts with it, so its numbers are the file's).
	DryRun bool `json:"-"`
	// Chart is Luca's own chart of accounts, read by the helper in this
	// transfer (nil: not read, the accounts go as they are). Lines move to
	// the account the chart names; a document on an account Luca does not
	// have is left out (ACCOUNT_NOT_OPEN_IN_LUCA) unless this is a DryRun,
	// which counts the accounts in Result.Needs as opened.
	Chart *ae.Chart `json:"-"`
	// Groups sends an invoice list as grouped fişler (aylık toplu fiş,
	// #1167) whatever the taxpayer's setting: the preview of the groups
	// asks for them before the setting is chosen.
	Groups bool `json:"-"`
}

// Result is the file and what went into it.
type Result struct {
	File
	Report Report
	// Export names this export in expense_export_documents.
	Export uuid.UUID
	// Needs: the accounts the documents post on that Luca's chart does not
	// have (Input.Chart), parents first.
	Needs []ae.ChartNeed
	// Groups: the grouped fişler of an invoice list (aylık toplu fiş,
	// #1167), in file order; nil when the list goes one fiş per invoice.
	Groups []GroupView
}

// Service builds the list files.
type Service struct {
	pool database.Pool
	q    *db.Queries
	gate PlanGate
	// planKnown tells whether the taxpayer has an account plan loaded.
	planKnown ae.PlanKnown
}

// WithPlanKnown lets the report say when the accounts could not be checked
// because no account plan is loaded (Report.PlanUnknown).
func (s *Service) WithPlanKnown(k ae.PlanKnown) *Service {
	s.planKnown = k
	return s
}

// PlanGate is the journal export's pre-export account check (#319,
// journals.PlanGate): issues for accounts the engagement's active plan does
// not have or that are group accounts; blockers when the office setting of
// ACCOUNT_NOT_IN_TARGET_PLAN blocks. No plan loaded: no issues.
type PlanGate func(ctx context.Context, scope engagementctx.Scope, driver string, entries []ae.Entry, block bool) ([]ae.Issue, error)

// WithPlanGate applies the journal export's plan check to the list files
// (#780): a document with a refused account stays out of the file and is
// reported (ACCOUNT_NOT_IN_TARGET_PLAN) instead of reaching Luca.
func (s *Service) WithPlanGate(g PlanGate) *Service {
	s.gate = g
	return s
}

// New builds the service.
func New(pool database.Pool) *Service {
	return &Service{pool: pool, q: database.QueriesFor(pool)}
}

// Export writes the period's documents of list as a Luca fiş file and
// records them for the double export guard. İşletme defteri / serbest
// meslek has no account codes: ErrInvalid. No document that can go:
// ErrNothingToExport.
func (s *Service) Export(ctx context.Context, sc engagementctx.Scope, userID int64, list List, in Input) (Result, error) {
	if !list.Valid() {
		return Result{}, fmt.Errorf("%w: unknown list", ErrInvalid)
	}
	period := strings.TrimSpace(in.Period)
	if !periodq.Valid(period) {
		return Result{}, fmt.Errorf("%w: period must be YYYY-MM", ErrInvalid)
	}
	t, err := ledger.Of(ctx, s.q, sc.OrganizationID, sc.ID)
	if err != nil {
		return Result{}, err
	}
	if ledger.SingleEntry(t) {
		return Result{}, fmt.Errorf("%w: this ledger has no account codes", ErrInvalid)
	}
	docs, skipped, err := s.docs(ctx, sc, list, period)
	if err != nil {
		return Result{}, err
	}
	// One fiş per document: two rows with the same key (the same ETTN
	// loaded twice) go once.
	keys := make([]string, 0, len(docs))
	seen := map[string]bool{}
	uniq := docs[:0:0]
	for _, d := range docs {
		if seen[d.Key] {
			continue
		}
		seen[d.Key] = true
		uniq = append(uniq, d)
		keys = append(keys, d.Key)
	}
	docs = uniq
	prior, priorAt, err := s.prior(ctx, sc, keys)
	if err != nil {
		return Result{}, err
	}
	docs, confirmed, left := Guard(docs, prior, in.ConfirmDocuments, in.IncludeExported)
	grouped := false
	if list == IncomingInvoices || list == OutgoingInvoices {
		if grouped = in.Groups; !grouped {
			m, err := s.q.GetLucaInvoiceLineMode(ctx, db.GetLucaInvoiceLineModeParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID})
			if err != nil {
				return Result{}, err
			}
			grouped = ae.InvoiceLineMode(m).Grouped()
		}
	}
	entries, kept, check, bad := Entries(docs)
	planUnknown := false
	var needs []ae.ChartNeed
	if in.Chart != nil && len(entries) > 0 {
		// Luca's own chart first: lines move to the accounts it names and
		// the plan gate is not asked about what the chart decided.
		cr := in.Chart.Apply(entries, in.DryRun)
		needs, check = cr.Needs, moveChecks(check, cr.Moved)
		ctx = ae.WithJudgedAccounts(ctx, cr.Judged)
		var dropped []Row
		entries, kept, dropped, _ = applyPlan(entries, kept, cr.Issues)
		bad = append(bad, dropped...)
	}
	if s.gate != nil && len(entries) > 0 {
		issues, err := s.gate(ctx, sc, luca.Name, entries, true)
		if err != nil {
			return Result{}, err
		}
		var dropped, warned []Row
		entries, kept, dropped, warned = applyPlan(entries, kept, issues)
		bad, check = append(bad, dropped...), append(check, warned...)
		if s.planKnown != nil {
			known, err := s.planKnown(ctx, sc, luca.Name)
			if err != nil {
				return Result{}, err
			}
			planUnknown = !known
		}
	}
	if grouped && len(entries) > 0 {
		// Aylık toplu fiş (#1167): each invoice was checked on its own
		// (balance, Luca's chart, the plan), so one invoice with a refused
		// account stays out alone, not its whole group. The groups come
		// after the guard too: a second transfer groups only the invoices
		// that did not go yet.
		var unbalanced []Row
		entries, kept, _, unbalanced = Entries(GroupDocs(period, WithEntryAccounts(kept, entries)))
		bad = append(bad, unbalanced...)
	}
	// e-Defter (#780): the office's Luca belge türü codes; a voucher with a
	// missing document field is written and listed for checking.
	org, err := s.q.GetOrganizationByID(ctx, sc.OrganizationID)
	if err != nil {
		return Result{}, err
	}
	codes := ae.LucaDocTypes(org.Settings)
	if err := ae.CheckLucaDocTypes(entries, codes, in.AllowMissingDocType || in.DryRun); err != nil {
		return Result{}, err
	}
	check = append(check, edefterRows(entries, kept, codes)...)
	rep := Report{Check: nonNil(check), Skipped: nonNil(append(skipped, bad...)), AlreadyExported: []Row{}, PlanUnknown: planUnknown}
	for _, d := range left {
		r := rowOf(d, ae.IssueDocumentAlreadyExported, "")
		if t := priorAt[d.Key]; !t.IsZero() {
			r.ExportedAt = t.UTC().Format(time.RFC3339)
		}
		rep.AlreadyExported = append(rep.AlreadyExported, r)
	}
	if len(entries) == 0 {
		// Every document already went to Luca (a second download of the
		// period): say so with the date, not "no documents" (#780).
		var at time.Time
		for _, d := range left {
			if t := priorAt[d.Key]; t.After(at) {
				at = t
			}
		}
		return Result{Report: rep, Needs: needs}, ae.NothingToExport(ErrNothingToExport, len(left), at)
	}
	rep.Exported, rep.Entries = 0, len(entries)
	var views []GroupView
	for _, k := range kept {
		rep.Exported += len(k.Docs())
		if grouped && len(k.Members) > 0 {
			views = append(views, viewOf(list, k))
		}
	}
	if in.DryRun {
		return Result{Report: rep, Needs: needs, Groups: views}, nil
	}
	f, err := WriteFile(list, period, entries, codes)
	if err != nil {
		return Result{}, err
	}
	res := Result{File: f, Report: rep, Export: uuid.New(), Groups: views}
	tx, err := database.Begin(ctx, s.pool)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.q.WithTx(tx)
	for _, k := range kept {
		file := f.EntryFiles[k.Key]
		if file == "" {
			file = f.Name
		}
		// A grouped fiş records each of its invoices (#1167).
		for _, d := range k.Docs() {
			codes := []string{}
			if confirmed[d.Key] {
				codes = []string{ae.IssueDocumentAlreadyExported}
			}
			date := pgtype.Date{}
			if !d.DocDate.IsZero() {
				date = pgtype.Date{Time: d.DocDate, Valid: true}
			}
			if err := q.InsertLucaListExportDocument(ctx, db.InsertLucaListExportDocumentParams{
				OrganizationID: sc.OrganizationID, EngagementID: sc.ID, ExportUuid: res.Export, Driver: luca.Name, Period: period,
				FileName: file, DocumentKey: d.Key, SourceKind: list.SourceKind(), SourceUuid: d.UUID,
				DocumentNo: pgtype.Text{String: d.No, Valid: d.No != ""}, DocumentDate: date,
				ConfirmedCodes: codes, ExportedBy: pgtype.Int8{Int64: userID, Valid: userID > 0},
			}); err != nil {
				return Result{}, err
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, err
	}
	return res, nil
}

// prior returns the keys already exported to Luca in a live export: the
// journal export (export_batch_documents) or a list / expense file
// (expense_export_documents).
func (s *Service) prior(ctx context.Context, sc engagementctx.Scope, keys []string) (map[string]bool, map[string]time.Time, error) {
	out, at := map[string]bool{}, map[string]time.Time{}
	if len(keys) == 0 {
		return out, at, nil
	}
	rows, err := s.q.ListLiveDocumentExports(ctx, db.ListLiveDocumentExportsParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, Driver: luca.Name, DocumentKeys: keys,
	})
	if err != nil {
		return nil, nil, err
	}
	for _, r := range rows { // oldest first: the latest wins
		out[r.DocumentKey] = true
		at[r.DocumentKey] = r.CreatedAt.Time
	}
	return out, at, nil
}

// docs loads the period's documents of list; the ones that cannot become a
// fiş come back as skipped rows.
func (s *Service) docs(ctx context.Context, sc engagementctx.Scope, list List, period string) ([]Doc, []Row, error) {
	switch list {
	case IncomingInvoices:
		return s.invoiceDocs(ctx, sc, "incoming", period)
	case OutgoingInvoices:
		return s.invoiceDocs(ctx, sc, "outgoing", period)
	case BankTransactions:
		return s.bankDocs(ctx, sc, period)
	default:
		return s.zDocs(ctx, sc, period)
	}
}

func (s *Service) invoiceDocs(ctx context.Context, sc engagementctx.Scope, direction, period string) ([]Doc, []Row, error) {
	ids, err := s.q.ListLucaListInvoices(ctx, db.ListLucaListInvoicesParams{
		TaxpayerID: sc.TaxpayerID, EngagementID: sc.ID, Direction: direction, Period: period,
	})
	if err != nil {
		return nil, nil, err
	}
	var docs []Doc
	var skipped []Row
	for _, id := range ids {
		inv, err := s.q.GetEngagementInvoice(ctx, db.GetEngagementInvoiceParams{TaxpayerID: sc.TaxpayerID, Uuid: id, EngagementID: sc.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		in, err := invoiceposting.InputFor(ctx, s.q, sc, inv)
		if err != nil {
			return nil, nil, err
		}
		rows, err := s.q.ListLucaListItemSuggestions(ctx, db.ListLucaListItemSuggestionsParams{
			TaxpayerID: sc.TaxpayerID, InvoiceID: inv.ID, OrganizationID: sc.OrganizationID, EngagementID: sc.ID,
		})
		if err != nil {
			return nil, nil, err
		}
		sug := map[int]ItemSuggestion{}
		for _, r := range rows {
			v := sug[int(r.LineNo)]
			if r.TargetField == "vat_account_code" {
				v.VATAccount = r.AccountCode
			} else {
				v.Account = r.AccountCode
			}
			sug[int(r.LineNo)] = v
		}
		var ettn *uuid.UUID
		if inv.Ettn.Valid {
			e := uuid.UUID(inv.Ettn.Bytes)
			ettn = &e
		}
		taxID := inv.CustomerTaxNumber.String
		if taxID == "" {
			taxID = inv.CustomerIdentityNumber.String
		}
		d, reason := InvoiceDoc(InvoiceKey(inv.Uuid, ettn), inv.Uuid, taxID, in, sug)
		if reason != "" {
			skipped = append(skipped, rowOf(d, reason, ""))
			continue
		}
		docs = append(docs, d)
	}
	return docs, skipped, nil
}

func (s *Service) bankDocs(ctx context.Context, sc engagementctx.Scope, period string) ([]Doc, []Row, error) {
	rows, err := s.q.ListLucaListBankMovements(ctx, db.ListLucaListBankMovementsParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID, Period: period,
	})
	if err != nil {
		return nil, nil, err
	}
	// A bank account without a saved code takes the mizan's 102 leaf
	// that names it (#780), as in the bank drafts.
	codes, err := bankposting.LedgerCodes(ctx, s.q, bankposting.Subject{OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID})
	if err != nil {
		return nil, nil, err
	}
	var docs []Doc
	var skipped []Row
	for _, r := range rows {
		if c, ok := codes[r.CashBoxID]; ok && r.BankAccountCode == "" {
			r.BankAccountCode = c
		}
		m := Movement{UUID: r.Uuid, ID: r.ID, In: banking.Direction(r.DebitCredit) == banking.DirIn,
			Amount: repository.Dec(r.Amount), Currency: r.Currency, Description: r.Description,
			Counterparty: r.CounterpartyName, TaxID: r.CounterpartyTaxID, DocNo: r.DocumentNo, Detail: r.KindDetail,
			Account: r.AccountCode, BankAccount: r.BankAccountCode,
			Commission: repository.Dec(r.CommissionAmount), CommissionAccount: r.CommissionAccountCode}
		if r.TransactionDate.Valid {
			m.Date = r.TransactionDate.Time
		}
		d, reason := BankDoc(m)
		if reason != "" {
			skipped = append(skipped, rowOf(d, reason, ""))
			continue
		}
		docs = append(docs, d)
	}
	return docs, skipped, nil
}

func (s *Service) zDocs(ctx context.Context, sc engagementctx.Scope, period string) ([]Doc, []Row, error) {
	rows, err := s.q.ListLucaListRetailSales(ctx, db.ListLucaListRetailSalesParams{TaxpayerID: sc.TaxpayerID, Period: period})
	if err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, nil
	}
	ids := make([]int64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	vat, err := s.q.ListRetailSaleVatLines(ctx, db.ListRetailSaleVatLinesParams{TaxpayerID: sc.TaxpayerID, Ids: ids})
	if err != nil {
		return nil, nil, err
	}
	lines := map[int64][]receiptposting.ZVatLine{}
	for _, v := range vat {
		lines[v.RetailSaleID] = append(lines[v.RetailSaleID], receiptposting.ZVatLine{
			Rate: repository.Dec(v.TaxRate), Base: repository.Dec(v.TaxBase), Tax: repository.Dec(v.TaxAmount)})
	}
	plan, err := s.plan(ctx, sc, "100", "108", "600", "391")
	if err != nil {
		return nil, nil, err
	}
	// Mükellef fiş hesap ayarları (#1167), the Z report's journal draft's.
	raw, err := s.q.GetReceiptAccountSettings(ctx, db.GetReceiptAccountSettingsParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID})
	if err != nil {
		return nil, nil, err
	}
	accounts := receiptposting.ParseAccountSettings(raw)
	// Kuruş farkı eşiği (#1167), as the approval uses it.
	tol := rules.ResolveRoundingTolerance(ctx, warningsrepo.NewConfig(s.q),
		warnengine.Subject{OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID})
	var docs []Doc
	var skipped []Row
	pos := map[string]string{}
	for _, r := range rows {
		z := ZReport{UUID: r.Uuid, ZNumber: r.ZReportNumber, OKC: r.OkcSerialNumber, Currency: r.Currency,
			Total: repository.Dec(r.TotalAmount), Tax: repository.Dec(r.TaxAmount),
			Cash: decPtr(r.CashAmount), Card: decPtr(r.CardAmount), Lines: lines[r.ID], Accounts: accounts, Tolerance: &tol}
		if r.SaleDate.Valid {
			z.Date = r.SaleDate.Time
		}
		if z.CardAccount, err = s.learnedPOS(ctx, sc, r.OkcSerialNumber, plan, pos); err != nil {
			return nil, nil, err
		}
		d, reason := ZDoc(z, plan)
		if reason != "" {
			skipped = append(skipped, rowOf(d, reason, ""))
			continue
		}
		docs = append(docs, d)
	}
	return docs, skipped, nil
}

// learnedPOS is the 108 leaf the office used last for the ÖKC, else for
// the taxpayer (fiş / Z mizan hafızası, #780 madde 14), the same as the
// Z report's journal draft; cache holds it per ÖKC.
func (s *Service) learnedPOS(ctx context.Context, sc engagementctx.Scope, okc string, plan []engine.PlanAccount, cache map[string]string) (string, error) {
	if code, ok := cache[okc]; ok {
		return code, nil
	}
	try := []string{""}
	if okc != "" {
		try = []string{okc, ""}
	}
	out := ""
	for _, o := range try {
		code, err := s.q.LastReceiptLineAccount(ctx, db.LastReceiptLineAccountParams{
			OrganizationID: sc.OrganizationID, EngagementID: sc.ID, SourcePrefix: "retail_sale:", MainCode: "108", OkcSerial: o,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return "", err
		}
		if receiptposting.LearnedLeaf(code, "108", plan) {
			out = code
			break
		}
	}
	cache[okc] = out
	return out, nil
}

// plan loads the taxpayer's active plan accounts under the given main codes.
func (s *Service) plan(ctx context.Context, sc engagementctx.Scope, mains ...string) ([]engine.PlanAccount, error) {
	target, err := s.q.ActiveAccountPlanTarget(ctx, db.ActiveAccountPlanTargetParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID})
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListPlanAccountsForMains(ctx, db.ListPlanAccountsForMainsParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, Target: target, Mains: mains,
	})
	if err != nil {
		return nil, err
	}
	out := make([]engine.PlanAccount, 0, len(rows))
	for _, r := range rows {
		out = append(out, engine.PlanAccount{Code: r.Code, Name: r.Name, IsLeaf: r.IsLeaf})
	}
	return out, nil
}

func decPtr(n pgtype.Numeric) *decimal.Decimal {
	if !n.Valid {
		return nil
	}
	d := repository.Dec(n)
	return &d
}

func nonNil(rows []Row) []Row {
	if rows == nil {
		return []Row{}
	}
	return rows
}
