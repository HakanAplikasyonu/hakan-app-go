package agenttasks

// Selector suggestions from a "Luca ekranlarını tanıt" report (format
// hakan.luca-screens/1). When the office records its Luca screens the
// developer fills helpermaps/luca.json by hand; SuggestLucaSelectors reads
// the (cleaned) report and proposes, for every discovery step, the map
// fields it can fill and candidate selectors with a confidence.
//
// Rules: a field name (name="…") or the visible text of a button comes
// first, then a stable id; generated ids (jqxWidget…, long digit runs) are
// never used. An element inside a frame gets the frame prefix of the map's
// selector language ("#frm3 >> …", nested frames chained). Text selectors
// are made only for buttons and for elements whose text matches a known
// field, so a company or person name in a link never becomes a selector.
// The report is cleaned (CleanScreenReport) before reading, so masked
// values (<vkn>, #) never reach a suggestion.

import (
	"regexp"
	"slices"
	"sort"
	"strings"
)

// LucaDiscoveryStepKeys is the discovery checklist (helpermaps/luca.json
// discovery_steps, desktop discover.go) in order.
var LucaDiscoveryStepKeys = []string{
	"home", "company", "accounts", "import", "plan_import", "fatura_aktarim",
	"edefter_uyumsuz", "edefter_toplu", "fis_export", "fis_export_dialog",
	"mizan", "bordro", "logout",
}

// Suggestion confidence levels.
const (
	ConfidenceHigh   = "yuksek"
	ConfidenceMedium = "orta"
	ConfidenceLow    = "dusuk"
)

// SelectorCandidate is one proposed selector for a map field.
type SelectorCandidate struct {
	// Field is the luca.json field it may fill ("import.file_input"); empty
	// for other stable elements of the screen.
	Field      string `json:"field,omitempty"`
	Selector   string `json:"selector"`
	Score      int    `json:"score"`
	Confidence string `json:"confidence"`
	Reason     string `json:"reason"`
}

// StepSuggestion is the proposal for one discovery step.
type StepSuggestion struct {
	Step string `json:"step"`
	// Captured: the report has a screen for this step.
	Captured   bool                `json:"captured"`
	Candidates []SelectorCandidate `json:"candidates,omitempty"`
	// Missing are the step's fields without any candidate.
	Missing []string `json:"missing,omitempty"`
}

// fieldRule recognises the element (or label) behind a map field.
type fieldRule struct {
	Field string
	Tags  []string       // allowed tags (empty = any)
	Type  string         // input type ("file"); empty = any
	Attr  *regexp.Regexp // matched against id and name
	Text  *regexp.Regexp // matched against visible text / label / title
	// Header: the field is found by a label text (page header), not an
	// interactive element; the candidate is the label's frame body.
	Header bool
}

var buttonTags = []string{"button", "input", "a", "span", "div", "td"}

func rx(s string) *regexp.Regexp { return regexp.MustCompile(s) }

