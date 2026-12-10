package whatsapp

import "testing"

// Numbers here are made up (555 000 00 xx).

func TestChatPhoneE164(t *testing.T) {
	for in, want := range map[string]string{
		"905550000001":  "+905550000001",
		"05550000001":   "+905550000001",
		"5550000001":    "+905550000001",
		"4915100000001": "+4915100000001",
	} {
		if got, ok := ChatPhoneE164(in); !ok || got != want {
			t.Errorf("ChatPhoneE164(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "12345", "g:12345678", "l:abcdef12", "905550000001x"} {
		if got, ok := ChatPhoneE164(in); ok {
			t.Errorf("ChatPhoneE164(%q) = %q, want none", in, got)
		}
	}
}

func TestAmbiguous(t *testing.T) {
	cases := []struct {
		visible int
		owners  int64
		want    bool
	}{
		{0, 0, false},
		{1, 1, false},
		{2, 2, true},
		// The caller sees one taxpayer, the office has two: still ambiguous.
		{1, 2, true},
		{0, 2, true},
	}
	for _, c := range cases {
		if got := Ambiguous(c.visible, c.owners); got != c.want {
			t.Errorf("Ambiguous(%d, %d) = %v, want %v", c.visible, c.owners, got, c.want)
		}
	}
}
