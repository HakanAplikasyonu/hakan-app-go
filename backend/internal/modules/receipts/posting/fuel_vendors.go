package posting

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/engine"
)

// Fuel stations (#1167): the passenger car KKEG of invoices and the fuel
// category of receipts recognise a fuel vendor by its name. The platform
// keywords below are the defaults; the office adds its own keywords and
// VKN / TCKN in the settings JSON (organizations.settings).
const (
	// SettingFuelVendorKeywords: extra fuel vendor name keywords (strings).
	SettingFuelVendorKeywords = "fuel_vendor_keywords"
	// SettingFuelVendorTaxIDs: fuel vendor VKN / TCKN (10–11 digits).
	SettingFuelVendorTaxIDs = "fuel_vendor_tax_ids"
	// MaxFuelVendorEntries bounds each list; MaxFuelVendorKeywordLen one
	// keyword.
	MaxFuelVendorEntries    = 200
	MaxFuelVendorKeywordLen = 60
)

// DefaultFuelVendorWords mark a fuel station by a whole word of its name
// (folded).
var DefaultFuelVendorWords = []string{"petrol", "petrolleri", "opet", "shell", "aytemiz", "akaryakıt", "otogaz", "total", "bp", "po"}

var fuelTaxIDRe = regexp.MustCompile(`^[0-9]{10,11}$`)

// FuelVendors recognises a fuel vendor by name keywords (whole words or
// phrases, folded) or by VKN / TCKN.
type FuelVendors struct {
	// Keywords: folded, word-normalised keywords (defaults and the office's).
	Keywords []string
	// Extra: the office's own keywords as entered (receipt category
	// keywords).
	Extra  []string
	TaxIDs map[string]bool
}

// fuelWords splits folded text into words joined by single spaces.
func fuelWords(s string) string {
	return strings.Join(strings.FieldsFunc(engine.Fold(s), func(r rune) bool {
		return r < 128 && (r < 'a' || r > 'z') && (r < '0' || r > '9')
	}), " ")
}

// FuelVendorsFrom reads the office's list from the settings JSON over the
// platform defaults; malformed entries are skipped.
func FuelVendorsFrom(settings []byte) FuelVendors {
	f := FuelVendors{TaxIDs: map[string]bool{}}
	seen := map[string]bool{}
	add := func(k string) bool {
		w := fuelWords(k)
		if w == "" || seen[w] {
			return false
		}
		seen[w] = true
		f.Keywords = append(f.Keywords, w)
		return true
	}
	for _, k := range DefaultFuelVendorWords {
		add(k)
	}
	var m struct {
		Keywords []any `json:"fuel_vendor_keywords"`
		TaxIDs   []any `json:"fuel_vendor_tax_ids"`
	}
	if len(settings) == 0 || json.Unmarshal(settings, &m) != nil {
		return f
	}
	for _, v := range m.Keywords {
		if s, ok := v.(string); ok && len(s) <= MaxFuelVendorKeywordLen && add(s) {
			f.Extra = append(f.Extra, strings.TrimSpace(s))
		}
	}
	for _, v := range m.TaxIDs {
		if s, ok := v.(string); ok && fuelTaxIDRe.MatchString(strings.TrimSpace(s)) {
			f.TaxIDs[strings.TrimSpace(s)] = true
		}
	}
	return f
}

// Match reports whether name (whole words) or taxID names a fuel vendor.
func (f FuelVendors) Match(name, taxID string) bool {
	if taxID = strings.TrimSpace(taxID); taxID != "" && f.TaxIDs[taxID] {
		return true
	}
	text := " " + fuelWords(name) + " "
	if text == "  " {
		return false
	}
	for _, k := range f.Keywords {
		if strings.Contains(text, " "+k+" ") {
			return true
		}
	}
	return false
}

// WithFuelKeywords returns cats with the office's extra fuel vendor
// keywords added to the fuel category ("akaryakit"); cats is not changed.
func WithFuelKeywords(cats []Category, extra []string) []Category {
	if len(extra) == 0 {
		return cats
	}
	out := make([]Category, len(cats))
	copy(out, cats)
	for i, c := range out {
		if c.Code == "akaryakit" {
			kw := make([]string, 0, len(c.Keywords)+len(extra))
			kw = append(kw, c.Keywords...)
			out[i].Keywords = append(kw, extra...)
		}
	}
	return out
}

// ValidateFuelVendorSettings checks the fuel vendor keys of a settings
// patch (raw values by key); absent keys are fine.
func ValidateFuelVendorSettings(m map[string]json.RawMessage) error {
	if v, ok := m[SettingFuelVendorKeywords]; ok {
		var list []string
		if err := json.Unmarshal(v, &list); err != nil {
			return fmt.Errorf("settings.%s must be a list of texts", SettingFuelVendorKeywords)
		}
		if len(list) > MaxFuelVendorEntries {
			return fmt.Errorf("settings.%s: at most %d keywords", SettingFuelVendorKeywords, MaxFuelVendorEntries)
		}
		for _, k := range list {
			if fuelWords(k) == "" || len(k) > MaxFuelVendorKeywordLen {
				return fmt.Errorf("settings.%s: each keyword must have a letter or digit and at most %d characters", SettingFuelVendorKeywords, MaxFuelVendorKeywordLen)
			}
		}
	}
	if v, ok := m[SettingFuelVendorTaxIDs]; ok {
		var list []string
		if err := json.Unmarshal(v, &list); err != nil {
			return fmt.Errorf("settings.%s must be a list of VKN / TCKN", SettingFuelVendorTaxIDs)
		}
		if len(list) > MaxFuelVendorEntries {
			return fmt.Errorf("settings.%s: at most %d VKN / TCKN", SettingFuelVendorTaxIDs, MaxFuelVendorEntries)
		}
		for _, id := range list {
			if !fuelTaxIDRe.MatchString(id) {
				return fmt.Errorf("settings.%s: each entry must be a 10-digit VKN or an 11-digit TCKN", SettingFuelVendorTaxIDs)
			}
		}
	}
	return nil
}
