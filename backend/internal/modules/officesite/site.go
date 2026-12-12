// Package officesite is the office's public web site (O1): the office builds
// it from ready blocks in its panel (Ayarlar → Web sitesi), previews the
// draft and publishes it at <subdomain>.<site domain>.
//
// The content is data, never markup: every text is plain (the site renders
// it as text, paragraphs split on blank lines) and every link is checked
// here (https, tel, mailto, wa.me, or an anchor on the page).
package officesite

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// ErrInvalid wraps every validation error; the message after ": " is
// shown to the office.
var ErrInvalid = errors.New("officesite: invalid")

// Block kinds.
const (
	KindBanner        = "banner"
	KindAbout         = "about"
	KindServices      = "services"
	KindTeam          = "team"
	KindAnnouncements = "announcements"
	KindContact       = "contact"
	// KindArticles: the office's own articles (Yazılar, #1167).
	KindArticles = "articles"
	// KindLegislation: the office's latest approved legislation posts
	// (filled in when the site is served, #1167).
	KindLegislation = "legislation"
	// KindSignup: the "Mükellefimiz olun" form (#1167).
	KindSignup = "signup"
)

// Kinds lists the block kinds in their default order.
var Kinds = []string{KindBanner, KindAbout, KindServices, KindTeam, KindAnnouncements, KindLegislation,
	KindArticles, KindSignup, KindContact}

// Templates are the page designs; every one uses the office's brand kit.
var Templates = []string{TemplateClassic, TemplateModern, TemplatePlain}

// Template keys.
const (
	TemplateClassic = "klasik"
	TemplateModern  = "modern"
	TemplatePlain   = "sade"
)

// Limits.
const (
	MaxBlocks    = 30
	MaxItems     = 20
	maxTitle     = 120
	maxSubtitle  = 240
	maxText      = 4000
	maxItemText  = 1000
	maxURL       = 500
	maxAddress   = 300
	maxLabel     = 40
	DefaultColor = "#1f6f5c"
)

// Site is the draft or the published content.
type Site struct {
	// Title is the page title (the office's name by default).
	Title string `json:"title"`
	// Description is the search-engine description of the page.
	Description string `json:"description"`
	// Color is the brand color, #rrggbb.
	Color string `json:"color"`
	// Index lets search engines list the site.
	Index bool `json:"index"`
	// Template is the page design (klasik, modern, sade; #1167).
	Template string  `json:"template"`
	Blocks   []Block `json:"blocks"`
}

// Block is one section of the page. Which fields a kind uses:
//
//	banner         title, subtitle, button_label, button_url, image
//	about          title, text, image
//	services       title, items (title, text)
//	team           title, items (title = name, text = role)
//	announcements  title, items (title, text, date)
//	articles       title, items (title, text, date)
//	legislation    title, subtitle
//	signup         title, subtitle, text (the consent notice)
//	contact        title, contact
type Block struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Hidden      bool   `json:"hidden"`
	Title       string `json:"title"`
	Subtitle    string `json:"subtitle,omitempty"`
	Text        string `json:"text,omitempty"`
	ButtonLabel string `json:"button_label,omitempty"`
	ButtonURL   string `json:"button_url,omitempty"`
	// Image is an uploaded site image's uuid (banner, about).
	Image   string   `json:"image,omitempty"`
	Items   []Item   `json:"items,omitempty"`
	Contact *Contact `json:"contact,omitempty"`
}

// Item is a service, a team member or an announcement.
type Item struct {
	Title string `json:"title"`
	Text  string `json:"text,omitempty"`
	// Date (announcements): YYYY-MM-DD.
	Date string `json:"date,omitempty"`
}

// Contact is the contact block's data.
type Contact struct {
	Address  string `json:"address,omitempty"`
	Phone    string `json:"phone,omitempty"`
	Email    string `json:"email,omitempty"`
	MapURL   string `json:"map_url,omitempty"`
	WhatsApp string `json:"whatsapp,omitempty"`
}

