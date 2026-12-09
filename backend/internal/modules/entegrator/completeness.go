package entegrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/catalog"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warningsrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/secrets"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/intconv"
)

// Period completeness (#780): every document the integrator lists is kept in
// entegrator_documents (ETTN, dates, direction, number; the counterparty and
// amount only in the sealed listing header). A document whose UBL could not
// be downloaded or processed is "missing in the panel": it raises
// UBL_MISSING until its invoice comes in. A document the integrator listed
// before but two consecutive full scans did not see raises
// MISSING_AT_SOURCE (05 §3.1, 37 §5.5) until it is listed again.
const (
	// GapProducer is the warning engine producer of the completeness codes.
	GapProducer = "sync_engine"
	// CodeUBLMissing: listed at the integrator, UBL not in the panel.
	CodeUBLMissing = "UBL_MISSING"
	// CodeMissingAtSource: in the panel, no longer listed at the integrator.
	CodeMissingAtSource = "MISSING_AT_SOURCE"
)

var gapCodes = []string{CodeUBLMissing, CodeMissingAtSource}

// maxGapItems caps the documents listed on the connection card.
const maxGapItems = 200

// completenessMonths is how many months the period picker offers.
const completenessMonths = 12

// ErrBadPeriod is answered for a period that is not YYYY-MM.
var ErrBadPeriod = errors.New("entegrator: period must be YYYY-MM")

var periodRe = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

// GapFindings decides the completeness findings of one document. fullScanFrom
// is the start of the current full scan (zero in other runs): a document
// first missed by an earlier full scan and still missing is the second
// consecutive miss. An open warning stays while its condition holds: a
// UBL_MISSING retried by "yeniden dene" (pending again) stays open until the
// invoice comes in.
func GapFindings(r db.ListEntegratorDocumentGapsRow, fullScanFrom time.Time) []engine.Finding {
	var out []engine.Finding
	retrying := r.UblStatus == "pending" || r.UblStatus == "failed"
	if r.UblMissing || (r.UblWarned && retrying) {
		p := map[string]any{"ettn": r.Ettn, "direction": r.Direction, "doc_kind": r.DocKind}
		if r.InvoiceNumber.Valid && r.InvoiceNumber.String != "" {
			p["invoice_number"] = r.InvoiceNumber.String
		}
		if reason := gapReason(r.UblStatus, r.UblError); reason != "" {
			p["reason"] = reason
		}
		out = append(out, engine.Finding{Code: CodeUBLMissing, Params: p})
	}
	if r.MissingSince.Valid {
		second := !fullScanFrom.IsZero() && r.MissingSince.Time.Before(fullScanFrom)
		if second || r.MissingWarned {
			p := map[string]any{"ettn": r.Ettn, "direction": r.Direction, "doc_kind": r.DocKind}
			if r.InvoiceNumber.Valid && r.InvoiceNumber.String != "" {
				p["invoice_number"] = r.InvoiceNumber.String
			}
			out = append(out, engine.Finding{Code: CodeMissingAtSource, Params: p})
		}
	}
	return out
}

// gapReason is the plain reason code of a missing UBL: not_available (the
// integrator does not give the file) or the failure code in lower case
// (fetch_failed, payload_unknown, uuid_mismatch, party_mismatch,
// mapping_failed, store_failed).
func gapReason(status string, raw []byte) string {
	if status == "not_available" {
		return "not_available"
	}
	var e struct {
		Code string `json:"code"`
	}
	if len(raw) > 0 && json.Unmarshal(raw, &e) == nil && e.Code != "" {
		return strings.ToLower(e.Code)
	}
	return ""
}

