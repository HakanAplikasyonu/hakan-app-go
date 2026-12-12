// Package brandkit is the office's brand kit (Kurumsal kimlik seti, #1167):
// logos for light and dark backgrounds, brand colors the office picks, a
// font from a short curated list, a slogan and the contact line. The
// letterhead PDF, the e-mail signature, the social media images, the
// legislation posts and the web site are made from it.
//
// Every value is plain text; colors are #rrggbb chosen by the office (no
// detection from the logo).
package brandkit

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// ErrInvalid wraps every validation error; the message after ": " is shown
// to the office.
var ErrInvalid = errors.New("brandkit: invalid")

// Fonts are the curated font choices (keys; the web maps them to families).
var Fonts = []string{"modern", "klasik", "yumusak", "kurumsal"}

// Default colors: a deep blue and a warm gold, readable on white.
const (
	DefaultPrimary   = "#1f4e79"
	DefaultSecondary = "#e0a526"
	DefaultFont      = "modern"
)

// Limits (the migration checks them too).
const (
	maxSlogan  = 120
	maxPhone   = 30
	maxEmail   = 254
	maxWebsite = 200
	maxAddress = 300
)

// Kit is what the office edits.
type Kit struct {
	PrimaryColor   string  `json:"primary_color"`
	SecondaryColor string  `json:"secondary_color"`
	AccentColor    *string `json:"accent_color"`
	Font           string  `json:"font"`
	Slogan         string  `json:"slogan"`
	Phone          string  `json:"phone"`
	Email          string  `json:"email"`
	Website        string  `json:"website"`
	Address        string  `json:"address"`
	// PublicIndex lets search engines list the public legislation pages.
	PublicIndex bool `json:"public_index"`
}

// Default is the kit of an office that never saved one.
func Default() Kit {
	return Kit{PrimaryColor: DefaultPrimary, SecondaryColor: DefaultSecondary, Font: DefaultFont}
}

var (
	colorRe = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	phoneRe = regexp.MustCompile(`^\+?[0-9 ()-]{7,20}$`)
)

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Normalize trims every text and validates the kit.
func (k *Kit) Normalize() error {
	k.PrimaryColor = strings.ToLower(strings.TrimSpace(k.PrimaryColor))
	k.SecondaryColor = strings.ToLower(strings.TrimSpace(k.SecondaryColor))
	k.Font = strings.TrimSpace(k.Font)
	k.Slogan = strings.TrimSpace(k.Slogan)
	k.Phone = strings.TrimSpace(k.Phone)
	k.Email = strings.TrimSpace(k.Email)
	k.Website = strings.TrimSpace(k.Website)
	k.Address = strings.TrimSpace(k.Address)
	if !colorRe.MatchString(k.PrimaryColor) || !colorRe.MatchString(k.SecondaryColor) {
		return invalid("Renkler #rrggbb biçiminde olmalı.")
	}
	if k.AccentColor != nil {
		a := strings.ToLower(strings.TrimSpace(*k.AccentColor))
		switch {
		case a == "":
			k.AccentColor = nil
		case !colorRe.MatchString(a):
			return invalid("Renkler #rrggbb biçiminde olmalı.")
		default:
			k.AccentColor = &a
		}
	}
	if k.Font == "" {
		k.Font = DefaultFont
	}
	known := false
	for _, f := range Fonts {
		known = known || f == k.Font
	}
	if !known {
		return invalid("Bilinmeyen yazı tipi.")
	}
	for _, c := range []struct {
		name, v string
		max     int
	}{
		{"Slogan", k.Slogan, maxSlogan}, {"Telefon", k.Phone, maxPhone}, {"E-posta", k.Email, maxEmail},
		{"Web adresi", k.Website, maxWebsite}, {"Adres", k.Address, maxAddress},
	} {
		if utf8.RuneCountInString(c.v) > c.max {
			return invalid("%s en fazla %d karakter olabilir.", c.name, c.max)
		}
		if strings.ContainsAny(c.v, "<>\r\n") && c.name != "Adres" {
			return invalid("%s alanında < > ya da satır sonu kullanılamaz.", c.name)
		}
	}
	if strings.ContainsAny(k.Address, "<>") {
		return invalid("Adres alanında < > kullanılamaz.")
	}
	if k.Phone != "" && !phoneRe.MatchString(k.Phone) {
		return invalid("Telefon numarası geçersiz.")
	}
	if k.Email != "" {
		a, err := mail.ParseAddress(k.Email)
		if err != nil || a.Address != k.Email {
			return invalid("E-posta adresi geçersiz.")
		}
	}
	if k.Website != "" {
		w, err := NormalizeWebsite(k.Website)
		if err != nil {
			return err
		}
		k.Website = w
	}
	return nil
}

// NormalizeWebsite accepts "ornek.com.tr", "www.ornek.com.tr" or an https
// address and returns the https address (http is upgraded).
func NormalizeWebsite(s string) (string, error) {
	raw := strings.TrimSpace(s)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || !strings.Contains(u.Host, ".") ||
		strings.ContainsAny(u.Host, " _") {
		return "", invalid("Web adresi geçersiz (ör. ornekmusavirlik.com.tr).")
	}
	u.Scheme = "https"
	return strings.TrimSuffix(u.String(), "/"), nil
}

// WebsiteLabel is the address without the scheme, for printing.
func WebsiteLabel(s string) string {
	s = strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	return strings.TrimSuffix(s, "/")
}

// ContactLine joins phone, e-mail, web address and address with " · ".
func (k Kit) ContactLine() string {
	var parts []string
	for _, v := range []string{k.Phone, k.Email, WebsiteLabel(k.Website), k.Address} {
		if v = strings.TrimSpace(strings.ReplaceAll(v, "\n", ", ")); v != "" {
			parts = append(parts, v)
		}
	}
	return strings.Join(parts, " · ")
}

// RGB parses #rrggbb (invalid: black).
func RGB(hex string) (int, int, int) {
	var r, g, b int
	if _, err := fmt.Sscanf(strings.TrimPrefix(hex, "#"), "%02x%02x%02x", &r, &g, &b); err != nil {
		return 0, 0, 0
	}
	return r, g, b
}

// Readable is a text color (dark or white) that reads on the background.
func Readable(hex string) string {
	r, g, b := RGB(hex)
	// Relative luminance (sRGB approximation) against a mid point.
	if 0.2126*float64(r)+0.7152*float64(g)+0.0722*float64(b) > 150 {
		return "#111827"
	}
	return "#ffffff"
}
