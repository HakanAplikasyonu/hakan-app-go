package officedash

import (
	"strings"
	"testing"
)

// Numbers here are made up (555 000 00 xx); none belongs to anyone.

func TestNormalizePhoneE164(t *testing.T) {
	ok := map[string]string{
		"0555 000 00 01":     "+905550000001",
		"05550000001":        "+905550000001",
		"5550000001":         "+905550000001",
		"+90 555 000 00 01":  "+905550000001",
		"+90 (555) 000-0001": "+905550000001",
		"905550000001":       "+905550000001",
		"0212 000 00 01":     "+902120000001",
		"0850 000 00 01":     "+908500000001",
		"+49 151 0000 0001":  "+4915100000001",
	}
	for in, want := range ok {
		got, valid := NormalizePhoneE164(in)
		if !valid || got != want {
			t.Errorf("NormalizePhoneE164(%q) = %q, %v; want %q", in, got, valid, want)
		}
	}
	for _, in := range []string{"", "   ", "12345", "0655 000 00 01", "0555 000 00 0x", "+0 123 456 789", "tel: 0555 000 00 01"} {
		if got, valid := NormalizePhoneE164(in); valid {
			t.Errorf("NormalizePhoneE164(%q) = %q, want invalid", in, got)
		}
	}
}

func TestDisplayPhone(t *testing.T) {
	for in, want := range map[string]string{
		"+905550000001":  "0555 000 00 01",
		"+902120000001":  "0212 000 00 01",
		"+4915100000001": "+4915100000001",
	} {
		if got := DisplayPhone(in); got != want {
			t.Errorf("DisplayPhone(%q) = %q, want %q", in, got, want)
		}
	}
	// Round trip: the display form normalizes back to the same number.
	for _, n := range []string{"+905550000001", "+908500000001", "+4915100000001"} {
		if got, ok := NormalizePhoneE164(DisplayPhone(n)); !ok || got != n {
			t.Errorf("round trip %q = %q, %v", n, got, ok)
		}
	}
}

func TestNormalizePhoneLabel(t *testing.T) {
	if got, ok := NormalizePhoneLabel("  Muhasebe   sorumlusu "); !ok || got != "Muhasebe sorumlusu" {
		t.Fatalf("label = %q, %v", got, ok)
	}
	if _, ok := NormalizePhoneLabel(strings.Repeat("a", PhoneLabelMax+1)); ok {
		t.Fatal("too long label accepted")
	}
	if _, ok := NormalizePhoneLabel("a\x00b"); ok {
		t.Fatal("control character accepted")
	}
}

func TestValidatePhoneInput(t *testing.T) {
	s := func(v string) *string { return &v }
	v, d := validatePhoneInput(PhoneInput{Number: s("0555 000 00 02"), Label: s(" Muhasebe "), Role: s("muhasebe")}, true)
	if len(d) != 0 || v.Number != "+905550000002" || v.Label != "Muhasebe" || v.Role != PhoneRoleAccounting {
		t.Fatalf("valid input = %+v, %v", v, d)
	}
	if _, d := validatePhoneInput(PhoneInput{}, true); len(d) != 1 || d[0].Field != "number" {
		t.Fatalf("create without number = %v", d)
	}
	if _, d := validatePhoneInput(PhoneInput{}, false); len(d) != 0 {
		t.Fatalf("empty patch = %v", d)
	}
	_, d = validatePhoneInput(PhoneInput{Number: s("12"), Role: s("patron"), Label: s(strings.Repeat("x", 61))}, false)
	fields := map[string]string{}
	for _, x := range d {
		fields[x.Field] = x.Code
	}
	if fields["number"] != CodePhoneInvalid || fields["role"] != CodeRoleInvalid || fields["label"] != CodeLabelInvalid {
		t.Fatalf("details = %v", d)
	}
	for _, r := range []string{"sahip", "muhasebe", "calisan", "diger"} {
		if !ValidPhoneRole(r) {
			t.Errorf("role %q rejected", r)
		}
	}
}
