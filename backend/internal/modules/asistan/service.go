package asistan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/agents/documents"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/tools"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/copilot"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/doctasks"
	receipts "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
	vat "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/vatforecast/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rbac"
)

// Errors.
var (
	ErrInvalid   = errors.New("asistan: invalid input")
	ErrNotFound  = errors.New("asistan: not found")
	ErrForbidden = errors.New("asistan: forbidden")
	ErrState     = errors.New("asistan: the action is already decided")
)

// Limits.
const (
	MaxTextLen     = 1000
	historyLimit   = 200
	aiHistoryTurns = 12
	maxCodeItems   = 200
	aiMaxSteps     = 6
)

// Queries is the db subset the service uses.
type Queries interface {
	InsertAsistanMessage(ctx context.Context, arg db.InsertAsistanMessageParams) (db.AsistanMessage, error)
	ListAsistanMessages(ctx context.Context, arg db.ListAsistanMessagesParams) ([]db.AsistanMessage, error)
	GetAsistanMessage(ctx context.Context, arg db.GetAsistanMessageParams) (db.AsistanMessage, error)
	GetAsistanMessageByID(ctx context.Context, arg db.GetAsistanMessageByIDParams) (db.AsistanMessage, error)
	UpdateAsistanMessagePayload(ctx context.Context, arg db.UpdateAsistanMessagePayloadParams) (db.AsistanMessage, error)
	ArchiveAsistanMessages(ctx context.Context, arg db.ArchiveAsistanMessagesParams) (int64, error)
	InsertAsistanAction(ctx context.Context, arg db.InsertAsistanActionParams) (db.AsistanAction, error)
	SetAsistanActionMessage(ctx context.Context, arg db.SetAsistanActionMessageParams) error
	GetAsistanActionForUpdate(ctx context.Context, arg db.GetAsistanActionForUpdateParams) (db.GetAsistanActionForUpdateRow, error)
	DecideAsistanAction(ctx context.Context, arg db.DecideAsistanActionParams) (db.AsistanAction, error)
}

// Docs is the file router (*documents.Service).
type Docs interface {
	ChatUpload(ctx context.Context, a documents.Actor, in documents.ChatInput) ([]documents.Document, error)
	Resolve(ctx context.Context, a documents.Actor, id uuid.UUID, in documents.ResolveInput) (documents.Document, error)
	Get(ctx context.Context, orgID int64, id uuid.UUID) (documents.Document, error)
}

// Workflow is the co-pilot's engagement list and month chain.
type Workflow interface {
	Engagements(ctx context.Context, v copilot.Viewer, search string) ([]copilot.EngagementRef, error)
	Status(ctx context.Context, organizationID int64, refs []copilot.EngagementRef, period string) (map[uuid.UUID]copilot.Row, error)
}

// Receipts is the expense and Z report service (*receipts.Service).
type Receipts interface {
	Expenses(ctx context.Context, sc engagementctx.Scope, f receipts.ExpenseFilter) (receipts.ExpensePage, error)
	RetailSales(ctx context.Context, sc engagementctx.Scope, f receipts.RetailFilter) (receipts.RetailPage, error)
	SetExpensePosting(ctx context.Context, sc engagementctx.Scope, id uuid.UUID, userID int64, in receipts.PostingInput) (receipts.ExpenseView, error)
}

// Missing is the missing documents list and request (*doctasks.Service).
type Missing interface {
	Missing(ctx context.Context, scope engagementctx.Scope, period string) (doctasks.MissingView, error)
	RequestMissing(ctx context.Context, scope engagementctx.Scope, actorID int64, in doctasks.MissingRequestInput) (doctasks.MissingRequestResult, error)
}

// VAT is the VAT forecast (*vat.Service).
type VAT interface {
	Forecast(ctx context.Context, sub vat.Subject, period string) (vat.Forecast, error)
}

// AI is the AI module's tool loop (*usecase.Service).
type AI interface {
	Enabled() bool
	RunTools(ctx context.Context, call usecase.Call, reg *tools.Registry, env tools.Env, maxSteps int) (usecase.Result, error)
}

// Deps are the services the assistant calls; any may be nil (its tools
// and file kinds are then left out).
type Deps struct {
	Docs        Docs
	Workflow    Workflow
	Receipts    Receipts
	Missing     Missing
	VAT         VAT
	AI          AI
	Engagements engagementctx.Resolver
	Log         *slog.Logger
}

// Service runs the assistant.
type Service struct {
	q   Queries
	d   Deps
	log *slog.Logger
	now func() time.Time
}

