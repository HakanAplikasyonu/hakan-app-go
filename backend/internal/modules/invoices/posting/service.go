package posting

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/engine"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
	receiptposting "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/posting"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/catalog"
	warnengine "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warningsrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/rules"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// Outcome of one invoice.
const (
	OutcomeCreated  = "created"
	OutcomeExisting = "existing"
	OutcomeRefused  = "refused"
)

// ErrNotFound: the invoice is not visible to the engagement.
var ErrNotFound = errors.New("posting: invoice not found")

// DraftRef points at the invoice's journal draft.
type DraftRef struct {
	UUID    uuid.UUID `json:"uuid"`
	EntryNo int32     `json:"entry_no"`
	Period  string    `json:"period"`
	Status  string    `json:"status"`
}

// Result is what happened to one invoice.
type Result struct {
	InvoiceUUID   uuid.UUID `json:"invoice_uuid"`
	InvoiceNumber string    `json:"invoice_number"`
	Outcome       string    `json:"outcome"`
	Draft         *DraftRef `json:"draft,omitempty"`
	// Reason, LineNo, Detail: why it was refused (Refusal).
	Reason string `json:"reason,omitempty"`
	LineNo int    `json:"line_no,omitempty"`
	Detail string `json:"detail,omitempty"`
	// Group: the invoice's kind and currency group (#1167), with its
	// automatic description ("Giden istisna e-faturalar (EUR)").
	Group *Group `json:"group,omitempty"`
	// Rebuild: what happened to the existing draft when the request asked
	// for a rebuild (#1167); nil otherwise.
	Rebuild *RebuildItem `json:"rebuild,omitempty"`
	// PassengerCar: the binek otomobil KKEG decision (#1167); nil when the
	// invoice is not a passenger car's cost.
	PassengerCar *CarView `json:"passenger_car,omitempty"`
}

// Service books invoices as journal drafts.
type Service struct {
	q        *db.Queries
	journals *journals.Service
}

// NewService builds the service.
func NewService(q *db.Queries, j *journals.Service) *Service {
	return &Service{q: q, journals: j}
}

