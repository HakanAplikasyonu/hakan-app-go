package effort

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

var monthRe = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

// ParseMonth parses "YYYY-MM" into the Istanbul month bounds.
func ParseMonth(m string) (time.Time, time.Time, error) {
	if !monthRe.MatchString(m) {
		return time.Time{}, time.Time{}, ErrInvalid
	}
	t, err := time.ParseInLocation("2006-01", m, Istanbul)
	if err != nil {
		return time.Time{}, time.Time{}, ErrInvalid
	}
	return t, t.AddDate(0, 1, 0), nil
}

func dec(n pgtype.Numeric) (decimal.Decimal, bool) {
	if !n.Valid || n.Int == nil {
		return decimal.Zero, false
	}
	return decimal.NewFromBigInt(n.Int, n.Exp), true
}

func num(d decimal.Decimal) pgtype.Numeric {
	return pgtype.Numeric{Int: d.Coefficient(), Exp: d.Exponent(), Valid: true}
}

// money is the display form of an amount: rounded to kuruş only here, the
// sums before it are exact.
func money(d decimal.Decimal) *string {
	v := d.StringFixed(2)
	return &v
}

// Piece is the part of an entry on one Istanbul day.
type Piece struct {
	// Day is the Istanbul midnight of the day.
	Day     time.Time
	Seconds int64
}

// DayPieces splits an entry [start, end] holding active seconds over the
// Istanbul days it touches, in proportion to the wall-clock time on each
// day. The pieces add up to active exactly (largest remainder). An entry
// with no length is all on its start day.
func DayPieces(start, end time.Time, active int64) []Piece {
	first := DayStart(start)
	if !end.After(start) || !end.After(first.AddDate(0, 0, 1)) {
		return []Piece{{Day: first, Seconds: active}}
	}
	var days []time.Time
	var walls []int64
	for d := first; d.Before(end); d = d.AddDate(0, 0, 1) {
		next := d.AddDate(0, 0, 1)
		from, to := start, end
		if d.After(from) {
			from = d
		}
		if next.Before(to) {
			to = next
		}
		days = append(days, d)
		walls = append(walls, int64(to.Sub(from)/time.Second))
	}
	parts := Apportion(active, walls)
	out := make([]Piece, 0, len(days))
	for i, d := range days {
		out = append(out, Piece{Day: d, Seconds: parts[i]})
	}
	return out
}

// Apportion splits total over weights so that the parts add up to total
// exactly (largest remainder; ties go to the earlier part).
func Apportion(total int64, weights []int64) []int64 {
	out := make([]int64, len(weights))
	var sum int64
	for _, w := range weights {
		if w > 0 {
			sum += w
		}
	}
	if len(weights) == 0 {
		return out
	}
	if sum == 0 {
		out[0] = total
		return out
	}
	type rem struct {
		i int
		r int64
	}
	rems := make([]rem, 0, len(weights))
	var given int64
	for i, w := range weights {
		if w <= 0 {
			continue
		}
		out[i] = total * w / sum
		given += out[i]
		rems = append(rems, rem{i, total * w % sum})
	}
	sort.SliceStable(rems, func(a, b int) bool { return rems[a].r > rems[b].r })
	for k := 0; given < total && k < len(rems); k++ {
		out[rems[k].i]++
		given++
	}
	return out
}

// Duration is the one way time is written for people: "7 sa 33 dk",
// "45 dk", "0 dk" (rounded to the nearest minute). The same rule as the
// browser (durationLabel); the Excel cells use the number format
// DurationNumFmt for the same text.
func Duration(seconds int64) string {
	if seconds < 0 {
		seconds = 0
	}
	mins := (seconds + 30) / 60
	h, m := mins/60, mins%60
	if h == 0 {
		return fmt.Sprintf("%d dk", m)
	}
	return fmt.Sprintf("%d sa %02d dk", h, m)
}

// DurationNumFmt shows an Excel time value (days) as "7 sa 33 dk"; the cell
// stays a number, so sums and filters still work.
const DurationNumFmt = `[h] "sa" mm "dk"`

