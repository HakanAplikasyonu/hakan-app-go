// Package engine is the account code rule engine (issue #25, docs/00 K6 T1):
// it picks the account code of an invoice line, its VAT or its counterparty
// from the engagement's versioned rules, then from the counterparty's
// history (kural hafızası), then from platform defaults. Every answer
// carries a confidence, a rationale and the rule version that produced it.
// The engine has no SQL; the usecase loads rules and history.
package engine

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ErrInvalid is returned for a malformed rule.
var ErrInvalid = errors.New("accountrules: invalid rule")

// Role is what a rule assigns.
type Role string

const (
	RoleLine         Role = "line"         // satırın gider / gelir / stok hesabı
	RoleVAT          Role = "vat"          // KDV hesabı (191 / 391)
	RoleCounterparty Role = "counterparty" // cari hesap (120 / 320 altı)
)

// Valid reports whether r is known.
func (r Role) Valid() bool { return r == RoleLine || r == RoleVAT || r == RoleCounterparty }

// Origins.
const (
	OriginManual    = "manual"
	OriginCandidate = "candidate"
	OriginTemplate  = "template"
)

// Conditions are ANDed; an empty field matches anything.
type Conditions struct {
	Direction         string `json:"direction,omitempty"` // incoming / outgoing
	InvoiceType       string `json:"invoice_type,omitempty"`
	CounterpartyTaxID string `json:"counterparty_tax_id,omitempty"`
	// CounterpartyTaxIDs: any of these VKN / TCKN (office preset rules,
	// #1167: one expense account for a list of utility or cargo companies).
	CounterpartyTaxIDs       []string `json:"counterparty_tax_ids,omitempty"`
	CounterpartyNameContains string   `json:"counterparty_name_contains,omitempty"`
	ItemNameContains         []string `json:"item_name_contains,omitempty"` // any of
	// KeywordField is where ItemNameContains is searched (#1167): the line
	// item name (empty, the default), the line description, the invoice
	// note(s) or the counterparty name.
	KeywordField string `json:"keyword_field,omitempty"`
	LineType     string `json:"line_type,omitempty"`
	TaxRate      string `json:"tax_rate,omitempty"`
}

var (
	codeRe  = regexp.MustCompile(`^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$`)
	taxIDRe = regexp.MustCompile(`^[0-9]{10,11}$`)
)

// Keyword fields (Conditions.KeywordField).
const (
	KeywordItemName     = "item_name"
	KeywordDescription  = "description"
	KeywordNote         = "note"
	KeywordCounterparty = "counterparty_name"
)

// MaxTaxIDs bounds the VKN / TCKN list of one rule.
const MaxTaxIDs = 500

// ValidCode reports whether code is a dotted account code.
func ValidCode(code string) bool { return len(code) <= 64 && codeRe.MatchString(code) }

// Validate checks c.
func (c *Conditions) Validate() error {
	bad := func(m string) error { return fmt.Errorf("%w: %s", ErrInvalid, m) }
	c.CounterpartyNameContains = strings.TrimSpace(c.CounterpartyNameContains)
	switch c.Direction {
	case "", "incoming", "outgoing":
	default:
		return bad("direction must be incoming or outgoing")
	}
	switch c.KeywordField {
	case "", KeywordItemName:
		c.KeywordField = "" // the default; stored rules keep matching item names
	case KeywordDescription, KeywordNote, KeywordCounterparty:
	default:
		return bad("keyword_field must be item_name, description, note or counterparty_name")
	}
	if c.CounterpartyTaxID != "" && !taxIDRe.MatchString(c.CounterpartyTaxID) {
		return bad("counterparty_tax_id must be a VKN or TCKN")
	}
	if c.TaxRate != "" {
		if _, err := decimal.NewFromString(c.TaxRate); err != nil {
			return bad("tax_rate must be a number")
		}
	}
	if len(c.CounterpartyTaxIDs) > 0 {
		seen := map[string]bool{}
		ids := make([]string, 0, len(c.CounterpartyTaxIDs))
		for _, id := range c.CounterpartyTaxIDs {
			id = strings.TrimSpace(id)
			if id == "" || seen[id] {
				continue
			}
			if !taxIDRe.MatchString(id) {
				return bad("counterparty_tax_ids must be VKN or TCKN numbers")
			}
			seen[id] = true
			ids = append(ids, id)
		}
		if len(ids) > MaxTaxIDs {
			return bad(fmt.Sprintf("at most %d VKN / TCKN in one rule", MaxTaxIDs))
		}
		c.CounterpartyTaxIDs = ids
	}
	kw := c.ItemNameContains[:0]
	for _, k := range c.ItemNameContains {
		if k = strings.TrimSpace(k); k != "" {
			kw = append(kw, k)
		}
	}
	c.ItemNameContains = kw
	if len(c.ItemNameContains) > 20 {
		return bad("at most 20 keywords")
	}
	return nil
}

