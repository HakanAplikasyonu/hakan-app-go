package luca

import (
	"errors"
	"testing"
)

func TestTitleInitial(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"Akdeniz Gıda": "A", "çınar ltd": "C", "Şimşek": "S", "İnci": "I", "ılgaz": "I",
		"Öz Ticaret": "O", "Ünal": "U", "Ğ": "G", "  \"Yıldız\" A.Ş.": "Y", "3M Türkiye": "3",
		"": "0", "---": "0", "zeytin": "Z",
	} {
		if got := TitleInitial(in); got != want {
			t.Errorf("TitleInitial(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCariOpeningValidate(t *testing.T) {
	t.Parallel()
	ok := []CariOpening{
		{}, {Method: CariSequential, Prefix: "120.10"}, {Method: CariTaxID, Prefix: "120.10"},
		{Method: CariFirstLetter}, {Method: CariFixed, FixedCode: "120.01.999"},
	}
	for _, o := range ok {
		if err := o.Validate("120"); err != nil {
			t.Errorf("%+v: %v", o, err)
		}
	}
	bad := []CariOpening{
		{Method: "other"}, {Prefix: "320.10"}, {Prefix: "120.A"}, {Method: CariFixed},
		{Method: CariFixed, FixedCode: "120"}, {Method: CariFixed, FixedCode: "320.01.999"},
	}
	for _, o := range bad {
		if err := o.Validate("120"); !errors.Is(err, ErrInvalidOpening) {
			t.Errorf("%+v accepted (%v)", o, err)
		}
	}
	if !(CariOpening{}).IsDefault() || (CariOpening{Prefix: "120.10"}).IsDefault() {
		t.Error("IsDefault")
	}
}

func TestNextCariCode(t *testing.T) {
	t.Parallel()
	plan := []string{"120", "120.01", "120.01.001", "120.01.002", "120.10", "120.10.005", "120.10.A", "120.10.A.01", "120.10.1111111111"}
	taken := map[string]bool{}
	for _, c := range plan {
		taken[c] = true
	}
	taken["120.10.A.02"] = true // handed out earlier
	cases := []struct {
		name, taxID, title string
		o                  CariOpening
		code, parent       string
		shared             bool
	}{
		{"sequential prefix", "", "Deniz", CariOpening{Method: CariSequential, Prefix: "120.01"}, "120.01.003", "120.01", false},
		{"sequential prefix skips VKN codes", "", "Deniz", CariOpening{Method: CariSequential, Prefix: "120.10"}, "120.10.006", "120.10", false},
		{"tax id", "2222222222", "Deniz", CariOpening{Method: CariTaxID, Prefix: "120.10"}, "120.10.2222222222", "120.10", false},
		{"tax id in plan", "1111111111", "Deniz", CariOpening{Method: CariTaxID, Prefix: "120.10"}, "120.10.1111111111", "120.10", false},
		{"tax id missing", "", "Deniz", CariOpening{Method: CariTaxID, Prefix: "120.10"}, "120.10.006", "120.10", false},
		{"first letter next free", "", "Ağaç Market", CariOpening{Method: CariFirstLetter, Prefix: "120.10"}, "120.10.A.03", "120.10.A", false},
		{"first letter Turkish", "", "Çınar", CariOpening{Method: CariFirstLetter, Prefix: "120.10"}, "120.10.C.01", "120.10.C", false},
		{"first letter no prefix", "", "Şahin", CariOpening{Method: CariFirstLetter}, "120.S.01", "120.S", false},
		{"fixed", "2222222222", "Deniz", CariOpening{Method: CariFixed, FixedCode: "120.01.999"}, "120.01.999", "120.01", true},
	}
	for _, c := range cases {
		code, parent, shared, err := NextCariCode("120", c.o, plan, taken, SubaccountLayout{2, 3}, c.taxID, c.title)
		if err != nil || code != c.code || parent != c.parent || shared != c.shared {
			t.Errorf("%s: got %s %s %v %v, want %s %s %v", c.name, code, parent, shared, err, c.code, c.parent, c.shared)
		}
	}
	// The default equals NextSubaccount on any plan.
	for _, p := range [][]string{nil, {"120"}, {"120.01.001", "120.02.007"}, plan} {
		want, wantParent, werr := NextSubaccount("120", p, map[string]bool{}, SubaccountLayout{2, 3})
		got, parent, _, err := NextCariCode("120", CariOpening{}, p, map[string]bool{}, SubaccountLayout{2, 3}, "", "X")
		if got != want || parent != wantParent || !errors.Is(err, werr) {
			t.Errorf("default on %v = %s %s %v, NextSubaccount %s %s %v", p, got, parent, err, want, wantParent, werr)
		}
	}
	if _, _, _, err := NextCariCode("120", CariOpening{Method: "x"}, nil, nil, nil, "", ""); !errors.Is(err, ErrInvalidOpening) {
		t.Errorf("invalid setting: %v", err)
	}
}

func TestCariExample(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		o    CariOpening
		want string
	}{
		{CariOpening{}, "320.01.001"},
		{CariOpening{Prefix: "320.10"}, "320.10.001"},
		{CariOpening{Method: CariTaxID, Prefix: "320.10"}, "320.10.<VKN/TCKN>"},
		{CariOpening{Method: CariFirstLetter, Prefix: "320.10"}, "320.10.A.01"},
		{CariOpening{Method: CariFixed, FixedCode: "320.01.999"}, "320.01.999"},
	} {
		if got := CariExample("320", c.o); got != c.want {
			t.Errorf("CariExample(%+v) = %q, want %q", c.o, got, c.want)
		}
	}
}
