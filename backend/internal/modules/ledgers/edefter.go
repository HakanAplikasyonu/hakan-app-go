package ledgers

// e-Defter beyan takibi ve saklama (#1167). The office signs and submits the
// e-defter at its integrator (HAKAN does not sign or submit); afterwards it
// drops the integrator's export here (a ZIP, or the XML / PDF files). Each
// file is read for its kind, period and taxpayer (VKN / TCKN), a file of
// another taxpayer is refused, and every file is kept per taxpayer and
// period (the same file twice is kept once). Per period the screen shows
// yevmiye, kebir, yevmiye beratı and kebir beratı and a status; the office
// page shows every e-defter taxpayer × period of a year.
//
// Complete: yevmiye + yevmiye beratı + kebir beratı. Since January 2025
// only the kebir's berat is uploaded to GİB, so the kebir file itself is
// shown but not required. A berat whose book is not known (an old upload
// without -YB- / -KB- in its name) counts as the yevmiye's.

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ledgers/parse"
	periodsusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/periods/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/periodq"
)

// Statuses of an e-defter period.
const (
	// EDefterComplete: yevmiye, yevmiye beratı and kebir beratı are kept.
	EDefterComplete = "complete"
	// EDefterBeratWaiting: the yevmiye is kept, a berat is not, the
	// deadline has not passed.
	EDefterBeratWaiting = "berat_waiting"
	// EDefterMissing: no yevmiye yet, the deadline has not passed.
	EDefterMissing = "missing"
	// EDefterOverdue: something required is missing after the deadline.
	EDefterOverdue = "overdue"
	// EDefterOpen: the period has not ended.
	EDefterOpen = "open"
	// EDefterNotExpected: before the engagement started, no file.
	EDefterNotExpected = "not_expected"
)

// RetentionYears: e-defter files and berats are kept for ten years (VUK
// 253); the screens say so.
const RetentionYears = 10

// Import limits.
const (
	// MaxImportBytes: one import request (all files).
	MaxImportBytes = 100 << 20
	// MaxImportFiles: files (after unpacking ZIPs) of one import.
	MaxImportFiles = 300
	// maxImportEntry: one file of an import (an e-defter XML is large).
	maxImportEntry = 64 << 20
)

// Reasons an imported file is refused.
const (
	ReasonVKNMismatch  = "vkn_mismatch"
	ReasonNoPeriod     = "no_period"
	ReasonFuture       = "future_period"
	ReasonNotEDefter   = "not_edefter"
	ReasonUnsupported  = "unsupported"
	ReasonTooLarge     = "too_large"
	ReasonTooManyFiles = "too_many_files"
	ReasonBadZip       = "bad_zip"
)

var taxIDRe = regexp.MustCompile(`^[0-9]{10,11}$`)

// NamedFile is one uploaded file.
type NamedFile struct {
	Name string
	Data []byte
}

// ImportInput is one drop of e-defter files.
type ImportInput struct {
	Files []NamedFile
	// Period: used for a file whose period cannot be read (a PDF without a
	// GİB name); empty: such a file is refused.
	Period string
	UserID int64
}

// ImportFile is what happened to one file.
type ImportFile struct {
	FileName string `json:"file_name"`
	// Status: created, replayed (kept before) or rejected.
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
	Kind    string `json:"kind,omitempty"`
	Period  string `json:"period,omitempty"`
	BeratOf string `json:"berat_of,omitempty"`
}

// ImportResult lists the files of an import.
type ImportResult struct {
	Files    []ImportFile `json:"files"`
	Created  int          `json:"created"`
	Replayed int          `json:"replayed"`
	Rejected int          `json:"rejected"`
}

// Import statuses.
const (
	ImportCreated  = "created"
	ImportReplayed = "replayed"
	ImportRejected = "rejected"
)

