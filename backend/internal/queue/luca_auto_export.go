package queue

import (
	"context"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
)

// TaskLucaAutoExportSweep opens the background Luca exports (Luca aktarım
// akışı tasarımı, 7): for a taxpayer whose "Onaylanan belgeleri Luca'ya
// kendiliğinden aktar" setting is on, with the office's helper online and
// new approved documents, an approved export passes the server pre-check.
const TaskLucaAutoExportSweep = "app:agenttasks:luca_auto_export"

// At most every 5 minutes (tasarım: sıklık en fazla 5 dakikada bir).
const lucaAutoExportSweepCron = "@every 5m"

// NewLucaAutoExportSweepTask builds the periodic sweep.
func NewLucaAutoExportSweepTask() *asynq.Task {
	return asynq.NewTask(TaskLucaAutoExportSweep, []byte("{}"))
}

// LucaAutoExportSweepFunc opens the auto exports and returns how many opened.
type LucaAutoExportSweepFunc func(ctx context.Context) (int, error)

// WithLucaAutoExportSweep registers the sweep.
func (w *Worker) WithLucaAutoExportSweep(fn LucaAutoExportSweepFunc) *Worker {
	w.mux.HandleFunc(TaskLucaAutoExportSweep, func(ctx context.Context, _ *asynq.Task) error {
		if fn == nil {
			return nil
		}
		n, err := fn(ctx)
		if n > 0 {
			w.log.Info("luca_auto_exports_opened", "count", n)
		}
		return err
	})
	return w
}

// RegisterLucaAutoExportSweepSchedule adds the 5-minute sweep.
func RegisterLucaAutoExportSweepSchedule(scheduler *asynq.Scheduler) error {
	if _, err := scheduler.Register(
		lucaAutoExportSweepCron, NewLucaAutoExportSweepTask(),
		asynq.Queue(QueueMaintenance), asynq.MaxRetry(1),
		asynq.Timeout(2*time.Minute), asynq.Unique(4*time.Minute),
	); err != nil {
		return fmt.Errorf("queue: register luca auto export sweep: %w", err)
	}
	return nil
}