// Default is a new office's starting draft: every block, with the office's
// name and short placeholder texts the office replaces.
func Default(name string) Site {
	return Site{
		Title: clip(name, maxTitle), Color: DefaultColor, Index: true, Template: TemplateClassic,
		Blocks: []Block{
			{ID: "banner", Kind: KindBanner, Title: clip(name, maxTitle), Subtitle: "Mali müşavirlik ve muhasebe hizmetleri",
				ButtonLabel: "Bize ulaşın", ButtonURL: "#iletisim"},
			{ID: "about", Kind: KindAbout, Title: "Hakkımızda", Text: "Ofisimizi ve çalışma şeklimizi burada anlatın."},
			{ID: "services", Kind: KindServices, Title: "Hizmetlerimiz", Items: []Item{
				{Title: "Defter ve beyanname", Text: "Defterlerinizi tutar, beyannamelerinizi zamanında veririz."},
				{Title: "Bordro ve SGK", Text: "Bordro ve SGK bildirgelerini hazırlarız."},
				{Title: "Şirket kuruluşu", Text: "Kuruluştan ilk beyannameye kadar yanınızdayız."},
			}},
			{ID: "team", Kind: KindTeam, Title: "Ekibimiz", Hidden: true},
			{ID: "announcements", Kind: KindAnnouncements, Title: "Duyurular", Hidden: true},
			{ID: "legislation", Kind: KindLegislation, Title: "Mevzuat gündemi",
				Subtitle: "Resmî Gazete'den sizi ilgilendiren düzenlemeler, kısa notlarımızla."},
			{ID: "articles", Kind: KindArticles, Title: "Yazılar", Hidden: true},
			{ID: "signup", Kind: KindSignup, Title: "Mükellefimiz olun",
				Subtitle: "Bilgilerinizi bırakın, sizi arayalım.", Text: DefaultConsent},
			{ID: "contact", Kind: KindContact, Title: "İletişim", Contact: &Contact{}},
		},
	}
}

var (
	blockID   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)
	imageID   = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	colorRe   = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	dateRe    = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	phoneRe   = regexp.MustCompile(`^\+?[0-9 ()-]{7,20}$`)
	waRe      = regexp.MustCompile(`^\+?[0-9]{10,15}$`)
	anchorRe  = regexp.MustCompile(`^#[a-z0-9-]{1,40}$`)
	subdomain = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	dashes    = regexp.MustCompile(`-+`)
)

// reserved subdomains: our own hosts and names that look official.
var reserved = map[string]bool{
	"www": true, "app": true, "api": true, "admin": true, "realtime": true, "mail": true, "smtp": true,
	"static": true, "cdn": true, "assets": true, "status": true, "docs": true, "help": true, "yardim": true,
	"panel": true, "platform": true, "login": true, "giris": true, "auth": true, "sso": true, "ofis": true,
	"site": true, "sites": true, "hakan": true, "destek": true, "support": true, "test": true, "demo": true,
	"staging": true, "dev": true, "gib": true, "sgk": true, "edevlet": true, "e-devlet": true,
}

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// CheckSubdomain validates a subdomain (lowercase letters, digits, hyphens;
// not one of ours).
func CheckSubdomain(s string) error {
	if !subdomain.MatchString(s) {
		return invalid("Alt alan adı yalnız küçük harf, rakam ve tire içerebilir (en fazla 63 karakter).")
	}
	if reserved[s] {
		return invalid("%q alt alan adı kullanılamaz.", s)
	}
	return nil
}

// SubdomainFor turns an office slug into a subdomain candidate.
func SubdomainFor(slug string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(slug) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == 'ç':
			b.WriteRune('c')
		case r == 'ğ':
			b.WriteRune('g')
		case r == 'ı':
			b.WriteRune('i')
		case r == 'ö':
			b.WriteRune('o')
		case r == 'ş':
			b.WriteRune('s')
		case r == 'ü':
			b.WriteRune('u')
		default:
			b.WriteRune('-')
		}
	}
	s := strings.Trim(dashes.ReplaceAllString(b.String(), "-"), "-")
	if len(s) > 50 {
		s = strings.TrimRight(s[:50], "-")
	}
	switch {
	case s == "":
		return "ofis-sitesi"
	case reserved[s]:
		return s + "-ofis"
	}
	return s
}

