package sgknotices

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// Service errors.
var (
	ErrNotFound         = errors.New("sgknotices: not found")
	ErrEmployeeNotFound = errors.New("sgknotices: employee not found")
	ErrInvalid          = errors.New("sgknotices: invalid input")
	ErrDuplicate        = errors.New("sgknotices: the employee already has this notice for that date")
)

// MaxNote is the longest note.
const MaxNote = 500

// Service is the notice use case layer.
type Service struct {
	q       *db.Queries
	checker *Checker
	now     func() time.Time
}

// New builds the service over the request's database scope.
func New(pool database.Ambient) *Service {
	return &Service{q: db.New(pool), now: time.Now}
}

// WithWarnings refreshes the engagement's notice warnings after each write.
func (s *Service) WithWarnings(c *Checker) *Service { s.checker = c; return s }

// WithClock overrides the clock (tests).
func (s *Service) WithClock(now func() time.Time) *Service { s.now = now; return s }

// Notice is the API view of a notice. The national id is masked.
type Notice struct {
	UUID             uuid.UUID  `json:"uuid"`
	EmployeeUUID     uuid.UUID  `json:"employee_uuid"`
	EmployeeName     string     `json:"employee_name"`
	NationalIDMasked *string    `json:"national_id_masked"`
	Kind             string     `json:"kind"`
	EventDate        string     `json:"event_date"`
	HireRule         *string    `json:"hire_rule"`
	ExitCode         *string    `json:"exit_code"`
	ExitCodeName     *string    `json:"exit_code_name"`
	DueDate          string     `json:"due_date"`
	FiledAt          *string    `json:"filed_at"`
	Status           string     `json:"status"`
	DaysLeft         *int       `json:"days_left"`
	Note             *string    `json:"note"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        *time.Time `json:"updated_at"`
}

// MissingExitView is an employee whose exit date (payroll or employee card)
// has no exit notice record.
type MissingExitView struct {
	EmployeeUUID     uuid.UUID `json:"employee_uuid"`
	EmployeeName     string    `json:"employee_name"`
	NationalIDMasked *string   `json:"national_id_masked"`
	ExitDate         string    `json:"exit_date"`
	DueDate          string    `json:"due_date"`
	Status           string    `json:"status"`
	DaysLeft         int       `json:"days_left"`
}

// Page is a page of notices with the unrecorded exits.
type Page struct {
	Items        []Notice          `json:"items"`
	Total        int64             `json:"total"`
	Limit        int32             `json:"limit"`
	Offset       int32             `json:"offset"`
	MissingExits []MissingExitView `json:"missing_exits"`
}

// Filter narrows the list.
type Filter struct {
	Kind, Status  string
	Limit, Offset int32
}

type noticeRow struct {
	uuid, employeeUUID        uuid.UUID
	employeeName              string
	masked, hireRule, code    pgtype.Text
	note                      pgtype.Text
	kind                      string
	eventDate, dueDate, filed pgtype.Date
	createdAt, updatedAt      pgtype.Timestamptz
}

func (s *Service) view(r noticeRow) Notice {
	today := Today(s.now())
	var filed *time.Time
	if r.filed.Valid {
		f := r.filed.Time
		filed = &f
	}
	status, left := Status(r.dueDate.Time, filed, today, DefaultDaysBefore)
	v := Notice{
		UUID: r.uuid, EmployeeUUID: r.employeeUUID, EmployeeName: r.employeeName, NationalIDMasked: textPtr(r.masked),
		Kind: r.kind, EventDate: day(r.eventDate.Time), HireRule: textPtr(r.hireRule), ExitCode: textPtr(r.code),
		DueDate: day(r.dueDate.Time), FiledAt: datePtr(r.filed), Status: status, DaysLeft: left,
		Note: textPtr(r.note), CreatedAt: r.createdAt.Time,
	}
	if c, ok := LookupExitCode(r.code.String); r.code.Valid && ok {
		v.ExitCodeName = &c.Name
	}
	if r.updatedAt.Valid {
		t := r.updatedAt.Time
		v.UpdatedAt = &t
	}
	return v
}

// List lists a taxpayer's notices (open first, then by last day, newest
// first) and the exits of the last DefaultLookbackDays days without a
// notice record.
func (s *Service) List(ctx context.Context, taxpayerID int64, f Filter) (Page, error) {
	rows, err := s.q.ListSgkNotices(ctx, db.ListSgkNoticesParams{
		TaxpayerID: taxpayerID, Kind: optText(f.Kind), Status: optText(f.Status), Lim: f.Limit, Off: f.Offset,
	})
	if err != nil {
		return Page{}, err
	}
	p := Page{Items: make([]Notice, len(rows)), Limit: f.Limit, Offset: f.Offset, MissingExits: []MissingExitView{}}
	for i, r := range rows {
		p.Items[i] = s.view(noticeRow{
			uuid: r.Uuid, employeeUUID: r.EmployeeUuid, employeeName: r.EmployeeName, masked: r.NationalIDMasked,
			hireRule: r.HireRule, code: r.ExitCode, note: r.Note, kind: r.Kind, eventDate: r.EventDate,
			dueDate: r.DueDate, filed: r.FiledAt, createdAt: r.CreatedAt, updatedAt: r.UpdatedAt,
		})
		p.Total = r.TotalCount
	}
	today := Today(s.now())
	exits, err := s.q.ListExitsWithoutNotice(ctx, db.ListExitsWithoutNoticeParams{
		TaxpayerID: taxpayerID, Since: pgtype.Date{Time: today.AddDate(0, 0, -DefaultLookbackDays), Valid: true},
	})
	if err != nil {
		return Page{}, err
	}
	for _, x := range exits {
		due := Due(KindExit, "", x.ExitDate.Time)
		status, left := Status(due, nil, today, DefaultDaysBefore)
		p.MissingExits = append(p.MissingExits, MissingExitView{
			EmployeeUUID: x.Uuid, EmployeeName: x.FullName, NationalIDMasked: textPtr(x.NationalIDMasked),
			ExitDate: day(x.ExitDate.Time), DueDate: day(due), Status: status, DaysLeft: *left,
		})
	}
	return p, nil
}

// Input creates or patches a notice. On a patch, kind and employee_uuid are
// not accepted; nil leaves a field, an empty filed_at / note clears it.
type Input struct {
	EmployeeUUID *string `json:"employee_uuid"`
	Kind         *string `json:"kind"`
	EventDate    *string `json:"event_date"`
	HireRule     *string `json:"hire_rule"`
	ExitCode     *string `json:"exit_code"`
	FiledAt      *string `json:"filed_at"`
	Note         *string `json:"note"`
}

type fields struct {
	kind                 string
	event, filed         pgtype.Date
	hireRule, code, note pgtype.Text
}

// apply validates in over base; hire is the employee's hire date (an exit
// cannot precede it).
func (s *Service) apply(base fields, in Input, hire pgtype.Date) (fields, pgtype.Date, error) {
	f := base
	if f.kind != KindHire && f.kind != KindExit {
		return f, pgtype.Date{}, fmt.Errorf("%w: kind must be hire or exit", ErrInvalid)
	}
	if in.EventDate != nil {
		d, err := parseDate(*in.EventDate)
		if err != nil {
			return f, pgtype.Date{}, fmt.Errorf("%w: event_date is YYYY-MM-DD", ErrInvalid)
		}
		f.event = d
	}
	if !f.event.Valid {
		return f, pgtype.Date{}, fmt.Errorf("%w: event_date is required (the employee has no %s date)", ErrInvalid, eventWord(f.kind))
	}
	if y := f.event.Time.Year(); y < 2000 || y > 2100 {
		return f, pgtype.Date{}, fmt.Errorf("%w: event_date is out of range", ErrInvalid)
	}
	switch f.kind {
	case KindHire:
		if in.ExitCode != nil && strings.TrimSpace(*in.ExitCode) != "" {
			return f, pgtype.Date{}, fmt.Errorf("%w: exit_code is for exit notices", ErrInvalid)
		}
		if in.HireRule != nil {
			r := strings.TrimSpace(*in.HireRule)
			if r == "" {
				r = HireStandard
			}
			if !ValidHireRule(r) {
				return f, pgtype.Date{}, fmt.Errorf("%w: hire_rule must be standard, same_day or one_month", ErrInvalid)
			}
			f.hireRule = optText(r)
		}
		if !f.hireRule.Valid {
			f.hireRule = optText(HireStandard)
		}
		f.code = pgtype.Text{}
	case KindExit:
		if in.HireRule != nil && strings.TrimSpace(*in.HireRule) != "" {
			return f, pgtype.Date{}, fmt.Errorf("%w: hire_rule is for hire notices", ErrInvalid)
		}
		if in.ExitCode != nil {
			c := strings.TrimSpace(*in.ExitCode)
			if _, ok := LookupExitCode(c); !ok {
				return f, pgtype.Date{}, fmt.Errorf("%w: exit_code is not an SGK exit reason code", ErrInvalid)
			}
			f.code = optText(c)
		}
		if !f.code.Valid {
			return f, pgtype.Date{}, fmt.Errorf("%w: exit_code is required for an exit notice", ErrInvalid)
		}
		if hire.Valid && f.event.Time.Before(hire.Time) {
			return f, pgtype.Date{}, fmt.Errorf("%w: the exit date is before the employee's hire date", ErrInvalid)
		}
		f.hireRule = pgtype.Text{}
	}
	if in.FiledAt != nil {
		if strings.TrimSpace(*in.FiledAt) == "" {
			f.filed = pgtype.Date{}
		} else {
			d, err := parseDate(*in.FiledAt)
			if err != nil {
				return f, pgtype.Date{}, fmt.Errorf("%w: filed_at is YYYY-MM-DD", ErrInvalid)
			}
			if d.Time.After(Today(s.now())) {
				return f, pgtype.Date{}, fmt.Errorf("%w: filed_at is in the future", ErrInvalid)
			}
			if d.Time.Year() < 2000 {
				return f, pgtype.Date{}, fmt.Errorf("%w: filed_at is out of range", ErrInvalid)
			}
			f.filed = d
		}
	}
	if in.Note != nil {
		n := strings.TrimSpace(*in.Note)
		if utf8.RuneCountInString(n) > MaxNote {
			return f, pgtype.Date{}, fmt.Errorf("%w: note is longer than %d characters", ErrInvalid, MaxNote)
		}
		f.note = optText(n)
	}
	due := pgtype.Date{Time: Due(f.kind, f.hireRule.String, f.event.Time), Valid: true}
	return f, due, nil
}

// Create records a notice for an employee. Without event_date the
// employee's hire / exit date is used.
func (s *Service) Create(ctx context.Context, sc engagementctx.Scope, actorID int64, in Input) (Notice, error) {
	if in.EmployeeUUID == nil || in.Kind == nil {
		return Notice{}, fmt.Errorf("%w: employee_uuid and kind are required", ErrInvalid)
	}
	empID, err := uuid.Parse(strings.TrimSpace(*in.EmployeeUUID))
	if err != nil {
		return Notice{}, fmt.Errorf("%w: employee_uuid is not a uuid", ErrInvalid)
	}
	emp, err := s.q.GetEmployeeByUUID(ctx, db.GetEmployeeByUUIDParams{TaxpayerID: sc.TaxpayerID, Uuid: empID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Notice{}, ErrEmployeeNotFound
	}
	if err != nil {
		return Notice{}, err
	}
	base := fields{kind: strings.TrimSpace(*in.Kind)}
	switch base.kind {
	case KindHire:
		base.event = emp.HireDate
	case KindExit:
		base.event = emp.ExitDate
	}
	f, due, err := s.apply(base, in, emp.HireDate)
	if err != nil {
		return Notice{}, err
	}
	var created pgtype.Int8
	if actorID > 0 {
		created = pgtype.Int8{Int64: actorID, Valid: true}
	}
	id, err := s.q.InsertSgkNotice(ctx, db.InsertSgkNoticeParams{
		TaxpayerID: sc.TaxpayerID, EmployeeID: emp.ID, Kind: f.kind, EventDate: f.event, HireRule: f.hireRule,
		ExitCode: f.code, DueDate: due, FiledAt: f.filed, Note: f.note, CreatedBy: created,
	})
	if isUnique(err) {
		return Notice{}, ErrDuplicate
	}
	if err != nil {
		return Notice{}, err
	}
	s.refresh(ctx, sc)
	return s.lookup(ctx, sc.TaxpayerID, id)
}

// Update patches a notice: its date, rule or code, "bildirge verildi"
// (filed_at) and the note.
func (s *Service) Update(ctx context.Context, sc engagementctx.Scope, id uuid.UUID, in Input) (Notice, error) {
	if in.EmployeeUUID != nil || in.Kind != nil {
		return Notice{}, fmt.Errorf("%w: employee_uuid and kind cannot be changed", ErrInvalid)
	}
	cur, err := s.q.GetSgkNoticeByUUID(ctx, db.GetSgkNoticeByUUIDParams{TaxpayerID: sc.TaxpayerID, Uuid: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Notice{}, ErrNotFound
	}
	if err != nil {
		return Notice{}, err
	}
	emp, err := s.q.GetEmployeeByUUID(ctx, db.GetEmployeeByUUIDParams{TaxpayerID: sc.TaxpayerID, Uuid: cur.EmployeeUuid})
	if err != nil {
		return Notice{}, err
	}
	f, due, err := s.apply(fields{
		kind: cur.Kind, event: cur.EventDate, filed: cur.FiledAt, hireRule: cur.HireRule, code: cur.ExitCode, note: cur.Note,
	}, in, emp.HireDate)
	if err != nil {
		return Notice{}, err
	}
	err = s.q.UpdateSgkNotice(ctx, db.UpdateSgkNoticeParams{
		TaxpayerID: sc.TaxpayerID, ID: cur.ID, EventDate: f.event, HireRule: f.hireRule, ExitCode: f.code,
		DueDate: due, FiledAt: f.filed, Note: f.note,
	})
	if isUnique(err) {
		return Notice{}, ErrDuplicate
	}
	if err != nil {
		return Notice{}, err
	}
	s.refresh(ctx, sc)
	return s.lookup(ctx, sc.TaxpayerID, id)
}

// lookup reads a notice back.
func (s *Service) lookup(ctx context.Context, taxpayerID int64, id uuid.UUID) (Notice, error) {
	r, err := s.q.GetSgkNoticeByUUID(ctx, db.GetSgkNoticeByUUIDParams{TaxpayerID: taxpayerID, Uuid: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Notice{}, ErrNotFound
	}
	if err != nil {
		return Notice{}, err
	}
	return s.view(noticeRow{
		uuid: r.Uuid, employeeUUID: r.EmployeeUuid, employeeName: r.EmployeeName, masked: r.NationalIDMasked,
		hireRule: r.HireRule, code: r.ExitCode, note: r.Note, kind: r.Kind, eventDate: r.EventDate,
		dueDate: r.DueDate, filed: r.FiledAt, createdAt: r.CreatedAt, updatedAt: r.UpdatedAt,
	}), nil
}

// refresh re-checks the engagement's notice warnings. The warning is
// additional information: a failure is logged and counted, never returned
// (the periodic sweep catches up).
func (s *Service) refresh(ctx context.Context, sc engagementctx.Scope) {
	if s.checker == nil {
		return
	}
	_ = database.BestEffort(ctx, "sgk_notice_warnings", func(ctx context.Context) error {
		_, err := s.checker.Check(ctx, engine.Subject{OrganizationID: sc.OrganizationID, EngagementID: sc.ID, TaxpayerID: sc.TaxpayerID})
		return err
	})
}

func eventWord(kind string) string {
	if kind == KindExit {
		return "exit"
	}
	return "hire"
}

func parseDate(v string) (pgtype.Date, error) {
	d, err := time.Parse(time.DateOnly, strings.TrimSpace(v))
	if err != nil {
		return pgtype.Date{}, err
	}
	return pgtype.Date{Time: d, Valid: true}, nil
}

func optText(v string) pgtype.Text {
	if v == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: v, Valid: true}
}

func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	v := t.String
	return &v
}

func datePtr(d pgtype.Date) *string {
	if !d.Valid {
		return nil
	}
	v := day(d.Time)
	return &v
}

func isUnique(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}