// excelDuration is the Excel time value of seconds, rounded to the minute
// like Duration.
func excelDuration(seconds int64) float64 {
	if seconds < 0 {
		seconds = 0
	}
	return float64((seconds+30)/60) / (24 * 60)
}

// Person is one staff member.
type Person struct {
	UserID     int64
	UUID       uuid.UUID
	Name       string
	Role       string
	HourlyCost *decimal.Decimal
}

// Engagement is one taxpayer of the report.
type Engagement struct {
	ID    int64
	UUID  uuid.UUID
	Title string
	TaxID string
}

// Cell is the effort of one (engagement, user, Istanbul day, source,
// category): an entry or its piece on one day.
type Cell struct {
	EngagementID int64
	UserID       int64
	Day          time.Time
	Source       string
	Category     string
	Seconds      int64
	Actions      int64
}

// StaffHours is one staff member's time on a taxpayer.
type StaffHours struct {
	UserUUID uuid.UUID `json:"user_uuid"`
	Name     string    `json:"name"`
	Seconds  int64     `json:"seconds"`
	Cost     *string   `json:"cost,omitempty"`
}

// ReportRow is one taxpayer in the month.
type ReportRow struct {
	EngagementUUID uuid.UUID        `json:"engagement_uuid"`
	TaxpayerTitle  string           `json:"taxpayer_title"`
	TaxpayerTaxID  string           `json:"taxpayer_tax_id"`
	Seconds        int64            `json:"seconds"`
	AutoSeconds    int64            `json:"auto_seconds"`
	ManualSeconds  int64            `json:"manual_seconds"`
	Actions        int64            `json:"actions"`
	ByCategory     map[string]int64 `json:"by_category"`
	ByStaff        []StaffHours     `json:"by_staff"`
	// Difficulty = Seconds / the month's average seconds per taxpayer
	// (1.0 = average). Explained in the UI.
	Difficulty float64 `json:"difficulty"`
	// Money: owners and admins only. CostMissing: some staff member on this
	// taxpayer has no hourly cost (counted as 0).
	Cost        *string `json:"cost,omitempty"`
	CostMissing bool    `json:"cost_missing,omitempty"`
	Fee         *string `json:"fee,omitempty"`
	Margin      *string `json:"margin,omitempty"`
}

// Timesheet is one staff member's month (puantaj): seconds per day.
type Timesheet struct {
	UserUUID uuid.UUID `json:"user_uuid"`
	Name     string    `json:"name"`
	Days     []int64   `json:"days"`
	Seconds  int64     `json:"seconds"`
	Cost     *string   `json:"cost,omitempty"`
}

