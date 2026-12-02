package queue

import (
	"context"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
)

// TaskStaleAgentTasksSweep ends desktop helper tasks whose agent stopped
// reporting (desktop audit K5): a task left by a closed or crashed
// computer does not stay open forever and block the office's other tasks.
// It also ends queued tasks the helper did not take ("Yardımcı almadı").
const TaskStaleAgentTasksSweep = "app:agenttasks:stale_sweep"

// The helper reports every 20 s; a task ends after 15 minutes without
// progress, a queued task the helper did not take after 10 minutes. A
// 1-minute sweep keeps both close to their limit.
const staleAgentTasksSweepCron = "@every 1m"

// NewStaleAgentTasksSweepTask builds the periodic sweep.
func NewStaleAgentTasksSweepTask() *asynq.Task {
	return asynq.NewTask(TaskStaleAgentTasksSweep, []byte("{}"))
}

// StaleAgentTasksSweepFunc ends the silent tasks and returns how many ended.
type StaleAgentTasksSweepFunc func(ctx context.Context) (int, error)

// WithStaleAgentTasksSweep registers the sweep.
func (w *Worker) WithStaleAgentTasksSweep(fn StaleAgentTasksSweepFunc) *Worker {
	w.mux.HandleFunc(TaskStaleAgentTasksSweep, func(ctx context.Context, _ *asynq.Task) error {
		if fn == nil {
			return nil
		}
		n, err := fn(ctx)
		if n > 0 {
			w.log.Info("agent_tasks_stale_ended", "count", n)
		}
		return err
	})
	return w
}

// RegisterStaleAgentTasksSweepSchedule adds the 1-minute sweep.
func RegisterStaleAgentTasksSweepSchedule(scheduler *asynq.Scheduler) error {
	if _, err := scheduler.Register(
		staleAgentTasksSweepCron, NewStaleAgentTasksSweepTask(),
		asynq.Queue(QueueMaintenance), asynq.MaxRetry(1),
		asynq.Timeout(time.Minute), asynq.Unique(50*time.Second),
	); err != nil {
		return fmt.Errorf("queue: register stale agent tasks sweep: %w", err)
	}
	return nil
}