// New builds the service.
func New(q Queries, d Deps) *Service {
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	return &Service{q: q, d: d, log: log, now: time.Now}
}

// WithClock sets the clock (tests).
func (s *Service) WithClock(now func() time.Time) *Service { s.now = now; return s }

// Viewer is the office user talking to the assistant.
type Viewer struct {
	Scope  orgctx.Scope
	UserID int64
}

func (v Viewer) orgID() int64 { return v.Scope.ID }

func (v Viewer) has(perm string) bool { return v.Scope.Has(perm) }

func (v Viewer) copilot() copilot.Viewer {
	return copilot.Viewer{OrganizationID: v.Scope.ID, UserID: v.UserID, ReadAll: v.has(rbac.PermTenantEngagementsReadAll), Has: v.has}
}

func (v Viewer) actor() documents.Actor {
	return documents.Actor{OrganizationID: v.Scope.ID, UserID: v.UserID, Has: v.has}
}

// AIEnabled reports whether answers come from the AI provider.
func (s *Service) AIEnabled() bool { return s.d.AI != nil && s.d.AI.Enabled() }

// scope resolves an engagement the viewer may reach (active, assigned or
// read-all).
func (s *Service) scope(ctx context.Context, v Viewer, id uuid.UUID) (engagementctx.Scope, error) {
	if s.d.Engagements == nil {
		return engagementctx.Scope{}, ErrForbidden
	}
	acc, err := s.d.Engagements.ResolveEngagement(ctx, v.orgID(), id, v.UserID)
	if err != nil || acc.OrganizationID != v.orgID() || acc.Status != engagementctx.StatusActive ||
		(!acc.Assigned && !v.has(rbac.PermTenantEngagementsReadAll)) {
		return engagementctx.Scope{}, ErrForbidden
	}
	return engagementctx.Scope{
		ID: acc.ID, UUID: acc.UUID, OrganizationID: acc.OrganizationID, TaxpayerID: acc.TaxpayerID,
		TaxpayerUUID: acc.TaxpayerUUID, Status: acc.Status, StartedAt: acc.StartedAt, ArchiveUntil: acc.ArchiveUntil,
		ViaReadAll: !acc.Assigned,
	}, nil
}

// ---- conversation ----

// Conversation returns the user's chat: the latest messages, or those after
// a message (polling: after = the last message the client has).
func (s *Service) Conversation(ctx context.Context, v Viewer, after *uuid.UUID, limit int) (Conversation, error) {
	if limit <= 0 || limit > historyLimit {
		limit = historyLimit
	}
	afterID := int64(0)
	if after != nil {
		m, err := s.q.GetAsistanMessage(ctx, db.GetAsistanMessageParams{OrganizationID: v.orgID(), UserID: v.UserID, Uuid: *after})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return Conversation{}, err
		}
		afterID = m.ID
	}
	rows, err := s.q.ListAsistanMessages(ctx, db.ListAsistanMessagesParams{OrganizationID: v.orgID(), UserID: v.UserID, AfterID: afterID, Lim: int32(limit)})
	if err != nil {
		return Conversation{}, err
	}
	out := Conversation{Items: make([]Message, 0, len(rows)), AI: s.AIEnabled(), Suggestions: starterSuggestions()}
	for _, r := range rows {
		out.Items = append(out.Items, messageView(r))
	}
	return out, nil
}

// Archive starts a new chat (the old messages stay, archived).
func (s *Service) Archive(ctx context.Context, v Viewer) error {
	_, err := s.q.ArchiveAsistanMessages(ctx, db.ArchiveAsistanMessagesParams{OrganizationID: v.orgID(), UserID: v.UserID})
	return err
}

func messageView(r db.AsistanMessage) Message {
	var p payload
	_ = json.Unmarshal(r.Payload, &p)
	m := Message{UUID: r.Uuid, Role: r.Role, Text: r.Text, CreatedAt: r.CreatedAt.Time, File: p.File,
		Cards: p.Cards, Suggestions: p.Suggestions, Planner: p.Planner}
	if r.BatchKey.Valid {
		m.Batch = r.BatchKey.String
	}
	if m.Cards == nil {
		m.Cards = []Card{}
	}
	if m.Suggestions == nil {
		m.Suggestions = []string{}
	}
	if m.File != nil {
		m.File.Message = r.Uuid
	}
	return m
}

