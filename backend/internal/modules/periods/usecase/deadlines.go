package usecase

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/taxreturns"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/workday"
)

// Beyan takvimi (#1145, denetim 48-49): bütün mükelleflerin önümüzdeki
// (ve geçmiş, verilmemiş) beyan son günleri tek listede. Yalnız sunucunun
// yasal son gününü hesaplayabildiği türler yer alır:
//
//   - kdv1, kdv2: izleyen ayın 28'i (KDVK 41, 46);
//   - muhsgk, damga: izleyen ayın 26'sı (GVK 98, DVK 22);
//   - babs: izleyen ayın son günü (VUK 396 Sıra No.lu Tebliğ);
//   - gecici: üç aylık dönemi izleyen ikinci ayın 17'si; yalnız Mart,
//     Haziran ve Eylül dönemleri (GVK 120; dördüncü dönem verilmez).
//
// Son gün hafta sonu ya da resmi tatile denk gelirse ilk iş gününe kayar
// (VUK 18, workday). Yıllık gelir / kurumlar, e-defter beratı gibi türler
// için sunucuda kural ya da kayıt yok; listede yer almaz.

// KindGecici: geçici vergi beyannamesi. tax_returns kaydı yoktur, bu yüzden
// yükümlülüğü ve durumu her zaman "bilinmiyor"dur, gecikti denmez.
const KindGecici = "gecici"

// DeadlineKinds are the kinds of the office deadline list, in screen order.
var DeadlineKinds = []string{
	taxreturns.KindKDV1, taxreturns.KindKDV2, taxreturns.KindMUHSGK,
	taxreturns.KindStamp, taxreturns.KindBABS, KindGecici,
}

// ValidDeadlineKind reports whether k is a kind of the deadline list.
func ValidDeadlineKind(k string) bool {
	for _, x := range DeadlineKinds {
		if x == k {
			return true
		}
	}
	return false
}

// hasRecords: the kind is kept in tax_returns, so its obligation follows
// from the taxpayer's records (#1145).
func hasRecords(kind string) bool { return kind != KindGecici }

// ErrNoDeadline: the kind is not filed for the period (geçici vergi for a
// month that does not end a quarter, or the fourth quarter).
var ErrNoDeadline = errors.New("periods: no deadline for the kind in the period")

// KindDueDate is the legal filing deadline of kind for period (YYYY-MM),
// moved to the next working day; rolled tells whether it moved.
func KindDueDate(kind, period string) (due time.Time, rolled bool, err error) {
	if kind != KindGecici {
		return taxreturns.DueDate(kind, period)
	}
	start, err := taxreturns.ParsePeriod(period)
	if err != nil {
		return time.Time{}, false, err
	}
	if m := start.Month(); m != time.March && m != time.June && m != time.September {
		return time.Time{}, false, ErrNoDeadline
	}
	due = time.Date(start.Year(), start.Month()+2, 17, 0, 0, 0, 0, taxreturns.Istanbul)
	due, rolled = workday.Next(due)
	return due, rolled, nil
}

// Deadline list limits.
const (
	// DefaultDeadlineDays: without ?to the window ends 30 days after today.
	DefaultDeadlineDays = 30
	// MaxDeadlineWindow: from .. to spans at most this many days.
	MaxDeadlineWindow = 200
	// DefaultDeadlineLimit / MaxDeadlineLimit: page size.
	DefaultDeadlineLimit = 200
	MaxDeadlineLimit     = 500
	// MaxDeadlineEngagements: engagements read at most (the SQL LIMIT).
	MaxDeadlineEngagements = 5000
)

// Obligations of a deadline row (the frontend's obligation() rule).
const (
	ObligationYes     = "yes"
	ObligationNo      = "no"
	ObligationUnknown = "unknown"
)

// Statuses of a deadline row.
const (
	DeadlineFiled    = "filed"
	DeadlineNotFiled = "not_filed"
	DeadlineUnknown  = "unknown"
)

// AssigneeFilter narrows a list by the engagement's assigned staff. The
// zero value does not filter.
type AssigneeFilter struct {
	// Unassigned: only engagements nobody is assigned to.
	Unassigned bool
	// UserID: only engagements this member (internal id) is assigned to.
	UserID int64
	// User: only engagements this member (uuid) is assigned to.
	User uuid.UUID
}

