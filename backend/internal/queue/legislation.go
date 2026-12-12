package queue

import (
	"context"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
)

// TaskLegislationFetch reads the Resmî Gazete daily index (#1167).
const TaskLegislationFetch = "app:legislation:fetch"

// The issue appears around midnight and is sometimes completed (mükerrer)
// in the morning: every 30 minutes from 00:00 to 09:59 Istanbul, then
// hourly. Items are stored once, so a rerun changes nothing.
const (
	legislationNightCron = "CRON_TZ=Europe/Istanbul */30 0-9 * * *"
	legislationDayCron   = "CRON_TZ=Europe/Istanbul 0 10-23 * * *"
)

// NewLegislationFetchTask builds the fetch.
func NewLegislationFetchTask() *asynq.Task {
	return asynq.NewTask(TaskLegislationFetch, []byte("{}"))
}

// WithLegislation registers the fetch (HTTP calls, no office: the items
// are platform-wide). A network failure is logged and the task ends
// without a retry: the next run tries again.
func (w *Worker) WithLegislation(fetch func(ctx context.Context) (int, error)) *Worker {
	w.mux.HandleFunc(TaskLegislationFetch, func(ctx context.Context, _ *asynq.Task) error {
		if fetch == nil {
			return nil
		}
		n, err := fetch(ctx)
		if err != nil {
			w.log.Warn("legislation_fetch_failed", "stored", n, "error", err)
		} else if n > 0 {
			w.log.Info("legislation_fetched", "items", n)
		}
		return nil
	})
	return w
}

// RegisterLegislationSchedule adds the fetch to the scheduler.
func RegisterLegislationSchedule(scheduler *asynq.Scheduler) error {
	for _, cron := range []string{legislationNightCron, legislationDayCron} {
		if _, err := scheduler.Register(
			cron, NewLegislationFetchTask(),
			asynq.Queue(QueueMaintenance), asynq.MaxRetry(0),
			asynq.Timeout(5*time.Minute), asynq.Unique(20*time.Minute),
		); err != nil {
			return fmt.Errorf("queue: register legislation fetch: %w", err)
		}
	}
	return nil
}
