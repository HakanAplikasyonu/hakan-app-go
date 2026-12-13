package effort

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

func TestParseMonth(t *testing.T) {
	from, to, err := ParseMonth("2026-02")
	if err != nil || from.Day() != 1 || from.Month() != time.February || to.Month() != time.March {
		t.Fatalf("got %v %v %v", from, to, err)
	}
	for _, bad := range []string{"", "2026-13", "2026-1", "x"} {
		if _, _, err := ParseMonth(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestParseAmount(t *testing.T) {
	max := decimal.NewFromInt(1000000)
	s := func(v string) *string { return &v }
	cases := []struct{ in, want string }{
		{"15000", "15000"},
		{"15.000", "15000"},
		{"15.000,50", "15000.5"},
		{"15.000,5", "15000.5"},
		{"15000,50", "15000.5"},
		{"15000.50", "15000.5"},
		{"15000.00", "15000"},
		{"1.250.000", "1250000"},
		{"1.5", "1.5"},
		{"0", "0"},
		{"750 TL", "750"},
		{"₺ 1.250,75", "1250.75"},
	}
	for _, tc := range cases {
		d, err := ParseAmount(s(tc.in), decimal.NewFromInt(10_000_000))
		if err != nil || d == nil || d.String() != tc.want {
			t.Errorf("%q: %v %v, want %s", tc.in, d, err, tc.want)
		}
	}
	for _, bad := range []string{"-1", "abc", "1,005", "1000000", "15.00,5", "1.2345", "15,000.50", "1.23.4", ","} {
		if _, err := ParseAmount(s(bad), max); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if d, err := ParseAmount(s("  "), max); d != nil || err != nil {
		t.Fatalf("empty: %v %v", d, err)
	}
	if d, err := ParseAmount(nil, max); d != nil || err != nil {
		t.Fatalf("nil: %v %v", d, err)
	}
}

func TestDuration(t *testing.T) {
	cases := []struct {
		secs int64
		want string
	}{
		{0, "0 dk"},
		{29, "0 dk"},
		{30, "1 dk"},
		{12*60 + 40, "13 dk"},
		{3600 + 5*60, "1 sa 05 dk"},
		// 7,55 hours is 7 sa 33 dk, not 7 sa 55 dk.
		{int64(7.55 * 3600), "7 sa 33 dk"},
		{3599, "1 sa 00 dk"},
		{-5, "0 dk"},
		{100 * 3600, "100 sa 00 dk"},
	}
	for _, tc := range cases {
		if got := Duration(tc.secs); got != tc.want {
			t.Errorf("Duration(%d) = %q, want %q", tc.secs, got, tc.want)
		}
	}
	if decimalHours(int64(7.55*3600)) != 7.55 || decimalHours(2825) != 0.78 {
		t.Fatal("decimal hours")
	}
}

func TestApportion(t *testing.T) {
	cases := []struct {
		total   int64
		weights []int64
		want    []int64
	}{
		{100, []int64{1, 1}, []int64{50, 50}},
		{101, []int64{1, 1}, []int64{51, 50}},
		{10, []int64{1, 1, 1}, []int64{4, 3, 3}},
		{7, []int64{0, 5}, []int64{0, 7}},
		{9, []int64{0, 0}, []int64{9, 0}},
		{0, []int64{3, 4}, []int64{0, 0}},
	}
	for _, tc := range cases {
		got := Apportion(tc.total, tc.weights)
		var sum int64
		for i := range got {
			sum += got[i]
			if got[i] != tc.want[i] {
				t.Errorf("Apportion(%d, %v) = %v, want %v", tc.total, tc.weights, got, tc.want)
				break
			}
		}
		if sum != tc.total {
			t.Errorf("Apportion(%d, %v) adds up to %d", tc.total, tc.weights, sum)
		}
	}
}

// TestDayPieces: an entry is split over the Istanbul days it touches.
func TestDayPieces(t *testing.T) {
	ist := func(m time.Month, d, h, mi int) time.Time { return time.Date(2026, m, d, h, mi, 0, 0, Istanbul) }
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, Istanbul) }
	cases := []struct {
		name       string
		start, end time.Time
		active     int64
		want       []Piece
	}{
		{"inside one day", ist(3, 10, 9, 0), ist(3, 10, 10, 0), 3600, []Piece{{day(3, 10), 3600}}},
		{"ends exactly at midnight", ist(3, 10, 23, 0), ist(3, 11, 0, 0), 3600, []Piece{{day(3, 10), 3600}}},
		{"stopwatch over midnight", ist(3, 10, 23, 30), ist(3, 11, 0, 30), 3600, []Piece{{day(3, 10), 1800}, {day(3, 11), 1800}}},
		{"over the month end", ist(3, 31, 23, 0), ist(4, 1, 1, 0), 7200, []Piece{{day(3, 31), 3600}, {day(4, 1), 3600}}},
		{"automatic session with gaps: in proportion", ist(3, 10, 23, 50), ist(3, 11, 0, 10), 600, []Piece{{day(3, 10), 300}, {day(3, 11), 300}}},
		{"UTC evening is the next Istanbul day", time.Date(2026, 3, 31, 22, 0, 0, 0, time.UTC), time.Date(2026, 3, 31, 22, 30, 0, 0, time.UTC), 1800, []Piece{{day(4, 1), 1800}}},
		{"UTC 20:30–21:30 crosses Istanbul midnight", time.Date(2026, 3, 10, 20, 30, 0, 0, time.UTC), time.Date(2026, 3, 10, 21, 30, 0, 0, time.UTC), 3600, []Piece{{day(3, 10), 1800}, {day(3, 11), 1800}}},
		{"no length", ist(3, 10, 9, 0), ist(3, 10, 9, 0), 0, []Piece{{day(3, 10), 0}}},
	}
	for _, tc := range cases {
		got := DayPieces(tc.start, tc.end, tc.active)
		if len(got) != len(tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
			continue
		}
		for i := range got {
			if !got[i].Day.Equal(tc.want[i].Day) || got[i].Seconds != tc.want[i].Seconds {
				t.Errorf("%s: piece %d = %v, want %v", tc.name, i, got[i], tc.want[i])
			}
		}
	}
}

// TestMonthCells: a month's report counts only the pieces inside it.
func TestMonthCells(t *testing.T) {
	mar, marTo, _ := ParseMonth("2026-03")
	apr, aprTo, _ := ParseMonth("2026-04")
	s := Session{
		EngagementID: 1, UserID: 2, Source: SourceManual, Category: CategoryMeeting,
		StartedAt: time.Date(2026, 3, 31, 23, 0, 0, 0, Istanbul), EndedAt: time.Date(2026, 4, 1, 1, 0, 0, 0, Istanbul),
		Seconds: 7200, Actions: 3,
	}
	m, a := MonthCells(mar, marTo, s), MonthCells(apr, aprTo, s)
	if len(m) != 1 || m[0].Seconds != 3600 || m[0].Day.Day() != 31 || len(a) != 1 || a[0].Seconds != 3600 || a[0].Day.Day() != 1 {
		t.Fatalf("march %+v april %+v", m, a)
	}
	if m[0].Actions+a[0].Actions != 3 {
		t.Fatalf("actions lost: %+v %+v", m, a)
	}
	if feb, febTo, _ := ParseMonth("2026-02"); len(MonthCells(feb, febTo, s)) != 0 {
		t.Fatal("february has a piece")
	}
}

func TestDifficulty(t *testing.T) {
	cases := []struct {
		secs, total, n int64
		want           float64
	}{
		{4 * 3600, 6 * 3600, 2, 1.3},
		{2 * 3600, 6 * 3600, 2, 0.7},
		// The average is not truncated first: 1000 s of 3001 s over 3
		// taxpayers is 1.0, 2001 s is 2.0.
		{1000, 3001, 3, 1.0},
		{2001, 3001, 3, 2.0},
		{100, 0, 0, 0},
	}
	for _, tc := range cases {
		if got := Difficulty(tc.secs, tc.total, tc.n); got != tc.want {
			t.Errorf("Difficulty(%d, %d, %d) = %v, want %v", tc.secs, tc.total, tc.n, got, tc.want)
		}
	}
}

// TestReportMoney: cost = Σ seconds ÷ 3600 × hourly cost, exact until
// display; kâr = monthly fee − cost.
func TestReportMoney(t *testing.T) {
	from, _, _ := ParseMonth("2026-03")
	day := time.Date(2026, 3, 2, 0, 0, 0, 0, Istanbul)
	d := func(v string) *decimal.Decimal { x := decimal.RequireFromString(v); return &x }
	engs := map[int64]Engagement{1: {ID: 1, UUID: uuid.New(), Title: "Alfa"}, 2: {ID: 2, UUID: uuid.New(), Title: "Beta"}}
	cases := []struct {
		name               string
		rates              map[int64]*decimal.Decimal
		cells              []Cell
		fees               map[int64]decimal.Decimal
		cost, fee, margin  string
		total, totalMargin string
		missing            bool
	}{
		{
			name:  "one person, 2825 s at 600 TL/h",
			rates: map[int64]*decimal.Decimal{10: d("600")},
			cells: []Cell{{EngagementID: 1, UserID: 10, Day: day, Source: SourceAuto, Seconds: 2825}},
			fees:  map[int64]decimal.Decimal{1: decimal.NewFromInt(3000)},
			cost:  "470.83", fee: "3000.00", margin: "2529.17", total: "470.83", totalMargin: "2529.17",
		},
		{
			name:  "rounded once: two half kuruş make one kuruş, not two",
			rates: map[int64]*decimal.Decimal{10: d("1"), 11: d("1")},
			cells: []Cell{
				{EngagementID: 1, UserID: 10, Day: day, Source: SourceAuto, Seconds: 18},
				{EngagementID: 1, UserID: 11, Day: day, Source: SourceAuto, Seconds: 18},
			},
			cost: "0.01", total: "0.01",
		},
		{
			name:  "seconds of several days and sources add up before the cost",
			rates: map[int64]*decimal.Decimal{10: d("450")},
			cells: []Cell{
				{EngagementID: 1, UserID: 10, Day: day, Source: SourceAuto, Seconds: 1},
				{EngagementID: 1, UserID: 10, Day: day.AddDate(0, 0, 1), Source: SourceManual, Category: CategoryMeeting, Seconds: 1},
			},
			fees: map[int64]decimal.Decimal{1: decimal.RequireFromString("15000")},
			// 2 s × 450 / 3600 = 0.25
			cost: "0.25", fee: "15000.00", margin: "14999.75", total: "0.25", totalMargin: "14999.75",
		},
		{
			name:  "no hourly cost: counted as 0 and flagged",
			rates: map[int64]*decimal.Decimal{},
			cells: []Cell{{EngagementID: 1, UserID: 10, Day: day, Source: SourceAuto, Seconds: 3600}},
			fees:  map[int64]decimal.Decimal{1: decimal.NewFromInt(1000)},
			cost:  "0.00", fee: "1000.00", margin: "1000.00", total: "0.00", totalMargin: "1000.00", missing: true,
		},
		{
			name:  "total margin only over taxpayers with a fee",
			rates: map[int64]*decimal.Decimal{10: d("100")},
			cells: []Cell{
				{EngagementID: 1, UserID: 10, Day: day, Source: SourceAuto, Seconds: 3600},
				{EngagementID: 2, UserID: 10, Day: day, Source: SourceAuto, Seconds: 1800},
			},
			fees: map[int64]decimal.Decimal{1: decimal.NewFromInt(500)},
			cost: "100.00", fee: "500.00", margin: "400.00", total: "150.00", totalMargin: "400.00",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			people := map[int64]Person{}
			for _, id := range []int64{10, 11} {
				people[id] = Person{UserID: id, UUID: uuid.New(), Name: "P", HourlyCost: tc.rates[id]}
			}
			r := BuildReport("2026-03", from, tc.cells, engs, people, tc.fees, true)
			var a ReportRow
			for _, row := range r.Rows {
				if row.TaxpayerTitle == "Alfa" {
					a = row
				}
			}
			str := func(p *string) string {
				if p == nil {
					return ""
				}
				return *p
			}
			if str(a.Cost) != tc.cost || str(a.Fee) != tc.fee || str(a.Margin) != tc.margin || a.CostMissing != tc.missing {
				t.Errorf("row: cost %s fee %s margin %s missing %v", str(a.Cost), str(a.Fee), str(a.Margin), a.CostMissing)
			}
			if str(r.Cost) != tc.total || str(r.Margin) != tc.totalMargin {
				t.Errorf("totals: cost %s margin %s", str(r.Cost), str(r.Margin))
			}
		})
	}
}

func TestBuildReport(t *testing.T) {
	from, _, _ := ParseMonth("2026-03")
	day := func(d int) time.Time { return time.Date(2026, 3, d, 0, 0, 0, 0, time.UTC) }
	ea, eb := uuid.New(), uuid.New()
	engs := map[int64]Engagement{1: {ID: 1, UUID: ea, Title: "Alfa"}, 2: {ID: 2, UUID: eb, Title: "Beta"}}
	cost := decimal.NewFromInt(600)
	people := map[int64]Person{
		10: {UserID: 10, UUID: uuid.New(), Name: "Ayşe", HourlyCost: &cost},
		11: {UserID: 11, UUID: uuid.New(), Name: "Can"},
	}
	cells := []Cell{
		{EngagementID: 1, UserID: 10, Day: day(2), Source: SourceAuto, Seconds: 3 * 3600, Actions: 40},
		{EngagementID: 1, UserID: 10, Day: day(3), Source: SourceManual, Category: CategoryMeeting, Seconds: 3600},
		{EngagementID: 2, UserID: 11, Day: day(31), Source: SourceAuto, Seconds: 2 * 3600},
	}
	fees := map[int64]decimal.Decimal{1: decimal.NewFromInt(5000)}

	r := BuildReport("2026-03", from, cells, engs, people, fees, true)
	if r.Seconds != 6*3600 || r.AverageSeconds != 3*3600 || len(r.Rows) != 2 {
		t.Fatalf("totals: %+v", r)
	}
	a := r.Rows[0]
	if a.TaxpayerTitle != "Alfa" || a.Seconds != 4*3600 || a.AutoSeconds != 3*3600 || a.ManualSeconds != 3600 {
		t.Fatalf("alfa: %+v", a)
	}
	if a.Difficulty != 1.3 || a.ByCategory[CategoryMeeting] != 3600 {
		t.Fatalf("alfa difficulty: %+v", a)
	}
	if *a.Cost != "2400.00" || *a.Fee != "5000.00" || *a.Margin != "2600.00" || a.CostMissing {
		t.Fatalf("alfa money: %v %v %v", *a.Cost, *a.Fee, *a.Margin)
	}
	b := r.Rows[1]
	if !b.CostMissing || *b.Cost != "0.00" || b.Fee != nil || b.Margin != nil || b.Difficulty != 0.7 {
		t.Fatalf("beta: %+v", b)
	}
	if len(r.Staff) != 2 || len(r.Staff[0].Days) != 31 || r.Staff[0].Name != "Ayşe" || r.Staff[0].Days[1] != 3*3600 {
		t.Fatalf("puantaj: %+v", r.Staff)
	}
	if r.Staff[1].Days[30] != 2*3600 || *r.Cost != "2400.00" || *r.Fee != "5000.00" {
		t.Fatalf("puantaj can / totals: %+v", r)
	}

	// Staff member: no money.
	s := BuildReport("2026-03", from, cells[:2], engs, people, nil, false)
	if s.Rows[0].Cost != nil || s.Rows[0].ByStaff[0].Cost != nil || s.Cost != nil || s.Rows[0].Difficulty != 1 {
		t.Fatalf("staff view: %+v", s.Rows[0])
	}

	// Excel opens and has both sheets.
	body, err := Excel(r)
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := f.GetCellValue("Mükellefler", "A2"); v != "Alfa" {
		t.Fatalf("A2 = %q", v)
	}
	if v, _ := f.GetCellValue("Puantaj", "AG1"); v != "Toplam" {
		t.Fatalf("AG1 = %q", v)
	}
	if v, _ := f.GetCellValue("Puantaj", "AH1"); v != "Saat (ondalık)" {
		t.Fatalf("AH1 = %q", v)
	}
	if v, _ := f.GetCellValue("Mükellefler", "K1"); v != "Kâr (TL)" {
		t.Fatalf("K1 = %q", v)
	}
	// Hours are "4 sa 00 dk" (a time value with that format), the decimal
	// column is labelled.
	if v, _ := f.GetCellValue("Mükellefler", "C1"); v != "Süre" {
		t.Fatalf("C1 = %q", v)
	}
	if v, _ := f.GetCellValue("Mükellefler", "D1"); v != "Saat (ondalık)" {
		t.Fatalf("D1 = %q", v)
	}
	if v, _ := f.GetCellValue("Mükellefler", "C2", excelize.Options{RawCellValue: true}); !strings.HasPrefix(v, "0.1666666") {
		t.Fatalf("C2 raw = %q", v)
	}
	if v, _ := f.GetCellValue("Mükellefler", "D2", excelize.Options{RawCellValue: true}); v != "4" {
		t.Fatalf("D2 raw = %q", v)
	}
	if v, _ := f.GetCellValue("Mükellefler", "H2"); v != "Ayşe (4 sa 00 dk)" {
		t.Fatalf("H2 = %q", v)
	}
	style, _ := f.GetCellStyle("Mükellefler", "C2")
	if st, err := f.GetStyle(style); err != nil || st.CustomNumFmt == nil || *st.CustomNumFmt != DurationNumFmt {
		t.Fatalf("C2 style: %+v %v", st, err)
	}
	empty, err := Excel(BuildReport("2026-02", time.Date(2026, 2, 1, 0, 0, 0, 0, Istanbul), nil, nil, nil, nil, false))
	if err != nil || len(empty) == 0 {
		t.Fatalf("empty excel: %v", err)
	}
}

func TestValidCategory(t *testing.T) {
	for _, c := range Categories {
		if !ValidCategory(c) {
			t.Fatal(c)
		}
	}
	if ValidCategory("auto") || ValidCategory("") {
		t.Fatal("unknown category accepted")
	}
}