func (s *Service) insert(ctx context.Context, v Viewer, role, text string, p payload, batch string, docID int64) (db.AsistanMessage, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return db.AsistanMessage{}, err
	}
	return s.q.InsertAsistanMessage(ctx, db.InsertAsistanMessageParams{
		OrganizationID: v.orgID(), UserID: v.UserID, Role: role, Text: truncate(text, 8000), Payload: raw,
		BatchKey: pgtype.Text{String: batch, Valid: batch != ""}, AgentDocumentID: pgtype.Int8{Int64: docID, Valid: docID > 0},
	})
}

// ---- files ----

// UploadInput is one dropped file.
type UploadInput struct {
	FileName string
	Data     []byte
	// Batch groups the files of one drop (client-chosen, ≤ 64 chars).
	Batch string
	// EngagementUUID / Period: where the chat was opened.
	EngagementUUID *uuid.UUID
	Period         string
	// Kind / ReceiptKind: the user already said what it is.
	Kind        string
	ReceiptKind string
}

// Upload routes a dropped file and records its card(s) in the chat.
func (s *Service) Upload(ctx context.Context, v Viewer, in UploadInput) (UploadResult, error) {
	if s.d.Docs == nil {
		return UploadResult{}, fmt.Errorf("%w: file routing is not configured", ErrInvalid)
	}
	if len([]rune(in.Batch)) > 64 {
		return UploadResult{}, fmt.Errorf("%w: batch", ErrInvalid)
	}
	in.Period = strings.TrimSpace(in.Period)
	if in.Period != "" && !copilot.ValidPeriod(in.Period) {
		return UploadResult{}, fmt.Errorf("%w: period must be YYYY-MM", ErrInvalid)
	}
	docs, err := s.d.Docs.ChatUpload(ctx, v.actor(), documents.ChatInput{
		FileName: in.FileName, Data: in.Data, EngagementUUID: in.EngagementUUID, Period: in.Period,
		Kind: in.Kind, ReceiptKind: in.ReceiptKind,
	})
	if err != nil {
		return UploadResult{}, err
	}
	out := UploadResult{Items: make([]FileCard, 0, len(docs))}
	var opts []Option
	for _, d := range docs {
		card := fileCard(d, in.Batch)
		if card.Question != nil && card.Question.Code == AskTaxpayer {
			if opts == nil {
				opts = s.taxpayerOptions(ctx, v, in.EngagementUUID)
			}
			card.Question.Options = opts
		}
		row, err := s.insert(ctx, v, RoleFile, card.FileName, payload{File: &card}, in.Batch, d.ID)
		if err != nil {
			return UploadResult{}, err
		}
		card.Message = row.Uuid
		out.Items = append(out.Items, card)
	}
	return out, nil
}

// ResolveInput answers a file's question.
type ResolveInput struct {
	EngagementUUID *uuid.UUID `json:"engagement_uuid"`
	Kind           string     `json:"kind"`
	ReceiptKind    string     `json:"receipt_kind"`
	Period         string     `json:"period"`
	// Dismiss: "yok say" (the file stays, the card closes).
	Dismiss bool `json:"dismiss"`
}

