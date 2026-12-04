// Package officialnotices keeps the e-Tebligat records of a mükellef and
// reminds both sides before the last day (#955, docs/04-e-tebligat-takibi.md
// Faz 0).
//
// The office or the mükellef enters a notice by hand: institution, subject,
// the day it reached the electronic mailbox and, if there is one, the last
// day to answer or sue. HAKAN computes the day the notice counts as served
// (VUK 107/A) and suggests no deadline. Nothing is asked from or sent to GİB.
// Following the notices stays the mükellef's responsibility; the records are
// only a reminder.
//
// The records belong to the mükellef: the current office sees and edits the
// same list. The office setting official_notices (default on) turns the
// feature off for the office and its mükellefs; the records stay.
package officialnotices

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	notifmodel "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/notifications/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
)

// Setting is the office setting (organizations.settings). Missing or true: on.
const Setting = "official_notices"

// Who entered a notice.
const (
	ByOffice   = "office"
	ByTaxpayer = "taxpayer"
)

// Limits.
const (
	MaxInstitution = 200
	MaxSubject     = 300
	MaxNote        = 2000
	MaxUploadBytes = 20 << 20
)

// Errors.
var (
	ErrNotFound    = errors.New("officialnotices: not found")
	ErrOff         = errors.New("officialnotices: turned off by the office")
	ErrInvalid     = errors.New("invalid input")
	ErrEmpty       = errors.New("officialnotices: empty file")
	ErrTooLarge    = errors.New("officialnotices: file too large")
	ErrUnsupported = errors.New("officialnotices: file is not an image or a PDF")
)

