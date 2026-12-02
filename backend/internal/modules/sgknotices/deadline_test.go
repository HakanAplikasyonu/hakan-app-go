package sgknotices

import (
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/catalog"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
)

func d(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestDue(t *testing.T) {
	cases := []struct {
		kind, rule, day, want string
	}{
		// İşe giriş: en geç bir gün önce; ay ve yıl başında geri sarar.
		{KindHire, HireStandard, "2026-12-01", "2026-11-30"},
		{KindHire, HireStandard, "2027-01-01", "2026-12-31"},
		{KindHire, "", "2026-03-01", "2026-02-28"},
		// İnşaat / tarım / balıkçılık: başladığı gün.
		{KindHire, HireSameDay, "2026-12-01", "2026-12-01"},
		// Yeni işyeri vb.: bir ay içinde.
		{KindHire, HireOneMonth, "2026-11-15", "2026-12-15"},
		// İşten çıkış: ayrılıştan sonraki 10 gün (ayrılış günü sayılmaz).
		{KindExit, "", "2026-11-25", "2026-12-05"},
		{KindExit, "", "2026-12-28", "2027-01-07"},
	}
	for _, c := range cases {
		if got := Due(c.kind, c.rule, d(c.day)); !got.Equal(d(c.want)) {
			t.Errorf("Due(%s, %s, %s) = %s, want %s", c.kind, c.rule, c.day, got.Format(time.DateOnly), c.want)
		}
	}
}

func TestStatus(t *testing.T) {
	today := d("2026-12-02")
	ptr := func(s string) *time.Time { v := d(s); return &v }
	cases := []struct {
		due    string
		filed  *time.Time
		status string
		left   *int
	}{
		{"2026-12-10", nil, StatusPending, intp(8)},
		{"2026-12-04", nil, StatusDueSoon, intp(2)},
		{"2026-12-02", nil, StatusDueSoon, intp(0)}, // bugün son gün
		{"2026-12-01", nil, StatusOverdue, intp(-1)},
		{"2026-12-01", ptr("2026-12-01"), StatusFiled, nil},
		{"2026-12-01", ptr("2026-11-20"), StatusFiled, nil},
		{"2026-12-01", ptr("2026-12-02"), StatusFiledLate, nil},
	}
	for _, c := range cases {
		st, left := Status(d(c.due), c.filed, today, DefaultDaysBefore)
		if st != c.status {
			t.Errorf("due %s filed %v: status %s, want %s", c.due, c.filed, st, c.status)
		}
		if (left == nil) != (c.left == nil) || (left != nil && *left != *c.left) {
			t.Errorf("due %s: days left %v, want %v", c.due, deref(left), deref(c.left))
		}
	}
}

func TestToday(t *testing.T) {
	// 22:30 UTC on 1 December is already 2 December in Istanbul.
	if got := Today(time.Date(2026, 12, 1, 22, 30, 0, 0, time.UTC)); !got.Equal(d("2026-12-02")) {
		t.Fatalf("Today = %s", got)
	}
}

func TestExitCodes(t *testing.T) {
	re := regexp.MustCompile(`^[0-9]{2}$`)
	prev := ""
	for _, c := range ExitCodes {
		if !re.MatchString(c.Code) {
			t.Errorf("code %q is not two digits", c.Code)
		}
		if c.Code <= prev {
			t.Errorf("code %s is out of order or repeated (after %s)", c.Code, prev)
		}
		if c.Name == "" {
			t.Errorf("code %s has no name", c.Code)
		}
		prev = c.Code
	}
	if c, ok := LookupExitCode("03"); !ok || c.Name == "" {
		t.Fatal("03 (istifa) missing")
	}
	for _, bad := range []string{"", "3", "00", "06", "99", "ab", "033"} {
		if _, ok := LookupExitCode(bad); ok {
			t.Errorf("LookupExitCode(%q) accepted", bad)
		}
	}
	for _, r := range HireRules {
		if !ValidHireRule(r) {
			t.Errorf("%s not valid", r)
		}
	}
	if ValidHireRule("") || ValidHireRule("weekly") {
		t.Fatal("ValidHireRule accepts junk")
	}
}

func TestRuleCheck(t *testing.T) {
	today := d("2026-12-02")
	in := RuleInput{
		Today: today,
		Notices: []OpenNotice{
			{ID: 1, Kind: KindHire, Employee: "Ayşe Demir", EventDate: d("2026-12-10"), Due: d("2026-12-09")}, // süre var
			{ID: 2, Kind: KindHire, Employee: "Ali Kaya", EventDate: d("2026-12-04"), Due: d("2026-12-03")},   // yaklaşıyor
			{ID: 3, Kind: KindExit, Employee: "Can Öz", EventDate: d("2026-11-20"), Due: d("2026-11-30")},     // geçti
		},
		Exits: []MissingExit{
			{EmployeeID: 7, Employee: "Deniz Ak", ExitDate: d("2026-11-28")},
			{EmployeeID: 8, Employee: "Eski Personel", ExitDate: d("2026-01-10")}, // lookback dışında
		},
	}
	cfg := map[string]engine.Effective{
		CodeDueSoon:     {Code: CodeDueSoon, Enabled: true, Params: map[string]any{"days_before": float64(2)}},
		CodeOverdue:     {Code: CodeOverdue, Enabled: true, Params: map[string]any{}},
		CodeExitMissing: {Code: CodeExitMissing, Enabled: true, Params: map[string]any{"lookback_days": float64(90)}},
	}
	outs, err := Rule{}.Check(in, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(outs) != 5 {
		t.Fatalf("%d outcomes, want 5 (every notice and every exit)", len(outs))
	}
	got := map[string]string{}
	for _, o := range outs {
		key := o.Entity.Type + ":" + itoa(*o.Entity.ID)
		if len(o.Findings) > 1 {
			t.Fatalf("%s: %d findings", key, len(o.Findings))
		}
		if len(o.Findings) == 1 {
			got[key] = o.Findings[0].Code
			for k, v := range o.Findings[0].Params {
				if _, ok := v.(string); !ok {
					t.Errorf("%s param %s is %T; the panel reads string params", key, k, v)
				}
			}
		} else {
			got[key] = ""
		}
		for _, c := range o.Owned {
			cat, ok := catalog.Lookup(c)
			if !ok || !cat.Allows(o.Entity.Type) {
				t.Errorf("%s: code %s not allowed on %s", key, c, o.Entity.Type)
			}
		}
	}
	want := map[string]string{
		"sgk_notice:1": "", "sgk_notice:2": CodeDueSoon, "sgk_notice:3": CodeOverdue,
		"employee:7": CodeExitMissing, "employee:8": "",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	// Params are stable (no "days left") and name the variant.
	for _, o := range outs {
		if o.Entity.Type == catalog.EntitySgkNotice && *o.Entity.ID == 3 {
			p := o.Findings[0].Params
			if p["variant"] != KindExit || p["due_date"] != "2026-11-30" || p["employee"] != "Can Öz" || o.Entity.Period != "2026-11" {
				t.Errorf("overdue params %v period %s", p, o.Entity.Period)
			}
		}
		if o.Entity.Type == catalog.EntityEmployee && *o.Entity.ID == 7 {
			if p := o.Findings[0].Params; p["exit_date"] != "2026-11-28" || p["due_date"] != "2026-12-08" {
				t.Errorf("missing exit params %v", p)
			}
		}
	}

	// A wider window marks notice 1 as due soon too.
	cfg[CodeDueSoon] = engine.Effective{Code: CodeDueSoon, Enabled: true, Params: map[string]any{"days_before": float64(7)}}
	outs, _ = Rule{}.Check(in, cfg)
	for _, o := range outs {
		if o.Entity.Type == catalog.EntitySgkNotice && *o.Entity.ID == 1 && (len(o.Findings) != 1 || o.Findings[0].Code != CodeDueSoon) {
			t.Errorf("days_before 7: notice 1 findings %v", o.Findings)
		}
	}
	// A bad param is an error, not a silent default.
	cfg[CodeDueSoon] = engine.Effective{Code: CodeDueSoon, Enabled: true, Params: map[string]any{"days_before": "iki"}}
	if _, err := (Rule{}).Check(in, cfg); err == nil {
		t.Fatal("string days_before accepted")
	}
}

func intp(v int) *int { return &v }

func deref(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }
