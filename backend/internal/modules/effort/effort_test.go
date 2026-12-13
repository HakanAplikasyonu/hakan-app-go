package effort

import (
	"bytes"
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
	cases := map[string]string{"1250.50": "1250.5", "1.250,50": "1250.5", "0": "0", "750": "750"}
	for in, want := range cases {
		d, err := ParseAmount(s(in), max)
		if err != nil || d == nil || d.String() != want {
			t.Fatalf("%q: %v %v", in, d, err)
		}
	}
	for _, bad := range []string{"-1", "abc", "1.234", "1000000", "1,005"} {
		if _, err := ParseAmount(s(bad), max); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
	if d, err := ParseAmount(s("  "), max); d != nil || err != nil {
		t.Fatalf("empty: %v %v", d, err)
	}
	if _, err := ParseAmount(s("1.234"), max); err == nil {
		t.Fatal("three decimals accepted")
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
	if v, _ := f.GetCellValue("Puantaj", "AG1"); v != "Toplam saat" {
		t.Fatalf("AG1 = %q", v)
	}
	if v, _ := f.GetCellValue("Mükellefler", "J1"); v != "Kâr" {
		t.Fatalf("J1 = %q", v)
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
