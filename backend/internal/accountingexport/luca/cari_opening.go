package luca

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// CariMethod is how a new counterparty (cari) sub account is coded when the
// counterparty has none yet (#1167, "cari bulunamazsa açılış yöntemi").
type CariMethod string

// Methods.
const (
	// CariSequential: the next free code (today's behaviour; with a prefix,
	// the next number under the prefix).
	CariSequential CariMethod = "sequential"
	// CariTaxID: prefix + the VKN / TCKN (120.10.<VKN>).
	CariTaxID CariMethod = "tax_id"
	// CariFirstLetter: prefix + the title's first letter + a number
	// (120.10.A.01, 120.10.A.02 …).
	CariFirstLetter CariMethod = "first_letter"
	// CariFixed: every new counterparty goes to one fixed account.
	CariFixed CariMethod = "fixed"
)

// Valid reports whether m is known.
func (m CariMethod) Valid() bool {
	switch m {
	case CariSequential, CariTaxID, CariFirstLetter, CariFixed:
		return true
	}
	return false
}

// CariOpening is one main account's (120 or 320) opening setting.
type CariOpening struct {
	Method CariMethod `json:"method"`
	// Prefix the new codes hang under ("120.10"); "" = the main account
	// (for sequential: today's behaviour, see NextSubaccount).
	Prefix string `json:"prefix"`
	// FixedCode is the account of the fixed method.
	FixedCode string `json:"fixed_code"`
}

// ErrInvalidOpening: a malformed opening setting.
var ErrInvalidOpening = errors.New("luca: invalid counterparty opening setting")

var (
	prefixRe    = regexp.MustCompile(`^[0-9]{3}(\.[0-9]+)*$`)
	fixedCodeRe = regexp.MustCompile(`^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)+$`)
	cariTaxIDRe = regexp.MustCompile(`^[0-9]{10,11}$`)
)

// Normalize trims o and fills the default method.
func (o CariOpening) Normalize() CariOpening {
	o.Prefix = strings.TrimSpace(o.Prefix)
	o.FixedCode = strings.TrimSpace(o.FixedCode)
	if o.Method == "" {
		o.Method = CariSequential
	}
	if o.Method != CariFixed {
		o.FixedCode = ""
	}
	return o
}

// IsDefault reports whether o keeps today's behaviour (sequential, no prefix).
func (o CariOpening) IsDefault() bool {
	o = o.Normalize()
	return o.Method == CariSequential && o.Prefix == ""
}

// Validate checks o for main ("120" / "320").
func (o CariOpening) Validate(main string) error {
	bad := func(m string) error { return fmt.Errorf("%w: %s", ErrInvalidOpening, m) }
	o = o.Normalize()
	if !o.Method.Valid() {
		return bad("method must be sequential, tax_id, first_letter or fixed")
	}
	if o.Prefix != "" && (len(o.Prefix) > 40 || !prefixRe.MatchString(o.Prefix) || o.Prefix[:3] != main) {
		return bad(fmt.Sprintf("prefix must be a numeric code under %s (e.g. %s.10)", main, main))
	}
	if o.Method == CariFixed && (len(o.FixedCode) > 64 || !fixedCodeRe.MatchString(o.FixedCode) || o.FixedCode[:3] != main) {
		return bad(fmt.Sprintf("fixed_code must be a sub account of %s (e.g. %s.01.999)", main, main))
	}
	return nil
}

// TitleInitial is the segment of the first-letter method: the first letter
// or digit of the title, upper case, Turkish letters folded to ASCII
// (Ç→C, Ğ→G, İ/ı→I, Ö→O, Ş→S, Ü→U); "0" when the title has none.
func TitleInitial(title string) string {
	for _, r := range title {
		switch r {
		case 'Ç', 'ç':
			return "C"
		case 'Ğ', 'ğ':
			return "G"
		case 'İ', 'ı', 'I', 'i':
			return "I"
		case 'Ö', 'ö':
			return "O"
		case 'Ş', 'ş':
			return "S"
		case 'Ü', 'ü':
			return "U"
		}
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return strings.ToUpper(string(r))
		}
		if unicode.IsLetter(r) {
			// Another alphabet's letter: no A-Z segment for it.
			return "0"
		}
	}
	return "0"
}

