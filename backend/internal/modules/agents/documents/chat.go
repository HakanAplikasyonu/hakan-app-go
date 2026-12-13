package documents

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/statement"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/upload"
	receipts "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
)

// ChatFolder is the folder column of a file dropped into the assistant chat.
const ChatFolder = "HAKAN Asistan"

// BankIntake is the statement intake of WhatsApp and the panel
// (*statement.Importer): imported at once when the balances add up and the
// account is found, else it waits on the Banka page ("kontrol bekliyor").
type BankIntake interface {
	Intake(ctx context.Context, req statement.IntakeRequest) (statement.IntakeResult, error)
}

// BankFollowUp matches and suggests accounts after an import (the panel and
// WhatsApp run the same follow-up).
type BankFollowUp interface {
	AfterImport(ctx context.Context, scope engagementctx.Scope, periods []string)
}

// InvoiceUploader is the e-invoice UBL upload (*upload.Service).
type InvoiceUploader interface {
	Upload(ctx context.Context, scope engagementctx.Scope, actorID int64, fileName string, data []byte) (upload.Job, error)
}

// WithBank routes the chat's bank statements to the statement intake.
func (s *Service) WithBank(b BankIntake, follow BankFollowUp) *Service {
	s.bank, s.bankFollow = b, follow
	return s
}

// WithInvoices routes the chat's e-invoices to the UBL upload.
func (s *Service) WithInvoices(u InvoiceUploader) *Service { s.invoices = u; return s }

// Detail is what an import said about the file (the chat card's line:
// "Z raporu", "48 hareket", "3 fatura eklendi").
type Detail struct {
	// ReceiptKind: the capture's kind (read, else the hint): z_report,
	// fuel_receipt, expense_receipt, purchase_invoice.
	ReceiptKind string `json:"receipt_kind,omitempty"`
	// ReceiptStatus: draft | failed | processing | duplicate.
	ReceiptStatus string `json:"receipt_status,omitempty"`
	// DraftType / DraftUUID: the expense or Z report row the capture opened.
	DraftType string     `json:"draft_type,omitempty"`
	DraftUUID *uuid.UUID `json:"draft_uuid,omitempty"`
	// Bank: imported | pending | replayed; lines read and inserted, the
	// reason it waits (BALANCE_BREAK, NO_ACCOUNT, ...).
	BankStatus   string `json:"bank_status,omitempty"`
	BankLines    int    `json:"bank_lines,omitempty"`
	BankInserted int    `json:"bank_inserted,omitempty"`
	BankReason   string `json:"bank_reason,omitempty"`
	// Invoice: the UBL job (queued | running | done | failed) and its report.
	InvoiceStatus    string `json:"invoice_status,omitempty"`
	InvoiceTotal     int    `json:"invoice_total,omitempty"`
	InvoiceAdded     int    `json:"invoice_added,omitempty"`
	InvoiceDuplicate int    `json:"invoice_duplicate,omitempty"`
	InvoiceFailed    int    `json:"invoice_failed,omitempty"`
	// period read by the bank import (not in the API).
	period string
}

func (d *Detail) empty() bool { return d == nil || *d == (Detail{}) }

func (d *Detail) receipt(v receipts.View, hint string) {
	d.ReceiptKind = hint
	if v.Kind != nil && *v.Kind != "" && *v.Kind != "other" {
		d.ReceiptKind = *v.Kind
	}
	d.ReceiptStatus = v.Status
	if v.Draft != nil {
		id := v.Draft.UUID
		d.DraftType, d.DraftUUID = v.Draft.Type, &id
	}
}

func (d *Detail) invoice(j upload.Job) {
	d.InvoiceStatus = j.Status
	if j.Report != nil {
		d.InvoiceTotal, d.InvoiceAdded, d.InvoiceDuplicate, d.InvoiceFailed = j.Report.Total, j.Report.Added, j.Report.Duplicate, j.Report.Failed
	}
}

// errBankFailed: the statement could not be read or imported.
type bankError struct{ err error }