// Report is the month's effort report.
type Report struct {
	Month          string      `json:"month"`
	Manager        bool        `json:"manager"`
	Rows           []ReportRow `json:"rows"`
	Staff          []Timesheet `json:"staff"`
	Seconds        int64       `json:"seconds"`
	AverageSeconds int64       `json:"average_seconds"`
	Cost           *string     `json:"cost,omitempty"`
	Fee            *string     `json:"fee,omitempty"`
	// Margin = Fee − Cost over the rows with a fee (owners and admins).
	Margin *string `json:"margin,omitempty"`
	// From, To: the Istanbul month [From, To) the report covers.
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

// BuildReport aggregates the month's cells. manager adds the money.
func BuildReport(month string, from time.Time, cells []Cell, engs map[int64]Engagement, people map[int64]Person, fees map[int64]decimal.Decimal, manager bool) Report {
	days := from.AddDate(0, 1, -1).Day()
	out := Report{Month: month, Manager: manager, Rows: []ReportRow{}, Staff: []Timesheet{}, From: from, To: from.AddDate(0, 1, 0)}
	type key struct{ e, u int64 }
	rows := map[int64]*ReportRow{}
	staffOn := map[key]int64{}
	sheets := map[int64]*Timesheet{}
	name := func(id int64) (uuid.UUID, string) {
		if p, ok := people[id]; ok {
			return p.UUID, p.Name
		}
		return uuid.Nil, "—"
	}
	for _, c := range cells {
		r := rows[c.EngagementID]
		if r == nil {
			e := engs[c.EngagementID]
			r = &ReportRow{EngagementUUID: e.UUID, TaxpayerTitle: e.Title, TaxpayerTaxID: e.TaxID, ByCategory: map[string]int64{}}
			rows[c.EngagementID] = r
		}
		r.Seconds += c.Seconds
		r.Actions += c.Actions
		if c.Source == SourceManual {
			r.ManualSeconds += c.Seconds
			r.ByCategory[c.Category] += c.Seconds
		} else {
			r.AutoSeconds += c.Seconds
		}
		staffOn[key{c.EngagementID, c.UserID}] += c.Seconds
		sh := sheets[c.UserID]
		if sh == nil {
			id, n := name(c.UserID)
			sh = &Timesheet{UserUUID: id, Name: n, Days: make([]int64, days)}
			sheets[c.UserID] = sh
		}
		if d := c.Day.In(Istanbul).Day(); d >= 1 && d <= days {
			sh.Days[d-1] += c.Seconds
		}
		sh.Seconds += c.Seconds
		out.Seconds += c.Seconds
	}
	// Cost = seconds × hourly cost ÷ 3600, kept exact (no rounding per
	// person or per taxpayer); money() rounds for display only.
	hourCost := func(userID int64, secs int64) (decimal.Decimal, bool) {
		p, ok := people[userID]
		if !ok || p.HourlyCost == nil {
			return decimal.Zero, false
		}
		return p.HourlyCost.Mul(decimal.NewFromInt(secs)).DivRound(decimal.NewFromInt(3600), 8), true
	}
	n := int64(len(rows))
	if n > 0 {
		out.AverageSeconds = (out.Seconds + n/2) / n
	}
	totalCost, totalFee, totalFeeCost := decimal.Zero, decimal.Zero, decimal.Zero
	hasFee := false
	for eid, r := range rows {
		cost := decimal.Zero
		for k, secs := range staffOn {
			if k.e != eid {
				continue
			}
			id, n := name(k.u)
			sh := StaffHours{UserUUID: id, Name: n, Seconds: secs}
			if manager {
				c, ok := hourCost(k.u, secs)
				if !ok {
					r.CostMissing = true
				}
				cost = cost.Add(c)
				sh.Cost = money(c)
			}
			r.ByStaff = append(r.ByStaff, sh)
		}
		sort.Slice(r.ByStaff, func(i, j int) bool {
			if r.ByStaff[i].Seconds != r.ByStaff[j].Seconds {
				return r.ByStaff[i].Seconds > r.ByStaff[j].Seconds
			}
			return r.ByStaff[i].Name < r.ByStaff[j].Name
		})
		r.Difficulty = Difficulty(r.Seconds, out.Seconds, n)
		if manager {
			r.Cost = money(cost)
			totalCost = totalCost.Add(cost)
			if fee, ok := fees[eid]; ok {
				r.Fee = money(fee)
				r.Margin = money(fee.Sub(cost))
				totalFee = totalFee.Add(fee)
				totalFeeCost = totalFeeCost.Add(cost)
				hasFee = true
			}
		}
		out.Rows = append(out.Rows, *r)
	}
	sort.Slice(out.Rows, func(i, j int) bool {
		if out.Rows[i].Seconds != out.Rows[j].Seconds {
			return out.Rows[i].Seconds > out.Rows[j].Seconds
		}
		return out.Rows[i].TaxpayerTitle < out.Rows[j].TaxpayerTitle
	})
	for uid, sh := range sheets {
		if manager {
			c, _ := hourCost(uid, sh.Seconds)
			sh.Cost = money(c)
		}
		out.Staff = append(out.Staff, *sh)
	}
	sort.Slice(out.Staff, func(i, j int) bool { return out.Staff[i].Name < out.Staff[j].Name })
	if manager {
		out.Cost = money(totalCost)
		out.Fee = money(totalFee)
		if hasFee {
			out.Margin = money(totalFee.Sub(totalFeeCost))
		}
	}
	return out
}

// Difficulty is a taxpayer's seconds ÷ the month's average seconds per
// taxpayer (total ÷ taxpayers), from the exact seconds, one decimal.
func Difficulty(seconds, total, taxpayers int64) float64 {
	if total <= 0 || taxpayers <= 0 {
		return 0
	}
	return math.Round(float64(seconds)*float64(taxpayers)/float64(total)*10) / 10
}

// Session is one finished entry as stored.
type Session struct {
	EngagementID, UserID int64
	Source, Category     string
	StartedAt, EndedAt   time.Time
	Seconds, Actions     int64
}

// MonthCells are the pieces of s on the days of the month [from, to): a
// piece on a day outside the month belongs to the other month's report.
func MonthCells(from, to time.Time, s Session) []Cell {
	pieces := DayPieces(s.StartedAt, s.EndedAt, s.Seconds)
	weights := make([]int64, len(pieces))
	for i, p := range pieces {
		weights[i] = p.Seconds
	}
	actions := Apportion(s.Actions, weights)
	var out []Cell
	for i, p := range pieces {
		if p.Day.Before(from) || !p.Day.Before(to) || (p.Seconds == 0 && actions[i] == 0 && len(pieces) > 1) {
			continue
		}
		out = append(out, Cell{
			EngagementID: s.EngagementID, UserID: s.UserID, Day: p.Day, Source: s.Source,
			Category: s.Category, Seconds: p.Seconds, Actions: actions[i],
		})
	}
	return out
}

// Caller is who asks for the report.
type Caller struct {
	OrganizationID int64
	UserID         int64
	// Manager: owner / admin (tenant.members.write); sees everyone's time
	// and the money.
	Manager bool
}

func (s *Service) staff(ctx context.Context, orgID int64) (map[int64]Person, []Person, error) {
	rows, err := s.q.ListEffortStaff(ctx, orgID)
	if err != nil {
		return nil, nil, err
	}
	m := make(map[int64]Person, len(rows))
	list := make([]Person, 0, len(rows))
	for _, r := range rows {
		p := Person{UserID: r.UserID, UUID: r.UserUuid, Name: strings.TrimSpace(r.Name + " " + r.Surname), Role: r.RoleKey}
		if d, ok := dec(r.HourlyCost); ok {
			p.HourlyCost = &d
		}
		m[r.UserID] = p
		list = append(list, p)
	}
	return m, list, nil
}

// Report builds the month's report for the caller.
func (s *Service) Report(ctx context.Context, c Caller, month string) (Report, error) {
	from, to, err := ParseMonth(month)
	if err != nil {
		return Report{}, err
	}
	rows, err := s.q.ListEffortMonth(ctx, db.ListEffortMonthParams{
		OrganizationID: c.OrganizationID, MonthFrom: ts(from), MonthTo: ts(to),
		AllUsers: c.Manager, UserID: c.UserID,
	})
	if err != nil {
		return Report{}, err
	}
	cells := make([]Cell, 0, len(rows))
	ids := []int64{}
	seen := map[int64]bool{}
	for _, r := range rows {
		in := MonthCells(from, to, Session{
			EngagementID: r.EngagementID, UserID: r.UserID, Source: r.Source, Category: r.Category,
			StartedAt: r.StartedAt.Time, EndedAt: r.EndedAt.Time,
			Seconds: int64(r.ActiveSeconds), Actions: int64(r.Actions),
		})
		if len(in) == 0 {
			continue
		}
		cells = append(cells, in...)
		if !seen[r.EngagementID] {
			seen[r.EngagementID] = true
			ids = append(ids, r.EngagementID)
		}
	}
	engs := map[int64]Engagement{}
	if len(ids) > 0 {
		er, err := s.q.ListEffortEngagements(ctx, db.ListEffortEngagementsParams{OrganizationID: c.OrganizationID, Ids: ids})
		if err != nil {
			return Report{}, err
		}
		for _, e := range er {
			engs[e.ID] = Engagement{ID: e.ID, UUID: e.Uuid, Title: e.TaxpayerTitle, TaxID: e.TaxpayerTaxID}
		}
	}
	people, _, err := s.staff(ctx, c.OrganizationID)
	if err != nil {
		return Report{}, err
	}
	fees := map[int64]decimal.Decimal{}
	if c.Manager {
		fr, err := s.q.ListEffortFees(ctx, c.OrganizationID)
		if err != nil {
			return Report{}, err
		}
		for _, f := range fr {
			if d, ok := dec(f.MonthlyFee); ok {
				fees[f.EngagementID] = d
			}
		}
	}
	return BuildReport(month, from, cells, engs, people, fees, c.Manager), nil
}

// decimalHours is seconds as decimal hours, two places ("Saat (ondalık)"
// column only; people read "7 sa 33 dk").
func decimalHours(secs int64) float64 { return math.Round(float64(secs)/36) / 100 }

func moneyFloat(s *string) any {
	if s == nil {
		return ""
	}
	d, err := decimal.NewFromString(*s)
	if err != nil {
		return *s
	}
	f, _ := d.Float64()
	return f
}

// durationCell marks a value written as a duration ("7 sa 33 dk").
type durationCell int64

// decimalCell marks a two-decimal number (money, decimal hours).
type decimalCell float64

// Excel writes the report as .xlsx: "Mükellefler" (per taxpayer) and
// "Puantaj" (per staff member per day). Times are written as "7 sa 33 dk"
// (an Excel time value with that number format, so it still sums); the
// "Saat (ondalık)" column has the same total as decimal hours (7,55 =
// 7 sa 33 dk) for formulas.
func Excel(r Report) ([]byte, error) {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	bold, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Color: []string{"EEF2F6"}, Pattern: 1}})
	twoDec, _ := f.NewStyle(&excelize.Style{NumFmt: 4})
	numFmt := DurationNumFmt
	dur, _ := f.NewStyle(&excelize.Style{CustomNumFmt: &numFmt})
	write := func(sheet string, header []string, rows [][]any, widths []float64) {
		for i, h := range header {
			cell, _ := excelize.CoordinatesToCellName(i+1, 1)
			_ = f.SetCellValue(sheet, cell, h)
			_ = f.SetCellStyle(sheet, cell, cell, bold)
			col, _ := excelize.ColumnNumberToName(i + 1)
			w := 10.0
			if i < len(widths) {
				w = widths[i]
			}
			_ = f.SetColWidth(sheet, col, col, w)
		}
		for ri, row := range rows {
			for ci, v := range row {
				cell, _ := excelize.CoordinatesToCellName(ci+1, ri+2)
				switch x := v.(type) {
				case durationCell:
					if x == 0 {
						continue
					}
					_ = f.SetCellValue(sheet, cell, excelDuration(int64(x)))
					_ = f.SetCellStyle(sheet, cell, cell, dur)
				case decimalCell:
					_ = f.SetCellValue(sheet, cell, float64(x))
					_ = f.SetCellStyle(sheet, cell, cell, twoDec)
				case float64:
					_ = f.SetCellValue(sheet, cell, x)
					_ = f.SetCellStyle(sheet, cell, cell, twoDec)
				default:
					_ = f.SetCellValue(sheet, cell, v)
				}
			}
		}
	}
	const first = "Mükellefler"
	if err := f.SetSheetName("Sheet1", first); err != nil {
		return nil, err
	}
	header := []string{"Mükellef", "VKN / TCKN", "Süre", "Saat (ondalık)", "Otomatik", "Elle", "Zorluk", "Çalışanlar"}
	if r.Manager {
		header = append(header, "Maliyet (TL)", "Aylık ücret (TL)", "Kâr (TL)")
	}
	rows := make([][]any, 0, len(r.Rows))
	for _, x := range r.Rows {
		names := make([]string, 0, len(x.ByStaff))
		for _, s := range x.ByStaff {
			names = append(names, fmt.Sprintf("%s (%s)", s.Name, Duration(s.Seconds)))
		}
		row := []any{x.TaxpayerTitle, x.TaxpayerTaxID, durationCell(x.Seconds), decimalCell(decimalHours(x.Seconds)),
			durationCell(x.AutoSeconds), durationCell(x.ManualSeconds), x.Difficulty, strings.Join(names, ", ")}
		if r.Manager {
			row = append(row, moneyFloat(x.Cost), moneyFloat(x.Fee), moneyFloat(x.Margin))
		}
		rows = append(rows, row)
	}
	write(first, header, rows, []float64{36, 14, 12, 14, 12, 12, 8, 48, 14, 16, 12})

	const second = "Puantaj"
	if _, err := f.NewSheet(second); err != nil {
		return nil, err
	}
	days := 0
	if len(r.Staff) > 0 {
		days = len(r.Staff[0].Days)
	} else if from, _, err := ParseMonth(r.Month); err == nil {
		days = from.AddDate(0, 1, -1).Day()
	}
	ph := []string{"Çalışan"}
	widths := []float64{28}
	for d := 1; d <= days; d++ {
		ph = append(ph, fmt.Sprintf("%d", d))
		widths = append(widths, 11)
	}
	ph = append(ph, "Toplam", "Saat (ondalık)")
	widths = append(widths, 12, 14)
	if r.Manager {
		ph = append(ph, "Maliyet (TL)")
		widths = append(widths, 14)
	}
	prow := make([][]any, 0, len(r.Staff))
	for _, s := range r.Staff {
		row := []any{s.Name}
		for _, v := range s.Days {
			row = append(row, durationCell(v))
		}
		row = append(row, durationCell(s.Seconds), decimalCell(decimalHours(s.Seconds)))
		if r.Manager {
			row = append(row, moneyFloat(s.Cost))
		}
		prow = append(prow, row)
	}
	write(second, ph, prow, widths)

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// StaffRate is one staff member's hourly cost.
type StaffRate struct {
	UserUUID   uuid.UUID `json:"user_uuid"`
	Name       string    `json:"name"`
	Role       string    `json:"role"`
	HourlyCost *string   `json:"hourly_cost"`
}

