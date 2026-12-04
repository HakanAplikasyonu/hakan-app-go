// Package gibqr reads the QR code GİB requires on the printed image of an
// e-Fatura / e-Arşiv fatura. The code carries the invoice's header as JSON:
//
//	{"vkntckn":"…","avkntckn":"…","senaryo":"EARSIVFATURA","tip":"SATIS",
//	 "tarih":"2026-11-05","no":"ABC2026000000001","ettn":"…",
//	 "parabirimi":"TRY","malhizmettoplam":"100.00","kdvmatrah(20)":"100.00",
//	 "hesaplanankdv(20)":"20.00","vergidahil":"120.00","odenecek":"120.00"}
//
// Integrators do not always write valid JSON (single or missing quotes, a
// trailing comma, no closing brace, "120,00" amounts, upper-case keys), so
// Parse reads the key/value pairs itself instead of using encoding/json. It
// reads only what is written and never computes a missing amount.
package gibqr

import (
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// maxContent bounds the text of one code (a QR holds under 3000 bytes).
const maxContent = 8 << 10

// Invoice is what the code says. Amounts are nil when the code has none.
type Invoice struct {
	SellerTaxID string // VKN or TCKN, digits only
	BuyerTaxID  string
	Scenario    string // TEMELFATURA, EARSIVFATURA …
	Type        string // SATIS, IADE, TEVKIFAT …
	Date        time.Time
	Number      string
	ETTN        string // lower-case canonical form, "" when not valid
	Currency    string // ISO code; TL is written as TRY; "" when absent
	LineTotal   *decimal.Decimal
	// TaxInclusive is "vergidahil", Payable "odenecek" (they differ on an
	// invoice with withholding).
	TaxInclusive *decimal.Decimal
	Payable      *decimal.Decimal
	// Rates are the VAT lines, by rate.
	Rates []Rate
}

// Rate is one VAT rate of the invoice.
type Rate struct {
	Rate decimal.Decimal
	Base *decimal.Decimal
	VAT  *decimal.Decimal
}

// VATTotal adds up the rates' VAT; ok is false when there is no rate or one
// of them has no VAT.
func (i Invoice) VATTotal() (decimal.Decimal, bool) {
	sum := decimal.Zero
	for _, r := range i.Rates {
		if r.VAT == nil {
			return decimal.Zero, false
		}
		sum = sum.Add(*r.VAT)
	}
	return sum, len(i.Rates) > 0
}

// Parse reads the text of a QR code. ok is false unless it is an invoice: a
// seller VKN/TCKN, a number, a date and a payable or tax-inclusive amount.
// Payment (TR Karekod), web address and ÖKC codes have none of these.
func Parse(text string) (Invoice, bool) {
	if len(text) > maxContent {
		return Invoice{}, false
	}
	var out Invoice
	rates := map[string]*Rate{}
	for _, p := range pairs(text) {
		name, arg, hasArg := strings.Cut(p.key, "(")
		if hasArg {
			addRate(rates, name, strings.TrimSuffix(arg, ")"), p.value)
			continue
		}
		switch name {
		case "vkntckn":
			setTaxID(&out.SellerTaxID, p.value)
		case "avkntckn":
			setTaxID(&out.BuyerTaxID, p.value)
		case "senaryo":
			setText(&out.Scenario, strings.ToUpper(p.value))
		case "tip":
			setText(&out.Type, strings.ToUpper(p.value))
		case "tarih":
			if d, ok := parseDate(p.value); ok && out.Date.IsZero() {
				out.Date = d
			}
		case "no", "faturano":
			setText(&out.Number, strings.ToUpper(strings.Join(strings.Fields(p.value), "")))
		case "ettn":
			if id, err := uuid.Parse(p.value); err == nil && out.ETTN == "" {
				out.ETTN = id.String()
			}
		case "parabirimi":
			c := strings.ToUpper(p.value)
			if c == "TL" || c == "TRL" || c == "YTL" {
				c = "TRY"
			}
			setText(&out.Currency, c)
		case "malhizmettoplam":
			setAmount(&out.LineTotal, p.value)
		case "vergidahil", "vergidahiltoplam":
			setAmount(&out.TaxInclusive, p.value)
		case "odenecek", "odenecektutar":
			setAmount(&out.Payable, p.value)
		}
	}
	for _, r := range rates {
		out.Rates = append(out.Rates, *r)
	}
	sort.Slice(out.Rates, func(a, b int) bool { return out.Rates[a].Rate.LessThan(out.Rates[b].Rate) })
	ok := out.SellerTaxID != "" && out.Number != "" && !out.Date.IsZero() && (out.Payable != nil || out.TaxInclusive != nil)
	if !ok {
		return Invoice{}, false
	}
	return out, true
}

// The first readable value of a field wins: a repeated key never replaces it.

func setText(dst *string, v string) {
	if *dst == "" {
		*dst = v
	}
}

func setTaxID(dst *string, v string) {
	if d := digits(v); *dst == "" && (len(d) == 10 || len(d) == 11) {
		*dst = d
	}
}

func setAmount(dst **decimal.Decimal, v string) {
	if *dst != nil {
		return
	}
	if d, ok := parseAmount(v); ok {
		*dst = &d
	}
}

func addRate(rates map[string]*Rate, name, arg, value string) {
	if name != "kdvmatrah" && name != "hesaplanankdv" {
		return
	}
	pct, ok := parseAmount(strings.Trim(arg, "% "))
	if !ok || pct.IsNegative() || pct.GreaterThan(decimal.NewFromInt(100)) {
		return
	}
	key := pct.String()
	if rates[key] == nil {
		rates[key] = &Rate{Rate: pct}
	}
	if name == "kdvmatrah" {
		setAmount(&rates[key].Base, value)
	} else {
		setAmount(&rates[key].VAT, value)
	}
}

type pair struct{ key, value string }

// pairs splits the text into key/value pairs: `"key":"value"`, `'key':'v'`,
// `key:value`, with ',' or ';' between them, braces ignored.
func pairs(text string) []pair {
	r := []rune(strings.NewReplacer(string(rune(0xFEFF)), "", "“", `"`, "”", `"`, "‘", "'", "’", "'").Replace(text))
	var out []pair
	for i := 0; i < len(r); {
		if separator(r[i]) {
			i++
			continue
		}
		key, next := token(r, i, func(c rune) bool { return c == ':' || c == '=' })
		i = next
		for i < len(r) && unicode.IsSpace(r[i]) {
			i++
		}
		if i >= len(r) || (r[i] != ':' && r[i] != '=') {
			if i == next && next < len(r) && !separator(r[i]) {
				i++ // not a pair: never stay on the same rune
			}
			continue
		}
		i++
		for i < len(r) && (r[i] == ' ' || r[i] == '\t') {
			i++
		}
		value, next := token(r, i, func(c rune) bool { return c == ',' || c == ';' || c == '}' || c == '\n' || c == '\r' })
		// An unquoted "120,50": the comma is the decimal mark when one or
		// two digits and then a separator follow a number.
		if next < len(r) && r[next] == ',' && i < len(r) && !quote(r[i]) && decimalTail(value, r[next+1:]) {
			j := next + 1
			for j < len(r) && r[j] >= '0' && r[j] <= '9' {
				j++
			}
			value, next = value+string(r[next:j]), j
		}
		i = next
		if k := normKey(key); k != "" && value != "" {
			out = append(out, pair{k, value})
		}
	}
	return out
}

func separator(c rune) bool {
	return unicode.IsSpace(c) || c == ',' || c == ';' || c == '{' || c == '}' || c == '[' || c == ']'
}

func quote(c rune) bool { return c == '"' || c == '\'' }

// token reads a quoted or bare token from i; it returns the token and the
// index after it. A quoted token whose closing quote is missing ends like a
// bare one.
func token(r []rune, i int, end func(rune) bool) (string, int) {
	if i >= len(r) {
		return "", i
	}
	if quote(r[i]) {
		for j := i + 1; j < len(r) && r[j] != '\n'; j++ {
			if r[j] == r[i] {
				return strings.TrimSpace(string(r[i+1 : j])), j + 1
			}
		}
		i++
	}
	j := i
	for j < len(r) && !end(r[j]) {
		j++
	}
	return strings.Trim(string(r[i:j]), " \t\r\n\"'{}"), j
}

func decimalTail(value string, rest []rune) bool {
	if value == "" || strings.ContainsFunc(value, func(c rune) bool { return (c < '0' || c > '9') && c != '.' && c != '-' }) {
		return false
	}
	n := 0
	for n < len(rest) && rest[n] >= '0' && rest[n] <= '9' {
		n++
	}
	if n == 0 || n > 2 {
		return false
	}
	return n == len(rest) || separator(rest[n])
}

// normKey lower-cases a key without Turkish letters, spaces and underscores:
// "ÖDENECEK", "odenecek" and "Ödenecek " are one key.
func normKey(s string) string {
	var b strings.Builder
	for _, c := range strings.NewReplacer("İ", "i", "I", "i", "ı", "i", "Ö", "o", "ö", "o", "Ğ", "g", "ğ", "g",
		"Ü", "u", "ü", "u", "Ş", "s", "ş", "s", "Ç", "c", "ç", "c").Replace(s) {
		if unicode.IsSpace(c) || c == '_' || c == '-' || quote(c) {
			continue
		}
		b.WriteRune(unicode.ToLower(c))
	}
	return b.String()
}

func digits(s string) string {
	return strings.Map(func(c rune) rune {
		if c >= '0' && c <= '9' {
			return c
		}
		return -1
	}, s)
}

func parseDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if len(s) > 10 {
		s = s[:10] // "2026-11-05T10:00:00"
	}
	for _, l := range []string{"2006-01-02", "02-01-2006", "02.01.2006", "02/01/2006", "2006.01.02", "2006/01/02", "20060102"} {
		if t, err := time.Parse(l, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// parseAmount reads "120.00", "120,00", "1.234,56", "1,234.56", "120.00 TL".
func parseAmount(s string) (decimal.Decimal, bool) {
	v := strings.NewReplacer("₺", "", "TRY", "", "TL", "", " ", "", string(rune(0xA0)), "").Replace(strings.ToUpper(s))
	c, d := strings.LastIndex(v, ","), strings.LastIndex(v, ".")
	switch {
	case c > d:
		v = strings.Replace(strings.ReplaceAll(v, ".", ""), ",", ".", 1)
	case d > c && c >= 0:
		v = strings.ReplaceAll(v, ",", "")
	case strings.Count(v, ".") > 1:
		v = strings.ReplaceAll(v, ".", "")
	}
	if v == "" || len(v) > 24 || strings.ContainsAny(v, "eE") {
		return decimal.Zero, false
	}
	out, err := decimal.NewFromString(v)
	return out, err == nil
}
