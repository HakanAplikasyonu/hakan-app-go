package queue

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

// TaskAccountSuggest proposes account codes for invoices just stored by any
// ingestion path (#319, #1167), or for an engagement's invoices that never
// had a suggestion (backfill). It runs on QueueImports.
const TaskAccountSuggest = "app:accountrules:suggest"

// AccountSuggestPayload names the engagement and its new invoices. Without
// an engagement the taxpayer's active one is used. Backfill: the
// engagement's invoices awaiting a suggestion instead of Invoices.
type AccountSuggestPayload struct {
	OrganizationID int64       `json:"organization_id"`
	EngagementID   int64       `json:"engagement_id"`
	TaxpayerID     int64       `json:"taxpayer_id"`
	Invoices       []uuid.UUID `json:"invoices"`
	Backfill       bool        `json:"backfill,omitempty"`
}

// NewAccountSuggestTask builds the task.
func NewAccountSuggestTask(p AccountSuggestPayload) (*asynq.Task, error) {
	body, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("queue: marshal account suggest: %w", err)
	}
	return asynq.NewTask(TaskAccountSuggest, body), nil
}

// WithAccountSuggest registers the account suggestion runner.
func (w *Worker) WithAccountSuggest(fn func(ctx context.Context, p AccountSuggestPayload) error) *Worker {
	w.mux.HandleFunc(TaskAccountSuggest, func(ctx context.Context, task *asynq.Task) error {
		var p AccountSuggestPayload
		if err := json.Unmarshal(task.Payload(), &p); err != nil {
			return fmt.Errorf("queue: unmarshal account suggest: %w", err)
		}
		return fn(ctx, p)
	})
	return w
}