// Link returns the invoice's draft, nil when it has none.
func (s *Service) Link(ctx context.Context, sc engagementctx.Scope, invoiceID int64) (*DraftRef, error) {
	l, err := s.q.GetInvoiceJournalLink(ctx, db.GetInvoiceJournalLinkParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, InvoiceID: invoiceID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &DraftRef{UUID: l.Uuid, EntryNo: l.EntryNo, Period: l.Period, Status: l.Status}, nil
}

// Invoice loads an invoice visible to the engagement.
func (s *Service) Invoice(ctx context.Context, sc engagementctx.Scope, id uuid.UUID) (db.Invoice, error) {
	inv, err := s.q.GetEngagementInvoice(ctx, db.GetEngagementInvoiceParams{TaxpayerID: sc.TaxpayerID, Uuid: id, EngagementID: sc.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return db.Invoice{}, ErrNotFound
	}
	return inv, err
}

// Post books one invoice: the existing draft when it has one, else a new
// draft, else the reason it cannot be booked.
func (s *Service) Post(ctx context.Context, sc engagementctx.Scope, actorID int64, inv db.Invoice) (Result, error) {
	res := Result{InvoiceUUID: inv.Uuid, InvoiceNumber: inv.InvoiceNumber}
	if ref, err := s.Link(ctx, sc, inv.ID); err != nil || ref != nil {
		res.Outcome, res.Draft = OutcomeExisting, ref
		return res, err
	}
	in, err := s.input(ctx, sc, inv)
	if err != nil {
		return res, err
	}
	g := GroupOf(in.Invoice, in.Items)
	res.Group = &g
	if in.Car.Status != CarNone {
		v := ViewOf(in.Car, inv.VehiclePlate.String)
		res.PassengerCar = &v
	}
	entry, err := Build(in)
	var refusal *Refusal
	if errors.As(err, &refusal) {
		res.Outcome, res.Reason, res.LineNo, res.Detail = OutcomeRefused, refusal.Code, refusal.LineNo, refusal.Detail
		s.roundingWarning(ctx, sc, inv, refusal, in.tolerance())
		return res, nil
	}
	if err != nil {
		return res, err
	}
	s.roundingWarning(ctx, sc, inv, nil, in.tolerance())
	d, err := s.journals.CreateDraft(ctx, sc, actorID, draftInput(inv, entry))
	if errors.Is(err, journals.ErrInvoicePosted) {
		// A concurrent request booked it first.
		ref, lerr := s.Link(ctx, sc, inv.ID)
		res.Outcome, res.Draft = OutcomeExisting, ref
		return res, lerr
	}
	if err != nil {
		return res, err
	}
	res.Outcome = OutcomeCreated
	res.Draft = &DraftRef{UUID: d.UUID, EntryNo: d.EntryNo, Period: d.Period, Status: d.Status}
	return res, nil
}

// PostPeriod books every unbooked active invoice of the entry period: sales
// of the document month, purchases of their KDV deduction month (#640).
// A non-empty documentClass books only that class (the e-Müstahsil page
// books its makbuzlar, #1167).
func (s *Service) PostPeriod(ctx context.Context, sc engagementctx.Scope, actorID int64, period, documentClass string) ([]Result, error) {
	rows, err := s.q.ListUnpostedInvoices(ctx, db.ListUnpostedInvoicesParams{
		TaxpayerID: sc.TaxpayerID, EngagementID: sc.ID, OrganizationID: sc.OrganizationID, Period: period,
	})
	if err != nil {
		return nil, err
	}
	out := make([]Result, 0, len(rows))
	// Kara liste (#1167): an invoice of a black listed counterparty stays
	// out of the bulk booking; the office books it alone after a look.
	cfg, err := s.warningConfig().Resolve(ctx, subject(sc), []string{rules.CodeBlacklisted})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		inv, err := s.Invoice(ctx, sc, r.Uuid)
		if err != nil {
			return out, err
		}
		if documentClass != "" && inv.DocumentClass != documentClass {
			continue
		}
		if id := partyTaxID(inv); id != "" {
			if _, hit := rules.Blacklisted(cfg, id); hit {
				out = append(out, Result{InvoiceUUID: inv.Uuid, InvoiceNumber: inv.InvoiceNumber,
					Outcome: OutcomeRefused, Reason: ReasonBlacklisted, Detail: id})
				continue
			}
		}
		res, err := s.Post(ctx, sc, actorID, inv)
		if err != nil {
			return out, fmt.Errorf("posting: invoice %s: %w", inv.InvoiceNumber, err)
		}
		out = append(out, res)
	}
	return out, nil
}

// GroupCount is one kind and currency group of a period's invoices
// (#1167): purchases and sales never share one.
type GroupCount struct {
	Group
	Created  int `json:"created"`
	Existing int `json:"existing"`
	Refused  int `json:"refused"`
}

// Groups counts the results by their group, in first-seen order.
func Groups(rs []Result) []GroupCount {
	out := []GroupCount{}
	idx := map[string]int{}
	for _, r := range rs {
		if r.Group == nil {
			continue
		}
		i, ok := idx[r.Group.Key]
		if !ok {
			i = len(out)
			idx[r.Group.Key] = i
			out = append(out, GroupCount{Group: *r.Group})
		}
		switch r.Outcome {
		case OutcomeCreated:
			out[i].Created++
		case OutcomeExisting:
			out[i].Existing++
		default:
			out[i].Refused++
		}
	}
	return out
}

// TaxAccounts returns the taxpayer's invoice tax accounts (#1167).
func (s *Service) TaxAccounts(ctx context.Context, sc engagementctx.Scope) (TaxAccounts, error) {
	return s.taxAccounts(ctx, sc)
}

// SaveTaxAccounts stores the taxpayer's invoice tax accounts. Fişler made
// before keep their accounts; the next booking uses the new ones.
func (s *Service) SaveTaxAccounts(ctx context.Context, sc engagementctx.Scope, actorID int64, in TaxAccounts) (TaxAccounts, error) {
	n, err := in.Normalize()
	if err != nil {
		return TaxAccounts{}, err
	}
	raw, err := json.Marshal(n)
	if err != nil {
		return TaxAccounts{}, err
	}
	saved, err := s.journals.SaveInvoiceTaxAccounts(ctx, sc, actorID, raw)
	if err != nil {
		return TaxAccounts{}, err
	}
	return ParseTaxAccounts(saved), nil
}

// draftInput maps the entry to a journal draft linked to the invoice.
func draftInput(inv db.Invoice, e Entry) journals.DraftInput {
	in := journals.DraftInput{
		Type: accountingexport.EntryMahsup, Date: e.Date, Description: e.Description, DocumentType: e.DocumentType,
		Origin: map[string]any{"source": "invoice", "invoice_uuid": inv.Uuid.String(), "invoice_number": inv.InvoiceNumber,
			"group": e.Group.Key, "group_label": e.Group.Label},
		InvoiceID: inv.ID,
	}
	for _, l := range e.Lines {
		dd := e.DocumentDate
		in.Lines = append(in.Lines, journals.LineInput{
			Account: l.Account, Description: l.Description, Debit: l.Debit, Credit: l.Credit, Quantity: l.Quantity,
			Currency: l.Currency, ExchangeRate: l.ExchangeRate, ForeignAmount: l.ForeignAmount,
			DocumentNo: e.DocumentNo, DocumentDate: &dd, SourceKind: SourceKind, SourceID: e.SourceID,
		})
	}
	return in
}

// InputFor loads what Build needs for one invoice with q: the lines and
// their approved account codes, the cari and the plan (the Luca list export
// builds the entry without writing a draft).
func InputFor(ctx context.Context, q *db.Queries, sc engagementctx.Scope, inv db.Invoice) (Input, error) {
	return (&Service{q: q}).input(ctx, sc, inv)
}

// input loads what Build needs.
func (s *Service) input(ctx context.Context, sc engagementctx.Scope, inv db.Invoice) (Input, error) {
	in := Input{Invoice: header(inv)}
	rows, err := s.q.ListInvoiceItemsForPosting(ctx, db.ListInvoiceItemsForPostingParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID, InvoiceID: inv.ID,
	})
	if err != nil {
		return in, err
	}
	for _, r := range rows {
		in.Items = append(in.Items, item(r))
	}
	if in.Plan, err = s.plan(ctx, sc, PlanMains(in.Invoice)...); err != nil {
		return in, err
	}
	if in.Cari, err = s.cari(ctx, sc, inv, MainsOf(in.Invoice).Cari, in.Plan); err != nil {
		return in, err
	}
	if in.Mode, err = s.lineMode(ctx, sc); err != nil {
		return in, err
	}
	if in.Accounts, err = s.taxAccounts(ctx, sc); err != nil {
		return in, err
	}
	// Kuruş farkı eşiği (#1167): the office's ROUNDING_DIFFERENCE tolerance.
	tol := rules.ResolveRoundingTolerance(ctx, s.warningConfig(), subject(sc))
	in.Tolerance = &tol
	in.Car, err = s.car(ctx, sc, inv, in)
	return in, err
}

