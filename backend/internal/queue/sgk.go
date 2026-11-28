package queue

import (
	"context"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
)

// TaskSGKCaptchaSweep deletes SGK security code images older than 5 minutes
// and ends their tasks as CAPTCHA_EXPIRED (luca-ajan-sozlesme.md 1.7).
const TaskSGKCaptchaSweep = "app:agenttasks:sgk_captcha_sweep"

// The code waits 5 minutes; a 1-minute sweep keeps the image at most about
// 6 minutes in the database even when nobody looks at the task.
const sgkCaptchaSweepCron = "@every 1m"

// NewSGKCaptchaSweepTask builds the periodic sweep.
func NewSGKCaptchaSweepTask() *asynq.Task {
	return asynq.NewTask(TaskSGKCaptchaSweep, []byte("{}"))
}

// SGKCaptchaSweepFunc expires the late codes and returns how many tasks ended.
type SGKCaptchaSweepFunc func(ctx context.Context) (int, error)

// WithSGKCaptchaSweep registers the sweep.
func (w *Worker) WithSGKCaptchaSweep(fn SGKCaptchaSweepFunc) *Worker {
	w.mux.HandleFunc(TaskSGKCaptchaSweep, func(ctx context.Context, _ *asynq.Task) error {
		if fn == nil {
			return nil
		}
		n, err := fn(ctx)
		if n > 0 {
			w.log.Info("sgk_captcha_expired", "count", n)
		}
		return err
	})
	return w
}

// RegisterSGKCaptchaSweepSchedule adds the 1-minute sweep.
func RegisterSGKCaptchaSweepSchedule(scheduler *asynq.Scheduler) error {
	if _, err := scheduler.Register(
		sgkCaptchaSweepCron, NewSGKCaptchaSweepTask(),
		asynq.Queue(QueueMaintenance), asynq.MaxRetry(1),
		asynq.Timeout(time.Minute), asynq.Unique(50*time.Second),
	); err != nil {
		return fmt.Errorf("queue: register sgk captcha sweep: %w", err)
	}
	return nil
}
