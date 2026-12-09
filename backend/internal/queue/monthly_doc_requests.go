package queue

import (
	"context"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
)

// TaskMonthlyDocAutoRequests opens last month's missing Z report, expense
// and purchase invoice requests on days 1–5 for the offices that turned the
// matching setting on (#780, office settings z_reports_auto_request,
// expenses_auto_request, purchase_invoices_auto_request). It runs on
// QueueMaintenance, next to the bank statement sweep.
const TaskMonthlyDocAutoRequests = "app:doctasks:monthly_auto_requests"

// monthlyDocAutoRequestsCron: every six hours, like the statement sweep. The
// run checks the day (1–5, Türkiye time) and never opens a request twice.
const monthlyDocAutoRequestsCron = "@every 6h"

// NewMonthlyDocAutoRequestsTask builds the periodic sweep.
func NewMonthlyDocAutoRequestsTask() *asynq.Task {
	return asynq.NewTask(TaskMonthlyDocAutoRequests, []byte("{}"))
}

// MonthlyDocAutoRequestsFunc opens the requests and returns how many it
// opened.
type MonthlyDocAutoRequestsFunc func(ctx context.Context) (int, error)

// WithMonthlyDocAutoRequests registers the sweep.
func (w *Worker) WithMonthlyDocAutoRequests(fn MonthlyDocAutoRequestsFunc) *Worker {
	w.mux.HandleFunc(TaskMonthlyDocAutoRequests, func(ctx context.Context, _ *asynq.Task) error {
		if fn == nil {
			return nil
		}
		n, err := fn(ctx)
		if n > 0 {
			w.log.Info("monthly_doc_auto_requests_opened", "created", n)
		}
		return err
	})
	return w
}

// RegisterMonthlyDocAutoRequestsSchedule adds the sweep.
func RegisterMonthlyDocAutoRequestsSchedule(scheduler *asynq.Scheduler) error {
	if _, err := scheduler.Register(
		monthlyDocAutoRequestsCron, NewMonthlyDocAutoRequestsTask(),
		asynq.Queue(QueueMaintenance), asynq.MaxRetry(1),
		asynq.Timeout(20*time.Minute), asynq.Unique(5*time.Hour),
	); err != nil {
		return fmt.Errorf("queue: register monthly doc auto requests: %w", err)
	}
	return nil
}