func (e bankError) Error() string { return "agentdocs: bank statement: " + e.err.Error() }
func (e bankError) Unwrap() error { return e.err }

// importBank runs the statement intake (source asistan) and the panel's
// follow-up after an import.
func (s *Service) importBank(ctx context.Context, a Actor, scope engagementctx.Scope, name string, data []byte, det *Detail) (uuid.UUID, error) {
	res, err := s.bank.Intake(ctx, statement.IntakeRequest{
		Request: statement.Request{TaxpayerID: scope.TaxpayerID, OrganizationID: scope.OrganizationID, EngagementID: scope.ID,
			FileName: name, Data: data},
		Source: statement.SourceAsistan, UserID: a.UserID,
	})
	if err != nil {
		return uuid.Nil, bankError{err}
	}
	det.BankStatus = res.Status
	var id uuid.UUID
	if res.Review != nil {
		id = res.Review.UUID
		det.BankReason, det.BankLines = res.Review.Reason, res.Review.Lines
	}
	if res.Report != nil {
		id = res.Report.ImportID
		det.BankLines, det.BankInserted = 0, 0
		last := ""
		for _, acc := range res.Report.Accounts {
			det.BankLines += acc.Lines
			det.BankInserted += acc.Inserted
			if len(acc.To) >= 7 && acc.To[:7] > last {
				last = acc.To[:7]
			}
		}
		det.period = last
		if s.bankFollow != nil && det.BankInserted > 0 {
			s.bankFollow.AfterImport(ctx, scope, statement.ImportPeriods(*res.Report))
		}
	}
	return id, nil
}

// ChatInput is one file dropped into the assistant chat.
type ChatInput struct {
	FileName string
	Data     []byte
	// EngagementUUID is the taxpayer the chat was opened on (the month
	// screen, a taxpayer page); a VKN / TCKN in the file wins over it.
	EngagementUUID *uuid.UUID
	// Period is the chat's month; used when the file does not say.
	Period string
	// Kind / ReceiptKind: the office's choice when it already knows
	// ("" = read from the content).
	Kind        string
	ReceiptKind string
}

// ChatUpload stores, recognises and imports one dropped file; a ZIP is
// unpacked and each file is routed on its own. A file seen before answers
// its first row (Replayed).
func (s *Service) ChatUpload(ctx context.Context, a Actor, in ChatInput) ([]Document, error) {
	if len(in.Data) == 0 || len(in.Data) > MaxFileBytes {
		return nil, fmt.Errorf("%w: the file is empty or larger than 20 MB", ErrInvalid)
	}
	if in.Kind != "" && !ValidChatKind(in.Kind) {
		return nil, fmt.Errorf("%w: kind", ErrInvalid)
	}
	if !ValidReceiptKind(in.ReceiptKind) {
		return nil, fmt.Errorf("%w: receipt_kind", ErrInvalid)
	}
	if in.Kind == "" && IsArchive(in.Data) {
		entries, err := Unzip(in.Data)
		if err != nil {
			return nil, err
		}
		out := make([]Document, 0, len(entries))
		for _, e := range entries {
			one := in
			one.FileName, one.Data = e.Name, e.Data
			if len(e.Data) == 0 {
				continue
			}
			d, err := s.chatOne(ctx, a, one)
			if err != nil {
				return nil, err
			}
			out = append(out, d)
		}
		return out, nil
	}
	d, err := s.chatOne(ctx, a, in)
	if err != nil {
		return nil, err
	}
	return []Document{d}, nil
}