// Rates lists the staff and their hourly costs (owners and admins).
func (s *Service) Rates(ctx context.Context, c Caller) ([]StaffRate, error) {
	if !c.Manager {
		return nil, ErrForbidden
	}
	_, list, err := s.staff(ctx, c.OrganizationID)
	if err != nil {
		return nil, err
	}
	out := make([]StaffRate, 0, len(list))
	for _, p := range list {
		r := StaffRate{UserUUID: p.UUID, Name: p.Name, Role: p.Role}
		if p.HourlyCost != nil {
			r.HourlyCost = money(*p.HourlyCost)
		}
		out = append(out, r)
	}
	return out, nil
}

var (
	// groupedRe: Turkish thousands groups without decimals ("15.000",
	// "1.250.000").
	groupedRe = regexp.MustCompile(`^[0-9]{1,3}(\.[0-9]{3})+$`)
	// trRe: Turkish with a decimal comma ("15000,5", "15.000,50").
	trRe = regexp.MustCompile(`^([0-9]{1,3}(\.[0-9]{3})+|[0-9]+),[0-9]{1,2}$`)
	// plainRe: digits with an optional dot decimal ("15000", "15000.50"),
	// the form the browser sends.
	plainRe = regexp.MustCompile(`^[0-9]+(\.[0-9]{1,2})?$`)
)