func subject(sc engagementctx.Scope) warnengine.Subject {
	return warnengine.Subject{OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID}
}

func (s *Service) warningConfig() *warningsrepo.Config { return warningsrepo.NewConfig(s.q) }

// partyTaxID is the invoice counterparty's VKN, else TCKN.
func partyTaxID(inv db.Invoice) string {
	if v := strings.TrimSpace(inv.CustomerTaxNumber.String); v != "" {
		return v
	}
	return strings.TrimSpace(inv.CustomerIdentityNumber.String)
}

// roundingWarning raises ROUNDING_DIFFERENCE on the invoice when its fiş
// was refused for a kuruş difference above the tolerance, and resolves it
// once the fiş is built (refusal nil or another reason). A failure only
// loses the warning: the posting result is what the screen shows.
func (s *Service) roundingWarning(ctx context.Context, sc engagementctx.Scope, inv db.Invoice, refusal *Refusal, tol decimal.Decimal) {
	var findings []warnengine.Finding
	if refusal != nil {
		if refusal.Code != ReasonRounding {
			return
		}
		diff, err := decimal.NewFromString(refusal.Detail)
		if err != nil {
			return
		}
		findings = []warnengine.Finding{rules.RoundingFinding(diff, tol)}
	}
	eng := warnengine.New(warningsrepo.NewWarnings(s.q), s.warningConfig())
	id := inv.ID
	_, _ = eng.Apply(ctx, subject(sc), rules.RoundingProducer,
		warnengine.Entity{Type: catalog.EntityInvoice, ID: &id, Period: inv.Period}, []string{rules.CodeRounding}, findings)
}

