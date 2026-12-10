package posting

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// RateAccounts are accounts by VAT rate (#1167). Empty: the plan decides
// (today's behaviour).
type RateAccounts struct {
	Rate0  string `json:"rate_0,omitempty"`
	Rate1  string `json:"rate_1,omitempty"`
	Rate10 string `json:"rate_10,omitempty"`
	Rate20 string `json:"rate_20,omitempty"`
}

// For is the account of rate; "" for a rate without a setting (or an
// unknown, negative rate).
func (r RateAccounts) For(rate decimal.Decimal) string {
	switch {
	case rate.Equal(decimal.Zero):
		return r.Rate0
	case rate.Equal(decimal.NewFromInt(1)):
		return r.Rate1
	case rate.Equal(decimal.NewFromInt(10)):
		return r.Rate10
	case rate.Equal(decimal.NewFromInt(20)):
		return r.Rate20
	}
	return ""
}

// Any reports whether some rate has an account.
func (r RateAccounts) Any() bool {
	return r.Rate0 != "" || r.Rate1 != "" || r.Rate10 != "" || r.Rate20 != ""
}

func (r *RateAccounts) fields() []*string { return []*string{&r.Rate0, &r.Rate1, &r.Rate10, &r.Rate20} }

// AccountSettings are the taxpayer's receipt account settings (#1167,
// export_settings.receipt_accounts). Every field is optional: an empty one
// keeps the account the plan gives today.
type AccountSettings struct {
	// CashAccount: Kasa (100.x); expenses paid in cash and the Z report's
	// cash part.
	CashAccount string `json:"cash_account,omitempty"`
	// POSAccount: the Z report's card part (108.x).
	POSAccount string `json:"pos_account,omitempty"`
	// CardAccount: expenses paid by credit card (309.x / 331.x ...).
	CardAccount string `json:"card_account,omitempty"`
	// ExpenseBase: gider fişi matrah account by rate (1/10/20); used when
	// the expense account was not chosen by a person, a rule or the
	// vendor's memory.
	ExpenseBase RateAccounts `json:"expense_base_accounts"`
	// ExpenseVAT: indirilecek KDV (191.x) by rate (1/10/20).
	ExpenseVAT RateAccounts `json:"expense_vat_accounts"`
	// ZSales: Z raporu satış matrahı (600.x) by rate (0/1/10/20).
	ZSales RateAccounts `json:"z_sales_accounts"`
	// ZVAT: Z raporu hesaplanan KDV (391.x) by rate (1/10/20).
	ZVAT RateAccounts `json:"z_vat_accounts"`
	// DescriptionFormat: the fiş açıklaması with placeholders
	// (DescriptionPlaceholders); empty: today's text.
	DescriptionFormat string `json:"description_format,omitempty"`
	// MaxLines: at most this many lines in one grouped Luca fiş (0: no
	// limit). Used only with GroupDays.
	MaxLines int `json:"max_lines_per_entry,omitempty"`
	// GroupDays: the expenses' Luca file puts the fişler of this many days
	// into one fiş (1–31; 0: one fiş per receipt, today's behaviour).
	GroupDays int `json:"group_days,omitempty"`
}

// Limits of the settings.
const (
	MaxDescriptionFormat = 200
	MaxLinesLimit        = 999
	MaxGroupDays         = 31
)

// ErrSettings is returned for an invalid setting.
var ErrSettings = errors.New("posting: invalid receipt account setting")

var accountCodeRE = regexp.MustCompile(`^[0-9]{3}(\.[0-9A-Za-z]{1,20}){0,6}$`)

