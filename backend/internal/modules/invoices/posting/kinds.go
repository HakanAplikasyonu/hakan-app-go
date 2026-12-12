package posting

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
)

// Kind says what kind of invoice Build books (#1167).
type Kind struct {
	// Return: an iade faturası.
	Return bool
	// Withholding: some line carries KDV withholding (tevkifat).
	Withholding bool
	// Exempt: KDV istisnası (3xx) or ihraç kayıtlı (7xx) on the invoice or
	// a line.
	Exempt bool
	// Export: an export (IHRACAT profile, mal / hizmet ihracatı 301 / 302).
	Export bool
	// ExportRegistered: ihraç kayıtlı teslim (type IHRACKAYITLI, 7xx).
	ExportRegistered bool
	// Special: ÖTV, ÖİV or another special tax on a line.
	Special bool
	// Foreign: not in TL.
	Foreign bool
}

// exportCodes are the exemption codes of an export: mal ihracatı (301) and
// hizmet ihracatı (302).
var exportCodes = map[string]bool{"301": true, "302": true}

// KindOf classifies the invoice.
func KindOf(inv Invoice, items []Item) Kind {
	k := Kind{
		Return:           inv.Type == model.TypeIade,
		Export:           inv.Profile == model.ProfileIhracat,
		ExportRegistered: inv.Type == model.TypeIhracKayitli,
		Exempt:           inv.Type == model.TypeIstisna || inv.Type == model.TypeIhracKayitli,
		Foreign:          foreign(inv.Currency),
	}
	code := func(c string) {
		if c == "" {
			return
		}
		k.Exempt = true
		if exportCodes[c] {
			k.Export = true
		}
		if strings.HasPrefix(c, "7") {
			k.ExportRegistered = true
		}
	}
	code(inv.GlobalExemptionCode)
	if !inv.Withholding.IsZero() {
		k.Withholding = true
	}
	for _, it := range items {
		code(it.ExemptionCode)
		for _, t := range it.Taxes {
			if t.Kind != "withholding" {
				code(t.ExemptionCode)
			}
		}
		if !it.Withholding.IsZero() {
			k.Withholding = true
		}
		if len(SpecialTaxes(it)) > 0 {
			k.Special = true
		}
	}
	return k
}

// Mains are the main accounts of an invoice's lines: the item default, the
// cari and the KDV account.
type Mains struct {
	Item, Cari, VAT string
}

// MainsOf is the invoice's main accounts:
//
//	alış: 153 / 320 / 191;   satış: 600 (ihracat 601) / 120 / 391;
//	gelen iade (müşterinin iadesi): 610 / 120 / 191;
//	giden iade (satıcıya iade): 153 / 320 / 191.
func MainsOf(inv Invoice) Mains {
	purchase := inv.Direction == string(model.DirectionIncoming)
	ret := inv.Type == model.TypeIade
	switch {
	case ret && purchase:
		return Mains{Item: "610", Cari: "120", VAT: "191"}
	case ret:
		return Mains{Item: "153", Cari: "320", VAT: "191"}
	case purchase:
		return Mains{Item: "153", Cari: "320", VAT: "191"}
	case KindOf(inv, nil).Export:
		return Mains{Item: "601", Cari: "120", VAT: "391"}
	default:
		return Mains{Item: "600", Cari: "120", VAT: "391"}
	}
}

// PlanMains are the main accounts whose plan accounts Build may need.
func PlanMains(inv Invoice) []string {
	m := MainsOf(inv)
	if IsMustahsil(inv) {
		return []string{m.Cari, "360", "361"}
	}
	return []string{m.Cari, m.VAT, "360", "601", "610"}
}

// under: code is main or one of its sub accounts.
func under(code, main string) bool {
	return code == main || strings.HasPrefix(code, main+".")
}

// itemAccount is the account a line is booked to: the approved account;
// an export's 600 becomes 601 (yurt dışı satışlar), a customer's return
// goes to 610 (satıştan iadeler). A return to a supplier on a sales account
// is refused: it reduces the purchase (153 / 7xx).
func itemAccount(inv Invoice, k Kind, it Item, in Input) (string, *Refusal) {
	acc := strings.TrimSpace(it.Account)
	purchase := inv.Direction == string(model.DirectionIncoming)
	switch {
	case k.Return && purchase:
		if !strings.HasPrefix(acc, "61") {
			return firstOf(in.Accounts.SalesReturn, leaf("610", in.Plan)), nil
		}
	case k.Return:
		if strings.HasPrefix(acc, "6") {
			return "", &Refusal{Code: ReasonItemAccount, LineNo: it.LineNo, Detail: "RETURN_NEEDS_PURCHASE_ACCOUNT"}
		}
	case !purchase && k.Export:
		if under(acc, "600") {
			return firstOf(in.Accounts.ExportSales, leaf("601", in.Plan)), nil
		}
	}
	return acc, nil
}

