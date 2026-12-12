package officesite

import (
	"errors"
	"testing"
)

func TestTemplateAndNewBlocks(t *testing.T) {
	s := Default("Örnek Ofis")
	if s.Template != TemplateClassic {
		t.Fatalf("default template %q", s.Template)
	}
	s.Template = ""
	if err := s.Normalize(); err != nil || s.Template != TemplateClassic {
		t.Fatalf("empty template: %q %v", s.Template, err)
	}
	s.Template = "parlak"
	if err := s.Normalize(); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown template: %v", err)
	}
	s.Template = TemplateModern

	// Images only on banner and about, and only as an uuid.
	img := "0b6f7e3a-2c1d-4e5f-8a9b-0c1d2e3f4a5b"
	s.Blocks[0].Image = img
	if err := s.Normalize(); err != nil {
		t.Fatalf("banner image: %v", err)
	}
	s.Blocks[0].Image = "../x.png"
	if err := s.Normalize(); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad image id: %v", err)
	}
	s.Blocks[0].Image = ""
	for i := range s.Blocks {
		if s.Blocks[i].Kind == KindServices {
			s.Blocks[i].Image = img
		}
	}
	if err := s.Normalize(); !errors.Is(err, ErrInvalid) {
		t.Fatalf("image on services: %v", err)
	}
	for i := range s.Blocks {
		s.Blocks[i].Image = ""
		if s.Blocks[i].Kind == KindArticles {
			s.Blocks[i].Items = []Item{{Title: "KDV iadesinde yeni dönem", Text: "Kısa yazı.", Date: "2026-12-01"}}
		}
	}
	if err := s.Normalize(); err != nil {
		t.Fatalf("dated article: %v", err)
	}
}

func TestApplyInput(t *testing.T) {
	ok := ApplyInput{Name: " Ayşe Örnek ", Phone: "0555 000 00 00", Consent: true}
	if err := ok.normalize(); err != nil || ok.Name != "Ayşe Örnek" {
		t.Fatalf("valid: %+v %v", ok, err)
	}
	for name, in := range map[string]ApplyInput{
		"no consent": {Name: "A", Email: "a@example.com"},
		"no name":    {Email: "a@example.com", Consent: true},
		"no contact": {Name: "A", Consent: true},
		"bad email":  {Name: "A", Email: "a@", Consent: true},
		"bad phone":  {Name: "A", Phone: "abc", Consent: true},
	} {
		if err := in.normalize(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	bot := ApplyInput{Name: "A", Email: "a@example.com", Consent: true, Website: "https://spam.example"}
	if err := bot.normalize(); !errors.Is(err, ErrSpam) {
		t.Fatalf("honeypot: %v", err)
	}
}