// lucaFieldRules are the fields each discovery step should yield.
var lucaFieldRules = map[string][]fieldRule{
	"home": {
		{Field: "company.header", Header: true, Text: rx(`(?i)döneminde\s+çalışıyorsunuz|vergi\s*no`)},
	},
	"company": {
		{Field: "company.select", Tags: []string{"select"}, Attr: rx(`(?i)sirket|şirket|firma|company`)},
		{Field: "company.period_select", Tags: []string{"select"}, Attr: rx(`(?i)donem|dönem|period`)},
		{Field: "company.header", Header: true, Text: rx(`(?i)döneminde\s+çalışıyorsunuz|vergi\s*no`)},
	},
	"accounts": {
		{Field: "accounts.ready", Tags: []string{"input"}, Attr: rx(`(?i)^hesap_?kodu$`)},
	},
	"import": {
		{Field: "import.open_button", Tags: buttonTags, Text: rx(`(?i)^fiş aktarım$`)},
		{Field: "import.file_input", Tags: []string{"input"}, Type: "file"},
		{Field: "import.upload_button", Tags: buttonTags, Text: rx(`(?i)^yükle$`)},
		{Field: "import.after_upload.open_button", Tags: buttonTags, Attr: rx(`(?i)fis-?kes`), Text: rx(`(?i)^fiş kes$`)},
		{Field: "import.result", Header: true, Text: rx(`(?i)sonu[cç]|başarı|aktarıldı|hata`)},
	},
	"plan_import": {
		{Field: "plan_import.file_input", Tags: []string{"input"}, Type: "file"},
		{Field: "plan_import.upload_button", Tags: buttonTags, Attr: rx(`(?i)kaydet`), Text: rx(`(?i)^yükle$`)},
		{Field: "plan_import.separator", Tags: []string{"select"}, Attr: rx(`(?i)ayrac|ayraç`)},
	},
	"fatura_aktarim": {
		{Field: "fatura_aktarim.file_input", Tags: []string{"input"}, Type: "file"},
		{Field: "fatura_aktarim.upload_button", Tags: buttonTags, Text: rx(`(?i)^(yükle|aktar)$`)},
	},
	"edefter_uyumsuz": {
		{Field: "edefter_check.uncompliant.list_button", Tags: buttonTags, Text: rx(`(?i)^listele$`)},
		{Field: "edefter_check.uncompliant.filter", Tags: []string{"select", "input"}, Attr: rx(`(?i)edefter|uyum`)},
	},
	"edefter_toplu": {
		{Field: "edefter_check.duplicate.list_button", Tags: buttonTags, Text: rx(`(?i)^listele$`)},
	},
	"fis_export": {
		{Field: "fis_export.backup_button", Tags: buttonTags, Text: rx(`(?i)^fiş yedekle-?\s*excel$`)},
		{Field: "fis_export.print_button", Tags: buttonTags, Text: rx(`(?i)^fiş dökümü$`)},
	},
	"fis_export_dialog": {
		{Field: "fis_export.dialog.report_type", Tags: []string{"select"}, Attr: rx(`(?i)report_?type|rapor_?tur`)},
		{Field: "fis_export.dialog.confirm_button", Tags: buttonTags, Text: rx(`(?i)^(tamam|indir|excel|rapor)$`)},
	},
	"mizan": {
		{Field: "exports.trial_balance.fields.start", Tags: []string{"input"}, Attr: rx(`(?i)^tarih_ilk$`)},
		{Field: "exports.trial_balance.fields.end", Tags: []string{"input"}, Attr: rx(`(?i)^tarih_son$`)},
		{Field: "exports.trial_balance.report_type", Tags: []string{"select"}, Attr: rx(`^REPORT_TYPE$`)},
		{Field: "exports.trial_balance.excel_button", Tags: buttonTags, Text: rx(`(?i)^rapor$`)},
	},
	"bordro": {
		{Field: "exports.payroll.fields.month", Tags: []string{"select"}, Attr: rx(`(?i)^p_ay$`)},
		{Field: "exports.payroll.fields.year", Tags: []string{"input"}, Attr: rx(`(?i)^p_yil$`)},
		{Field: "exports.payroll.report_type", Tags: []string{"select"}, Attr: rx(`^REPORT_TYPE$`)},
		{Field: "exports.payroll.excel_button", Tags: buttonTags, Text: rx(`(?i)^rapor$`)},
	},
	"logout": {
		{Field: "logout.button", Attr: rx(`(?i)cikis|çıkış|logout`), Text: rx(`(?i)^(güvenli )?çıkış$`)},
	},
}

var (
	// unstableToken: generated ids, masked values, long digit runs.
	unstableToken = rx(`(?i)jqx|\d{3,}|[<>#]|^[0-9a-f-]{16,}$`)
	cssIdent      = rx(`^[A-Za-z_][A-Za-z0-9_-]*$`)
	maskedText    = rx(`<[a-zç-]+>|#|\d`)
)