// ParseAssignee reads ?assignee=: "" (everyone), "me" (self), "none"
// (unassigned) or a member's uuid.
func ParseAssignee(v string, self int64) (AssigneeFilter, error) {
	switch v = strings.TrimSpace(v); v {
	case "", "all":
		return AssigneeFilter{}, nil
	case "me":
		if self <= 0 {
			return AssigneeFilter{}, fmt.Errorf("%w: assignee", ErrInvalid)
		}
		return AssigneeFilter{UserID: self}, nil
	case "none":
		return AssigneeFilter{Unassigned: true}, nil
	}
	id, err := uuid.Parse(v)
	if err != nil || id == uuid.Nil {
		return AssigneeFilter{}, fmt.Errorf("%w: assignee must be me, none or a member uuid", ErrInvalid)
	}
	return AssigneeFilter{User: id}, nil
}

// DeadlineFilter selects the rows of the deadline list.
type DeadlineFilter struct {
	OrganizationID int64
	AllEngagements bool
	UserID         int64
	Assignee       AssigneeFilter
	// From, To: YYYY-MM-DD, inclusive; empty From is today, empty To is
	// From + DefaultDeadlineDays.
	From, To string
	// Kind: one kind of DeadlineKinds; empty lists every kind.
	Kind          string
	Limit, Offset int32
}

// Assignee is a member assigned to an engagement.
type Assignee struct {
	UserUUID uuid.UUID `json:"user_uuid"`
	Name     string    `json:"name"`
}

// AssigneeName is "Ad Soyad", or the e-mail when both are empty.
func AssigneeName(name, surname, email string) string {
	if n := strings.TrimSpace(name + " " + surname); n != "" {
		return n
	}
	return email
}

// DeadlineRecords are what the deadline list reads per engagement.
type DeadlineRecords struct {
	Returns     map[MatrixKey][]CellReturn
	ReturnKinds map[int64][]ReturnKind
	Assignees   map[int64][]Assignee
}

// DeadlineRow is one taxpayer × kind × period of the list.
type DeadlineRow struct {
	EngagementUUID uuid.UUID `json:"engagement_uuid"`
	TaxpayerUUID   uuid.UUID `json:"taxpayer_uuid"`
	TaxpayerTitle  string    `json:"taxpayer_title"`
	TaxpayerTaxID  string    `json:"taxpayer_tax_id"`
	Kind           string    `json:"kind"`
	Period         string    `json:"period"`
	DueDate        string    `json:"due_date"`
	RolledForward  bool      `json:"rolled_forward"`
	// DaysLeft: calendar days from today (Türkiye) to the due date;
	// negative when it passed.
	DaysLeft int `json:"days_left"`
	// Status: filed, not_filed or unknown (no obligation data).
	Status string `json:"status"`
	// ReturnStatus: the tax return record's status, null without one.
	ReturnStatus  *string `json:"return_status"`
	PayableAmount *string `json:"payable_amount"`
	// Obligation: yes, no or unknown (same rule as the office table).
	Obligation string     `json:"obligation"`
	Assignees  []Assignee `json:"assignees"`
}

// Deadlines is one page of the deadline list.
type Deadlines struct {
	From  string        `json:"from"`
	To    string        `json:"to"`
	Today string        `json:"today"`
	Kinds []string      `json:"kinds"`
	Items []DeadlineRow `json:"items"`
	Total int64         `json:"total"`
	Limit int32         `json:"limit"`
	// Offset of the page.
	Offset int32 `json:"offset"`
	// Truncated: the office has more engagements than one list reads
	// (MaxDeadlineEngagements); narrow it with ?assignee or ?kind.
	Truncated bool `json:"truncated"`
}

// obligationOf is the office table's obligation() rule (#1145): a record
// in the period → yes; no record of any kind → unknown; records of other
// kinds only → no; a period before the kind's first record → unknown.
// Kinds without records (geçici vergi) are always unknown.
func obligationOf(kinds []ReturnKind, kind, period string, hasRecord bool) string {
	if hasRecord {
		return ObligationYes
	}
	if !hasRecords(kind) || len(kinds) == 0 {
		return ObligationUnknown
	}
	for _, k := range kinds {
		if k.Kind == kind {
			if period < k.FirstPeriod {
				return ObligationUnknown
			}
			return ObligationYes
		}
	}
	return ObligationNo
}

// deadlineSlot is one kind × period whose due date is in the window.
type deadlineSlot struct {
	kind, period string
	due          time.Time
	rolled       bool
}

