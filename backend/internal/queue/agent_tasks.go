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
const TaskStaleAgentTasksSweep = "app:agenttasks:stale_sweep"

// The helper reports every 20 s and a task ends after 30 silent minutes; a
// 5-minute sweep ends it at most about 35 minutes after the last report.
const staleAgentTasksSweepCron = "@every 5m"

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

// RegisterStaleAgentTasksSweepSchedule adds the 5-minute sweep.
func RegisterStaleAgentTasksSweepSchedule(scheduler *asynq.Scheduler) error {
	if _, err := scheduler.Register(
		staleAgentTasksSweepCron, NewStaleAgentTasksSweepTask(),
		asynq.Queue(QueueMaintenance), asynq.MaxRetry(1),
		asynq.Timeout(time.Minute), asynq.Unique(4*time.Minute),
	); err != nil {
		return fmt.Errorf("queue: register stale agent tasks sweep: %w", err)
	}
	return nil
}
