package officialnotices

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	notifmodel "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/notifications/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/events"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

// Notification template / source event codes (seeded with the table).
const (
	TemplateRecorded = events.OfficialNoticesRecorded
	TemplateDue      = events.OfficialNoticesDue
)

// Reminders go out in the daytime only: the in-app row is also a phone push.
const (
	firstHour = 9
	lastHour  = 20
)

// reminderBatch caps one run; the next hourly run continues.
const reminderBatch = 500

// message is one notice to tell people about.
type message struct {
	template       string
	organizationID int64
	taxpayerID     int64
	uuid           uuid.UUID
	institution    string
	subject        string
	servedOn       string
	dueOn          *string
}

func trDate(isoDay string) string {
	d, err := time.Parse(time.DateOnly, isoDay)
	if err != nil {
		return isoDay
	}
	return d.Format("02.01.2006")
}

// send tells users about m; link is where they open the notice.
func (s *Service) send(ctx context.Context, m message, names db.GetDocumentTaskNotifyNamesRow, users []int64, link string) int {
	vars := map[string]string{
		"org_name": names.OrganizationName, "taxpayer_name": names.TaxpayerTitle,
		"institution": m.institution, "subject": m.subject, "served_on": trDate(m.servedOn), "link": link,
		"due_on": "", "due_text_tr": "Son gün girilmedi.", "due_text_en": "No deadline was entered.",
	}
	if m.dueOn != nil {
		d := trDate(*m.dueOn)
		vars["due_on"] = d
		vars["due_text_tr"] = "Cevap ya da dava için son gün: " + d + "."
		vars["due_text_en"] = "Last day to answer or sue: " + d + "."
	}
	sent := 0
	for _, id := range users {
		org, user := m.organizationID, id
		err := database.BestEffort(ctx, "official_notice_notification", func(ctx context.Context) error {
			_, err := s.notifier.Enqueue(ctx, notifmodel.EnqueueInput{
				OrganizationID: &org, UserID: &user,
				Channels:     []string{notifmodel.ChannelInapp, notifmodel.ChannelEmail},
				TemplateCode: m.template, SourceEvent: m.template, ActionURL: &link,
				TemplateVars: vars,
				Payload: map[string]any{
					"kind": "official_notice", "notice_uuid": m.uuid.String(),
					"taxpayer_uuid": names.TaxpayerUuid.String(), "organization_slug": names.OrganizationSlug,
				},
			})
			return err
		})
		if err == nil {
			sent++
		}
	}
	return sent
}

func (s *Service) taxpayerLink(names db.GetDocumentTaskNotifyNamesRow, id uuid.UUID) string {
	return s.frontendURL + "/m/" + names.TaxpayerUuid.String() + "/official-notices?notice=" + id.String()
}

func (s *Service) officeLink(names db.GetDocumentTaskNotifyNamesRow, engagement, id uuid.UUID) string {
	return s.frontendURL + "/t/" + names.OrganizationSlug + "/official-notices?engagement=" + engagement.String() + "&notice=" + id.String()
}

// notifyRecorded tells the side that did not enter the notice. A failure is
// logged; the record stays.
func (s *Service) notifyRecorded(ctx context.Context, taxpayerID int64, n Notice) {
	if s.notifier == nil {
		return
	}
	eng, err := s.q.GetActiveEngagementForTaxpayer(ctx, taxpayerID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			s.log.Warn("official_notice_engagement_failed", "error", err, "taxpayer_id", taxpayerID)
		}
		return
	}
	m := message{
		template: TemplateRecorded, organizationID: eng.OrganizationID, taxpayerID: taxpayerID, uuid: n.UUID,
		institution: n.Institution, subject: n.Subject, servedOn: n.ServedOn, dueOn: n.DueOn,
	}
	// Who to tell is read outside the caller's row level security scope: the
	// mükellef does not see the office's members. Separate connection.
	var (
		users []int64
		names db.GetDocumentTaskNotifyNamesRow
	)
	err = rls.System(detached(ctx), s.db, "officialnotices: who to tell about a new notice", func(sctx context.Context, _ pgx.Tx) error {
		var err error
		if n.EnteredBy == ByTaxpayer {
			users, err = s.q.ListOfficialNoticeOfficeRecipients(sctx, db.ListOfficialNoticeOfficeRecipientsParams{
				OrganizationID: eng.OrganizationID, EngagementID: eng.ID,
			})
		} else {
			users, err = s.q.ListDocumentTaskRecipients(sctx, taxpayerID)
		}
		if err != nil || len(users) == 0 {
			return err
		}
		names, err = s.q.GetDocumentTaskNotifyNames(sctx, db.GetDocumentTaskNotifyNamesParams{OrganizationID: eng.OrganizationID, TaxpayerID: taxpayerID})
		return err
	})
	if err != nil {
		s.log.Warn("official_notice_recipients_failed", "error", err, "taxpayer_id", taxpayerID)
		return
	}
	link := s.taxpayerLink(names, n.UUID)
	if n.EnteredBy == ByTaxpayer {
		link = s.officeLink(names, eng.Uuid, n.UUID)
	}
	// The notifications are the office's rows (#307).
	if err := rls.ForOffice(ctx, eng.OrganizationID, taxpayerID, func(ctx context.Context) error {
		s.send(ctx, m, names, users, link)
		return nil
	}); err != nil {
		s.log.Warn("official_notice_notify_failed", "error", err, "taxpayer_id", taxpayerID)
	}
}