// ParseAmount parses a non-negative TL amount, at most two decimals. Turkish
// forms: "15000", "15.000" (fifteen thousand), "15.000,50", "15000,50";
// the browser's form "15000.50". "1.5" is 1,50 (a dot with one or two
// digits after it is a decimal point); "1.234,5.6" and "1,234" are refused.
// Spaces, "TL" and "₺" are ignored. Empty or nil means "not set".
func ParseAmount(v *string, max decimal.Decimal) (*decimal.Decimal, error) {
	if v == nil {
		return nil, nil
	}
	s := strings.NewReplacer(" ", "", "\u00a0", "", "TL", "", "tl", "", "₺", "").Replace(strings.TrimSpace(*v))
	if s == "" {
		return nil, nil
	}
	switch {
	case groupedRe.MatchString(s):
		s = strings.ReplaceAll(s, ".", "")
	case trRe.MatchString(s):
		s = strings.ReplaceAll(strings.ReplaceAll(s, ".", ""), ",", ".")
	case plainRe.MatchString(s):
	default:
		return nil, ErrInvalid
	}
	d, err := decimal.NewFromString(s)
	if err != nil || d.IsNegative() || d.GreaterThanOrEqual(max) {
		return nil, ErrInvalid
	}
	return &d, nil
}

var (
	maxRate = decimal.NewFromInt(1_000_000)
	maxFee  = decimal.NewFromInt(100_000_000)
)