// car decides the invoice's binek otomobil KKEG split (#1167) and loads
// what it needs: the taxpayer's vehicles on the invoice date, the
// office's rate and VAT option (the receipts' setting) and each expense
// account's KKEG account (receiptposting.KKEGAccountFor: a KKEG leaf under
// the expense account, else the "kkeg" category's account, 689).
func (s *Service) car(ctx context.Context, sc engagementctx.Scope, inv db.Invoice, in Input) (Car, error) {
	none := Car{Status: CarNone, Found: []string{}, Candidates: []string{}}
	if in.Invoice.Direction != string(model.DirectionIncoming) || in.Invoice.Type == model.TypeIade {
		return none, nil
	}
	expense := false
	for _, it := range in.Items {
		expense = expense || ExpenseAccount(it.Account)
	}
	if !expense {
		return none, nil
	}
	rows, err := s.q.ListTaxpayerVehicles(ctx, sc.TaxpayerID)
	if err != nil {
		return none, err
	}
	var vehicles []Vehicle
	for _, v := range rows {
		if validOn(v, in.Invoice.IssueDate) {
			vehicles = append(vehicles, Vehicle{Plate: v.Plate, PassengerCar: v.PassengerCar})
		}
	}
	org, err := s.q.GetOrganizationByID(ctx, sc.OrganizationID)
	if err != nil {
		return none, fmt.Errorf("office settings: %w", err)
	}
	c := DecideCar(CarInput{Invoice: in.Invoice, Items: in.Items, Notes: inv.Notes.String, Vehicles: vehicles, Chosen: inv.VehiclePlate.String,
		CounterpartTaxID: firstOf(inv.CustomerTaxNumber.String, inv.CustomerIdentityNumber.String), FuelVendors: receiptposting.FuelVendorsFrom(org.Settings)})
	if len(c.Lines) == 0 {
		return c, nil
	}
	c.Share, c.VAT = receiptposting.PassengerCarRule(org.Settings)
	cats, err := s.categories(ctx, sc)
	if err != nil {
		return c, err
	}
	kkegMain := "689"
	if cat, ok := receiptposting.Find(cats, "kkeg"); ok && cat.AccountCode != "" {
		kkegMain = mainOf(cat.AccountCode)
	}
	lines := map[int]bool{}
	for _, n := range c.Lines {
		lines[n] = true
	}
	mains := []string{kkegMain}
	for _, it := range in.Items {
		if lines[it.LineNo] {
			mains = append(mains, mainOf(it.Account))
		}
	}
	plan, err := s.plan(ctx, sc, mains...)
	if err != nil {
		return c, err
	}
	c.KKEG = map[string]string{}
	for _, it := range in.Items {
		if lines[it.LineNo] && c.KKEG[it.Account] == "" {
			c.KKEG[it.Account] = receiptposting.KKEGAccountFor(it.Account, cats, plan)
		}
	}
	return c, nil
}

