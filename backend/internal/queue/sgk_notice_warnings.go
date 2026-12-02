package queue

import (
	"context"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
)

// TaskSgkNoticeWarnings refreshes the SGK işe giriş / işten çıkış
// bildirgesi deadline warnings of every office (denetim-sgk A2,
// SGK_NOTICE_DUE_SOON / SGK_NOTICE_OVERDUE / SGK_EXIT_NOTICE_MISSING).
const TaskSgkNoticeWarnings = "app:warnings:sgk_notice_sweep"

// sgkNoticeWarningsCron: deadlines are whole days and every notice write
// refreshes its engagement at once; hourly is enough for the day boundary
// and for exit dates written by a payroll import.
const sgkNoticeWarningsCron = "@every 1h"

// NewSgkNoticeWarningsTask builds the periodic sweep.
func NewSgkNoticeWarningsTask() *asynq.Task {
	return asynq.NewTask(TaskSgkNoticeWarnings, []byte("{}"))
}

// SgkNoticeWarningsFunc runs the sweep and returns how many warnings opened.
type SgkNoticeWarningsFunc func(ctx context.Context) (int, error)

// WithSgkNoticeWarnings registers the sweep.
func (w *Worker) WithSgkNoticeWarnings(fn SgkNoticeWarningsFunc) *Worker {
	w.mux.HandleFunc(TaskSgkNoticeWarnings, func(ctx context.Context, _ *asynq.Task) error {
		if fn == nil {
			return nil
		}
		n, err := fn(ctx)
		if n > 0 {
			w.log.Info("sgk_notice_warnings_opened", "count", n)
		}
		return err
	})
	return w
}

// RegisterSgkNoticeWarningsSchedule adds the sweep to the scheduler.
func RegisterSgkNoticeWarningsSchedule(scheduler *asynq.Scheduler) error {
	if _, err := scheduler.Register(
		sgkNoticeWarningsCron, NewSgkNoticeWarningsTask(),
		asynq.Queue(QueueMaintenance), asynq.MaxRetry(1),
		asynq.Timeout(10*time.Minute), asynq.Unique(55*time.Minute),
	); err != nil {
		return fmt.Errorf("queue: register sgk notice warnings: %w", err)
	}
	return nil
}
