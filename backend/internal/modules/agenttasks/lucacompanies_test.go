package agenttasks

import (
	"strings"
	"testing"
)

func TestCompanyNameScore(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		min  float64
		max  float64
	}{
		// Legal form words and Turkish letters do not matter.
		{"ORNEK FIRMA LTD. ŞTİ.", "Örnek Firma Limited Şirketi", 1, 1},
		{"ÖRNEK GIDA TİCARET VE SANAYİ A.Ş.", "ornek gida a.s.", 1, 1},
		// A shorter word matches its longer form.
		{"Zeytin Gıda", "Zeytincilik Gıda Ltd.", 1, 1},
		{"ORNEK FIRMA", "ORNEK INSAAT", 0.5, 0.5},
		{"ORNEK FIRMA", "BASKA SIRKET", 0, 0},
		{"", "ORNEK", 0, 0},
	} {
		got := CompanyNameScore(tc.a, tc.b)
		if got < tc.min || got > tc.max {
			t.Errorf("score(%q, %q) = %v, want [%v, %v]", tc.a, tc.b, got, tc.min, tc.max)
		}
	}
}

func TestSuggestLucaCompanies(t *testing.T) {
	names := []string{"BASKA SIRKET A.Ş.", "ORNEK FIRMA LTD. ŞTİ.", "ORNEK INSAAT", "ORNEK FIRMA SUBE"}
	got := SuggestLucaCompanies("Örnek Firma Limited Şirketi", names)
	if len(got) == 0 || got[0].Label != "ORNEK FIRMA LTD. ŞTİ." || got[0].Score != 1 {
		t.Fatalf("best suggestion = %+v", got)
	}
	if len(got) > lucaSuggestions {
		t.Fatalf("%d suggestions", len(got))
	}
	for _, s := range got {
		if s.Label == "BASKA SIRKET A.Ş." {
			t.Errorf("unrelated name suggested: %+v", got)
		}
	}
	if s := SuggestLucaCompanies("ORNEK", nil); s == nil || len(s) != 0 {
		t.Errorf("no names: %+v", s)
	}
}

// A tax id never travels with Luca's company names.
func TestCleanLucaCompanies(t *testing.T) {
	got := cleanLucaCompanies([]string{
		"  ORNEK   FIRMA LTD. ŞTİ.  ", "ornek firma ltd şti", "BASKA FIRMA 1111111111", "1111111111", "   ", "33333333333 - ",
		strings.Repeat("A", 300),
	})
	want := []string{strings.Repeat("A", MaxLucaCompanyLabel), "BASKA FIRMA", "ORNEK FIRMA LTD. ŞTİ."}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("cleaned = %q, want %q", got, want)
	}
	for _, n := range got {
		if lucaTaxIDRun.MatchString(n) {
			t.Errorf("tax id left in %q", n)
		}
	}
}