// Normalize trims every text and validates the site.
func (s *Site) Normalize() error {
	s.Title = strings.TrimSpace(s.Title)
	s.Description = strings.TrimSpace(s.Description)
	s.Color = strings.ToLower(strings.TrimSpace(s.Color))
	if s.Title == "" {
		return invalid("Site başlığı boş olamaz.")
	}
	if err := textLen("Site başlığı", s.Title, maxTitle); err != nil {
		return err
	}
	if err := textLen("Site açıklaması", s.Description, maxSubtitle); err != nil {
		return err
	}
	if s.Color == "" {
		s.Color = DefaultColor
	}
	s.Template = strings.TrimSpace(s.Template)
	switch s.Template {
	case "":
		s.Template = TemplateClassic
	case TemplateClassic, TemplateModern, TemplatePlain:
	default:
		return invalid("Bilinmeyen site şablonu: %q.", s.Template)
	}
	if !colorRe.MatchString(s.Color) {
		return invalid("Renk #rrggbb biçiminde olmalı.")
	}
	if len(s.Blocks) > MaxBlocks {
		return invalid("En fazla %d blok eklenebilir.", MaxBlocks)
	}
	if s.Blocks == nil {
		s.Blocks = []Block{}
	}
	seen := map[string]bool{}
	for i := range s.Blocks {
		b := &s.Blocks[i]
		if !blockID.MatchString(b.ID) || seen[b.ID] {
			return invalid("Blok kimliği geçersiz ya da tekrar ediyor: %q.", b.ID)
		}
		seen[b.ID] = true
		if err := b.normalize(); err != nil {
			return err
		}
	}
	return nil
}

func (b *Block) normalize() error {
	b.Title = strings.TrimSpace(b.Title)
	b.Subtitle = strings.TrimSpace(b.Subtitle)
	b.Text = strings.TrimSpace(b.Text)
	b.ButtonLabel = strings.TrimSpace(b.ButtonLabel)
	b.ButtonURL = strings.TrimSpace(b.ButtonURL)
	b.Image = strings.ToLower(strings.TrimSpace(b.Image))
	name := kindName[b.Kind]
	if name == "" {
		return invalid("Bilinmeyen blok türü: %q.", b.Kind)
	}
	if err := textLen(name+" başlığı", b.Title, maxTitle); err != nil {
		return err
	}
	// Fields a kind does not use must be empty: no hidden content.
	uses := func(field string) bool { return strings.Contains(kindFields[b.Kind], field) }
	for field, v := range map[string]bool{
		"subtitle": b.Subtitle != "", "text": b.Text != "", "button": b.ButtonLabel != "" || b.ButtonURL != "",
		"items": len(b.Items) > 0, "contact": b.Contact != nil, "image": b.Image != "",
	} {
		if v && !uses(field) {
			return invalid("%s bloğunda %s alanı kullanılmaz.", name, field)
		}
	}
	if err := textLen(name+" alt başlığı", b.Subtitle, maxSubtitle); err != nil {
		return err
	}
	if err := textLen(name+" metni", b.Text, maxText); err != nil {
		return err
	}
	if err := textLen("Düğme metni", b.ButtonLabel, maxLabel); err != nil {
		return err
	}
	if b.Image != "" && !imageID.MatchString(b.Image) {
		return invalid("Görsel kimliği geçersiz.")
	}
	if (b.ButtonLabel == "") != (b.ButtonURL == "") {
		return invalid("Düğmenin hem metni hem bağlantısı olmalı.")
	}
	if b.ButtonURL != "" {
		if err := checkLink(b.ButtonURL); err != nil {
			return err
		}
	}
	if len(b.Items) > MaxItems {
		return invalid("%s bloğunda en fazla %d öğe olabilir.", name, MaxItems)
	}
	for i := range b.Items {
		it := &b.Items[i]
		it.Title, it.Text, it.Date = strings.TrimSpace(it.Title), strings.TrimSpace(it.Text), strings.TrimSpace(it.Date)
		if it.Title == "" {
			return invalid("%s bloğunda başlığı boş öğe var.", name)
		}
		if err := textLen(name+" öğe başlığı", it.Title, maxTitle); err != nil {
			return err
		}
		if err := textLen(name+" öğe metni", it.Text, maxItemText); err != nil {
			return err
		}
		if it.Date != "" && ((b.Kind != KindAnnouncements && b.Kind != KindArticles) || !dateRe.MatchString(it.Date)) {
			return invalid("Tarih yalnız duyuru ve yazılarda, YYYY-AA-GG biçiminde olur.")
		}
	}
	if b.Contact != nil {
		return b.Contact.normalize()
	}
	return nil
}

