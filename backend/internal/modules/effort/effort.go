// Package effort is "Efor / adam-saat ölçümü" (#1167): how much time the
// office spends on each taxpayer.
//
// Time comes in two ways:
//   - automatic: while an engagement page is visible and the user was active
//     in the last two minutes the browser sends a heartbeat about every 30
//     seconds. Heartbeats are folded into one row per working session
//     (effort_sessions, source 'auto'), see Credit for the exact rule. In
//     short: a person's time is counted once. A beat adds only the seconds
//     since the person's last counted moment anywhere in the office (at most
//     MaxCredit), so two tabs on one taxpayer or two taxpayers open side by
//     side share the time instead of doubling it; a gap longer than
//     IdleSeconds (a sleeping laptop, a coffee break) starts a new session
//     and adds one interval only; an automatic session never runs past
//     midnight (Istanbul), the next beat starts a new one;
//   - manual: the "Süre başlat / durdur" stopwatch in the taxpayer header,
//     with a category and a note, and entries added afterwards ("Süre ekle")
//     for work done outside HAKAN. While the stopwatch runs, heartbeats add
//     nothing: the stopwatch is the person's time. Users fix their own
//     manual entries.
//
// The report splits every entry over the Istanbul days it touches (a
// stopwatch from 23:30 to 00:30 is half on each day, and half in each month
// at a month end); seconds are summed exactly and only rounded for display.
//
// The monthly report (report.go) adds hours per taxpayer and per staff
// member, cost (hourly cost per staff member), the taxpayer's monthly fee,
// the margin and a difficulty score. Staff see only their own time; owners
// and admins (tenant.members.write) see everyone and the money.
package effort

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

// Sources (000311 chk_effort_sessions_source).
const (
	SourceAuto   = "auto"
	SourceManual = "manual"
)

// Heartbeat timing. The browser sends a beat every HeartbeatSeconds while
// the page is visible and the user was active in the last IdleSeconds.
const (
	HeartbeatSeconds = 30
	IdleSeconds      = 120
	// MaxCredit bounds the seconds one beat adds: one interval plus a
	// little network jitter. A beat after a skipped one (the page was
	// hidden or the user idle at the previous tick) stands for one interval,
	// not the whole gap; a late beat after a sleeping laptop wakes up does
	// not add the gap either.
	MaxCredit = HeartbeatSeconds + 5
	// MaxActions bounds the action count of one beat.
	MaxActions = 500
	// MaxNote is the note length limit (000311 chk_effort_sessions_note).
	MaxNote = 500
	// MaxEntryMinutes bounds one manual entry (one day).
	MaxEntryMinutes = 24 * 60
)

// Manual entry categories (000311 chk_effort_sessions_category).
const (
	CategoryMeeting   = "gorusme"
	CategoryAdvice    = "danismanlik"
	CategoryTaxReturn = "beyanname"
	CategoryOther     = "diger"
)

// Categories lists the manual entry categories in display order.
var Categories = []string{CategoryMeeting, CategoryAdvice, CategoryTaxReturn, CategoryOther}

// Errors.
var (
	ErrInvalid   = errors.New("effort: invalid input")
	ErrNotFound  = errors.New("effort: entry not found")
	ErrNoTimer   = errors.New("effort: no running timer")
	ErrForbidden = errors.New("effort: only owners and admins")
)

// Istanbul is the day and month boundary of the report.
var Istanbul = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Istanbul")
	if err != nil {
		return time.FixedZone("TRT", 3*60*60)
	}
	return loc
}()

