// Package legislation is the legislation feed (Mevzuat akışı, #1167): the
// worker reads the daily index of the Resmî Gazete, stores every item once
// (platform-wide, no office), tags the ones that concern an accounting
// office (tax, social security, e-invoice…) and, with AI on, writes a short
// plain-Turkish note for them. An office sees the feed on its "Mevzuat"
// page and approves an item to share it with its clients under its own
// title and note.
package legislation

import (
	"html"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// Item is one entry of a day's index.
type Item struct {
	Date time.Time
	// Repeated: published in a mükerrer (extra) issue.
	Repeated bool
	Position int
	// Section: YÜRÜTME VE İDARE BÖLÜMÜ, YARGI BÖLÜMÜ…
	Section string
	// Kind: YÖNETMELİKLER, TEBLİĞLER, CUMHURBAŞKANI KARARLARI…
	Kind  string
	Title string
	URL   string
	Tags  []string
}

// Relevant: at least one tag.
func (i Item) Relevant() bool { return len(i.Tags) > 0 }

var (
	// The index is a flat sequence of section titles, kind subtitles and
	// items inside <div id="html-content">.
	blockRe = regexp.MustCompile(`(?s)<div class="((?:card-title html-title|html-subtitle|fihrist-item)[^"]*)"[^>]*>(.*?)</div>`)
	hrefRe  = regexp.MustCompile(`href="([^"]+)"`)
	tagRe   = regexp.MustCompile(`<[^>]+>`)
	spaceRe = regexp.MustCompile(`\s+`)
)

// DefaultBaseURL is the Resmî Gazete site.
const DefaultBaseURL = "https://www.resmigazete.gov.tr"

// Parse reads a day's index page. Notices (İLÂN BÖLÜMÜ: court and tender
// notices, the exchange rate table) are left out; items without a link or
// with a link that is not https on the Resmî Gazete host are skipped.
func Parse(page []byte, day time.Time, repeated bool, base string) []Item {
	s := string(page)
	if i := strings.Index(s, `id="html-content"`); i >= 0 {
		s = s[i:]
	}
	baseURL, _ := url.Parse(base)
	var out []Item
	var section, kind string
	seen := map[string]bool{}
	for _, m := range blockRe.FindAllStringSubmatch(s, -1) {
		cls, inner := m[1], m[2]
		txt := clean(inner)
		if txt == "" {
			continue
		}
		switch {
		case strings.Contains(cls, "html-title"):
			section, kind = txt, ""
		case strings.Contains(cls, "html-subtitle"):
			kind = txt
		case strings.Contains(cls, "fihrist-item"):
			if isNotices(section) || !strings.HasPrefix(txt, "–") && !strings.HasPrefix(txt, "—") {
				continue
			}
			title := strings.TrimSpace(strings.TrimLeft(txt, "–—- "))
			link := hrefRe.FindStringSubmatch(inner)
			if title == "" || link == nil {
				continue
			}
			u := resolve(baseURL, html.UnescapeString(link[1]))
			if u == "" || seen[u] {
				continue
			}
			seen[u] = true
			out = append(out, Item{Date: day, Repeated: repeated, Position: len(out) + 1, Section: section,
				Kind: kind, Title: clip(title, 2000), URL: u, Tags: Tags(title + " " + kind)})
		}
	}
	return out
}

// ForDay reports whether the page is the issue of day: its links carry
// the day as YYYYMMDD (eskiler/2026/12/20261211-1.pdf). The home page
// shortly after midnight may still be the previous issue.
func ForDay(page []byte, day time.Time) bool {
	return strings.Contains(string(page), day.Format("20060102"))
}

func isNotices(section string) bool {
	up := strings.ToUpper(section)
	return strings.Contains(up, "İLÂN") || strings.Contains(up, "İLAN")
}

func clean(inner string) string {
	t := html.UnescapeString(tagRe.ReplaceAllString(inner, " "))
	return strings.TrimSpace(spaceRe.ReplaceAllString(t, " "))
}

// resolve makes the link absolute on the base host and keeps it only when
// it is https on that host (http is upgraded).
func resolve(base *url.URL, href string) string {
	u, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return ""
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	if u.Scheme == "http" {
		u.Scheme = "https"
	}
	if u.Scheme != "https" || u.Host == "" || u.User != nil || (base != nil && !strings.EqualFold(u.Host, base.Host)) {
		return ""
	}
	return u.String()
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// tagRules: a tag and the lower-case (Turkish) words that give it. A
// title matches a word anywhere (so "vergi" also catches "vergisi").
var tagRules = []struct {
	tag   string
	words []string
}{
	{"KDV", []string{"katma değer vergisi", "kdv"}},
	{"Gelir vergisi", []string{"gelir vergisi"}},
	{"Kurumlar vergisi", []string{"kurumlar vergisi"}},
	{"Damga vergisi", []string{"damga vergisi"}},
	{"ÖTV", []string{"özel tüketim vergisi", "ötv"}},
	{"Stopaj", []string{"stopaj", "tevkifat"}},
	{"Harçlar", []string{"harç"}},
	{"Vergi", []string{"vergi", "vergilendirme", "vergi usul"}},
	{"Gelir", []string{"gelir"}},
	{"SGK", []string{"sosyal güvenlik", "sosyal sigorta", "sgk", "prim"}},
	{"Asgari ücret", []string{"asgari ücret"}},
	{"Muhasebe", []string{"muhasebe", "mali müşavir", "denetim standard"}},
	{"e-Fatura", []string{"e-fatura", "elektronik fatura", "e-arşiv"}},
	{"e-Defter", []string{"e-defter", "elektronik defter"}},
	{"Hazine ve Maliye", []string{"hazine", "maliye bakan", "gelir idaresi"}},
	{"Gümrük", []string{"gümrük", "ithalat"}},
	{"Yeniden değerleme", []string{"yeniden değerleme"}},
	{"Teşvik", []string{"teşvik", "yatırım indirim", "destek programı"}},
	{"İhracat", []string{"ihracat", "ihracatçı"}},
	{"Ticaret", []string{"ticaret sicil", "ticaret kanun", "şirket", "kooperatif"}},
}

// Categories group the tags into the feed's filter chips (GET
// /v1/tenant/legislation?category=…). An item is in a category when it
// has any of its tags.
var Categories = map[string][]string{
	"vergi": {"Vergi", "Gelir", "KDV", "Gelir vergisi", "Kurumlar vergisi", "Damga vergisi", "ÖTV", "Stopaj",
		"Harçlar", "Hazine ve Maliye", "Yeniden değerleme"},
	"kdv":      {"KDV"},
	"sgk":      {"SGK", "Asgari ücret"},
	"ebelge":   {"e-Fatura", "e-Defter"},
	"ticaret":  {"Ticaret", "Gümrük", "İhracat", "Teşvik"},
	"muhasebe": {"Muhasebe"},
}

// specific tags make the generic "Vergi" and "Gelir" redundant.
var specific = map[string]bool{
	"KDV": true, "Gelir vergisi": true, "Kurumlar vergisi": true, "Damga vergisi": true, "ÖTV": true,
	"Stopaj": true,
}

// Tags returns the relevance tags of a title (nil: not relevant).
func Tags(title string) []string {
	low := lower(title)
	var tags []string
	hasSpecific := false
	for _, r := range tagRules {
		for _, w := range r.words {
			if containsWord(low, w) {
				tags = append(tags, r.tag)
				hasSpecific = hasSpecific || specific[r.tag]
				break
			}
		}
	}
	if hasSpecific {
		out := tags[:0]
		for _, t := range tags {
			if t != "Vergi" && t != "Gelir" {
				out = append(out, t)
			}
		}
		tags = out
	}
	return tags
}

// lower is the Turkish lower case (İ → i, I → ı).
func lower(s string) string {
	return strings.ToLowerSpecial(unicode.TurkishCase, s)
}

// containsWord: w appears at the start of a word in s (prefix match, so
// "vergi" catches "vergisi" but "prim" does not catch "eprim").
func containsWord(s, w string) bool {
	for i := 0; ; {
		j := strings.Index(s[i:], w)
		if j < 0 {
			return false
		}
		at := i + j
		if at == 0 {
			return true
		}
		prev := []rune(s[:at])
		if p := prev[len(prev)-1]; !unicode.IsLetter(p) && !unicode.IsDigit(p) {
			return true
		}
		i = at + len(w)
	}
}
