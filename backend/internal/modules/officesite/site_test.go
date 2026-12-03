package officesite

import (
	"errors"
	"strings"
	"testing"
)

func TestDefaultIsValid(t *testing.T) {
	s := Default("Örnek Mali Müşavirlik")
	if err := s.Normalize(); err != nil {
		t.Fatal(err)
	}
	if len(s.Blocks) != len(Kinds) || s.Color != DefaultColor || s.Title != "Örnek Mali Müşavirlik" {
		t.Fatalf("default %+v", s)
	}
	for i, k := range Kinds {
		if s.Blocks[i].Kind != k {
			t.Fatalf("block %d kind %q, want %q", i, s.Blocks[i].Kind, k)
		}
	}
}

func TestSubdomain(t *testing.T) {
	for in, want := range map[string]string{
		"ornek-musavirlik": "ornek-musavirlik",
		"Örnek Şirket":     "ornek-sirket",
		"--a__b--":         "a-b",
		"www":              "www-ofis",
		"":                 "ofis-sitesi",
		"çağ.ışık":         "cag-isik",
	} {
		got := SubdomainFor(in)
		if got != want {
			t.Errorf("SubdomainFor(%q) = %q, want %q", in, got, want)
		}
		if err := CheckSubdomain(got); err != nil {
			t.Errorf("SubdomainFor(%q) = %q is not valid: %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "-a", "a-", "A", "a_b", "a.b", "www", "app", "api", "gib", strings.Repeat("a", 64)} {
		if err := CheckSubdomain(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("CheckSubdomain(%q) = %v", bad, err)
		}
	}
}

func valid() Site {
	return Site{Title: "Ofis", Color: "#AABBCC", Blocks: []Block{
		{ID: "b", Kind: KindBanner, Title: " Başlık ", Subtitle: "Alt", ButtonLabel: "Ara", ButtonURL: "tel:+902125550000"},
		{ID: "a", Kind: KindAbout, Title: "Hakkımızda", Text: "Metin <b>kalın değil</b>"},
		{ID: "s", Kind: KindServices, Title: "Hizmetler", Items: []Item{{Title: "Defter"}}},
		{ID: "n", Kind: KindAnnouncements, Title: "Duyurular", Items: []Item{{Title: "Tatil", Date: "2026-12-31"}}},
		{ID: "c", Kind: KindContact, Title: "İletişim", Contact: &Contact{Phone: "0212 555 00 00", Email: "info@example.com",
			MapURL: "https://maps.example.com/?q=1", WhatsApp: "90 532 123 45 67"}},
	}}
}

func TestNormalize(t *testing.T) {
	s := valid()
	if err := s.Normalize(); err != nil {
		t.Fatal(err)
	}
	if s.Color != "#aabbcc" || s.Blocks[0].Title != "Başlık" || s.Blocks[4].Contact.WhatsApp != "905321234567" {
		t.Fatalf("normalized %+v", s)
	}
	for name, tc := range map[string]struct {
		change func(*Site)
		want   string
	}{
		"empty title":       {func(s *Site) { s.Title = " " }, "başlığı boş"},
		"bad color":         {func(s *Site) { s.Color = "red" }, "#rrggbb"},
		"duplicate id":      {func(s *Site) { s.Blocks[1].ID = "b" }, "tekrar"},
		"unknown kind":      {func(s *Site) { s.Blocks[1].Kind = "html" }, "Bilinmeyen blok"},
		"javascript link":   {func(s *Site) { s.Blocks[0].ButtonURL = "javascript:alert(1)" }, "Bağlantı"},
		"http link":         {func(s *Site) { s.Blocks[0].ButtonURL = "http://example.com" }, "Bağlantı"},
		"link with user":    {func(s *Site) { s.Blocks[0].ButtonURL = "https://a@example.com" }, "Bağlantı"},
		"button no label":   {func(s *Site) { s.Blocks[0].ButtonLabel = "" }, "hem metni"},
		"text on services":  {func(s *Site) { s.Blocks[2].Text = "gizli" }, "kullanılmaz"},
		"items on about":    {func(s *Site) { s.Blocks[1].Items = []Item{{Title: "x"}} }, "kullanılmaz"},
		"contact on banner": {func(s *Site) { s.Blocks[0].Contact = &Contact{} }, "kullanılmaz"},
		"empty item":        {func(s *Site) { s.Blocks[2].Items[0].Title = "" }, "boş öğe"},
		"date on services":  {func(s *Site) { s.Blocks[2].Items[0].Date = "2026-01-01" }, "Tarih"},
		"bad date":          {func(s *Site) { s.Blocks[3].Items[0].Date = "31.12.2026" }, "Tarih"},
		"long text":         {func(s *Site) { s.Blocks[1].Text = strings.Repeat("ş", maxText+1) }, "en fazla"},
		"too many items":    {func(s *Site) { s.Blocks[2].Items = make([]Item, MaxItems+1) }, "en fazla"},
		"bad email":         {func(s *Site) { s.Blocks[4].Contact.Email = "Ad <a@example.com>" }, "E-posta"},
		"http map":          {func(s *Site) { s.Blocks[4].Contact.MapURL = "http://maps.example.com" }, "Harita"},
		"bad whatsapp":      {func(s *Site) { s.Blocks[4].Contact.WhatsApp = "0532" }, "WhatsApp"},
		"bad phone":         {func(s *Site) { s.Blocks[4].Contact.Phone = "ara beni" }, "Telefon"},
	} {
		t.Run(name, func(t *testing.T) {
			s := valid()
			tc.change(&s)
			err := s.Normalize()
			if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestLinks(t *testing.T) {
	for _, ok := range []string{"#iletisim", "https://example.com/a?b=1", "tel:+902125550000", "mailto:info@example.com"} {
		if err := checkLink(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"#İletişim", "//example.com", "data:text/html,x", "ftp://example.com", "tel:abc", "mailto:", "https://"} {
		if err := checkLink(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestSiteURL(t *testing.T) {
	if u := New(nil, "Ofis.Example.com.", "https://app.example.com/").SiteURL("ornek"); u != "https://ornek.ofis.example.com" {
		t.Fatalf("base: %q", u)
	}
	if u := New(nil, "", "https://app.example.com/").SiteURL("ornek"); u != "https://app.example.com/site/ornek" {
		t.Fatalf("no base: %q", u)
	}
}
