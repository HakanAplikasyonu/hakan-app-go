package queue

import (
	"context"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
)

// TaskEDefterWarnings refreshes the e-defter berat deadline warnings of
// every office (#1167, EDEFTER_BERAT_MISSING).
const TaskEDefterWarnings = "app:warnings:edefter_berat_sweep"

// edefterWarningsCron: deadlines are whole days and every upload refreshes
// its engagement at once; every six hours covers the day boundary.
const edefterWarningsCron = "@every 6h"

// NewEDefterWarningsTask builds the periodic sweep.
func NewEDefterWarningsTask() *asynq.Task {
	return asynq.NewTask(TaskEDefterWarnings, []byte("{}"))
}

// EDefterWarningsFunc runs the sweep and returns how many warnings opened.
type EDefterWarningsFunc func(ctx context.Context) (int, error)

// WithEDefterWarnings registers the sweep.
func (w *Worker) WithEDefterWarnings(fn EDefterWarningsFunc) *Worker {
	w.mux.HandleFunc(TaskEDefterWarnings, func(ctx context.Context, _ *asynq.Task) error {
		if fn == nil {
			return nil
		}
		n, err := fn(ctx)
		if n > 0 {
			w.log.Info("edefter_warnings_opened", "count", n)
		}
		return err
	})
	return w
}

// RegisterEDefterWarningsSchedule adds the sweep to the scheduler.
func RegisterEDefterWarningsSchedule(scheduler *asynq.Scheduler) error {
	if _, err := scheduler.Register(
		edefterWarningsCron, NewEDefterWarningsTask(),
		asynq.Queue(QueueMaintenance), asynq.MaxRetry(1),
		asynq.Timeout(20*time.Minute), asynq.Unique(5*time.Hour),
	); err != nil {
		return fmt.Errorf("queue: register e-defter warnings: %w", err)
	}
	return nil
}