// categories are the office's and the taxpayer's expense categories over
// the platform template (only the "kkeg" category's account is read).
func (s *Service) categories(ctx context.Context, sc engagementctx.Scope) ([]receiptposting.Category, error) {
	rows, err := s.q.ListExpenseCategories(ctx, db.ListExpenseCategoriesParams{
		OrganizationID: sc.OrganizationID, EngagementID: pgtype.Int8{Int64: sc.ID, Valid: sc.ID > 0},
	})
	if err != nil {
		return nil, err
	}
	var office, own []receiptposting.Category
	for _, r := range rows {
		c := receiptposting.Category{Code: r.Code, Name: r.Name, AccountCode: r.AccountCode, Active: r.IsActive, Scope: receiptposting.ScopeOffice}
		if r.EngagementID.Valid {
			c.Scope = receiptposting.ScopeTaxpayer
			own = append(own, c)
		} else {
			office = append(office, c)
		}
	}
	return receiptposting.Merge(receiptposting.DefaultCategories, office, own), nil
}

// validOn: the vehicle is registered on the date (no bound: always).
func validOn(v db.TaxpayerVehicle, on time.Time) bool {
	if on.IsZero() {
		return true
	}
	day := on.Format(time.DateOnly)
	if v.ValidFrom.Valid && v.ValidFrom.Time.Format(time.DateOnly) > day {
		return false
	}
	return !v.ValidTo.Valid || v.ValidTo.Time.Format(time.DateOnly) >= day
}

func mainOf(code string) string {
	code = strings.TrimSpace(code)
	if i := strings.IndexByte(code, '.'); i > 0 {
		return code[:i]
	}
	return code
}

// taxAccounts are the taxpayer's invoice tax accounts (#1167), read like
// the line layout.
func (s *Service) taxAccounts(ctx context.Context, sc engagementctx.Scope) (TaxAccounts, error) {
	if s.journals != nil {
		raw, err := s.journals.InvoiceTaxAccounts(ctx, sc)
		return ParseTaxAccounts(raw), err
	}
	raw, err := s.q.GetInvoiceTaxAccounts(ctx, db.GetInvoiceTaxAccountsParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID})
	return ParseTaxAccounts(raw), err
}

// lineMode is the taxpayer's invoice line layout (#1160). The posting
// routes run without a row level security scope, so the journals service
// reads it in one; InputFor (the Luca list export) already runs in one.
func (s *Service) lineMode(ctx context.Context, sc engagementctx.Scope) (accountingexport.InvoiceLineMode, error) {
	if s.journals != nil {
		return s.journals.InvoiceLineMode(ctx, sc)
	}
	m, err := s.q.GetLucaInvoiceLineMode(ctx, db.GetLucaInvoiceLineModeParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID})
	return accountingexport.InvoiceLineMode(m).OrDefault(), err
}