// Count is the number of set conditions (specificity).
func (c Conditions) Count() int {
	n := 0
	for _, s := range []string{c.Direction, c.InvoiceType, c.CounterpartyTaxID, c.CounterpartyNameContains, c.LineType, c.TaxRate} {
		if s != "" {
			n++
		}
	}
	if len(c.ItemNameContains) > 0 {
		n++
	}
	if len(c.CounterpartyTaxIDs) > 0 {
		n++
	}
	return n
}

// Context is what a rule is matched against: one invoice line.
type Context struct {
	Direction         string
	InvoiceType       string
	CounterpartyTaxID string
	CounterpartyName  string
	ItemName          string
	// LineDescription: the line's free-text description (UBL Item
	// Description); InvoiceNote: the invoice note(s), joined.
	LineDescription string
	InvoiceNote     string
	LineType        string
	TaxRate         decimal.Decimal
}

// keywordText is the text the rule's keywords are searched in and the
// reason key reported when one matches.
func (c Conditions) keywordText(x Context) (text, reason string) {
	switch c.KeywordField {
	case KeywordDescription:
		return x.LineDescription, "description"
	case KeywordNote:
		return x.InvoiceNote, "note"
	case KeywordCounterparty:
		return x.CounterpartyName, "counterparty_name"
	default:
		return x.ItemName, "item_name"
	}
}

// Match reports whether c holds for x and which conditions matched.
func (c Conditions) Match(x Context) (bool, []string) {
	var why []string
	if c.Direction != "" {
		if c.Direction != x.Direction {
			return false, nil
		}
		why = append(why, "direction="+c.Direction)
	}
	if c.InvoiceType != "" {
		if !strings.EqualFold(c.InvoiceType, x.InvoiceType) {
			return false, nil
		}
		why = append(why, "invoice_type="+c.InvoiceType)
	}
	if c.CounterpartyTaxID != "" {
		if c.CounterpartyTaxID != x.CounterpartyTaxID {
			return false, nil
		}
		why = append(why, "counterparty_tax_id="+c.CounterpartyTaxID)
	}
	if len(c.CounterpartyTaxIDs) > 0 {
		hit := false
		for _, id := range c.CounterpartyTaxIDs {
			if id == x.CounterpartyTaxID && id != "" {
				hit = true
				break
			}
		}
		if !hit {
			return false, nil
		}
		why = append(why, "counterparty_tax_ids="+x.CounterpartyTaxID)
	}
	if c.CounterpartyNameContains != "" {
		if !strings.Contains(Fold(x.CounterpartyName), Fold(c.CounterpartyNameContains)) {
			return false, nil
		}
		why = append(why, "counterparty_name~"+c.CounterpartyNameContains)
	}
	if len(c.ItemNameContains) > 0 {
		text, reason := c.keywordText(x)
		name, hit := Fold(text), ""
		for _, k := range c.ItemNameContains {
			if strings.Contains(name, Fold(k)) {
				hit = k
				break
			}
		}
		if hit == "" {
			return false, nil
		}
		why = append(why, reason+"~"+hit)
	}
	if c.LineType != "" {
		if c.LineType != x.LineType {
			return false, nil
		}
		why = append(why, "line_type="+c.LineType)
	}
	if c.TaxRate != "" {
		r, _ := decimal.NewFromString(c.TaxRate)
		if !r.Equal(x.TaxRate) {
			return false, nil
		}
		why = append(why, "tax_rate="+c.TaxRate)
	}
	return true, why
}

var fold = strings.NewReplacer("İ", "i", "I", "ı", "Ş", "ş", "Ğ", "ğ", "Ü", "ü", "Ö", "ö", "Ç", "ç")

// Fold lower-cases with Turkish dotted / dotless i.
func Fold(s string) string { return strings.ToLower(fold.Replace(strings.TrimSpace(s))) }

// Rule is one active rule version.
type Rule struct {
	ID          int64 // 0 for platform defaults
	Key         uuid.UUID
	Version     int
	Role        Role
	Priority    int
	Name        string
	Conditions  Conditions
	AccountCode string
	Confidence  decimal.Decimal
	Origin      string
	// Office: an office-wide rule (engagement_id NULL) applied live to
	// every taxpayer (#1167); it ranks with the template copies.
	Office bool
	// Ref names the rule version in provenance ("account_rule:42@v3",
	// "global:line_sales").
	Ref string
}

// Assignment is the engine's answer.
type Assignment struct {
	Role        Role
	AccountCode string
	Confidence  decimal.Decimal
	Rationale   string
	RuleID      int64
	RuleRef     string
	Matched     []string
	// Tier of the rule that answered (Rule.Tier).
	Tier int
	// RuleName: the answering rule's name (a hint for plan leaves).
	RuleName string
}

// Tier orders the rule levels (docs: "mükellef > şablon > varsayılan",
// #319): the engagement's own rules (written or promoted for this taxpayer)
// always win over the office template copied into the engagement, which
// wins over the platform defaults. Priority only orders rules of one tier.
func (r Rule) Tier() int {
	switch {
	case r.ID == 0:
		return 2
	case r.Origin == OriginTemplate || r.Office:
		return 1
	default:
		return 0
	}
}