func (s *Service) chatOne(ctx context.Context, a Actor, in ChatInput) (Document, error) {
	name := cleanName(in.FileName)
	sum := sha256.Sum256(in.Data)
	sha := hex.EncodeToString(sum[:])
	if prev, err := s.q.GetAgentDocumentBySha(ctx, db.GetAgentDocumentByShaParams{OrganizationID: a.OrganizationID, Sha256: sha}); err == nil {
		return s.view(ctx, a.OrganizationID, prev, true)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Document{}, fmt.Errorf("agentdocs: find: %w", err)
	}
	if s.store == nil {
		return Document{}, ErrStorageMissing
	}
	cls := ClassifyChat(name, in.Data)
	if in.Kind != "" {
		cls.Kind = in.Kind
	}
	if in.ReceiptKind != "" {
		cls.ReceiptKind = in.ReceiptKind
	}
	period := cls.Period
	if period == "" && (cls.Kind == KindPayroll || cls.Kind == KindTrialBalance) {
		period = strings.TrimSpace(in.Period)
	}
	ct := contentType(name, in.Data)
	key := fmt.Sprintf("agent-documents/%d/%s%s", a.OrganizationID, sha, strings.ToLower(path.Ext(name)))
	if err := s.store.Upload(ctx, storage.File{Body: bytes.NewReader(in.Data), Size: int64(len(in.Data)), ContentType: ct, Filename: name}, key); err != nil {
		return Document{}, fmt.Errorf("agentdocs: store: %w", err)
	}
	row, err := s.q.CreateAgentDocument(ctx, db.CreateAgentDocumentParams{
		OrganizationID: a.OrganizationID, Folder: ChatFolder,
		FileName: name, Sha256: sha, SizeBytes: int64(len(in.Data)), ContentType: ct, StorageKey: key,
		Kind: cls.Kind, Period: optText(period), CreatedBy: optID(a.UserID),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		prev, err := s.q.GetAgentDocumentBySha(ctx, db.GetAgentDocumentByShaParams{OrganizationID: a.OrganizationID, Sha256: sha})
		if err != nil {
			return Document{}, fmt.Errorf("agentdocs: find: %w", err)
		}
		return s.view(ctx, a.OrganizationID, prev, true)
	}
	if err != nil {
		return Document{}, fmt.Errorf("agentdocs: create: %w", err)
	}
	target, src, err := s.matchChat(ctx, a.OrganizationID, cls, in.EngagementUUID)
	if err != nil {
		return Document{}, err
	}
	row, det, err := s.process(ctx, a, row, cls.Kind, period, target, src, in.Data, importOpt{receiptKind: cls.ReceiptKind})
	if err != nil {
		return Document{}, err
	}
	d, err := s.view(ctx, a.OrganizationID, row, false)
	if err != nil {
		return Document{}, err
	}
	if det == nil && cls.Lines > 0 {
		det = &Detail{BankLines: cls.Lines}
	}
	if det == nil && cls.ReceiptKind != "" {
		det = &Detail{ReceiptKind: cls.ReceiptKind}
	}
	d.Detail = det
	return d, nil
}

// matchChat: the VKN / TCKN in the file, else the chat's taxpayer.
func (s *Service) matchChat(ctx context.Context, orgID int64, cls Classified, chat *uuid.UUID) (*uuid.UUID, string, error) {
	rows, err := s.q.ListAgentDocumentCandidates(ctx, orgID)
	if err != nil {
		return nil, "", fmt.Errorf("agentdocs: candidates: %w", err)
	}
	cands := make([]Candidate, 0, len(rows))
	for _, r := range rows {
		cands = append(cands, Candidate{EngagementUUID: r.EngagementUuid, TaxID: r.TaxID, Title: r.Title})
	}
	if c, ok := ByTaxID(cls.TaxIDs, cands); ok {
		return &c.EngagementUUID, MatchContent, nil
	}
	if chat != nil {
		for _, c := range cands {
			if c.EngagementUUID == *chat {
				return &c.EngagementUUID, MatchOffice, nil
			}
		}
	}
	return nil, "", nil
}

// Get returns one document of the office (the chat card of a file).
func (s *Service) Get(ctx context.Context, orgID int64, id uuid.UUID) (Document, error) {
	row, err := s.get(ctx, orgID, id)
	if err != nil {
		return Document{}, err
	}
	return s.view(ctx, orgID, row, false)
}