// DB is what the service needs from Postgres.
type DB interface {
	db.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

// ObjectStore is the storage.Driver subset the service uses.
type ObjectStore interface {
	Upload(ctx context.Context, file storage.File, path string) error
	Download(ctx context.Context, path string) (io.ReadCloser, int64, error)
}

// Notifier enqueues notifications (notifications usecase.Service).
type Notifier interface {
	Enqueue(ctx context.Context, in notifmodel.EnqueueInput) ([]notifmodel.Notification, error)
}

// Service is the use case layer.
type Service struct {
	db          DB
	q           *db.Queries
	store       ObjectStore
	notifier    Notifier
	frontendURL string
	log         *slog.Logger
	now         func() time.Time
}

// New builds the service. store and notifier may be nil (no documents, no
// notifications).
func New(pool DB, store ObjectStore, notifier Notifier, frontendURL string, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{
		db: pool, q: database.QueriesFor(pool), store: store, notifier: notifier,
		frontendURL: strings.TrimRight(frontendURL, "/"), log: log, now: time.Now,
	}
}

// WithClock overrides the clock (tests).
func (s *Service) WithClock(now func() time.Time) *Service { s.now = now; return s }

// Document is the file kept with a notice.
type Document struct {
	FileName    string `json:"file_name"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

// Notice is the API view of a notice.
type Notice struct {
	UUID        uuid.UUID `json:"uuid"`
	Institution string    `json:"institution"`
	Subject     string    `json:"subject"`
	DeliveredOn string    `json:"delivered_on"`
	ServedOn    string    `json:"served_on"`
	DueOn       *string   `json:"due_on"`
	// DaysLeft until the last day; negative when it passed, null without a
	// last day or when the notice is closed.
	DaysLeft  *int       `json:"days_left"`
	Note      string     `json:"note"`
	Document  *Document  `json:"document"`
	EnteredBy string     `json:"entered_by"`
	ClosedAt  *time.Time `json:"closed_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// OfficeNotice is a notice in the office's list over all its mükellefs.
type OfficeNotice struct {
	Notice
	EngagementUUID uuid.UUID `json:"engagement_uuid"`
	TaxpayerUUID   uuid.UUID `json:"taxpayer_uuid"`
	TaxpayerTitle  string    `json:"taxpayer_title"`
}

// Filter narrows a list.
type Filter struct {
	Status        string // open, closed; "" = all
	Engagement    *uuid.UUID
	Limit, Offset int32
}

func (s *Service) view(n db.OfficialNotice, fileName, contentType pgtype.Text, size pgtype.Int8) Notice {
	v := Notice{
		UUID: n.Uuid, Institution: n.Institution, Subject: n.Subject,
		DeliveredOn: n.DeliveredOn.Time.Format(time.DateOnly), ServedOn: n.ServedOn.Time.Format(time.DateOnly),
		Note: n.Note, EnteredBy: n.EnteredBy, CreatedAt: n.CreatedAt.Time,
	}
	if n.ClosedAt.Valid {
		t := n.ClosedAt.Time
		v.ClosedAt = &t
	}
	if n.DueOn.Valid {
		d := n.DueOn.Time.Format(time.DateOnly)
		v.DueOn = &d
		if !n.ClosedAt.Valid {
			left := daysBetween(today(s.now()), n.DueOn.Time)
			v.DaysLeft = &left
		}
	}
	if n.AttachmentID.Valid {
		v.Document = &Document{FileName: fileName.String, ContentType: contentType.String, SizeBytes: size.Int64}
	}
	return v
}

// Enabled reads the office setting from organizations.settings.
func Enabled(settings []byte) bool {
	var m map[string]any
	if len(settings) == 0 || json.Unmarshal(settings, &m) != nil {
		return true
	}
	on, ok := m[Setting].(bool)
	return !ok || on
}

// OfficeEnabled reports whether the office uses the feature.
func (s *Service) OfficeEnabled(ctx context.Context, organizationID int64) (bool, error) {
	org, err := s.q.GetOrganizationByID(ctx, organizationID)
	if err != nil {
		return false, err
	}
	return Enabled(org.Settings), nil
}

// TaxpayerEnabled reports whether the mükellef's current office uses the
// feature. Without an office it is on: the record is the mükellef's own.
func (s *Service) TaxpayerEnabled(ctx context.Context, taxpayerID int64) (bool, error) {
	eng, err := s.q.GetActiveEngagementForTaxpayer(ctx, taxpayerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	on := true
	err = rls.ForOffice(ctx, eng.OrganizationID, taxpayerID, func(ctx context.Context) error {
		on, err = s.OfficeEnabled(ctx, eng.OrganizationID)
		return err
	})
	return on, err
}

// ListOffice lists the notices of the office's active mükellefs.
func (s *Service) ListOffice(ctx context.Context, organizationID int64, f Filter) ([]OfficeNotice, int64, error) {
	p := db.ListOfficeOfficialNoticesParams{OrganizationID: organizationID, Status: optText(f.Status), Lim: f.Limit, Off: f.Offset}
	if f.Engagement != nil {
		p.Engagement = pgtype.UUID{Bytes: *f.Engagement, Valid: true}
	}
	rows, err := s.q.ListOfficeOfficialNotices(ctx, p)
	if err != nil {
		return nil, 0, err
	}
	out := make([]OfficeNotice, 0, len(rows))
	var total int64
	for _, r := range rows {
		out = append(out, OfficeNotice{
			Notice: s.view(db.OfficialNotice{
				Uuid: r.Uuid, Institution: r.Institution, Subject: r.Subject, DeliveredOn: r.DeliveredOn, ServedOn: r.ServedOn,
				DueOn: r.DueOn, Note: r.Note, AttachmentID: r.AttachmentID, EnteredBy: r.EnteredBy, ClosedAt: r.ClosedAt, CreatedAt: r.CreatedAt,
			}, r.FileName, r.ContentType, r.SizeBytes),
			EngagementUUID: r.EngagementUuid, TaxpayerUUID: r.TaxpayerUuid, TaxpayerTitle: r.TaxpayerTitle,
		})
		total = r.TotalCount
	}
	return out, total, nil
}

// List lists a mükellef's notices.
func (s *Service) List(ctx context.Context, taxpayerID int64, f Filter) ([]Notice, int64, error) {
	rows, err := s.q.ListTaxpayerOfficialNotices(ctx, db.ListTaxpayerOfficialNoticesParams{
		TaxpayerID: taxpayerID, Status: optText(f.Status), Lim: f.Limit, Off: f.Offset,
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Notice, 0, len(rows))
	var total int64
	for _, r := range rows {
		out = append(out, s.view(db.OfficialNotice{
			Uuid: r.Uuid, Institution: r.Institution, Subject: r.Subject, DeliveredOn: r.DeliveredOn, ServedOn: r.ServedOn,
			DueOn: r.DueOn, Note: r.Note, AttachmentID: r.AttachmentID, EnteredBy: r.EnteredBy, ClosedAt: r.ClosedAt, CreatedAt: r.CreatedAt,
		}, r.FileName, r.ContentType, r.SizeBytes))
		total = r.TotalCount
	}
	return out, total, nil
}

func (s *Service) row(ctx context.Context, taxpayerID int64, id uuid.UUID) (db.GetOfficialNoticeRow, error) {
	r, err := s.q.GetOfficialNotice(ctx, db.GetOfficialNoticeParams{TaxpayerID: taxpayerID, Uuid: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// Get returns one notice of the mükellef.
func (s *Service) Get(ctx context.Context, taxpayerID int64, id uuid.UUID) (Notice, error) {
	r, err := s.row(ctx, taxpayerID, id)
	if err != nil {
		return Notice{}, err
	}
	return s.view(db.OfficialNotice{
		Uuid: r.Uuid, Institution: r.Institution, Subject: r.Subject, DeliveredOn: r.DeliveredOn, ServedOn: r.ServedOn,
		DueOn: r.DueOn, Note: r.Note, AttachmentID: r.AttachmentID, EnteredBy: r.EnteredBy, ClosedAt: r.ClosedAt, CreatedAt: r.CreatedAt,
	}, r.FileName, r.ContentType, r.SizeBytes), nil
}

// Input creates or patches a notice. On a patch nil leaves a field; an empty
// due_on removes the last day.
type Input struct {
	Institution *string `json:"institution"`
	Subject     *string `json:"subject"`
	DeliveredOn *string `json:"delivered_on"`
	DueOn       *string `json:"due_on"`
	Note        *string `json:"note"`
	// Closed marks the notice as done (true) or open again (false); patch only.
	Closed *bool `json:"closed"`
}

type fields struct {
	institution, subject, note string
	delivered, due             pgtype.Date
	closedAt                   pgtype.Timestamptz
}

func line(v *string, name string, limit int) (string, error) {
	t := strings.Join(strings.Fields(*v), " ")
	if t == "" {
		return "", fmt.Errorf("%w: %s is required", ErrInvalid, name)
	}
	if utf8.RuneCountInString(t) > limit {
		return "", fmt.Errorf("%w: %s is longer than %d characters", ErrInvalid, name, limit)
	}
	return t, nil
}

func (s *Service) apply(f fields, in Input) (fields, error) {
	var err error
	if in.Institution != nil {
		if f.institution, err = line(in.Institution, "institution", MaxInstitution); err != nil {
			return f, err
		}
	}
	if in.Subject != nil {
		if f.subject, err = line(in.Subject, "subject", MaxSubject); err != nil {
			return f, err
		}
	}
	if in.Note != nil {
		f.note = strings.TrimSpace(*in.Note)
		if utf8.RuneCountInString(f.note) > MaxNote {
			return f, fmt.Errorf("%w: note is longer than %d characters", ErrInvalid, MaxNote)
		}
	}
	if in.DeliveredOn != nil {
		if f.delivered, err = parseDate(*in.DeliveredOn, "delivered_on"); err != nil {
			return f, err
		}
		if f.delivered.Time.After(today(s.now())) {
			return f, fmt.Errorf("%w: delivered_on is in the future", ErrInvalid)
		}
	}
	if in.DueOn != nil {
		f.due = pgtype.Date{}
		if strings.TrimSpace(*in.DueOn) != "" {
			if f.due, err = parseDate(*in.DueOn, "due_on"); err != nil {
				return f, err
			}
		}
	}
	switch {
	case f.institution == "" || f.subject == "" || !f.delivered.Valid:
		return f, fmt.Errorf("%w: institution, subject and delivered_on are required", ErrInvalid)
	case f.due.Valid && f.due.Time.Before(f.delivered.Time):
		return f, fmt.Errorf("%w: due_on is before delivered_on", ErrInvalid)
	}
	if in.Closed != nil {
		switch {
		case !*in.Closed:
			f.closedAt = pgtype.Timestamptz{}
		case !f.closedAt.Valid:
			f.closedAt = pgtype.Timestamptz{Time: s.now(), Valid: true}
		}
	}
	return f, nil
}

// Create records a notice and tells the other side about it.
func (s *Service) Create(ctx context.Context, taxpayerID, userID int64, by string, in Input) (Notice, error) {
	if in.Closed != nil {
		return Notice{}, fmt.Errorf("%w: closed is for a recorded notice", ErrInvalid)
	}
	f, err := s.apply(fields{}, in)
	if err != nil {
		return Notice{}, err
	}
	id, err := s.q.InsertOfficialNotice(ctx, db.InsertOfficialNoticeParams{
		TaxpayerID: taxpayerID, Institution: f.institution, Subject: f.subject, DeliveredOn: f.delivered,
		ServedOn: pgtype.Date{Time: ServedOn(f.delivered.Time), Valid: true}, DueOn: f.due, Note: f.note,
		EnteredBy: by, CreatedBy: pgtype.Int8{Int64: userID, Valid: userID > 0},
	})
	if err != nil {
		return Notice{}, err
	}
	n, err := s.Get(ctx, taxpayerID, id)
	if err != nil {
		return Notice{}, err
	}
	s.notifyRecorded(ctx, taxpayerID, n)
	return n, nil
}

// Update patches a notice: correct a field, close it or open it again.
func (s *Service) Update(ctx context.Context, taxpayerID int64, id uuid.UUID, in Input) (Notice, error) {
	r, err := s.row(ctx, taxpayerID, id)
	if err != nil {
		return Notice{}, err
	}
	f, err := s.apply(fields{
		institution: r.Institution, subject: r.Subject, note: r.Note, delivered: r.DeliveredOn, due: r.DueOn, closedAt: r.ClosedAt,
	}, in)
	if err != nil {
		return Notice{}, err
	}
	if err := s.q.UpdateOfficialNotice(ctx, db.UpdateOfficialNoticeParams{
		TaxpayerID: taxpayerID, ID: r.ID, Institution: f.institution, Subject: f.subject, DeliveredOn: f.delivered,
		ServedOn: pgtype.Date{Time: ServedOn(f.delivered.Time), Valid: true}, DueOn: f.due, Note: f.note, ClosedAt: f.closedAt,
	}); err != nil {
		return Notice{}, err
	}
	return s.Get(ctx, taxpayerID, id)
}

// SetDocument keeps the notice's document (photo or PDF); a second upload
// replaces the first.
func (s *Service) SetDocument(ctx context.Context, taxpayerID int64, id uuid.UUID, fileName string, data []byte) (Notice, error) {
	if s.store == nil {
		return Notice{}, errors.New("officialnotices: storage is not configured")
	}
	switch {
	case len(data) == 0:
		return Notice{}, ErrEmpty
	case len(data) > MaxUploadBytes:
		return Notice{}, ErrTooLarge
	}
	contentType, kind, ext, ok := sniff(data)
	if !ok {
		return Notice{}, ErrUnsupported
	}
	if _, err := s.row(ctx, taxpayerID, id); err != nil {
		return Notice{}, err
	}
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	name := cleanName(fileName, ext)
	// Content-addressed like every attachment: the same file is one object.
	key := fmt.Sprintf("attachments/%d/%s%s", taxpayerID, sha, ext)
	if err := s.store.Upload(ctx, storage.File{Body: bytes.NewReader(data), Size: int64(len(data)), Filename: name, ContentType: contentType}, key); err != nil {
		return Notice{}, fmt.Errorf("officialnotices: store file: %w", err)
	}
	att, err := s.q.UpsertAttachment(ctx, db.UpsertAttachmentParams{
		TaxpayerID: taxpayerID, Kind: kind, StorageKey: key, Sha256: sha, SizeBytes: int64(len(data)),
		ContentType: pgtype.Text{String: contentType, Valid: true}, FileName: pgtype.Text{String: name, Valid: true},
	})
	if err != nil {
		return Notice{}, fmt.Errorf("officialnotices: attachment: %w", err)
	}
	if _, err := s.q.SetOfficialNoticeAttachment(ctx, db.SetOfficialNoticeAttachmentParams{
		TaxpayerID: taxpayerID, Uuid: id, AttachmentID: pgtype.Int8{Int64: att.ID, Valid: true},
	}); err != nil {
		return Notice{}, err
	}
	return s.Get(ctx, taxpayerID, id)
}

// File is an opened document. The caller closes Body.
type File struct {
	Body        io.ReadCloser
	Size        int64
	ContentType string
	Name        string
}

// OpenDocument opens the notice's document.
func (s *Service) OpenDocument(ctx context.Context, taxpayerID int64, id uuid.UUID) (File, error) {
	r, err := s.row(ctx, taxpayerID, id)
	if err != nil {
		return File{}, err
	}
	if !r.AttachmentID.Valid {
		return File{}, ErrNotFound
	}
	if s.store == nil {
		return File{}, errors.New("officialnotices: storage is not configured")
	}
	rc, size, err := s.store.Download(ctx, r.StorageKey.String)
	if err != nil {
		return File{}, fmt.Errorf("officialnotices: download: %w", err)
	}
	f := File{Body: rc, Size: size, ContentType: r.ContentType.String, Name: r.FileName.String}
	if f.ContentType == "" {
		f.ContentType = "application/octet-stream"
	}
	if f.Name == "" {
		f.Name = "tebligat"
	}
	return f, nil
}

func parseDate(v, name string) (pgtype.Date, error) {
	d, err := time.Parse(time.DateOnly, strings.TrimSpace(v))
	if err != nil {
		return pgtype.Date{}, fmt.Errorf("%w: %s is YYYY-MM-DD", ErrInvalid, name)
	}
	if y := d.Year(); y < 2000 || y > 2100 {
		return pgtype.Date{}, fmt.Errorf("%w: %s is out of range", ErrInvalid, name)
	}
	return pgtype.Date{Time: d, Valid: true}, nil
}

func optText(v string) pgtype.Text { return pgtype.Text{String: v, Valid: v != ""} }

// sniff accepts photos (JPEG, PNG, WebP, HEIC/HEIF) and PDF by content, not
// by the file name or the client's Content-Type.
func sniff(data []byte) (contentType, kind, ext string, ok bool) {
	if len(data) >= 12 && string(data[4:8]) == "ftyp" {
		switch string(data[8:12]) {
		case "heic", "heix", "hevc", "heim", "heis", "mif1", "msf1":
			return "image/heic", "image", ".heic", true
		}
	}
	switch ct := http.DetectContentType(data); ct {
	case "application/pdf":
		return ct, "pdf", ".pdf", true
	case "image/jpeg":
		return ct, "image", ".jpg", true
	case "image/png":
		return ct, "image", ".png", true
	case "image/webp":
		return ct, "image", ".webp", true
	}
	return "", "", "", false
}

func cleanName(name, ext string) string {
	name = path.Base(strings.ReplaceAll(strings.TrimSpace(name), `\`, "/"))
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, name)
	if name == "" || name == "." || name == "/" {
		name = "tebligat" + ext
	}
	if r := []rune(name); len(r) > 200 {
		name = string(r[:200])
	}
	return name
}