// Pick returns the best matching rule of role: the engagement's own rules
// before the office template before platform defaults (Tier), then lowest
// priority, then the most specific.
func Pick(rules []Rule, role Role, x Context) (Assignment, bool) {
	type cand struct {
		r   Rule
		why []string
	}
	var cs []cand
	for _, r := range rules {
		if r.Role != role {
			continue
		}
		if ok, why := r.Conditions.Match(x); ok {
			cs = append(cs, cand{r, why})
		}
	}
	if len(cs) == 0 {
		return Assignment{}, false
	}
	sort.SliceStable(cs, func(i, j int) bool {
		a, b := cs[i].r, cs[j].r
		if at, bt := a.Tier(), b.Tier(); at != bt {
			return at < bt
		}
		if a.Priority != b.Priority {
			return a.Priority < b.Priority
		}
		if ac, bc := a.Conditions.Count(), b.Conditions.Count(); ac != bc {
			return ac > bc
		}
		return false
	})
	best := cs[0]
	return Assignment{
		Role: role, AccountCode: best.r.AccountCode, Confidence: best.r.Confidence,
		RuleID: best.r.ID, RuleRef: best.r.Ref, Matched: best.why, Tier: best.r.Tier(), RuleName: best.r.Name,
		Rationale: Describe(best.r, best.why),
	}, true
}

// Describe is the rule's answer in the user's language (#378): scope, name,
// account code and the matched conditions, e.g. "Sistem kuralı: Ticari mal
// alımı → 153 · gelen faturalarda". Rule keys ("global:line_goods") and
// "key=value" pairs stay in provenance (RuleRef, Matched), not here.
func Describe(r Rule, matched []string) string {
	scope := [...]string{"Mükellef kuralı", "Ofis kuralı", "Sistem kuralı"}[r.Tier()]
	name := r.Name
	if name == "" {
		name = "Adsız kural"
	}
	out := fmt.Sprintf("%s: %s → %s", scope, name, r.AccountCode)
	var parts []string
	for _, m := range matched {
		if p := conditionText(m); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) > 0 {
		out += " · " + strings.Join(parts, ", ")
	}
	return out
}

var lineTypeText = map[string]string{
	"goods": "mal satırlarında", "service": "hizmet satırlarında",
	"fixed_asset_candidate": "demirbaş adayı satırlarda", "discount": "iskonto satırlarında",
	"expense": "gider satırlarında", "unknown": "türü belirsiz satırlarda",
}

// conditionText turns one Match reason ("direction=incoming",
// "item_name~kumaş") into Turkish.
func conditionText(m string) string {
	key, val := m, ""
	if i := strings.IndexAny(m, "=~"); i > 0 {
		key, val = m[:i], m[i+1:]
	}
	switch key {
	case "direction":
		switch val {
		case "incoming":
			return "gelen faturalarda"
		case "outgoing":
			return "giden faturalarda"
		}
	case "invoice_type":
		return val + " tipindeki faturalarda"
	case "counterparty_tax_id":
		return "VKN/TCKN " + val
	case "counterparty_tax_ids":
		return "VKN/TCKN listesinde (" + val + ")"
	case "counterparty_name":
		return "karşı taraf adında “" + val + "” geçiyorsa"
	case "item_name":
		return "satırda “" + val + "” geçiyorsa"
	case "description":
		return "satır açıklamasında “" + val + "” geçiyorsa"
	case "note":
		return "fatura notunda “" + val + "” geçiyorsa"
	case "line_type":
		if t, ok := lineTypeText[val]; ok {
			return t
		}
	case "tax_rate":
		return "KDV %" + val
	}
	return ""
}

// legacyRationale is the pre-#378 rule text: `Kural "Ad" (global:line_goods)
// → 153; koşullar: direction=incoming` and an optional "; …" tail.
var legacyRationale = regexp.MustCompile(`^Kural "(.*?)" \(([^)]*)\) → (\S+); koşullar: ([^;]*)(.*)$`)

// HumanizeRationale rewrites a rule rationale stored before #378 into the
// user's language at read time; any other text is returned unchanged.
func HumanizeRationale(s string) string {
	m := legacyRationale.FindStringSubmatch(s)
	if m == nil {
		return s
	}
	label, ref, code, why, tail := m[1], m[2], m[3], strings.TrimSpace(m[4]), m[5]
	scope := "Kural"
	if strings.HasPrefix(ref, "global:") {
		scope = "Sistem kuralı"
	}
	if label == "" || label == ref {
		label = "Adsız kural"
	}
	out := fmt.Sprintf("%s: %s → %s", scope, label, code)
	var parts []string
	if why != "always" && why != "" {
		for _, w := range strings.Split(why, ", ") {
			if p := conditionText(w); p != "" {
				parts = append(parts, p)
			}
		}
	}
	if len(parts) > 0 {
		out += " · " + strings.Join(parts, ", ")
	}
	return out + tail
}