// NextCariCode is the code a new counterparty gets under main by o. plan
// and taken are as for NextSubaccount; taxID and title are the
// counterparty's. The default setting is NextSubaccount itself. fixed
// returns the fixed account (shared by every counterparty: shared true).
func NextCariCode(main string, o CariOpening, plan []string, taken map[string]bool, fallback SubaccountLayout, taxID, title string) (code, parent string, shared bool, err error) {
	o = o.Normalize()
	if err := o.Validate(main); err != nil {
		return "", "", false, err
	}
	prefix := o.Prefix
	if prefix == "" {
		prefix = main
	}
	switch o.Method {
	case CariFixed:
		return o.FixedCode, o.FixedCode[:strings.LastIndexByte(o.FixedCode, '.')], true, nil
	case CariTaxID:
		if cariTaxIDRe.MatchString(taxID) {
			c := prefix + "." + taxID
			// The plan's own account for this VKN, or a free code.
			if !taken[c] || inPlan(plan, c) {
				return c, prefix, false, nil
			}
		}
	case CariFirstLetter:
		parent = prefix + "." + TitleInitial(title)
		code, err := nextUnder(parent, plan, taken, 2)
		return code, parent, false, err
	}
	if o.Prefix == "" {
		if o.Method == CariTaxID {
			// The VKN codes are not numbers of the sequence.
			plan = withoutTaxIDCodes(plan)
		}
		code, parent, err = NextSubaccount(main, plan, taken, fallback)
		return code, parent, false, err
	}
	width := 3
	if len(fallback) > 0 {
		width = fallback[len(fallback)-1]
	}
	code, err = nextUnder(prefix, plan, taken, width)
	return code, prefix, false, err
}

func withoutTaxIDCodes(plan []string) []string {
	out := make([]string, 0, len(plan))
	for _, c := range plan {
		if last := c[strings.LastIndexByte(c, '.')+1:]; cariTaxIDRe.MatchString(last) && strings.Contains(c, ".") {
			continue
		}
		out = append(out, c)
	}
	return out
}

func inPlan(plan []string, code string) bool {
	for _, c := range plan {
		if c == code {
			return true
		}
	}
	return false
}

// nextUnder is the next free numeric child of parent: one more than the
// highest number used under it (plan and taken), as wide as the widest
// existing child or width.
func nextUnder(parent string, plan []string, taken map[string]bool, width int) (string, error) {
	highest := 0
	consider := func(c string) {
		if !strings.HasPrefix(c, parent+".") {
			return
		}
		last := c[len(parent)+1:]
		// VKN / TCKN codes of the tax id method (10-11 digits) are not
		// numbers of the sequence.
		if strings.Contains(last, ".") || last == "" || len(last) > 6 || strings.Trim(last, "0123456789") != "" {
			return
		}
		if len(last) > width {
			width = len(last)
		}
		if n, err := strconv.Atoi(last); err == nil && n > highest {
			highest = n
		}
	}
	for _, c := range plan {
		consider(c)
	}
	for c := range taken {
		consider(c)
	}
	limit := 1
	for range width {
		limit *= 10
	}
	for n := highest + 1; n < limit; n++ {
		c := fmt.Sprintf("%s.%0*d", parent, width, n)
		if !taken[c] {
			return c, nil
		}
	}
	return "", ErrNoFreeCode
}

// CariExample is an example code for the setting screen: what the first
// counterparty would get with an empty plan ("120.10.A.01").
func CariExample(main string, o CariOpening) string {
	o = o.Normalize()
	prefix := o.Prefix
	if prefix == "" {
		prefix = main
	}
	switch o.Method {
	case CariFixed:
		return o.FixedCode
	case CariTaxID:
		return prefix + ".<VKN/TCKN>"
	case CariFirstLetter:
		return prefix + ".A.01"
	}
	if o.Prefix == "" {
		return main + ".01.001"
	}
	return prefix + ".001"
}