// Queries is the persistence the service needs.
type Queries interface {
	LockEffortUser(ctx context.Context, arg db.LockEffortUserParams) error
	LastEffortCredit(ctx context.Context, arg db.LastEffortCreditParams) (pgtype.Timestamptz, error)
	ExtendEffortSession(ctx context.Context, arg db.ExtendEffortSessionParams) (db.ExtendEffortSessionRow, error)
	InsertEffortSession(ctx context.Context, arg db.InsertEffortSessionParams) (db.InsertEffortSessionRow, error)
	GetRunningEffortTimer(ctx context.Context, arg db.GetRunningEffortTimerParams) (db.GetRunningEffortTimerRow, error)
	StopEffortTimer(ctx context.Context, arg db.StopEffortTimerParams) (db.StopEffortTimerRow, error)
	ListMyEffortEntries(ctx context.Context, arg db.ListMyEffortEntriesParams) ([]db.ListMyEffortEntriesRow, error)
	ListMyEffortMonth(ctx context.Context, arg db.ListMyEffortMonthParams) ([]db.ListMyEffortMonthRow, error)
	UpdateEffortEntry(ctx context.Context, arg db.UpdateEffortEntryParams) (db.UpdateEffortEntryRow, error)
	DeleteEffortEntry(ctx context.Context, arg db.DeleteEffortEntryParams) (int64, error)
	ListEffortMonth(ctx context.Context, arg db.ListEffortMonthParams) ([]db.ListEffortMonthRow, error)
	ListEffortEngagements(ctx context.Context, arg db.ListEffortEngagementsParams) ([]db.ListEffortEngagementsRow, error)
	ListEffortStaff(ctx context.Context, organizationID int64) ([]db.ListEffortStaffRow, error)
	UpsertEffortRate(ctx context.Context, arg db.UpsertEffortRateParams) error
	DeleteEffortRate(ctx context.Context, arg db.DeleteEffortRateParams) error
	ListEffortFees(ctx context.Context, organizationID int64) ([]db.ListEffortFeesRow, error)
	GetEffortFee(ctx context.Context, arg db.GetEffortFeeParams) (pgtype.Numeric, error)
	UpsertEffortFee(ctx context.Context, arg db.UpsertEffortFeeParams) error
	DeleteEffortFee(ctx context.Context, arg db.DeleteEffortFeeParams) error
}

// Service is the effort use case.
type Service struct {
	q   Queries
	now func() time.Time
}

// New builds the service.
func New(q Queries) *Service { return &Service{q: q, now: time.Now} }

// WithClock replaces the clock (tests).
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

// Subject is the caller on one engagement.
type Subject struct {
	OrganizationID int64
	EngagementID   int64
	UserID         int64
}

// ValidCategory reports whether c is a manual entry category.
func ValidCategory(c string) bool {
	for _, v := range Categories {
		if v == c {
			return true
		}
	}
	return false
}

// small is a bounded count (seconds of one entry, actions of one beat) as
// int32; out of range values are clamped (callers validate the range).
func small(v int) int32 {
	if v < 0 {
		return 0
	}
	if v > 86400 {
		return 86400
	}
	return int32(v)
}

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func timePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	v := t.String
	return &v
}

// BeatResult is the session a heartbeat landed in.
type BeatResult struct {
	// Session is empty when the beat added nothing to a session (a
	// stopwatch runs, or another tab already counted this moment).
	Session       *uuid.UUID `json:"session_uuid"`
	StartedAt     *time.Time `json:"started_at"`
	ActiveSeconds int        `json:"active_seconds"`
	// Credited: seconds this beat added.
	Credited int `json:"credited_seconds"`
	// TimerRunning: the caller's stopwatch runs, automatic time is paused.
	TimerRunning bool `json:"timer_running"`
}

// Credit is the seconds one heartbeat at now adds, given last, the
// person's last counted moment in the office within IdleSeconds (zero when
// none): the time since last, at most MaxCredit; with no recent counted
// moment the beat stands for one interval (HeartbeatSeconds).
func Credit(now, last time.Time) int {
	if last.IsZero() || now.Sub(last) > IdleSeconds*time.Second {
		return HeartbeatSeconds
	}
	d := int(now.Sub(last) / time.Second)
	if d < 0 {
		return 0
	}
	if d > MaxCredit {
		return MaxCredit
	}
	return d
}

// DayStart is the Istanbul midnight that starts t's day.
func DayStart(t time.Time) time.Time {
	l := t.In(Istanbul)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, Istanbul)
}