// reconcileGaps raises and auto-resolves the completeness warnings of the
// connection's documents for the office serving the taxpayer now. Without
// an active engagement there is no office to warn.
func (j *job) reconcileGaps(ctx context.Context, fullScanFrom time.Time) error {
	scope, err := j.scope(ctx, j.conn.TaxpayerID)
	if err != nil {
		return err
	}
	inScope := rls.InScope(ctx)
	tx, err := database.Begin(ctx, j.s.pool)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if !inScope {
		if err := rls.Apply(ctx, tx, scope); err != nil {
			return err
		}
	}
	q := db.New(tx)
	eng, err := q.GetActiveEngagementForTaxpayer(ctx, j.conn.TaxpayerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	rows, err := q.ListEntegratorDocumentGaps(ctx, db.ListEntegratorDocumentGapsParams{
		MaxAttempts: intconv.Int32(j.s.cfg.MaxUBLAttempts), OrganizationID: eng.OrganizationID, EngagementID: eng.ID,
		Producer: GapProducer, TaxpayerID: j.conn.TaxpayerID, ConnectionID: j.conn.ID,
	})
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	we := engine.New(warningsrepo.NewWarnings(q), warningsrepo.NewConfig(q))
	subject := engine.Subject{OrganizationID: eng.OrganizationID, EngagementID: eng.ID, TaxpayerID: j.conn.TaxpayerID}
	for _, r := range rows {
		id := r.ID
		ent := engine.Entity{Type: catalog.EntityEntegratorDocument, ID: &id, Period: r.Period}
		if _, err := we.Apply(ctx, subject, GapProducer, ent, gapCodes, GapFindings(r, fullScanFrom)); err != nil {
			return fmt.Errorf("completeness warning: %w", err)
		}
	}
	return tx.Commit(ctx)
}

// CompletenessMonth is one period's counts on the connection card.
type CompletenessMonth struct {
	Period string `json:"period"`
	// Listed: documents the integrator listed for the period.
	Listed int `json:"listed"`
	// InPanel: documents whose invoice is in the panel.
	InPanel int `json:"in_panel"`
	// Missing: listed, UBL could not be downloaded or processed.
	Missing int `json:"missing"`
	// Pending: UBL still being downloaded (or retried).
	Pending int `json:"pending"`
	// Held: UBL downloaded, but the period is locked: the invoice waits in a
	// change request (or its content was rejected) and is not in the panel
	// (#1130). Listed = InPanel + Missing + Pending + Held.
	Held int `json:"held"`
	// NotAtSource: listed before, no longer seen at the integrator.
	NotAtSource int `json:"not_at_source"`
}

// GapDocument is one missing document. The counterparty of a real person
// (11-digit TCKN) is masked and has no name (personal data).
type GapDocument struct {
	ETTN              string  `json:"ettn"`
	InvoiceNumber     *string `json:"invoice_number"`
	IssueDate         *string `json:"issue_date"`
	Direction         string  `json:"direction"`
	DocKind           string  `json:"doc_kind"`
	CounterpartyTaxID *string `json:"counterparty_tax_id"`
	CounterpartyName  *string `json:"counterparty_name"`
	Amount            *string `json:"amount"`
	Currency          *string `json:"currency"`
	// State is missing (UBL not in the panel) or not_at_source.
	State string `json:"state"`
	// Reason is the plain reason code of a missing UBL (gapReason).
	Reason   *string `json:"reason"`
	Attempts int     `json:"attempts"`
	InPanel  bool    `json:"in_panel"`
}

// Completeness is the period summary of a connection: "Entegratörde N
// belge, panelde M; eksik K".
type Completeness struct {
	CompletenessMonth
	Months []CompletenessMonth `json:"months"`
	Items  []GapDocument       `json:"items"`
	// Truncated: more missing documents than listed.
	Truncated bool `json:"truncated"`
}

// RetryResult is what "yeniden dene" did.
type RetryResult struct {
	// Reset: documents put back in the download queue.
	Reset int `json:"reset"`
	// Queued: a sync was queued (false without a job queue or when the
	// connection has no credentials yet; the next scheduled sync takes them).
	Queued bool `json:"queued"`
}

// periodStart is the first period the picker offers before now.
func periodStart(now time.Time) string {
	l := now.In(istanbul)
	return time.Date(l.Year(), l.Month()-time.Month(completenessMonths-1), 1, 0, 0, 0, 0, istanbul).Format("2006-01")
}

// Completeness returns the period summary of a connection. period is YYYY-MM;
// empty selects the current month (İstanbul).
func (c *Connections) Completeness(ctx context.Context, taxpayerID int64, id uuid.UUID, period string) (Completeness, error) {
	now := c.clock()
	if period == "" {
		period = now.In(istanbul).Format("2006-01")
	}
	if !periodRe.MatchString(period) {
		return Completeness{}, ErrBadPeriod
	}
	row, err := c.load(ctx, taxpayerID, id)
	if err != nil {
		return Completeness{}, err
	}
	since := periodStart(now)
	if period < since {
		since = period
	}
	months, err := c.q.EntegratorCompletenessMonths(ctx, db.EntegratorCompletenessMonthsParams{
		MaxAttempts: defaultUBLAttempts, TaxpayerID: taxpayerID, ConnectionID: row.ID, SincePeriod: since,
	})
	if err != nil {
		return Completeness{}, err
	}
	out := Completeness{CompletenessMonth: CompletenessMonth{Period: period}, Months: []CompletenessMonth{}, Items: []GapDocument{}}
	for _, m := range months {
		cm := CompletenessMonth{Period: m.Period, Listed: int(m.Listed), InPanel: int(m.InPanel), Missing: int(m.Missing), Pending: int(m.Pending), Held: int(m.Held), NotAtSource: int(m.NotAtSource)}
		if m.Period == period {
			out.CompletenessMonth = cm
		}
		out.Months = append(out.Months, cm)
	}
	gaps, err := c.q.ListEntegratorPeriodGaps(ctx, db.ListEntegratorPeriodGapsParams{
		MaxAttempts: defaultUBLAttempts, TaxpayerID: taxpayerID, ConnectionID: row.ID, Period: period, Lim: maxGapItems + 1,
	})
	if err != nil {
		return Completeness{}, err
	}
	if len(gaps) > maxGapItems {
		gaps, out.Truncated = gaps[:maxGapItems], true
	}
	for _, g := range gaps {
		out.Items = append(out.Items, gapDocument(g))
	}
	return out, nil
}

func gapDocument(g db.ListEntegratorPeriodGapsRow) GapDocument {
	d := GapDocument{ETTN: g.Ettn, Direction: g.Direction, DocKind: g.DocKind, State: "missing", Attempts: int(g.UblAttempts), InPanel: g.InvoiceID.Valid}
	if !g.UblMissing {
		d.State = "not_at_source"
	} else if r := gapReason(g.UblStatus, g.UblError); r != "" {
		d.Reason = &r
	}
	if g.InvoiceNumber.Valid && g.InvoiceNumber.String != "" {
		n := g.InvoiceNumber.String
		d.InvoiceNumber = &n
	}
	if g.IssueDate.Valid {
		s := g.IssueDate.Time.Format(time.DateOnly)
		d.IssueDate = &s
	} else if g.CreatedAtSource.Valid {
		s := g.CreatedAtSource.Time.In(istanbul).Format(time.DateOnly)
		d.IssueDate = &s
	}
	applyHeader(&d, g.HeaderRaw)
	return d
}

// listedHeader is the subset of the listed header shown for a missing
// document (provider.DocumentInfo field names).
type listedHeader struct {
	SenderVKN    string
	SenderName   string
	ReceiverVKN  string
	ReceiverName string
	Currency     string
	Payable      string
}

// applyHeader fills the counterparty and amount from the sealed listing
// header. A header that cannot be opened is skipped.
func applyHeader(d *GapDocument, sealed []byte) {
	raw, err := secrets.OpenField(secrets.PurposeEntegratorHeader, sealed)
	if err != nil {
		return
	}
	var h listedHeader
	if json.Unmarshal(raw, &h) != nil {
		return
	}
	taxID, name := h.SenderVKN, h.SenderName
	if d.Direction == "outgoing" {
		taxID, name = h.ReceiverVKN, h.ReceiverName
	}
	taxID, name = CounterpartyView(taxID, name)
	if taxID != "" {
		d.CounterpartyTaxID = &taxID
	}
	if name != "" {
		d.CounterpartyName = &name
	}
	if p := strings.TrimSpace(h.Payable); p != "" {
		d.Amount = &p
		if cur := strings.TrimSpace(h.Currency); cur != "" {
			d.Currency = &cur
		}
	}
}

// CounterpartyView is the counterparty shown on the card: a company's VKN
// (10 digits) and name as listed; a real person's TCKN (11 digits) masked
// and without a name (personal data, KVKK).
func CounterpartyView(taxID, name string) (string, string) {
	taxID, name = strings.TrimSpace(taxID), strings.TrimSpace(name)
	if len(taxID) == 11 {
		return maskTaxID(taxID), ""
	}
	return taxID, name
}

// RetryMissing puts the connection's documents whose UBL did not come in
// (optionally of one period) back in the download queue and queues a sync.
// The open UBL_MISSING warnings stay until the invoices come in.
func (c *Connections) RetryMissing(ctx context.Context, taxpayerID int64, id uuid.UUID, period string) (RetryResult, error) {
	if period != "" && !periodRe.MatchString(period) {
		return RetryResult{}, ErrBadPeriod
	}
	row, err := c.load(ctx, taxpayerID, id)
	if err != nil {
		return RetryResult{}, err
	}
	n, err := c.q.RetryEntegratorMissingUBL(ctx, db.RetryEntegratorMissingUBLParams{
		TaxpayerID: taxpayerID, ConnectionID: row.ID, Period: pgtype.Text{String: period, Valid: period != ""},
	})
	if err != nil {
		return RetryResult{}, err
	}
	res := RetryResult{Reset: int(n)}
	name, _ := ProviderName(row.SourceSystem)
	info, _ := integrator(name)
	if n > 0 && c.enqueue != nil && (row.CredentialsRef.Valid || info.IPFiltered) && row.SetupState != "draft" {
		if err := c.enqueue(ctx, taxpayerID, row.Uuid, RunManual); err != nil {
			return res, err
		}
		res.Queued = true
	}
	return res, nil
}