// Normalize trims the settings and checks them.
func (s AccountSettings) Normalize() (AccountSettings, error) {
	check := func(name string, v *string) error {
		*v = strings.TrimSpace(*v)
		if *v != "" && !accountCodeRE.MatchString(*v) {
			return fmt.Errorf("%w: %s is not an account code", ErrSettings, name)
		}
		return nil
	}
	for name, v := range map[string]*string{"cash_account": &s.CashAccount, "pos_account": &s.POSAccount, "card_account": &s.CardAccount} {
		if err := check(name, v); err != nil {
			return AccountSettings{}, err
		}
	}
	for name, r := range map[string]*RateAccounts{"expense_base_accounts": &s.ExpenseBase, "expense_vat_accounts": &s.ExpenseVAT,
		"z_sales_accounts": &s.ZSales, "z_vat_accounts": &s.ZVAT} {
		for _, v := range r.fields() {
			if err := check(name, v); err != nil {
				return AccountSettings{}, err
			}
		}
	}
	// No 0 % rate for expenses (nothing to deduct) nor for the Z VAT.
	if s.ExpenseBase.Rate0 != "" || s.ExpenseVAT.Rate0 != "" || s.ZVAT.Rate0 != "" {
		return AccountSettings{}, fmt.Errorf("%w: the 0%% rate has an account only for the Z report sales", ErrSettings)
	}
	s.DescriptionFormat = strings.TrimSpace(s.DescriptionFormat)
	if len([]rune(s.DescriptionFormat)) > MaxDescriptionFormat {
		return AccountSettings{}, fmt.Errorf("%w: description_format is at most %d characters", ErrSettings, MaxDescriptionFormat)
	}
	if s.MaxLines < 0 || s.MaxLines > MaxLinesLimit {
		return AccountSettings{}, fmt.Errorf("%w: max_lines_per_entry is 0–%d", ErrSettings, MaxLinesLimit)
	}
	if s.MaxLines > 0 && s.MaxLines < 3 {
		return AccountSettings{}, fmt.Errorf("%w: max_lines_per_entry is at least 3", ErrSettings)
	}
	if s.GroupDays < 0 || s.GroupDays > MaxGroupDays {
		return AccountSettings{}, fmt.Errorf("%w: group_days is 0–%d", ErrSettings, MaxGroupDays)
	}
	return s, nil
}

// ParseAccountSettings reads the stored JSON; a broken value is no setting
// (today's behaviour), never an error for the posting.
func ParseAccountSettings(raw []byte) AccountSettings {
	var s AccountSettings
	if len(raw) == 0 || json.Unmarshal(raw, &s) != nil {
		return AccountSettings{}
	}
	if n, err := s.Normalize(); err == nil {
		return n
	}
	return AccountSettings{}
}

// Description placeholders of DescriptionFormat.
const (
	PhType     = "{tur}"      // "Masraf" / "Z raporu"
	PhVendor   = "{satici}"   // vendor name
	PhCategory = "{kategori}" // expense category
	PhDocNo    = "{belge_no}" // receipt number / Z number
	PhDate     = "{tarih}"    // DD.MM.YYYY
	PhOKC      = "{okc}"      // ÖKC serial number
)

// DescriptionPlaceholders lists them for the screen.
var DescriptionPlaceholders = []string{PhType, PhVendor, PhCategory, PhDocNo, PhDate, PhOKC}

// DescFields are the values of the placeholders.
type DescFields struct {
	Type, Vendor, Category, DocNo, OKC string
	Date                               time.Time
}

var (
	repeatedSep = regexp.MustCompile(`\s*([-/|,;:])(\s*[-/|,;:])+\s*`)
	spaces      = regexp.MustCompile(`\s+`)
	emptyParens = regexp.MustCompile(`\(\s*\)`)
)

// FormatDescription fills format; separators left by empty values are
// dropped ("{satici} - {belge_no}" without a number is the vendor). An
// empty format or result: "" (the caller keeps its own text).
func FormatDescription(format string, f DescFields) string {
	if strings.TrimSpace(format) == "" {
		return ""
	}
	date := ""
	if !f.Date.IsZero() {
		date = f.Date.Format("02.01.2006")
	}
	out := strings.NewReplacer(PhType, f.Type, PhVendor, f.Vendor, PhCategory, f.Category, PhDocNo, f.DocNo,
		PhDate, date, PhOKC, f.OKC).Replace(format)
	out = emptyParens.ReplaceAllString(out, "")
	out = repeatedSep.ReplaceAllString(out, " $1 ")
	out = strings.Trim(spaces.ReplaceAllString(out, " "), " -/|,;:")
	return strings.TrimSpace(out)
}

// mainOf is the main code of an account ("191" of "191.01.020").
func mainOf(code string) string {
	if i := strings.IndexByte(code, '.'); i > 0 {
		return code[:i]
	}
	return code
}

// rateSetting is the setting's account for rate when it is under the same
// main account as main (a category that books its VAT elsewhere keeps it).
func rateSetting(r RateAccounts, rate decimal.Decimal, main string) string {
	acc := r.For(rate)
	if acc == "" || mainOf(acc) != mainOf(main) {
		return ""
	}
	return acc
}