// SetRate sets (or with nil clears) a staff member's hourly cost.
func (s *Service) SetRate(ctx context.Context, c Caller, user uuid.UUID, cost *string) (StaffRate, error) {
	if !c.Manager {
		return StaffRate{}, ErrForbidden
	}
	amount, err := ParseAmount(cost, maxRate)
	if err != nil {
		return StaffRate{}, err
	}
	_, list, err := s.staff(ctx, c.OrganizationID)
	if err != nil {
		return StaffRate{}, err
	}
	for _, p := range list {
		if p.UUID != user {
			continue
		}
		out := StaffRate{UserUUID: p.UUID, Name: p.Name, Role: p.Role}
		if amount == nil {
			err = s.q.DeleteEffortRate(ctx, db.DeleteEffortRateParams{OrganizationID: c.OrganizationID, UserID: p.UserID})
		} else {
			err = s.q.UpsertEffortRate(ctx, db.UpsertEffortRateParams{
				OrganizationID: c.OrganizationID, UserID: p.UserID, HourlyCost: num(*amount),
				UpdatedBy: pgtype.Int8{Int64: c.UserID, Valid: c.UserID != 0},
			})
			out.HourlyCost = money(*amount)
		}
		return out, err
	}
	return StaffRate{}, ErrNotFound
}