// deadlineSlots lists the kind × period deadlines with a due date in
// [from, to], by due date. A deadline is at most three months after its
// period starts (geçici vergi, rolled forward), so the periods from three
// months before `from` are enough.
func deadlineSlots(from, to time.Time, kinds []string) []deadlineSlot {
	var out []deadlineSlot
	start := time.Date(from.Year(), from.Month()-3, 1, 0, 0, 0, 0, taxreturns.Istanbul)
	end := time.Date(to.Year(), to.Month(), 1, 0, 0, 0, 0, taxreturns.Istanbul)
	for p := start; !p.After(end); p = p.AddDate(0, 1, 0) {
		period := p.Format("2006-01")
		for _, k := range kinds {
			due, rolled, err := KindDueDate(k, period)
			if err != nil || due.Before(from) || due.After(to) {
				continue
			}
			out = append(out, deadlineSlot{kind: k, period: period, due: due, rolled: rolled})
		}
	}
	return out
}

func parseDay(v string) (time.Time, error) {
	return time.ParseInLocation(time.DateOnly, v, taxreturns.Istanbul)
}

// window resolves the from / to of f against today.
func window(f DeadlineFilter, today time.Time) (from, to time.Time, err error) {
	from = today
	if f.From != "" {
		if from, err = parseDay(f.From); err != nil {
			return from, to, fmt.Errorf("%w: from must be YYYY-MM-DD", ErrInvalid)
		}
	}
	to = from.AddDate(0, 0, DefaultDeadlineDays)
	if f.To != "" {
		if to, err = parseDay(f.To); err != nil {
			return from, to, fmt.Errorf("%w: to must be YYYY-MM-DD", ErrInvalid)
		}
	}
	if to.Before(from) {
		return from, to, fmt.Errorf("%w: to is before from", ErrInvalid)
	}
	if days(from, to) > MaxDeadlineWindow {
		return from, to, fmt.Errorf("%w: from .. to spans at most %d days", ErrInvalid, MaxDeadlineWindow)
	}
	return from, to, nil
}

// days counts calendar days from a to b (both Istanbul midnights).
func days(a, b time.Time) int {
	ad := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.UTC)
	bd := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.UTC)
	return int(bd.Sub(ad).Hours() / 24)
}

// Deadlines lists the filing deadlines of the office's taxpayers with a
// due date in [from, to]: per taxpayer × kind × period the due date, status
// and obligation. A kind the taxpayer does not file (obligation no) is left
// out. A deadline of unknown obligation is listed with status unknown even
// when it passed (the client, with its own today, never calls it late).
// Rows are by due date, then taxpayer, then kind.
func (s *Service) Deadlines(ctx context.Context, f DeadlineFilter) (Deadlines, error) {
	if f.OrganizationID <= 0 {
		return Deadlines{}, ErrEngagementScoped
	}
	now := s.now().In(istanbul)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, taxreturns.Istanbul)
	from, to, err := window(f, today)
	if err != nil {
		return Deadlines{}, err
	}
	kinds := DeadlineKinds
	if f.Kind != "" {
		if !ValidDeadlineKind(f.Kind) {
			return Deadlines{}, fmt.Errorf("%w: kind", ErrInvalid)
		}
		kinds = []string{f.Kind}
	}
	if f.Limit <= 0 {
		f.Limit = DefaultDeadlineLimit
	}
	f.Limit = min(f.Limit, MaxDeadlineLimit)
	f.Offset = max(f.Offset, 0)
	out := Deadlines{From: from.Format(time.DateOnly), To: to.Format(time.DateOnly), Today: today.Format(time.DateOnly),
		Kinds: kinds, Items: []DeadlineRow{}, Limit: f.Limit, Offset: f.Offset}
	slots := deadlineSlots(from, to, kinds)
	if len(slots) == 0 {
		return out, nil
	}
	engs, err := s.store.DeadlineEngagements(ctx, f)
	if err != nil {
		return Deadlines{}, err
	}
	out.Truncated = len(engs) >= MaxDeadlineEngagements
	if len(engs) == 0 {
		return out, nil
	}
	ids := make([]int64, 0, len(engs))
	for _, e := range engs {
		ids = append(ids, e.ID)
	}
	seen := map[string]bool{}
	var periods []string
	for _, sl := range slots {
		if !seen[sl.period] {
			seen[sl.period] = true
			periods = append(periods, sl.period)
		}
	}
	rec, err := s.store.DeadlineRecords(ctx, f.OrganizationID, ids, periods)
	if err != nil {
		return Deadlines{}, err
	}
	var rows []DeadlineRow
	for _, e := range engs {
		assignees := rec.Assignees[e.ID]
		if assignees == nil {
			assignees = []Assignee{}
		}
		for _, sl := range slots {
			var ret *CellReturn
			for i, r := range rec.Returns[MatrixKey{EngagementID: e.ID, Period: sl.period}] {
				if r.Kind == sl.kind {
					ret = &rec.Returns[MatrixKey{EngagementID: e.ID, Period: sl.period}][i]
					break
				}
			}
			ob := obligationOf(rec.ReturnKinds[e.ID], sl.kind, sl.period, ret != nil)
			left := days(today, sl.due)
			if ob == ObligationNo {
				continue
			}
			row := DeadlineRow{EngagementUUID: e.UUID, TaxpayerUUID: e.TaxpayerUUID, TaxpayerTitle: e.TaxpayerTitle, TaxpayerTaxID: e.TaxpayerTaxID,
				Kind: sl.kind, Period: sl.period, DueDate: sl.due.Format(time.DateOnly), RolledForward: sl.rolled, DaysLeft: left,
				Status: DeadlineNotFiled, Obligation: ob, Assignees: assignees}
			switch {
			case ob == ObligationUnknown:
				row.Status = DeadlineUnknown
			case ret != nil && ret.Status == taxreturns.StatusFiled:
				row.Status = DeadlineFiled
			}
			if ret != nil {
				st := ret.Status
				row.ReturnStatus = &st
				if ret.Status != taxreturns.StatusDraft {
					row.PayableAmount = ret.PayableAmount
				}
			}
			rows = append(rows, row)
		}
	}
	order := map[string]int{}
	for i, k := range DeadlineKinds {
		order[k] = i
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.DueDate != b.DueDate {
			return a.DueDate < b.DueDate
		}
		if a.TaxpayerTitle != b.TaxpayerTitle {
			return a.TaxpayerTitle < b.TaxpayerTitle
		}
		if a.Kind != b.Kind {
			return order[a.Kind] < order[b.Kind]
		}
		if a.Period != b.Period {
			return a.Period < b.Period
		}
		return a.EngagementUUID.String() < b.EngagementUUID.String()
	})
	out.Total = int64(len(rows))
	lo := min(int(f.Offset), len(rows))
	hi := min(lo+int(f.Limit), len(rows))
	out.Items = append(out.Items, rows[lo:hi]...)
	return out, nil
}

