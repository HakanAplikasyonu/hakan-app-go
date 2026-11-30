package queue

import (
	"context"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
)

// TaskStatementAutoRequests opens last month's missing bank statement
// requests on days 1–5 for the offices that turned it on (#780, office
// setting bank_statement_auto_request). It runs on QueueMaintenance.
const TaskStatementAutoRequests = "app:bank_statements:auto_requests"

// statementAutoRequestsCron: every six hours. The run itself checks the day
// (1–5, Türkiye time) and never opens a request twice, so repeating it is
// harmless; four runs a day catch an office that turns it on mid-week.
const statementAutoRequestsCron = "@every 6h"

// NewStatementAutoRequestsTask builds the periodic sweep.
func NewStatementAutoRequestsTask() *asynq.Task {
	return asynq.NewTask(TaskStatementAutoRequests, []byte("{}"))
}

// StatementAutoRequestsFunc opens the requests and returns how many it
// opened.
type StatementAutoRequestsFunc func(ctx context.Context) (int, error)

// WithStatementAutoRequests registers the sweep.
func (w *Worker) WithStatementAutoRequests(fn StatementAutoRequestsFunc) *Worker {
	w.mux.HandleFunc(TaskStatementAutoRequests, func(ctx context.Context, _ *asynq.Task) error {
		if fn == nil {
			return nil
		}
		n, err := fn(ctx)
		if n > 0 {
			w.log.Info("statement_auto_requests_opened", "created", n)
		}
		return err
	})
	return w
}

// RegisterStatementAutoRequestsSchedule adds the sweep.
func RegisterStatementAutoRequestsSchedule(scheduler *asynq.Scheduler) error {
	if _, err := scheduler.Register(
		statementAutoRequestsCron, NewStatementAutoRequestsTask(),
		asynq.Queue(QueueMaintenance), asynq.MaxRetry(1),
		asynq.Timeout(20*time.Minute), asynq.Unique(5*time.Hour),
	); err != nil {
		return fmt.Errorf("queue: register statement auto requests: %w", err)
	}
	return nil
}