// Fee is a taxpayer's monthly fee.
type Fee struct {
	MonthlyFee *string `json:"monthly_fee"`
}

// GetFee returns the engagement's monthly fee (owners and admins).
func (s *Service) GetFee(ctx context.Context, c Caller, engagementID int64) (Fee, error) {
	if !c.Manager {
		return Fee{}, ErrForbidden
	}
	n, err := s.q.GetEffortFee(ctx, db.GetEffortFeeParams{OrganizationID: c.OrganizationID, EngagementID: engagementID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Fee{}, nil
	}
	if err != nil {
		return Fee{}, err
	}
	if d, ok := dec(n); ok {
		return Fee{MonthlyFee: money(d)}, nil
	}
	return Fee{}, nil
}

// SetFee sets (or with nil clears) the engagement's monthly fee.
func (s *Service) SetFee(ctx context.Context, c Caller, engagementID int64, fee *string) (Fee, error) {
	if !c.Manager {
		return Fee{}, ErrForbidden
	}
	amount, err := ParseAmount(fee, maxFee)
	if err != nil {
		return Fee{}, err
	}
	if amount == nil {
		return Fee{}, s.q.DeleteEffortFee(ctx, db.DeleteEffortFeeParams{OrganizationID: c.OrganizationID, EngagementID: engagementID})
	}
	if err := s.q.UpsertEffortFee(ctx, db.UpsertEffortFeeParams{
		OrganizationID: c.OrganizationID, EngagementID: engagementID, MonthlyFee: num(*amount),
		UpdatedBy: pgtype.Int8{Int64: c.UserID, Valid: c.UserID != 0},
	}); err != nil {
		return Fee{}, err
	}
	return Fee{MonthlyFee: money(*amount)}, nil
}