// e-Defter berat yükleme son günü (#1167).
//
// Kural (varsayılan; GİB duyurusuyla doğrulanmadı, araştırma notundan):
// aylık e-defterin beratları, dönemi izleyen dördüncü ayın 10'una (şahıs,
// gelir vergisi mükellefi) ya da 14'üne (şirket, kurumlar vergisi
// mükellefi) kadar GİB'e yüklenir. Ocak 2026 → 10 / 14 Mayıs 2026. 3 aylık
// yükleyen mükellefte çeyreğin son ayına aynı kural uygulanır (Mart 2026
// çeyreği → 10 / 14 Temmuz 2026). Son gün hafta sonu ya da resmi tatile
// denk gelirse ilk iş gününe kayar (VUK 18, workday).
//
// GİB süreleri sık uzatır: ofis bir dönemin son gününü elle girer
// (edefter_deadline_overrides); o zaman bu kural kullanılmaz. Sabitler
// burada tek yerde; kural değişirse yalnız bunlar değişir.
const (
	// EDefterBeratMonthsAfter: son gün dönemin son ayından kaç ay sonra.
	EDefterBeratMonthsAfter = 4
	// EDefterBeratDayIndividual: şahıs (gelir vergisi) mükellefinin günü.
	EDefterBeratDayIndividual = 10
	// EDefterBeratDayLegal: şirket (kurumlar vergisi) mükellefinin günü.
	EDefterBeratDayLegal = 14
)

// EDefterBeratDueDate is the default last day to upload the berat of the
// e-defter of period (YYYY-MM, the month or the last month of a quarter);
// legal is a company (kurumlar vergisi mükellefi). rolled tells whether it
// moved to the next working day.
func EDefterBeratDueDate(period string, legal bool) (due time.Time, rolled bool, err error) {
	start, err := taxreturns.ParsePeriod(period)
	if err != nil {
		return time.Time{}, false, err
	}
	day := EDefterBeratDayIndividual
	if legal {
		day = EDefterBeratDayLegal
	}
	due = time.Date(start.Year(), start.Month()+EDefterBeratMonthsAfter, day, 0, 0, 0, 0, taxreturns.Istanbul)
	due, rolled = workday.Next(due)
	return due, rolled, nil
}
