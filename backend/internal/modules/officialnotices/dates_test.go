package officialnotices

import (
	"testing"
	"time"
)

func date(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestServedOn(t *testing.T) {
	for _, c := range []struct{ delivered, served, why string }{
		{"2026-12-01", "2026-12-06", "fifth day, also on a Sunday"},
		{"2026-12-28", "2027-01-02", "year end and 1 January do not move it"},
		{"2028-02-25", "2028-03-01", "leap year"},
		{"2027-02-25", "2027-03-02", "ordinary February"},
	} {
		if got := ServedOn(date(t, c.delivered)).Format(time.DateOnly); got != c.served {
			t.Errorf("%s: delivered %s, served %s, want %s", c.why, c.delivered, got, c.served)
		}
	}
}

func TestServedOnIgnoresTheClock(t *testing.T) {
	late := time.Date(2026, 12, 1, 23, 59, 0, 0, time.UTC)
	if got := ServedOn(late).Format(time.DateOnly); got != "2026-12-06" {
		t.Fatalf("served %s", got)
	}
}

func TestToday(t *testing.T) {
	// 21:30 UTC is already the next day in Türkiye.
	if got := today(time.Date(2026, 12, 4, 21, 30, 0, 0, time.UTC)).Format(time.DateOnly); got != "2026-12-05" {
		t.Fatalf("today %s", got)
	}
}

func TestReminderStep(t *testing.T) {
	want := map[int]int{0: 1, 1: 1, 2: 3, 3: 3, 4: 7, 5: 7, 6: 7, 7: 7}
	for left := -2; left <= 9; left++ {
		step, ok := reminderStep(left)
		if w, exists := want[left]; ok != exists || step != w {
			t.Errorf("%d days left: step %d (%v), want %d (%v)", left, step, ok, w, exists)
		}
	}
}