// expand unpacks ZIPs (one nested level) into their XML and PDF files.
func expand(files []NamedFile) ([]NamedFile, []ImportFile) {
	var out []NamedFile
	var bad []ImportFile
	var walk func(f NamedFile, depth int)
	walk = func(f NamedFile, depth int) {
		switch parse.DetectFormat(f.Name, f.Data) {
		case "xml", "pdf":
			out = append(out, f)
			return
		case "zip":
		default:
			bad = append(bad, ImportFile{FileName: baseName(f.Name), Status: ImportRejected, Reason: ReasonUnsupported})
			return
		}
		if depth > 1 {
			bad = append(bad, ImportFile{FileName: baseName(f.Name), Status: ImportRejected, Reason: ReasonUnsupported})
			return
		}
		zr, err := zip.NewReader(bytes.NewReader(f.Data), int64(len(f.Data)))
		if err != nil {
			bad = append(bad, ImportFile{FileName: baseName(f.Name), Status: ImportRejected, Reason: ReasonBadZip})
			return
		}
		for _, e := range zr.File {
			if e.FileInfo().IsDir() || strings.HasPrefix(path.Base(e.Name), ".") || strings.Contains(e.Name, "__MACOSX") {
				continue
			}
			if len(out)+len(bad) >= MaxImportFiles {
				bad = append(bad, ImportFile{FileName: baseName(e.Name), Status: ImportRejected, Reason: ReasonTooManyFiles})
				return
			}
			if e.UncompressedSize64 > maxImportEntry {
				bad = append(bad, ImportFile{FileName: baseName(e.Name), Status: ImportRejected, Reason: ReasonTooLarge})
				continue
			}
			rc, err := e.Open()
			if err != nil {
				bad = append(bad, ImportFile{FileName: baseName(e.Name), Status: ImportRejected, Reason: ReasonBadZip})
				continue
			}
			b, err := io.ReadAll(io.LimitReader(rc, maxImportEntry+1))
			_ = rc.Close()
			if err != nil || len(b) > maxImportEntry {
				bad = append(bad, ImportFile{FileName: baseName(e.Name), Status: ImportRejected, Reason: ReasonTooLarge})
				continue
			}
			if len(b) == 0 {
				continue
			}
			walk(NamedFile{Name: e.Name, Data: b}, depth+1)
		}
	}
	for _, f := range files {
		if len(out)+len(bad) >= MaxImportFiles {
			bad = append(bad, ImportFile{FileName: baseName(f.Name), Status: ImportRejected, Reason: ReasonTooManyFiles})
			continue
		}
		walk(f, 0)
	}
	return out, bad
}

func baseName(n string) string {
	return path.Base(strings.ReplaceAll(n, `\`, "/"))
}

// Classify reads one e-defter file: its kind, period, berat part and VKN,
// or why it is refused. taxID is the engagement's taxpayer; fallback the
// period for a file that does not tell; current the current month.
func Classify(f NamedFile, taxID, fallback, current string) (parse.EDefterMeta, string) {
	var m parse.EDefterMeta
	switch parse.DetectFormat(f.Name, f.Data) {
	case "xml":
		m = parse.ReadEDefterMeta(f.Name, f.Data)
		if m.Kind == parse.KindOther && m.Period == "" && m.TaxID == "" {
			return m, ReasonNotEDefter
		}
	case "pdf":
		m = parse.MetaFromName(f.Name)
		m.Kind = parse.KindOther
	default:
		return m, ReasonUnsupported
	}
	if m.TaxID != "" && taxID != "" && m.TaxID != taxID {
		return m, ReasonVKNMismatch
	}
	if m.Period == "" {
		m.Period = fallback
	}
	if !periodq.Valid(m.Period) {
		return m, ReasonNoPeriod
	}
	if m.Period > current {
		return m, ReasonFuture
	}
	return m, ""
}

// Import keeps the e-defter files of one drop.
func (s *Service) Import(ctx context.Context, sub Subject, in ImportInput) (ImportResult, error) {
	if in.Period != "" && !periodq.Valid(in.Period) {
		return ImportResult{}, fmt.Errorf("%w: period must be YYYY-MM", ErrInvalid)
	}
	if len(in.Files) == 0 {
		return ImportResult{}, fmt.Errorf("%w: no file", ErrInvalid)
	}
	if s.store == nil {
		return ImportResult{}, ErrStorageMissing
	}
	tp, err := s.q.GetLedgerTaxpayer(ctx, db.GetLedgerTaxpayerParams{OrganizationID: sub.OrganizationID, EngagementID: sub.EngagementID})
	if err != nil {
		return ImportResult{}, fmt.Errorf("ledgers: taxpayer: %w", err)
	}
	files, bad := expand(in.Files)
	out := ImportResult{Files: make([]ImportFile, 0, len(files)+len(bad))}
	current := monthOf(s.now().In(istanbul())).Format("2006-01")
	for _, f := range files {
		m, reason := Classify(f, tp.TaxID, in.Period, current)
		row := ImportFile{FileName: baseName(f.Name), Kind: m.Kind, Period: m.Period, BeratOf: m.BeratOf}
		if reason != "" {
			row.Status, row.Reason = ImportRejected, reason
			out.Files = append(out.Files, row)
			continue
		}
		meta := m
		res, err := s.storeFile(ctx, sub, fileInput{
			FileName: baseName(f.Name), Data: f.Data, Period: m.Period, Kind: m.Kind, BeratOf: m.BeratOf,
			TaxID: m.TaxID, UserID: in.UserID, Meta: &meta,
		})
		switch {
		case errors.Is(err, ErrUnsupported):
			row.Status, row.Reason = ImportRejected, ReasonUnsupported
		case errors.Is(err, ErrInvalid):
			row.Status, row.Reason = ImportRejected, ReasonFuture
		case err != nil:
			return ImportResult{}, err
		case res.Replayed:
			row.Status = ImportReplayed
		default:
			row.Status = ImportCreated
		}
		out.Files = append(out.Files, row)
	}
	out.Files = append(out.Files, bad...)
	for _, f := range out.Files {
		switch f.Status {
		case ImportCreated:
			out.Created++
		case ImportReplayed:
			out.Replayed++
		default:
			out.Rejected++
		}
	}
	if out.Created > 0 {
		s.changed(ctx, sub)
	}
	return out, nil
}

// EDefterFile is the part of a kept file the period status reads.
type EDefterFile struct {
	Kind, Period, BeratOf string
}

// EDefterPeriod is one month (or quarter, keyed by its last month) of the
// e-defter grid.
type EDefterPeriod struct {
	Period       string `json:"period"`
	Yevmiye      bool   `json:"yevmiye"`
	Kebir        bool   `json:"kebir"`
	YevmiyeBerat bool   `json:"yevmiye_berat"`
	KebirBerat   bool   `json:"kebir_berat"`
	Status       string `json:"status"`
	// DueDate: the last day to upload the berats (YYYY-MM-DD).
	DueDate string `json:"due_date"`
	// DueOverridden: the office entered the day (GİB extension).
	DueOverridden bool `json:"due_overridden"`
}

// Incomplete reports a period that has ended and is not complete.
func (p EDefterPeriod) Incomplete() bool {
	switch p.Status {
	case EDefterMissing, EDefterBeratWaiting, EDefterOverdue:
		return true
	}
	return false
}

// MissingParts lists what a period lacks: yevmiye, yevmiye_berat,
// kebir_berat.
func (p EDefterPeriod) MissingParts() []string {
	var out []string
	if !p.Yevmiye {
		out = append(out, "yevmiye")
	}
	if !p.YevmiyeBerat {
		out = append(out, "yevmiye_berat")
	}
	if !p.KebirBerat {
		out = append(out, "kebir_berat")
	}
	return out
}

// DueRule gives the berat deadline of a period: the office's override, or
// the default rule (periods/usecase EDefterBeratDueDate).
type DueRule struct {
	Legal     bool
	Overrides map[string]time.Time
}

// Due is the deadline of period (YYYY-MM, a month or a quarter's last
// month).
func (r DueRule) Due(period string) (time.Time, bool) {
	if d, ok := r.Overrides[period]; ok {
		return d, true
	}
	d, _, err := periodsusecase.EDefterBeratDueDate(period, r.Legal)
	if err != nil {
		return time.Time{}, false
	}
	return d, false
}

// YearPeriods lists the periods of year: 12 months, or 4 quarters keyed by
// their last month.
func YearPeriods(kind string, year int) []string {
	step, first := 1, 1
	if kind == PeriodQuarterly {
		step, first = 3, 3
	}
	var out []string
	for m := first; m <= 12; m += step {
		out = append(out, fmt.Sprintf("%04d-%02d", year, m))
	}
	return out
}

// BuildEDefterPeriods is the status of each period. lastCompleted is the
// last month that has ended; first the first expected period (the
// engagement start, empty: every period); today the day in Türkiye.
func BuildEDefterPeriods(kind string, periods []string, files []EDefterFile, rule DueRule, lastCompleted, first string, today time.Time) []EDefterPeriod {
	have := map[string]*EDefterPeriod{}
	for _, p := range periods {
		have[p] = &EDefterPeriod{Period: p}
	}
	for _, f := range files {
		r := have[Bucket(kind, f.Period)]
		if r == nil {
			continue
		}
		switch f.Kind {
		case parse.KindYevmiye:
			r.Yevmiye = true
		case parse.KindKebir:
			r.Kebir = true
		case parse.KindBerat:
			if f.BeratOf == parse.BeratOfKebir {
				r.KebirBerat = true
			} else {
				r.YevmiyeBerat = true
			}
		}
	}
	day := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	out := make([]EDefterPeriod, 0, len(periods))
	for _, p := range periods {
		r := *have[p]
		due, over := rule.Due(p)
		if !due.IsZero() {
			r.DueDate, r.DueOverridden = due.Format(time.DateOnly), over
		}
		any := r.Yevmiye || r.Kebir || r.YevmiyeBerat || r.KebirBerat
		dueDay := time.Date(due.Year(), due.Month(), due.Day(), 0, 0, 0, 0, time.UTC)
		switch {
		case r.Yevmiye && r.YevmiyeBerat && r.KebirBerat:
			r.Status = EDefterComplete
		case p > lastCompleted:
			r.Status = EDefterOpen
		case !any && first != "" && p < first:
			r.Status = EDefterNotExpected
		case !due.IsZero() && day.After(dueDay):
			r.Status = EDefterOverdue
		case r.Yevmiye:
			r.Status = EDefterBeratWaiting
		default:
			r.Status = EDefterMissing
		}
		out = append(out, r)
	}
	return out
}

// lastCompletedBucket is the last period that has ended: the last
// completed month, or the last completed quarter.
func lastCompletedBucket(kind string, now time.Time) string {
	last, _ := parsePeriod(LastCompleted(now))
	if kind == PeriodQuarterly {
		for int(last.Month())%3 != 0 {
			last = last.AddDate(0, -1, 0)
		}
	}
	return last.Format("2006-01")
}

func firstBucket(kind string, started time.Time) string {
	if started.IsZero() {
		return ""
	}
	return Bucket(kind, monthOf(started.In(istanbul())).Format("2006-01"))
}

func todayIn(now time.Time) time.Time {
	t := now.In(istanbul())
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func (s *Service) dueRule(ctx context.Context, orgID int64, legal bool) (DueRule, error) {
	rows, err := s.q.ListEDefterDeadlineOverrides(ctx, orgID)
	if err != nil {
		return DueRule{}, fmt.Errorf("ledgers: deadline overrides: %w", err)
	}
	r := DueRule{Legal: legal, Overrides: make(map[string]time.Time, len(rows))}
	for _, o := range rows {
		if o.DueDate.Valid {
			r.Overrides[o.Period] = o.DueDate.Time
		}
	}
	return r, nil
}

// EDefterView is the e-defter grid of one taxpayer and year.
type EDefterView struct {
	Year       int    `json:"year"`
	PeriodKind string `json:"period_kind"`
	EDefter    bool   `json:"e_defter"`
	// TaxpayerKind: legal (şirket) or individual (şahıs); the deadline
	// day depends on it.
	TaxpayerKind   string          `json:"taxpayer_kind"`
	Today          string          `json:"today"`
	Periods        []EDefterPeriod `json:"periods"`
	RetentionYears int             `json:"retention_years"`
	FetchAvailable bool            `json:"fetch_available"`
}

// ValidYear checks a year of the e-defter screens.
func ValidYear(y int) bool { return y >= 2010 && y <= 2100 }

// EDefter answers the e-defter grid of one taxpayer.
func (s *Service) EDefter(ctx context.Context, sub Subject, year int) (EDefterView, error) {
	now := s.now()
	if year == 0 {
		year = lastCompletedYear(now)
	}
	if !ValidYear(year) {
		return EDefterView{}, fmt.Errorf("%w: year", ErrInvalid)
	}
	set, err := s.settings(ctx, sub)
	if err != nil {
		return EDefterView{}, err
	}
	tp, err := s.q.GetLedgerTaxpayer(ctx, db.GetLedgerTaxpayerParams{OrganizationID: sub.OrganizationID, EngagementID: sub.EngagementID})
	if err != nil {
		return EDefterView{}, fmt.Errorf("ledgers: taxpayer: %w", err)
	}
	rule, err := s.dueRule(ctx, sub.OrganizationID, tp.Kind == "legal")
	if err != nil {
		return EDefterView{}, err
	}
	items, err := s.items(ctx, sub)
	if err != nil {
		return EDefterView{}, err
	}
	files := make([]EDefterFile, 0, len(items))
	for _, it := range items {
		files = append(files, EDefterFile{Kind: it.Kind, Period: it.Period, BeratOf: it.BeratOf})
	}
	kind := set.PeriodKind
	periods := BuildEDefterPeriods(kind, YearPeriods(kind, year), files, rule,
		lastCompletedBucket(kind, now), firstBucket(kind, startOf(sub.StartedAt, items)), todayIn(now))
	return EDefterView{
		Year: year, PeriodKind: kind, EDefter: set.EDefter, TaxpayerKind: tp.Kind,
		Today: todayIn(now).Format(time.DateOnly), Periods: periods, RetentionYears: RetentionYears,
		FetchAvailable: s.fetch != nil && sub.TaxpayerID > 0 && s.fetch(ctx, sub.TaxpayerID),
	}, nil
}

// lastCompletedYear: the year of the last completed month.
func lastCompletedYear(now time.Time) int {
	t, _ := parsePeriod(LastCompleted(now))
	return t.Year()
}

// ArchiveFile is one file of a year's ZIP.
type ArchiveFile struct {
	Name       string
	StorageKey string
}

// archiveName: "2026-01/yevmiye/<file>" (berats under berat).
func archiveName(period, kind, file string) string {
	dir := "diger"
	switch kind {
	case parse.KindYevmiye:
		dir = "yevmiye"
	case parse.KindKebir:
		dir = "kebir"
	case parse.KindBerat:
		dir = "berat"
	}
	return period + "/" + dir + "/" + file
}

// Archive lists the e-defter files of a taxpayer's year for the ZIP;
// ErrNotFound when there are none.
func (s *Service) Archive(ctx context.Context, sub Subject, year int) ([]ArchiveFile, error) {
	if !ValidYear(year) {
		return nil, fmt.Errorf("%w: year", ErrInvalid)
	}
	if s.store == nil {
		return nil, ErrStorageMissing
	}
	rows, err := s.q.ListLedgerArchiveFiles(ctx, db.ListLedgerArchiveFilesParams{
		OrganizationID: sub.OrganizationID, EngagementID: sub.EngagementID,
		PeriodFrom: fmt.Sprintf("%04d-01", year), PeriodTo: fmt.Sprintf("%04d-12", year),
	})
	if err != nil {
		return nil, fmt.Errorf("ledgers: archive: %w", err)
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	seen := map[string]bool{}
	out := make([]ArchiveFile, 0, len(rows))
	for _, r := range rows {
		name := archiveName(r.Period, r.Kind, r.FileName)
		if seen[name] {
			ext := path.Ext(name)
			name = strings.TrimSuffix(name, ext) + "-" + strconv.FormatInt(r.ID, 10) + ext
		}
		seen[name] = true
		out = append(out, ArchiveFile{Name: name, StorageKey: r.StorageKey})
	}
	return out, nil
}

// WriteArchive writes the files as a ZIP to w. A file missing from the
// store is skipped (logged): the ZIP holds what is there.
func (s *Service) WriteArchive(ctx context.Context, w io.Writer, files []ArchiveFile) error {
	zw := zip.NewWriter(w)
	for _, f := range files {
		rc, _, err := s.store.Download(ctx, f.StorageKey)
		if err != nil {
			s.log.WarnContext(ctx, "ledgers: archive download", "key", f.StorageKey, "error", err)
			continue
		}
		fw, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: zip.Deflate, Modified: s.now()})
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, err = io.Copy(fw, rc)
		_ = rc.Close()
		if err != nil {
			return err
		}
	}
	return zw.Close()
}

// OfficeFilter selects the rows of the office e-Defter page.
type OfficeFilter struct {
	OrganizationID int64
	AllEngagements bool
	UserID         int64
	Year           int
	// OnlyIncomplete: only taxpayers with an incomplete ended period.
	OnlyIncomplete bool
}

// OfficeRow is one taxpayer of the office e-Defter page.
type OfficeRow struct {
	EngagementUUID string          `json:"engagement_uuid"`
	TaxpayerTitle  string          `json:"taxpayer_title"`
	TaxpayerTaxID  string          `json:"taxpayer_tax_id"`
	TaxpayerKind   string          `json:"taxpayer_kind"`
	PeriodKind     string          `json:"period_kind"`
	Periods        []EDefterPeriod `json:"periods"`
	Complete       int             `json:"complete"`
	Incomplete     int             `json:"incomplete"`
	Overdue        int             `json:"overdue"`
	// NextDue: the nearest deadline of an incomplete period that has not
	// passed (YYYY-MM-DD), null when none.
	NextDue       *string `json:"next_due"`
	NextDuePeriod *string `json:"next_due_period"`
}

// DeadlineOverride is a deadline the office entered (GİB extension).
type DeadlineOverride struct {
	Period  string `json:"period"`
	DueDate string `json:"due_date"`
	Note    string `json:"note"`
}

// Office is the office e-Defter page.
type Office struct {
	Year           int                `json:"year"`
	Today          string             `json:"today"`
	Items          []OfficeRow        `json:"items"`
	Taxpayers      int                `json:"taxpayers"`
	Incomplete     int                `json:"incomplete"`
	Overdue        int                `json:"overdue"`
	Overrides      []DeadlineOverride `json:"overrides"`
	RetentionYears int                `json:"retention_years"`
	// Rule: the default deadline (months after the period, day for şahıs
	// and şirket), shown on the page.
	Rule DeadlineRule `json:"rule"`
}

// DeadlineRule describes the default deadline.
type DeadlineRule struct {
	MonthsAfter   int `json:"months_after"`
	DayIndividual int `json:"day_individual"`
	DayLegal      int `json:"day_legal"`
}

// DefaultRule is the rule of periods/usecase.
var DefaultRule = DeadlineRule{
	MonthsAfter:   periodsusecase.EDefterBeratMonthsAfter,
	DayIndividual: periodsusecase.EDefterBeratDayIndividual,
	DayLegal:      periodsusecase.EDefterBeratDayLegal,
}

func overrideRows(rows []db.ListEDefterDeadlineOverridesRow) []DeadlineOverride {
	out := make([]DeadlineOverride, 0, len(rows))
	for _, o := range rows {
		out = append(out, DeadlineOverride{Period: o.Period, DueDate: o.DueDate.Time.Format(time.DateOnly), Note: o.Note})
	}
	return out
}

// OfficeEDefter answers the office e-Defter page.
func (s *Service) OfficeEDefter(ctx context.Context, f OfficeFilter) (Office, error) {
	now := s.now()
	if f.Year == 0 {
		f.Year = lastCompletedYear(now)
	}
	if !ValidYear(f.Year) {
		return Office{}, fmt.Errorf("%w: year", ErrInvalid)
	}
	engs, err := s.q.ListEDefterEngagements(ctx, db.ListEDefterEngagementsParams{
		OrganizationID: f.OrganizationID, AllEngagements: f.AllEngagements, UserID: f.UserID,
	})
	if err != nil {
		return Office{}, fmt.Errorf("ledgers: e-defter engagements: %w", err)
	}
	ov, err := s.q.ListEDefterDeadlineOverrides(ctx, f.OrganizationID)
	if err != nil {
		return Office{}, fmt.Errorf("ledgers: deadline overrides: %w", err)
	}
	overrides := map[string]time.Time{}
	for _, o := range ov {
		overrides[o.Period] = o.DueDate.Time
	}
	ids := make([]int64, 0, len(engs))
	for _, e := range engs {
		ids = append(ids, e.ID)
	}
	byEng := map[int64][]EDefterFile{}
	if len(ids) > 0 {
		rows, err := s.q.ListEDefterFiles(ctx, db.ListEDefterFilesParams{
			OrganizationID: f.OrganizationID, EngagementIds: ids,
			PeriodFrom: fmt.Sprintf("%04d-01", f.Year), PeriodTo: fmt.Sprintf("%04d-12", f.Year),
		})
		if err != nil {
			return Office{}, fmt.Errorf("ledgers: e-defter files: %w", err)
		}
		for _, r := range rows {
			byEng[r.EngagementID] = append(byEng[r.EngagementID], EDefterFile{Kind: r.Kind, Period: r.Period, BeratOf: r.BeratOf.String})
		}
	}
	today := todayIn(now)
	out := Office{Year: f.Year, Today: today.Format(time.DateOnly), Items: []OfficeRow{}, Overrides: overrideRows(ov),
		RetentionYears: RetentionYears, Rule: DefaultRule}
	for _, e := range engs {
		kind := e.PeriodKind
		var started time.Time
		if e.StartedAt.Valid {
			started = e.StartedAt.Time
		}
		// As the taxpayer's screen: an earlier book moves the start back.
		for _, f := range byEng[e.ID] {
			if t, ok := parsePeriod(f.Period); ok && (started.IsZero() || t.Before(monthOf(started.In(istanbul())))) {
				started = t
			}
		}
		periods := BuildEDefterPeriods(kind, YearPeriods(kind, f.Year), byEng[e.ID],
			DueRule{Legal: e.TaxpayerKind == "legal", Overrides: overrides},
			lastCompletedBucket(kind, now), firstBucket(kind, started), today)
		row := OfficeRow{EngagementUUID: e.Uuid.String(), TaxpayerTitle: e.TaxpayerTitle, TaxpayerTaxID: e.TaxpayerTaxID,
			TaxpayerKind: e.TaxpayerKind, PeriodKind: kind, Periods: periods}
		for _, p := range periods {
			switch {
			case p.Status == EDefterComplete:
				row.Complete++
			case p.Incomplete():
				row.Incomplete++
				if p.Status == EDefterOverdue {
					row.Overdue++
				} else if p.DueDate != "" && (row.NextDue == nil || p.DueDate < *row.NextDue) {
					d, per := p.DueDate, p.Period
					row.NextDue, row.NextDuePeriod = &d, &per
				}
			}
		}
		out.Taxpayers++
		if row.Incomplete > 0 {
			out.Incomplete++
		}
		if row.Overdue > 0 {
			out.Overdue++
		}
		if f.OnlyIncomplete && row.Incomplete == 0 {
			continue
		}
		out.Items = append(out.Items, row)
	}
	sort.SliceStable(out.Items, func(i, j int) bool {
		a, b := out.Items[i], out.Items[j]
		return a.Overdue > b.Overdue
	})
	return out, nil
}

// SetDeadline sets (dueDate YYYY-MM-DD) or clears (empty) the office's
// deadline of a period.
func (s *Service) SetDeadline(ctx context.Context, orgID int64, period, dueDate, note string, userID int64) (*DeadlineOverride, error) {
	if !periodq.Valid(period) {
		return nil, fmt.Errorf("%w: period must be YYYY-MM", ErrInvalid)
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) > 300 {
		return nil, fmt.Errorf("%w: note is too long", ErrInvalid)
	}
	if dueDate == "" {
		if _, err := s.q.DeleteEDefterDeadlineOverride(ctx, db.DeleteEDefterDeadlineOverrideParams{OrganizationID: orgID, Period: period}); err != nil {
			return nil, fmt.Errorf("ledgers: delete deadline: %w", err)
		}
		return nil, nil
	}
	d, err := time.Parse(time.DateOnly, dueDate)
	if err != nil {
		return nil, fmt.Errorf("%w: due_date must be YYYY-MM-DD", ErrInvalid)
	}
	p, _ := parsePeriod(period)
	if !d.After(p.AddDate(0, 1, -1)) || d.After(p.AddDate(2, 0, 0)) {
		return nil, fmt.Errorf("%w: due_date must be after the period and within two years", ErrInvalid)
	}
	row, err := s.q.UpsertEDefterDeadlineOverride(ctx, db.UpsertEDefterDeadlineOverrideParams{
		OrganizationID: orgID, Period: period, DueDate: pgtype.Date{Time: d, Valid: true}, Note: note,
		UpdatedBy: pgtype.Int8{Int64: userID, Valid: userID > 0},
	})
	if err != nil {
		return nil, fmt.Errorf("ledgers: save deadline: %w", err)
	}
	return &DeadlineOverride{Period: row.Period, DueDate: row.DueDate.Time.Format(time.DateOnly), Note: row.Note}, nil
}