func stableToken(s string) bool {
	return s != "" && cssIdent.MatchString(s) && !unstableToken.MatchString(s)
}

// frameChain is the selector prefix that reaches the frame path ("0.2" →
// "#frm3 >> "); ok is false when a frame on the way has no stable name/id.
func frameChain(sc Screen, path string) (string, bool) {
	if path == "" || path == "0" {
		return "", true
	}
	byPath := make(map[string]ScreenFrame, len(sc.Frames))
	for _, f := range sc.Frames {
		byPath[f.Path] = f
	}
	parts := strings.Split(path, ".")
	var chain []string
	for i := 2; i <= len(parts); i++ {
		f, ok := byPath[strings.Join(parts[:i], ".")]
		switch {
		case !ok:
			return "", false
		case stableToken(f.ID):
			chain = append(chain, "#"+f.ID)
		case stableToken(f.Name):
			chain = append(chain, "[name='"+f.Name+"']")
		default:
			return "", false
		}
	}
	return strings.Join(chain, " >> ") + " >> ", true
}

func (r fieldRule) matches(e ScreenElement) bool {
	if r.Header {
		return false
	}
	if len(r.Tags) > 0 && !slices.Contains(r.Tags, e.Tag) {
		return false
	}
	if r.Type != "" && !strings.EqualFold(e.Type, r.Type) {
		return false
	}
	if r.Attr == nil && r.Text == nil {
		return true
	}
	if r.Attr != nil && (r.Attr.MatchString(e.ID) || r.Attr.MatchString(e.Name)) {
		return true
	}
	return r.Text != nil && (r.Text.MatchString(visibleText(e)) || r.Text.MatchString(e.Title))
}

func visibleText(e ScreenElement) string {
	t := strings.TrimSpace(e.Text)
	if t == "" {
		t = strings.TrimSpace(e.Label)
	}
	return strings.Join(strings.Fields(t), " ")
}

func isButtonLike(e ScreenElement) bool {
	switch e.Tag {
	case "button":
		return true
	case "input":
		t := strings.ToLower(e.Type)
		return t == "button" || t == "submit"
	}
	return e.Role == "button"
}

func confidence(score int) string {
	switch {
	case score >= 80:
		return ConfidenceHigh
	case score >= 60:
		return ConfidenceMedium
	}
	return ConfidenceLow
}

// elementCandidates are the selectors for one element, best first. field
// is set when a rule matched (text selectors only then or for buttons).
func elementCandidates(sc Screen, e ScreenElement, field string, counts map[string]int) []SelectorCandidate {
	prefix, ok := frameChain(sc, e.Frame)
	if !ok {
		return nil
	}
	var out []SelectorCandidate
	add := func(sel string, score int, key, reason string) {
		if counts[e.Frame+"|"+key] > 1 {
			score -= 25
			reason += "; çerçevede tek değil"
		}
		if field == "" {
			score -= 10
		}
		out = append(out, SelectorCandidate{Field: field, Selector: prefix + sel, Score: score, Reason: reason})
	}
	if stableToken(e.Name) {
		add(e.Tag+"[name='"+e.Name+"']", 92, "name:"+e.Name, "alan adı (name)")
	}
	text := visibleText(e)
	if text != "" && (field != "" || isButtonLike(e)) && !maskedText.MatchString(text) && !strings.ContainsAny(text, "'\"") {
		add(e.Tag+":text('"+text+"')", 84, "text:"+e.Tag+":"+text, "görünen yazı")
	}
	if e.StableID && stableToken(e.ID) {
		add("#"+e.ID, 80, "id:"+e.ID, "kararlı id")
	}
	if t := strings.TrimSpace(e.Title); t != "" && !maskedText.MatchString(t) && !strings.ContainsAny(t, "'\"") {
		add(e.Tag+"[title='"+t+"']", 65, "title:"+t, "title özniteliği")
	}
	if len(out) == 0 && e.Selector != "" && !strings.HasPrefix(e.Selector, "/") && !strings.HasPrefix(e.Selector, "(") &&
		!strings.Contains(e.Selector, "nth-") && !unstableToken.MatchString(e.Selector) {
		add(e.Selector, 50, "sel:"+e.Selector, "masaüstünün önerisi")
	}
	return out
}