// SendReminders tells the mükellef's members and the office before the last
// day: 7, 3 and 1 days before, each once per last day. It is the scheduled
// job's entry point and scans every office, so the caller runs it as the
// system. Outside the daytime it does nothing.
func (s *Service) SendReminders(ctx context.Context) (int, error) {
	now := s.now()
	if h := now.In(istanbul).Hour(); s.notifier == nil || h < firstHour || h >= lastHour {
		return 0, nil
	}
	day := today(now)
	rows, err := s.q.ListDueOfficialNotices(ctx, db.ListDueOfficialNoticesParams{
		Today: pgDate(day), Until: pgDate(day.AddDate(0, 0, reminderDays[len(reminderDays)-1])), Lim: reminderBatch,
	})
	if err != nil {
		return 0, fmt.Errorf("officialnotices: due notices: %w", err)
	}
	sent := 0
	for _, r := range rows {
		step, ok := reminderStep(daysBetween(day, r.DueOn.Time))
		if !ok {
			continue
		}
		// Written first: whoever inserts the row sends the reminder.
		n, err := s.q.InsertOfficialNoticeReminder(ctx, db.InsertOfficialNoticeReminderParams{
			TaxpayerID: r.TaxpayerID, NoticeID: r.ID, DueOn: r.DueOn, DaysBefore: int16(step), //nolint:gosec // 1, 3 or 7
		})
		if err != nil {
			return sent, fmt.Errorf("officialnotices: mark reminder: %w", err)
		}
		if n == 0 {
			continue
		}
		names, err := s.q.GetDocumentTaskNotifyNames(ctx, db.GetDocumentTaskNotifyNamesParams{OrganizationID: r.OrganizationID, TaxpayerID: r.TaxpayerID})
		if err != nil {
			return sent, fmt.Errorf("officialnotices: names: %w", err)
		}
		members, err := s.q.ListDocumentTaskRecipients(ctx, r.TaxpayerID)
		if err != nil {
			return sent, fmt.Errorf("officialnotices: members: %w", err)
		}
		office, err := s.q.ListOfficialNoticeOfficeRecipients(ctx, db.ListOfficialNoticeOfficeRecipientsParams{
			OrganizationID: r.OrganizationID, EngagementID: r.EngagementID,
		})
		if err != nil {
			return sent, fmt.Errorf("officialnotices: office recipients: %w", err)
		}
		due := r.DueOn.Time.Format(time.DateOnly)
		m := message{
			template: TemplateDue, organizationID: r.OrganizationID, taxpayerID: r.TaxpayerID, uuid: r.Uuid,
			institution: r.Institution, subject: r.Subject, servedOn: r.ServedOn.Time.Format(time.DateOnly), dueOn: &due,
		}
		sent += s.send(ctx, m, names, members, s.taxpayerLink(names, r.Uuid))
		sent += s.send(ctx, m, names, without(office, members), s.officeLink(names, r.EngagementUuid, r.Uuid))
	}
	return sent, nil
}

// without drops from ids the ones in skip: a person on both sides is told once.
func without(ids, skip []int64) []int64 {
	seen := make(map[int64]bool, len(skip))
	for _, id := range skip {
		seen[id] = true
	}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			out = append(out, id)
		}
	}
	return out
}

func pgDate(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

// detached keeps the request's values (logging, tracing) but drops its
// database transaction, so rls.System opens its own connection.
func detached(ctx context.Context) context.Context { return noTx{ctx} }

type noTx struct{ context.Context }

func (c noTx) Value(key any) any {
	if v := c.Context.Value(key); v != nil {
		if _, isTx := v.(pgx.Tx); isTx {
			return nil
		}
		return v
	}
	return nil
}
