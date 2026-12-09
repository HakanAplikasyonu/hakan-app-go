package doctasks

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// "Şimdi hatırlat": the office reminds the taxpayer of an open request by
// hand, from the task row or for every open request of a taxpayer on the
// document collection page. Unlike /send (10 minute cooldown, channels only)
// it works with the office setting off too and goes out at most once a day
// per task, so a busy month never floods the taxpayer.

// remindCooldown is the least time between two reminders of one task
// (manual, scheduled or backoff).
const remindCooldown = 24 * time.Hour

// ErrRemindedToday: the task was reminded within the last 24 hours.
var ErrRemindedToday = errors.New("doctasks: reminded within the last 24 hours")

// RemindAllResult is what POST .../document-tasks/remind did.
type RemindAllResult struct {
	// Reminded: open requests reminded now.
	Reminded int `json:"reminded"`
	// Skipped: open requests already reminded within the last 24 hours.
	Skipped int `json:"skipped"`
}

// lastReminded is the latest reminder of t on any path.
func lastReminded(t Task) *time.Time {
	last := t.LastRemindedAt
	if c := t.ChannelRemindedAt; c != nil && (last == nil || c.After(*last)) {
		last = c
	}
	return last
}

func (s *Service) remindedToday(t Task) bool {
	last := lastReminded(t)
	return last != nil && s.now().Sub(*last) < remindCooldown
}

// Remind sends one reminder of an open task now: on the task's channels
// (push when it has none) when the office uses channels, otherwise as the
// in-app + e-mail reminder notification. A task reminded within the last
// 24 hours is refused with ErrRemindedToday.
func (s *Service) Remind(ctx context.Context, scope engagementctx.Scope, actorID int64, id uuid.UUID) (Task, error) {
	t, err := s.Get(ctx, scope, id)
	if err != nil {
		return Task{}, err
	}
	if t.Status != StatusOpen {
		return t, ErrClosed
	}
	if s.remindedToday(t) {
		return t, ErrRemindedToday
	}
	sent, err := s.remind(ctx, scope, actorID, t)
	if err != nil {
		return Task{}, err
	}
	out, err := s.Get(ctx, scope, id)
	if err != nil {
		return Task{}, err
	}
	out.Deliveries = mergeDeliveries(out.Deliveries, sent)
	return out, nil
}

// RemindAll reminds every open document request of the engagement that was
// not reminded within the last 24 hours. Several due requests go out as one
// message per channel listing them all, so the taxpayer gets one SMS or
// e-mail instead of one per request.
func (s *Service) RemindAll(ctx context.Context, scope engagementctx.Scope, actorID int64) (RemindAllResult, error) {
	var res RemindAllResult
	open, err := s.OpenRequests(ctx, scope)
	if err != nil {
		return res, err
	}
	due := make([]Task, 0, len(open))
	for _, t := range open {
		if s.remindedToday(t) {
			res.Skipped++
			continue
		}
		due = append(due, t)
	}
	switch {
	case len(due) == 0:
		return res, nil
	case len(due) == 1:
		if _, err := s.remind(ctx, scope, actorID, due[0]); err != nil {
			return res, err
		}
		res.Reminded = 1
		return res, nil
	}
	if s.channelsOn(ctx, scope.OrganizationID) {
		s.sendChannels(ctx, scope, actorID, combineTasks(due), unionChannels(due), true)
	} else {
		s.notifyMembers(ctx, TemplateReminder, scope.OrganizationID, scope.TaxpayerID, len(due), "")
	}
	for _, t := range due {
		if _, err := s.q.MarkDocumentTaskChannelReminded(ctx, db.MarkDocumentTaskChannelRemindedParams{
			Now: ts(s.now()), OrganizationID: scope.OrganizationID, EngagementID: scope.ID, ID: t.id,
		}); err != nil {
			return res, fmt.Errorf("doctasks: mark reminded: %w", err)
		}
		res.Reminded++
	}
	return res, nil
}

// combineTasks is the one message standing for several due requests: their
// titles in one line and the earliest due date. It keeps the first request's
// identity for the delivery records.
func combineTasks(due []Task) Task {
	c := due[0]
	titles := make([]string, 0, len(due))
	for _, t := range due {
		titles = append(titles, taskTitle(t))
		if t.DueAt.Before(c.DueAt) {
			c.DueAt = t.DueAt
		}
	}
	c.Title = fmt.Sprintf("%d belge (%s)", len(due), strings.Join(titles, ", "))
	c.Note = ""
	c.combined = true
	return c
}

// unionChannels is every channel any of the requests uses, push when none.
func unionChannels(due []Task) []string {
	var out []string
	for _, t := range due {
		for _, c := range t.Channels {
			if !slices.Contains(out, c) {
				out = append(out, c)
			}
		}
	}
	if len(out) == 0 {
		out = []string{ChannelPush}
	}
	return out
}

// remind sends the reminder of t and records it on the task.
func (s *Service) remind(ctx context.Context, scope engagementctx.Scope, actorID int64, t Task) ([]ChannelDelivery, error) {
	var sent []ChannelDelivery
	if s.channelsOn(ctx, scope.OrganizationID) {
		channels := t.Channels
		if len(channels) == 0 {
			channels = []string{ChannelPush}
		}
		sent = s.sendChannels(ctx, scope, actorID, t, channels, true)
	} else {
		s.notifyMembers(ctx, TemplateReminder, scope.OrganizationID, scope.TaxpayerID, 1, t.UUID.String())
	}
	if _, err := s.q.MarkDocumentTaskChannelReminded(ctx, db.MarkDocumentTaskChannelRemindedParams{
		Now: ts(s.now()), OrganizationID: scope.OrganizationID, EngagementID: scope.ID, ID: t.id,
	}); err != nil {
		return nil, fmt.Errorf("doctasks: mark reminded: %w", err)
	}
	return sent, nil
}