// SuggestLucaSelectors proposes selectors for every discovery step from a
// raw report (the desktop's JSON or the server's stored report).
func SuggestLucaSelectors(raw []byte) ([]StepSuggestion, error) {
	rep, err := CleanScreenReport(raw)
	if err != nil {
		return nil, err
	}
	screens := map[string]Screen{}
	for _, sc := range rep.Screens {
		screens[sc.Step] = sc
	}
	out := make([]StepSuggestion, 0, len(LucaDiscoveryStepKeys))
	for _, step := range LucaDiscoveryStepKeys {
		sc, ok := screens[step]
		s := StepSuggestion{Step: step, Captured: ok}
		if ok {
			s.Candidates = suggestScreen(sc, lucaFieldRules[step])
		}
		have := map[string]bool{}
		for _, c := range s.Candidates {
			have[c.Field] = true
		}
		for _, r := range lucaFieldRules[step] {
			if !have[r.Field] && !slices.Contains(s.Missing, r.Field) {
				s.Missing = append(s.Missing, r.Field)
			}
		}
		out = append(out, s)
	}
	return out, nil
}

// maxOtherCandidates caps the unmatched stable elements per step.
const maxOtherCandidates = 15

func suggestScreen(sc Screen, rules []fieldRule) []SelectorCandidate {
	counts := map[string]int{}
	for _, e := range sc.Elements {
		if e.Name != "" {
			counts[e.Frame+"|name:"+e.Name]++
		}
		if e.ID != "" {
			counts[e.Frame+"|id:"+e.ID]++
		}
		if t := visibleText(e); t != "" {
			counts[e.Frame+"|text:"+e.Tag+":"+t]++
		}
		if t := strings.TrimSpace(e.Title); t != "" {
			counts[e.Frame+"|title:"+t]++
		}
	}
	var matched, other []SelectorCandidate
	seen := map[string]bool{}
	push := func(list *[]SelectorCandidate, cs []SelectorCandidate) {
		for _, c := range cs {
			if seen[c.Field+"|"+c.Selector] {
				continue
			}
			seen[c.Field+"|"+c.Selector] = true
			c.Confidence = confidence(c.Score)
			*list = append(*list, c)
		}
	}
	for _, r := range rules {
		if !r.Header {
			continue
		}
		for _, l := range sc.Labels {
			if !r.Text.MatchString(l.Text) {
				continue
			}
			prefix, ok := frameChain(sc, l.Frame)
			if !ok {
				continue
			}
			push(&matched, []SelectorCandidate{{Field: r.Field, Selector: prefix + "body", Score: 60,
				Reason: "başlık yazısı bu çerçevede (" + l.Tag + "); kesin öğe kayıtta yok"}})
			break
		}
	}
	for _, e := range sc.Elements {
		field := ""
		for _, r := range rules {
			if r.matches(e) {
				field = r.Field
				break
			}
		}
		cs := elementCandidates(sc, e, field, counts)
		if field != "" {
			push(&matched, cs)
		} else if len(cs) > 0 {
			push(&other, cs[:1])
		}
	}
	sortCandidates(matched)
	sortCandidates(other)
	if len(other) > maxOtherCandidates {
		other = other[:maxOtherCandidates]
	}
	return append(matched, other...)
}

func sortCandidates(cs []SelectorCandidate) {
	sort.SliceStable(cs, func(i, j int) bool {
		if cs[i].Field != cs[j].Field {
			return cs[i].Field < cs[j].Field
		}
		return cs[i].Score > cs[j].Score
	})
}