// Resolve takes the answer to a file's question. A partial answer (only the
// kind) is kept on the card and the next question is asked; once the kind
// and the taxpayer are known the file goes to its intake.
func (s *Service) Resolve(ctx context.Context, v Viewer, messageID uuid.UUID, in ResolveInput) (FileCard, error) {
	row, err := s.q.GetAsistanMessage(ctx, db.GetAsistanMessageParams{OrganizationID: v.orgID(), UserID: v.UserID, Uuid: messageID})
	if errors.Is(err, pgx.ErrNoRows) {
		return FileCard{}, ErrNotFound
	}
	if err != nil {
		return FileCard{}, err
	}
	var p payload
	if err := json.Unmarshal(row.Payload, &p); err != nil || p.File == nil || row.Role != RoleFile {
		return FileCard{}, ErrNotFound
	}
	card := *p.File
	kind, rk := card.Kind, ""
	if card.Detail != nil {
		rk = card.Detail.ReceiptKind
	}
	if in.Kind != "" {
		k, r, ok := splitKind(in.Kind)
		if !ok {
			return FileCard{}, fmt.Errorf("%w: kind", ErrInvalid)
		}
		kind, rk = k, r
	}
	if in.ReceiptKind != "" {
		if !documents.ValidReceiptKind(in.ReceiptKind) {
			return FileCard{}, fmt.Errorf("%w: receipt_kind", ErrInvalid)
		}
		rk = in.ReceiptKind
	}
	in.Period = strings.TrimSpace(in.Period)
	if in.Period != "" && !copilot.ValidPeriod(in.Period) {
		return FileCard{}, fmt.Errorf("%w: period must be YYYY-MM", ErrInvalid)
	}
	eng := card.EngagementUUID
	if in.EngagementUUID != nil {
		eng = in.EngagementUUID
	}
	var doc documents.Document
	switch {
	case in.Dismiss:
		return s.dismissCard(ctx, v, row, card)
	case kind == documents.KindUnknown || kind == "" || eng == nil:
		// Not enough yet: keep the answer, ask the next thing.
		card.Kind = kind
		if rk != "" {
			card.Detail = &documents.Detail{ReceiptKind: rk}
		}
		card.EngagementUUID = eng
		card.Category = category(kind, card.Detail)
		card.Question = question(card.Kind, card.EngagementUUID, "")
		if card.Question != nil && card.Question.Code == AskTaxpayer {
			card.Question.Options = s.taxpayerOptions(ctx, v, nil)
		}
		card.Note = questionNote(card.Question)
	default:
		doc, err = s.d.Docs.Resolve(ctx, v.actor(), card.UUID, documents.ResolveInput{
			EngagementUUID: *eng, Kind: kind, Period: in.Period, ReceiptKind: rk,
		})
		if err != nil {
			return FileCard{}, err
		}
		next := fileCard(doc, card.Batch)
		if next.Question != nil && next.Question.Code == AskTaxpayer {
			next.Question.Options = s.taxpayerOptions(ctx, v, nil)
		}
		card = next
	}
	card.Message = row.Uuid
	if err := s.saveCard(ctx, v, row, card); err != nil {
		return FileCard{}, err
	}
	return card, nil
}

func (s *Service) dismissCard(ctx context.Context, v Viewer, row db.AsistanMessage, card FileCard) (FileCard, error) {
	card.State, card.Question, card.Note = FileDismissed, nil, "Yok sayıldı; dosya Ajan belgeleri listesinde duruyor."
	card.Message = row.Uuid
	if err := s.saveCard(ctx, v, row, card); err != nil {
		return FileCard{}, err
	}
	return card, nil
}

func (s *Service) saveCard(ctx context.Context, v Viewer, row db.AsistanMessage, card FileCard) error {
	raw, err := json.Marshal(payload{File: &card})
	if err != nil {
		return err
	}
	_, err = s.q.UpdateAsistanMessagePayload(ctx, db.UpdateAsistanMessagePayloadParams{
		OrganizationID: v.orgID(), UserID: v.UserID, ID: row.ID, Payload: raw})
	return err
}

// TaxpayerOption is one engagement the user may pick.
type TaxpayerOption struct {
	EngagementUUID uuid.UUID `json:"engagement_uuid"`
	Title          string    `json:"title"`
}

// Taxpayers searches the engagements the user reaches (the question's
// picker; mobile uses the same list).
func (s *Service) Taxpayers(ctx context.Context, v Viewer, q string) ([]TaxpayerOption, error) {
	return s.taxpayers(ctx, v, q, 20)
}

func (s *Service) taxpayers(ctx context.Context, v Viewer, q string, limit int) ([]TaxpayerOption, error) {
	if limit <= 0 || limit > 20 {
		limit = 20
	}
	if s.d.Workflow == nil {
		return []TaxpayerOption{}, nil
	}
	refs, err := s.d.Workflow.Engagements(ctx, v.copilot(), strings.TrimSpace(q))
	if err != nil {
		return nil, err
	}
	out := make([]TaxpayerOption, 0, min(len(refs), limit))
	for _, r := range refs {
		if len(out) == limit {
			break
		}
		out = append(out, TaxpayerOption{EngagementUUID: r.UUID, Title: r.TaxpayerTitle})
	}
	return out, nil
}

// taxpayerOptions: the chat's taxpayer first, then the user's first ones.
func (s *Service) taxpayerOptions(ctx context.Context, v Viewer, first *uuid.UUID) []Option {
	list, err := s.Taxpayers(ctx, v, "")
	if err != nil {
		s.log.WarnContext(ctx, "asistan_taxpayer_options_failed", "error", err)
		return []Option{}
	}
	out := make([]Option, 0, 6)
	for _, t := range list {
		if first != nil && t.EngagementUUID == *first {
			out = append([]Option{{Value: t.EngagementUUID.String(), Label: t.Title}}, out...)
			continue
		}
		if len(out) < 6 {
			out = append(out, Option{Value: t.EngagementUUID.String(), Label: t.Title})
		}
	}
	return out
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
