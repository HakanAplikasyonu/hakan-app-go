// Package asistan is HAKAN Asistan (#1167): one chat for the office. The
// müşavir drops every file the taxpayer sent into it and the server routes
// each one by its content to the intake the office uses by hand (receipt
// capture for Z reports and expense / fuel receipts, the statement intake,
// the e-invoice UBL upload, the Luca payroll and trial balance imports); a
// file whose taxpayer or kind is unclear makes the chat ask one short
// question. Typed questions are answered with a small set of tools over the
// office's data (an AI provider when configured, keyword rules without
// one). Writes are only proposed: an action card runs the existing service
// with the user's own permissions after the user confirms it.
//
// The API is plain REST (multipart upload, JSON conversation) with an
// optional SSE stream on the message endpoint, so the web drawer and the
// mobile office app share it unchanged.
package asistan

import (
	"time"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/agents/documents"
)

// Message roles.
const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleFile      = "file"
)

// Planners of an assistant answer.
const (
	PlannerAI    = "ai"
	PlannerRules = "rules"
)

// Screens a link points at; clients map them to their own routes.
const (
	ScreenMonth        = "month"
	ScreenExpenses     = "expenses"
	ScreenZReports     = "z_reports"
	ScreenBank         = "bank"
	ScreenInvoices     = "invoices"
	ScreenPayroll      = "payroll"
	ScreenTrialBalance = "trial_balance"
	ScreenAccountPlan  = "account_plan"
	ScreenDocuments    = "documents"
	ScreenReport       = "report"
	ScreenForeign      = "foreign_invoices"
	ScreenAgentDocs    = "agent_documents"
)

// Link opens a screen of the office app.
type Link struct {
	Screen         string     `json:"screen"`
	EngagementUUID *uuid.UUID `json:"engagement_uuid,omitempty"`
	Period         string     `json:"period,omitempty"`
	Label          string     `json:"label"`
}

// Question is what the chat asks about a file.
const (
	AskTaxpayer = "taxpayer"
	AskKind     = "kind"
	AskPeriod   = "period"
)

// Option is one answer button of a question.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// FileQuestion asks the user one thing about a waiting file.
type FileQuestion struct {
	Code    string   `json:"code"`
	Text    string   `json:"text"`
	Options []Option `json:"options"`
}

// File states of a card (client-side states such as uploading come before).
const (
	FileImported   = "imported"
	FileNeedsMatch = "needs_match"
	FileFailed     = "failed"
	FileDismissed  = "dismissed"
	FileDuplicate  = "duplicate"
)

// FileCard is one routed file of the chat.
type FileCard struct {
	// UUID is the routed document (agent_documents.uuid).
	UUID     uuid.UUID `json:"uuid"`
	FileName string    `json:"file_name"`
	Size     int64     `json:"size_bytes"`
	// Kind: receipt | bank_statement | e_invoice | payroll | trial_balance
	// | account_plan | foreign_invoice | unknown. Category is the line the
	// summary counts: z_report, expense, fuel, purchase_invoice, receipt,
	// bank_statement, e_invoice, e_archive, payroll, trial_balance,
	// account_plan, foreign_invoice, unknown.
	Kind     string `json:"kind"`
	Category string `json:"category"`
	// State: imported | needs_match | failed | dismissed | duplicate.
	State string `json:"state"`
	// Title is the card's line: "Z raporu · Atlas Gıda · Ekim 2026".
	Title string `json:"title"`
	// Note: what happened ("48 hareket aktarıldı", the reason it waits).
	Note           string        `json:"note"`
	EngagementUUID *uuid.UUID    `json:"engagement_uuid"`
	TaxpayerTitle  string        `json:"taxpayer_title"`
	Period         *string       `json:"period"`
	ResultUUID     *uuid.UUID    `json:"result_uuid"`
	Link           *Link         `json:"link"`
	Question       *FileQuestion `json:"question"`
	// Count is how many records the file made (bank movements, invoices).
	Count   int               `json:"count"`
	Detail  *documents.Detail `json:"detail"`
	Batch   string            `json:"batch"`
	Message uuid.UUID         `json:"message_uuid"`
}

// Card types of an assistant answer.
const (
	CardStats   = "stats"
	CardList    = "list"
	CardAction  = "action"
	CardChoices = "choices"
)

// StatItem is one number of a stats card.
type StatItem struct {
	Label string `json:"label"`
	Value string `json:"value"`
	// Tone: neutral | good | warn | bad.
	Tone string `json:"tone"`
}

// ListItem is one row of a list card.
type ListItem struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Value    string `json:"value"`
	Link     *Link  `json:"link"`
}

// ChoiceOption is a button that sends a message.
type ChoiceOption struct {
	Label string `json:"label"`
	Send  string `json:"send"`
}

// Card is a block of an assistant answer.
type Card struct {
	Type    string         `json:"type"`
	Title   string         `json:"title"`
	Stats   []StatItem     `json:"stats,omitempty"`
	Items   []ListItem     `json:"items,omitempty"`
	More    int            `json:"more,omitempty"`
	Options []ChoiceOption `json:"options,omitempty"`
	Action  *ActionView    `json:"action,omitempty"`
	Link    *Link          `json:"link,omitempty"`
}

// Action kinds and statuses (asistan_actions).
const (
	ActionCodeExpenses     = "code_expenses"
	ActionRequestDocuments = "request_documents"

	ActionPending   = "pending"
	ActionDone      = "done"
	ActionFailed    = "failed"
	ActionCancelled = "cancelled"
)

// ActionView is a confirm card: what will be written once confirmed.
type ActionView struct {
	UUID           uuid.UUID  `json:"uuid"`
	Kind           string     `json:"kind"`
	Status         string     `json:"status"`
	Title          string     `json:"title"`
	Summary        string     `json:"summary"`
	Items          []ListItem `json:"items"`
	Count          int        `json:"count"`
	ConfirmLabel   string     `json:"confirm_label"`
	EngagementUUID uuid.UUID  `json:"engagement_uuid"`
	TaxpayerTitle  string     `json:"taxpayer_title"`
	Period         string     `json:"period"`
	// Result is the outcome sentence once decided.
	Result string `json:"result"`
	Link   *Link  `json:"link"`
}

// Message is one line of the conversation.
type Message struct {
	UUID      uuid.UUID `json:"uuid"`
	Role      string    `json:"role"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
	// Batch groups the files of one drop.
	Batch       string    `json:"batch,omitempty"`
	File        *FileCard `json:"file,omitempty"`
	Cards       []Card    `json:"cards"`
	Suggestions []string  `json:"suggestions"`
	// Planner of an assistant answer: ai | rules.
	Planner string `json:"planner,omitempty"`
}

// payload is what asistan_messages.payload holds.
type payload struct {
	File        *FileCard `json:"file,omitempty"`
	Cards       []Card    `json:"cards,omitempty"`
	Suggestions []string  `json:"suggestions,omitempty"`
	Planner     string    `json:"planner,omitempty"`
}

// Conversation is the user's chat.
type Conversation struct {
	Items []Message `json:"items"`
	// AI: answers come from the AI provider (else keyword rules).
	AI bool `json:"ai"`
	// Suggestions are the starter questions.
	Suggestions []string `json:"suggestions"`
}

// UploadResult is what one dropped file became (a ZIP: several files).
type UploadResult struct {
	Items []FileCard `json:"items"`
}
