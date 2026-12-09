package doctasks

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/communication"
)

// TestRemindNow ("Şimdi hatırlat"): one reminder goes out now; a second one
// within 24 hours is refused; after a day it goes again; a closed task is
// refused. With channels the reminder is a record in the communication
// history.
func TestRemindNow(t *testing.T) {
	w := setupWorld(t)
	ctx := context.Background()

	task, err := w.svc.CreateRequest(ctx, w.scope, 0, RequestInput{Title: "Kasım banka ekstresi", DueDate: "2026-11-20"})
	if err != nil {
		t.Fatal(err)
	}
	before := w.notif.count(TemplateReminder)
	got, err := w.svc.Remind(ctx, w.scope, 0, task.UUID)
	if err != nil {
		t.Fatal(err)
	}
	if got.LastRemindedAt == nil || got.ReminderCount == nil || *got.ReminderCount != 1 {
		t.Fatalf("reminded: %+v", got)
	}
	// Ofis kanalları kullanmıyor: uygulama + e-posta hatırlatma bildirimi.
	if n := w.notif.count(TemplateReminder); n != before+1 {
		t.Fatalf("reminder notifications = %d, want %d", n, before+1)
	}

	// 24 saat dolmadan ikincisi reddedilir, bildirim gitmez.
	later := w.clock.Add(23 * time.Hour)
	w.clock = &later
	if _, err := w.svc.Remind(ctx, w.scope, 0, task.UUID); !errors.Is(err, ErrRemindedToday) {
		t.Fatalf("second remind: %v", err)
	}
	if n := w.notif.count(TemplateReminder); n != before+1 {
		t.Fatalf("guarded remind notified: %d", n)
	}

	// Bir gün sonra yeniden gider.
	next := w.clock.Add(2 * time.Hour)
	w.clock = &next
	again, err := w.svc.Remind(ctx, w.scope, 0, task.UUID)
	if err != nil || *again.ReminderCount != 2 {
		t.Fatalf("remind after a day: %+v %v", again, err)
	}

	// Kapalı istek hatırlatılmaz.
	if _, err := w.svc.Cancel(ctx, w.scope, task.UUID, 0, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Remind(ctx, w.scope, 0, task.UUID); !errors.Is(err, ErrClosed) {
		t.Fatalf("closed remind: %v", err)
	}
}

// TestRemindAll: every open request of the taxpayer is reminded once; one
// reminded within the last day is skipped.
func TestRemindAll(t *testing.T) {
	w := setupWorld(t)
	ctx := context.Background()
	if err := w.d.Pool.QueryRow(ctx, `SELECT uuid FROM engagements WHERE id = $1`, w.scope.ID).Scan(&w.scope.UUID); err != nil {
		t.Fatal(err)
	}
	w.svc.WithChannels(CommunicationChannels{Svc: communication.NewService(w.d.Pool, nil, communication.Options{})})

	first, err := w.svc.CreateRequest(ctx, w.scope, 0, RequestInput{Title: "Z raporları", DueDate: "2026-11-20", Channels: []string{"push"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.CreateRequest(ctx, w.scope, 0, RequestInput{Title: "Masraf fişleri", DueDate: "2026-11-20", Channels: []string{"push"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Remind(ctx, w.scope, 0, first.UUID); err != nil {
		t.Fatal(err)
	}
	var records int
	if err := w.d.Pool.QueryRow(ctx, `SELECT count(*) FROM push_messages WHERE organization_id = $1 AND source_rule = $2 AND source_ref = $3`,
		w.scope.OrganizationID, SourceReminder, first.UUID.String()).Scan(&records); err != nil {
		t.Fatal(err)
	}
	if records != 1 {
		t.Fatalf("reminder push records = %d", records)
	}

	res, err := w.svc.RemindAll(ctx, w.scope, 0)
	if err != nil {
		t.Fatal(err)
	}
	if res.Reminded != 1 || res.Skipped != 1 {
		t.Fatalf("remind all: %+v", res)
	}
	res, err = w.svc.RemindAll(ctx, w.scope, 0)
	if err != nil || res.Reminded != 0 || res.Skipped != 2 {
		t.Fatalf("remind all again: %+v %v", res, err)
	}
}

func TestLastReminded(t *testing.T) {
	t.Parallel()
	a := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	b := a.Add(time.Hour)
	if lastReminded(Task{}) != nil {
		t.Fatal("never reminded")
	}
	if got := lastReminded(Task{LastRemindedAt: &a, ChannelRemindedAt: &b}); !got.Equal(b) {
		t.Fatalf("got %v", got)
	}
	if got := lastReminded(Task{LastRemindedAt: &b, ChannelRemindedAt: &a}); !got.Equal(b) {
		t.Fatalf("got %v", got)
	}
}
