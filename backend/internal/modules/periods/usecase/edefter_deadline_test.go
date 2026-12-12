package usecase

import (
	"testing"
	"time"
)

// e-Defter berat son günü (#1167): dönemi izleyen dördüncü ayın 10'u (şahıs)
// ya da 14'ü (şirket), iş gününe kayar.
func TestEDefterBeratDueDate(t *testing.T) {
	cases := []struct {
		period string
		legal  bool
		want   string
		rolled bool
	}{
		{"2026-01", false, "2026-05-11", true}, // 10 Mayıs Pazar
		{"2026-01", true, "2026-05-14", false}, // Perşembe
		{"2026-03", true, "2026-07-14", false}, // çeyreğin son ayı
		{"2026-09", false, "2027-01-11", true}, // yıl atlar; 10 Ocak 2027 Pazar
		{"2026-12", true, "2027-04-14", false}, // Aralık → Nisan
		{"2026-06", false, "2026-10-12", true}, // 10 Ekim Cumartesi
	}
	for _, c := range cases {
		due, rolled, err := EDefterBeratDueDate(c.period, c.legal)
		if err != nil {
			t.Fatalf("%s: %v", c.period, err)
		}
		if got := due.Format(time.DateOnly); got != c.want || rolled != c.rolled {
			t.Errorf("%s legal=%v: %s rolled=%v, want %s rolled=%v", c.period, c.legal, got, rolled, c.want, c.rolled)
		}
	}
	if _, _, err := EDefterBeratDueDate("2026-13", true); err == nil {
		t.Error("bad period accepted")
	}
}