func firstOf(vs ...string) string {
	for _, v := range vs {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

// withholdingAccount is the 360 account of KDV withheld on a purchase: the
// taxpayer's setting, else the plan's only 360 leaf named "tevkifat", else
// the plan's only 360 leaf, else 360.
func withholdingAccount(in Input) string {
	if a := strings.TrimSpace(in.Accounts.PurchaseWithholding); a != "" {
		return a
	}
	var named []string
	for _, a := range in.Plan {
		if a.IsLeaf && strings.HasPrefix(a.Code, "360.") && strings.Contains(strings.ToUpper(a.Name), "TEVK") {
			named = append(named, a.Code)
		}
	}
	if len(named) == 1 {
		return named[0]
	}
	return leaf("360", in.Plan)
}

// stopaj: gelir / kurumlar vergisi stopajı (Build does not book these).
func stopaj(code string) bool { return code == "0003" || code == "0011" }

// SpecialTaxes are a line's taxes other than KDV and stopaj (ÖTV, ÖİV,
// konaklama vergisi …): from its tax subtotals, else from its ÖTV / ÖİV
// amounts (0071 / 4080).
func SpecialTaxes(it Item) []Tax {
	var out []Tax
	for _, t := range it.Taxes {
		if t.Kind != "tax" || t.TypeCode == vatTypeCode || stopaj(t.TypeCode) || t.Amount.IsZero() {
			continue
		}
		out = append(out, t)
	}
	if len(out) > 0 {
		return out
	}
	if !it.Excise.IsZero() {
		out = append(out, Tax{Kind: "tax", TypeCode: "0071", Amount: it.Excise})
	}
	if !it.Communications.IsZero() {
		out = append(out, Tax{Kind: "tax", TypeCode: "4080", Amount: it.Communications})
	}
	return out
}

// SpecialTaxName is the short name of a UBL tax type: ÖTV, ÖİV …
func SpecialTaxName(code string) string {
	switch {
	case code == "4080" || code == "4081":
		return "ÖİV"
	case strings.HasPrefix(code, "007") || code == "9077":
		return "ÖTV"
	case code == "0059":
		return "Konaklama vergisi"
	default:
		return "Vergi " + code
	}
}

// Group is the kind and currency group of an invoice fiş (#1167): its key
// and its automatic description, e.g. "Giden istisna e-faturalar (EUR)".
type Group struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// GroupOf groups the invoice by direction, kind and currency. Purchases and
// sales never share a group.
func GroupOf(inv Invoice, items []Item) Group {
	if IsMustahsil(inv) {
		return Group{Key: "incoming|mustahsil|TRY", Label: "Gelen e-müstahsil makbuzları"}
	}
	k := KindOf(inv, items)
	purchase := inv.Direction == string(model.DirectionIncoming)
	dir, key := "Giden", "outgoing"
	if purchase {
		dir, key = "Gelen", "incoming"
	}
	var words, keys []string
	add := func(w, k string) { words, keys = append(words, w), append(keys, k) }
	switch {
	case k.Return:
		add("iade", "return")
	case k.Export && !purchase:
		add("ihracat", "export")
	case k.ExportRegistered:
		add("ihraç kayıtlı", "export_registered")
	case k.Exempt:
		add("istisna", "exempt")
	}
	if k.Withholding {
		add("tevkifatlı", "withholding")
	}
	if k.Special {
		add("özel vergili", "special_tax")
	}
	noun := "faturalar"
	switch inv.Profile {
	case "":
	case model.ProfileEArsiv:
		noun = "e-arşiv faturalar"
	default:
		noun = "e-faturalar"
	}
	label := strings.Join(append(append([]string{dir}, words...), noun), " ")
	cur := inv.Currency
	if cur == "" {
		cur = "TRY"
	}
	if foreign(cur) {
		label += " (" + cur + ")"
	}
	if len(keys) == 0 {
		keys = []string{"normal"}
	}
	return Group{Key: key + "|" + strings.Join(keys, "+") + "|" + cur, Label: label}
}

// SpecialToItem as a special tax's account books the tax to the line's own
// account (maliyete eklenir).
const SpecialToItem = "item"

// SpecialKey is the TaxAccounts.Special key of a tax: "incoming:4080".
func SpecialKey(direction, code string) string { return direction + ":" + code }

// TaxAccounts are the taxpayer's invoice tax accounts (#1167,
// export_settings.invoice_tax_accounts). An empty field is found in the
// plan.
type TaxAccounts struct {
	// Special: the account of a special tax by direction and UBL tax type
	// code ("incoming:4080" → "689.01"); "item" books it to the line's own
	// account. Asked for the first time, then remembered.
	Special map[string]string `json:"special,omitempty"`
	// PurchaseWithholding: the 360 account of KDV withheld on purchases.
	PurchaseWithholding string `json:"purchase_withholding,omitempty"`
	// ExportSales: the 601 account of export sales.
	ExportSales string `json:"export_sales,omitempty"`
	// SalesReturn: the 610 account of returns from customers.
	SalesReturn string `json:"sales_return,omitempty"`
	// e-Müstahsil makbuzu (#1167). ProducerWithholding: the 360 account of
	// the gelir vergisi stopajı; ProducerSocialSecurity: the 361 account of
	// the SGK / Bağ-Kur prim kesintisi; ProducerOtherDeductions: the account
	// of the other deductions (borsa tescil ücreti, mera fonu …);
	// ProducerPayment: the account of the net paid ("" = the producer's
	// 320 cari; 100 / 102 when paid at once).
	ProducerWithholding     string `json:"producer_withholding,omitempty"`
	ProducerSocialSecurity  string `json:"producer_social_security,omitempty"`
	ProducerOtherDeductions string `json:"producer_other_deductions,omitempty"`
	ProducerPayment         string `json:"producer_payment,omitempty"`
}

// ErrTaxAccounts is returned for an invalid invoice tax account setting.
var ErrTaxAccounts = errors.New("posting: invalid invoice tax account setting")

var (
	accountCodeRE = regexp.MustCompile(`^[0-9]{3}(\.[0-9A-Za-z]{1,20}){0,6}$`)
	specialKeyRE  = regexp.MustCompile(`^(incoming|outgoing):[0-9]{4}$`)
)

// MaxSpecialAccounts bounds the special tax accounts of a taxpayer.
const MaxSpecialAccounts = 50

// Normalize trims the settings and checks them.
func (t TaxAccounts) Normalize() (TaxAccounts, error) {
	for name, v := range map[string]*string{"purchase_withholding": &t.PurchaseWithholding, "export_sales": &t.ExportSales, "sales_return": &t.SalesReturn,
		"producer_withholding": &t.ProducerWithholding, "producer_social_security": &t.ProducerSocialSecurity,
		"producer_other_deductions": &t.ProducerOtherDeductions, "producer_payment": &t.ProducerPayment} {
		*v = strings.TrimSpace(*v)
		if *v != "" && !accountCodeRE.MatchString(*v) {
			return TaxAccounts{}, fmt.Errorf("%w: %s is not an account code", ErrTaxAccounts, name)
		}
	}
	if len(t.Special) > MaxSpecialAccounts {
		return TaxAccounts{}, fmt.Errorf("%w: at most %d special tax accounts", ErrTaxAccounts, MaxSpecialAccounts)
	}
	special := map[string]string{}
	for k, v := range t.Special {
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if !specialKeyRE.MatchString(k) {
			return TaxAccounts{}, fmt.Errorf("%w: %q is not direction:tax_type_code", ErrTaxAccounts, k)
		}
		if v == "" {
			continue // cleared
		}
		if v != SpecialToItem && !accountCodeRE.MatchString(v) {
			return TaxAccounts{}, fmt.Errorf("%w: %s is not an account code", ErrTaxAccounts, k)
		}
		special[k] = v
	}
	t.Special = special
	if len(special) == 0 {
		t.Special = nil
	}
	return t, nil
}

// ParseTaxAccounts reads the stored settings; a broken value is empty.
func ParseTaxAccounts(raw []byte) TaxAccounts {
	var t TaxAccounts
	if len(raw) == 0 || json.Unmarshal(raw, &t) != nil {
		return TaxAccounts{}
	}
	return t
}