// cari: the approved customer account, else the counterparty memory, else
// the plan's account with the counterparty's name; "" = main account.
func (s *Service) cari(ctx context.Context, sc engagementctx.Scope, inv db.Invoice, main string, plan []engine.PlanAccount) (string, error) {
	if inv.CustomerID.Valid {
		code, err := s.q.GetInvoiceCustomerAccount(ctx, db.GetInvoiceCustomerAccountParams{
			OrganizationID: sc.OrganizationID, EngagementID: sc.ID, CustomerID: inv.CustomerID.Int64,
		})
		if err != nil {
			return "", err
		}
		if code != "" {
			return code, nil
		}
	}
	taxID := inv.CustomerTaxNumber.String
	if taxID == "" {
		taxID = inv.CustomerIdentityNumber.String
	}
	if taxID != "" {
		c, err := s.q.GetCounterpartyAccount(ctx, db.GetCounterpartyAccountParams{
			OrganizationID: sc.OrganizationID, EngagementID: sc.ID, CounterpartyTaxID: taxID, MainCode: main,
		})
		if err == nil {
			return c.AccountCode, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
	}
	if inv.CustomerName.String != "" {
		if pr := engine.ProposeCounterparty(main, inv.CustomerName.String, plan); pr.Existing {
			return pr.AccountCode, nil
		}
	}
	return "", nil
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

func header(inv db.Invoice) Invoice {
	var issue time.Time
	if inv.IssueDate.Valid {
		issue = inv.IssueDate.Time
	}
	out := Invoice{
		ID: inv.ID, Number: inv.InvoiceNumber, Direction: inv.Direction, Type: inv.Type, Profile: inv.Profile.String, Currency: inv.Currency,
		Status: inv.StatusNormalized, Excluded: inv.ExcludedAt.Valid, IssueDate: issue, Counterpart: inv.CustomerName.String,
		DocumentClass: inv.DocumentClass, Net: repository.Dec(inv.PayableAmount),
		VATDeductionPeriod: inv.VatDeductionPeriod.String,
		TaxExclusive:       repository.Dec(inv.TaxExclusiveAmount), Tax: repository.Dec(inv.TaxAmount),
		Payable:     payable(inv),
		Withholding: repository.Dec(inv.WithholdingAmount), Excise: repository.Dec(inv.ExciseAmount),
		Communications: repository.Dec(inv.CommunicationsTaxAmount), IncomeTax: repository.Dec(inv.IncomeTaxWithholdingAmount),
		GlobalExemptionCode: inv.GlobalTaxExemptionCode.String,
		ExchangeRate:        repository.Dec(inv.ExchangeRate), RealizationRate: repository.Dec(inv.RealizationRate),
	}
	if inv.RealizationDate.Valid {
		t := inv.RealizationDate.Time
		out.RealizationDate = &t
	}
	return out
}

// payable: the tax inclusive amount (KDV and the special taxes); Build
// takes the KDV withholding off itself. payable_amount also nets rounding
// and prepaid amounts, which Build would then flag as a mismatch.
func payable(inv db.Invoice) decimal.Decimal {
	if inv.TaxInclusiveAmount.Valid {
		return repository.Dec(inv.TaxInclusiveAmount)
	}
	return repository.Dec(inv.PayableAmount)
}

func item(r db.ListInvoiceItemsForPostingRow) Item {
	it := Item{
		LineNo: int(r.LineNo), Name: r.Name, Description: r.Description.String,
		Net: repository.Dec(r.TaxExclusiveAmount), VAT: vatOf(r),
		Quantity: repository.Dec(r.Quantity), Unit: r.UnitCode.String, UnitPrice: repository.Dec(r.UnitPrice),
		Account: r.AccountCode, VATAccount: r.VatAccountCode,
		Withholding: repository.Dec(r.WithholdingAmount), Excise: repository.Dec(r.ExciseAmount),
		Communications: repository.Dec(r.CommunicationsTaxAmount), IncomeTax: repository.Dec(r.IncomeTaxWithholdingAmount),
		ExemptionCode:   r.TaxExemptionCode.String,
		WithholdingCode: r.WithholdingCode.String, WithholdingRate: repository.Dec(r.WithholdingRate),
	}
	if r.TaxRate.Valid {
		rate := repository.Dec(r.TaxRate)
		it.Rate = &rate
	}
	if !r.TaxExclusiveAmount.Valid {
		it.Net = repository.Dec(r.LineExtensionAmount)
	}
	for _, t := range breakdowns(r.TaxBreakdowns) {
		amt, _ := decimal.NewFromString(t.TaxAmount)
		it.Taxes = append(it.Taxes, Tax{Kind: t.Kind, TypeCode: t.TaxTypeCode, Amount: amt, ExemptionCode: t.ExemptionCode, Name: t.Name})
	}
	return it
}

// vatOf: the line's KDV (total_tax_amount holds only the 0015 subtotals;
// ÖTV and ÖİV have their own columns and tax breakdowns).
func vatOf(r db.ListInvoiceItemsForPostingRow) decimal.Decimal {
	return repository.Dec(r.TotalTaxAmount)
}

func breakdowns(raw []byte) []model.TaxBreakdown {
	if len(raw) == 0 {
		return nil
	}
	var out []model.TaxBreakdown
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}