// Heartbeat records that the user worked on the engagement for about the
// last HeartbeatSeconds, with actions user actions (clicks, keys) since the
// previous beat. The person's time is counted once: see Credit. While the
// person's stopwatch runs nothing is added.
func (s *Service) Heartbeat(ctx context.Context, sub Subject, actions int) (BeatResult, error) {
	if sub.UserID == 0 {
		return BeatResult{}, ErrInvalid
	}
	if actions < 0 {
		actions = 0
	}
	if actions > MaxActions {
		actions = MaxActions
	}
	now := s.now().UTC().Truncate(time.Second)
	if err := s.q.LockEffortUser(ctx, db.LockEffortUserParams{OrganizationID: sub.OrganizationID, UserID: sub.UserID}); err != nil {
		return BeatResult{}, err
	}
	if _, err := s.q.GetRunningEffortTimer(ctx, db.GetRunningEffortTimerParams{OrganizationID: sub.OrganizationID, UserID: sub.UserID}); err == nil {
		return BeatResult{TimerRunning: true}, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return BeatResult{}, err
	}
	last, err := s.q.LastEffortCredit(ctx, db.LastEffortCreditParams{
		OrganizationID: sub.OrganizationID, UserID: sub.UserID,
		Since: ts(now.Add(-IdleSeconds * time.Second)),
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return BeatResult{}, err
	}
	var lastAt time.Time
	if last.Valid {
		lastAt = last.Time
	}
	credit := Credit(now, lastAt)
	row, err := s.q.ExtendEffortSession(ctx, db.ExtendEffortSessionParams{
		Now: ts(now), Credit: small(credit), Actions: small(actions),
		OrganizationID: sub.OrganizationID, EngagementID: sub.EngagementID, UserID: sub.UserID,
		IdleSeconds: IdleSeconds, DayStart: ts(DayStart(now)),
	})
	if err == nil {
		id, at := row.Uuid, row.StartedAt.Time
		return BeatResult{Session: &id, StartedAt: &at, ActiveSeconds: int(row.ActiveSeconds), Credited: credit}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return BeatResult{}, err
	}
	if credit == 0 {
		// Another tab or taxpayer already counted this moment.
		return BeatResult{}, nil
	}
	// New session: the beat stands for the credited seconds before it.
	start := now.Add(-time.Duration(credit) * time.Second)
	ins, err := s.q.InsertEffortSession(ctx, db.InsertEffortSessionParams{
		OrganizationID: sub.OrganizationID, EngagementID: sub.EngagementID, UserID: sub.UserID,
		Source: SourceAuto, StartedAt: ts(start), EndedAt: ts(now),
		ActiveSeconds: small(credit), Actions: small(actions),
	})
	if err != nil {
		return BeatResult{}, err
	}
	id, at := ins.Uuid, ins.StartedAt.Time
	return BeatResult{Session: &id, StartedAt: &at, ActiveSeconds: int(ins.ActiveSeconds), Credited: credit}, nil
}

// Entry is one finished session of the caller.
type Entry struct {
	UUID          uuid.UUID  `json:"uuid"`
	Source        string     `json:"source"`
	Category      *string    `json:"category"`
	Note          string     `json:"note"`
	StartedAt     time.Time  `json:"started_at"`
	EndedAt       *time.Time `json:"ended_at"`
	ActiveSeconds int        `json:"active_seconds"`
	Actions       int        `json:"actions"`
}

// Timer is the caller's running stopwatch.
type Timer struct {
	UUID           uuid.UUID `json:"uuid"`
	Category       string    `json:"category"`
	Note           string    `json:"note"`
	StartedAt      time.Time `json:"started_at"`
	EngagementUUID uuid.UUID `json:"engagement_uuid"`
	TaxpayerTitle  string    `json:"taxpayer_title"`
	// Here: the timer runs on this engagement.
	Here bool `json:"here"`
}

// View is the effort panel of one engagement for the caller.
type View struct {
	Timer            *Timer   `json:"timer"`
	Entries          []Entry  `json:"entries"`
	MonthSeconds     int64    `json:"month_seconds"`
	Categories       []string `json:"categories"`
	HeartbeatSeconds int      `json:"heartbeat_seconds"`
	IdleSeconds      int      `json:"idle_seconds"`
}

// MonthBounds is the [from, to) of the Istanbul month of t.
func MonthBounds(t time.Time) (time.Time, time.Time) {
	l := t.In(Istanbul)
	from := time.Date(l.Year(), l.Month(), 1, 0, 0, 0, 0, Istanbul)
	return from, from.AddDate(0, 1, 0)
}

func (s *Service) timer(ctx context.Context, sub Subject, engagement uuid.UUID) (*Timer, error) {
	row, err := s.q.GetRunningEffortTimer(ctx, db.GetRunningEffortTimerParams{OrganizationID: sub.OrganizationID, UserID: sub.UserID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &Timer{
		UUID: row.Uuid, Category: row.Category.String, Note: row.Note, StartedAt: row.StartedAt.Time,
		EngagementUUID: row.EngagementUuid, TaxpayerTitle: row.TaxpayerTitle, Here: row.EngagementUuid == engagement,
	}, nil
}

// CurrentTimer returns the caller's running stopwatch anywhere in the office
// (nil when none): the office header shows it on every page.
func (s *Service) CurrentTimer(ctx context.Context, c Caller) (*Timer, error) {
	return s.timer(ctx, Subject{OrganizationID: c.OrganizationID, UserID: c.UserID}, uuid.Nil)
}

// View returns the caller's timer, recent entries and month total on the
// engagement.
func (s *Service) View(ctx context.Context, sub Subject, engagement uuid.UUID) (View, error) {
	t, err := s.timer(ctx, sub, engagement)
	if err != nil {
		return View{}, err
	}
	rows, err := s.q.ListMyEffortEntries(ctx, db.ListMyEffortEntriesParams{
		OrganizationID: sub.OrganizationID, EngagementID: sub.EngagementID, UserID: sub.UserID,
	})
	if err != nil {
		return View{}, err
	}
	from, to := MonthBounds(s.now())
	month, err := s.q.ListMyEffortMonth(ctx, db.ListMyEffortMonthParams{
		OrganizationID: sub.OrganizationID, EngagementID: sub.EngagementID, UserID: sub.UserID,
		MonthFrom: ts(from), MonthTo: ts(to),
	})
	if err != nil {
		return View{}, err
	}
	var sum int64
	for _, r := range month {
		for _, p := range DayPieces(r.StartedAt.Time, r.EndedAt.Time, int64(r.ActiveSeconds)) {
			if !p.Day.Before(from) && p.Day.Before(to) {
				sum += p.Seconds
			}
		}
	}
	out := View{
		Timer: t, Entries: make([]Entry, 0, len(rows)), MonthSeconds: sum, Categories: Categories,
		HeartbeatSeconds: HeartbeatSeconds, IdleSeconds: IdleSeconds,
	}
	for _, r := range rows {
		out.Entries = append(out.Entries, Entry{
			UUID: r.Uuid, Source: r.Source, Category: textPtr(r.Category), Note: r.Note,
			StartedAt: r.StartedAt.Time, EndedAt: timePtr(r.EndedAt),
			ActiveSeconds: int(r.ActiveSeconds), Actions: int(r.Actions),
		})
	}
	return out, nil
}

func cleanNote(n string) (string, error) {
	n = strings.TrimSpace(n)
	if utf8.RuneCountInString(n) > MaxNote {
		return "", ErrInvalid
	}
	return n, nil
}

// TimerInput starts a stopwatch.
type TimerInput struct {
	Category string `json:"category"`
	Note     string `json:"note"`
}

// Start starts the caller's stopwatch on the engagement. A stopwatch
// running elsewhere is stopped first (one at a time).
func (s *Service) Start(ctx context.Context, sub Subject, engagement uuid.UUID, in TimerInput) (*Timer, error) {
	if sub.UserID == 0 || !ValidCategory(in.Category) {
		return nil, ErrInvalid
	}
	note, err := cleanNote(in.Note)
	if err != nil {
		return nil, err
	}
	now := s.now().UTC().Truncate(time.Second)
	if _, err := s.q.StopEffortTimer(ctx, db.StopEffortTimerParams{Now: ts(now), OrganizationID: sub.OrganizationID, UserID: sub.UserID}); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if _, err := s.q.InsertEffortSession(ctx, db.InsertEffortSessionParams{
		OrganizationID: sub.OrganizationID, EngagementID: sub.EngagementID, UserID: sub.UserID,
		Source: SourceManual, Category: pgtype.Text{String: in.Category, Valid: true}, Note: note,
		StartedAt: ts(now),
	}); err != nil {
		return nil, err
	}
	return s.timer(ctx, sub, engagement)
}

// Stop stops the caller's stopwatch (wherever it runs).
func (s *Service) Stop(ctx context.Context, sub Subject) (Entry, error) {
	now := s.now().UTC().Truncate(time.Second)
	row, err := s.q.StopEffortTimer(ctx, db.StopEffortTimerParams{Now: ts(now), OrganizationID: sub.OrganizationID, UserID: sub.UserID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, ErrNoTimer
	}
	if err != nil {
		return Entry{}, err
	}
	return Entry{
		UUID: row.Uuid, Source: SourceManual, StartedAt: row.StartedAt.Time,
		EndedAt: timePtr(row.EndedAt), ActiveSeconds: int(row.ActiveSeconds),
	}, nil
}

// EntryInput adds or corrects one manual entry.
type EntryInput struct {
	Category  string    `json:"category"`
	Note      string    `json:"note"`
	StartedAt time.Time `json:"started_at"`
	Minutes   int       `json:"minutes"`
}

func (s *Service) checkEntry(in EntryInput) (start, end time.Time, note string, err error) {
	if !ValidCategory(in.Category) || in.Minutes < 1 || in.Minutes > MaxEntryMinutes || in.StartedAt.IsZero() {
		return start, end, "", ErrInvalid
	}
	note, err = cleanNote(in.Note)
	if err != nil {
		return start, end, "", err
	}
	start = in.StartedAt.UTC().Truncate(time.Second)
	end = start.Add(time.Duration(in.Minutes) * time.Minute)
	if end.After(s.now().Add(time.Minute)) {
		return start, end, "", ErrInvalid
	}
	return start, end, note, nil
}

// AddEntry adds a finished manual entry for work done outside HAKAN (a
// phone call, work in Luca): a date, a duration and a note.
func (s *Service) AddEntry(ctx context.Context, sub Subject, in EntryInput) (Entry, error) {
	if sub.UserID == 0 {
		return Entry{}, ErrInvalid
	}
	start, end, note, err := s.checkEntry(in)
	if err != nil {
		return Entry{}, err
	}
	row, err := s.q.InsertEffortSession(ctx, db.InsertEffortSessionParams{
		OrganizationID: sub.OrganizationID, EngagementID: sub.EngagementID, UserID: sub.UserID,
		Source: SourceManual, Category: pgtype.Text{String: in.Category, Valid: true}, Note: note,
		StartedAt: ts(start), EndedAt: ts(end), ActiveSeconds: small(in.Minutes * 60),
	})
	if err != nil {
		return Entry{}, err
	}
	return Entry{
		UUID: row.Uuid, Source: row.Source, Category: textPtr(row.Category), Note: row.Note,
		StartedAt: row.StartedAt.Time, EndedAt: timePtr(row.EndedAt),
		ActiveSeconds: int(row.ActiveSeconds), Actions: int(row.Actions),
	}, nil
}

// UpdateEntry corrects one of the caller's finished manual entries.
func (s *Service) UpdateEntry(ctx context.Context, sub Subject, id uuid.UUID, in EntryInput) (Entry, error) {
	start, end, note, err := s.checkEntry(in)
	if err != nil {
		return Entry{}, err
	}
	row, err := s.q.UpdateEffortEntry(ctx, db.UpdateEffortEntryParams{
		Category: pgtype.Text{String: in.Category, Valid: true}, Note: note,
		StartedAt: ts(start), EndedAt: ts(end), ActiveSeconds: small(in.Minutes * 60),
		OrganizationID: sub.OrganizationID, EngagementID: sub.EngagementID, Uuid: id, UserID: sub.UserID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Entry{}, ErrNotFound
	}
	if err != nil {
		return Entry{}, err
	}
	return Entry{
		UUID: row.Uuid, Source: row.Source, Category: textPtr(row.Category), Note: row.Note,
		StartedAt: row.StartedAt.Time, EndedAt: timePtr(row.EndedAt),
		ActiveSeconds: int(row.ActiveSeconds), Actions: int(row.Actions),
	}, nil
}

// DeleteEntry removes one of the caller's finished manual entries.
func (s *Service) DeleteEntry(ctx context.Context, sub Subject, id uuid.UUID) error {
	n, err := s.q.DeleteEffortEntry(ctx, db.DeleteEffortEntryParams{
		OrganizationID: sub.OrganizationID, EngagementID: sub.EngagementID, Uuid: id, UserID: sub.UserID,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
