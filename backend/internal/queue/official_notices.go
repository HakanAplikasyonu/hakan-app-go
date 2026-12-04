package queue

import (
	"context"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
)

// TaskOfficialNoticeReminders notifies both sides of an e-Tebligat whose last
// day is near (#955). It runs on QueueMaintenance.
const TaskOfficialNoticeReminders = "app:official_notices:reminders"

// officialNoticeRemindersCron: hourly. What was sent is kept per notice, so a
// run only touches the notices whose next reminder is due.
const officialNoticeRemindersCron = "@every 1h"

// NewOfficialNoticeRemindersTask builds the periodic reminder sweep.
func NewOfficialNoticeRemindersTask() *asynq.Task {
	return asynq.NewTask(TaskOfficialNoticeReminders, []byte("{}"))
}

// OfficialNoticeRemindersFunc sends due reminders and returns how many members were
// notified.
type OfficialNoticeRemindersFunc func(ctx context.Context) (int, error)

// WithOfficialNoticeReminders registers the reminder sweep.
func (w *Worker) WithOfficialNoticeReminders(fn OfficialNoticeRemindersFunc) *Worker {
	w.mux.HandleFunc(TaskOfficialNoticeReminders, func(ctx context.Context, _ *asynq.Task) error {
		if fn == nil {
			return nil
		}
		n, err := fn(ctx)
		if n > 0 {
			w.log.Info("official_notice_reminders_sent", "notified", n)
		}
		return err
	})
	return w
}

// RegisterOfficialNoticeRemindersSchedule adds the hourly reminder sweep.
func RegisterOfficialNoticeRemindersSchedule(scheduler *asynq.Scheduler) error {
	if _, err := scheduler.Register(
		officialNoticeRemindersCron, NewOfficialNoticeRemindersTask(),
		asynq.Queue(QueueMaintenance), asynq.MaxRetry(1),
		asynq.Timeout(10*time.Minute), asynq.Unique(55*time.Minute),
	); err != nil {
		return fmt.Errorf("queue: register official notice reminders: %w", err)
	}
	return nil
}