var kindName = map[string]string{
	KindBanner: "Üst bant", KindAbout: "Hakkımızda", KindServices: "Hizmetler", KindTeam: "Ekip",
	KindAnnouncements: "Duyurular", KindContact: "İletişim", KindArticles: "Yazılar", KindLegislation: "Mevzuat",
	KindSignup: "Mükellefimiz olun",
}

var kindFields = map[string]string{
	KindBanner: "subtitle button image", KindAbout: "text image", KindServices: "items", KindTeam: "items",
	KindAnnouncements: "items", KindContact: "contact", KindArticles: "items", KindLegislation: "subtitle",
	KindSignup: "subtitle text",
}

// DefaultConsent is the signup form's short consent notice; the office
// edits it (its own KVKK text).
const DefaultConsent = "Bilgileriniz yalnız sizinle iletişime geçmek için kullanılır ve üçüncü kişilerle paylaşılmaz. " +
	"Ayrıntılı bilgi için bize ulaşabilirsiniz."

func (c *Contact) normalize() error {
	c.Address, c.Phone, c.Email = strings.TrimSpace(c.Address), strings.TrimSpace(c.Phone), strings.TrimSpace(c.Email)
	c.MapURL, c.WhatsApp = strings.TrimSpace(c.MapURL), strings.ReplaceAll(strings.TrimSpace(c.WhatsApp), " ", "")
	if err := textLen("Adres", c.Address, maxAddress); err != nil {
		return err
	}
	if c.Phone != "" && !phoneRe.MatchString(c.Phone) {
		return invalid("Telefon numarası geçersiz.")
	}
	if c.Email != "" {
		a, err := mail.ParseAddress(c.Email)
		if err != nil || a.Address != c.Email || len(c.Email) > 254 {
			return invalid("E-posta adresi geçersiz.")
		}
	}
	if c.MapURL != "" {
		if u, err := url.Parse(c.MapURL); err != nil || u.Scheme != "https" || u.Host == "" || len(c.MapURL) > maxURL {
			return invalid("Harita bağlantısı https:// ile başlamalı.")
		}
	}
	if c.WhatsApp != "" && !waRe.MatchString(c.WhatsApp) {
		return invalid("WhatsApp numarası ülke koduyla, yalnız rakam olmalı (ör. 905321234567).")
	}
	return nil
}

// checkLink: https, tel:, mailto:, wa.me or an anchor on the page.
func checkLink(s string) error {
	if len(s) > maxURL {
		return invalid("Bağlantı çok uzun.")
	}
	if anchorRe.MatchString(s) {
		return nil
	}
	u, err := url.Parse(s)
	if err == nil {
		switch u.Scheme {
		case "https":
			if u.Host != "" && u.User == nil {
				return nil
			}
		case "tel":
			if phoneRe.MatchString(u.Opaque) {
				return nil
			}
		case "mailto":
			if _, err := mail.ParseAddress(u.Opaque); err == nil {
				return nil
			}
		}
	}
	return invalid("Bağlantı https://, tel:, mailto: ya da sayfa içi (#iletisim) olmalı.")
}

func textLen(name, v string, max int) error {
	if utf8.RuneCountInString(v) > max {
		return invalid("%s en fazla %d karakter olabilir.", name, max)
	}
	return nil
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
