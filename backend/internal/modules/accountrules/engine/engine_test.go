package engine

import (
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

func TestPickPrefersPriorityThenSpecificityThenEngagement(t *testing.T) {
	t.Parallel()
	x := Context{Direction: "incoming", CounterpartyTaxID: "1234567890", CounterpartyName: "KİRA A.Ş.", ItemName: "Ofis kirası Ekim", LineType: "service", TaxRate: decimal.NewFromInt(20)}
	rules := append([]Rule{
		{ID: 1, Version: 1, Role: RoleLine, Priority: 100, Conditions: Conditions{Direction: "incoming"}, AccountCode: "770", Ref: "account_rule:1@v1"},
		{ID: 2, Version: 3, Role: RoleLine, Priority: 100, Conditions: Conditions{Direction: "incoming", ItemNameContains: []string{"KİRA"}}, AccountCode: "770.01", Ref: "account_rule:2@v3"},
		{ID: 3, Version: 1, Role: RoleLine, Priority: 100, Conditions: Conditions{CounterpartyTaxID: "9999999999"}, AccountCode: "760"},
	}, Defaults...)
	a, ok := Pick(rules, RoleLine, x)
	if !ok || a.AccountCode != "770.01" || a.RuleID != 2 || a.RuleRef != "account_rule:2@v3" {
		t.Fatalf("pick = %+v", a)
	}
	// A lower priority number wins over specificity.
	rules = append(rules, Rule{ID: 4, Role: RoleLine, Priority: 10, AccountCode: "740"})
	if a, _ := Pick(rules, RoleLine, x); a.AccountCode != "740" {
		t.Fatalf("priority: %+v", a)
	}
	// VAT and defaults.
	if a, _ := Pick(Defaults, RoleVAT, x); a.AccountCode != "191" {
		t.Fatalf("vat default = %+v", a)
	}
	if a, _ := Pick(Defaults, RoleLine, Context{Direction: "outgoing", InvoiceType: "IADE"}); a.AccountCode != "610" {
		t.Fatalf("sales return default = %+v", a)
	}
	if a, _ := Pick(Defaults, RoleLine, x); a.AccountCode != "770" || a.RuleID != 0 {
		t.Fatalf("service default = %+v", a)
	}
}

func TestConditionsValidate(t *testing.T) {
	t.Parallel()
	for _, c := range []Conditions{{Direction: "x"}, {CounterpartyTaxID: "12"}, {TaxRate: "yirmi"}} {
		if err := c.Validate(); err == nil {
			t.Errorf("%+v must be invalid", c)
		}
	}
	c := Conditions{ItemNameContains: []string{" kira ", ""}}
	if err := c.Validate(); err != nil || len(c.ItemNameContains) != 1 || c.ItemNameContains[0] != "kira" {
		t.Fatalf("keywords = %+v %v", c, err)
	}
}

func TestProposeCounterparty(t *testing.T) {
	t.Parallel()
	plan := []PlanAccount{
		{Code: "320", Name: "SATICILAR"},
		{Code: "320.01", Name: "Yurtiçi"},
		{Code: "320.01.001", Name: "Kira A.Ş.", IsLeaf: true},
		{Code: "320.01.009", Name: "Elektrik", IsLeaf: true},
		{Code: "320.02.01", Name: "Yurtdışı", IsLeaf: true},
	}
	if p := ProposeCounterparty("320", "KİRA A.Ş.", plan); !p.Existing || p.AccountCode != "320.01.001" {
		t.Fatalf("existing = %+v", p)
	}
	if p := ProposeCounterparty("320", "Yeni Tedarikçi", plan); p.Existing || p.AccountCode != "320.01.010" {
		t.Fatalf("new = %+v", p)
	}
	if p := ProposeCounterparty("120", "Alıcı", nil); p.AccountCode != "120.01.001" {
		t.Fatalf("empty plan = %+v", p)
	}
}

// #310: punctuation and spacing differences between the mizan and the
// invoice must not open a duplicate cari account.
func TestProposeCounterpartyIgnoresPunctuation(t *testing.T) {
	t.Parallel()
	plan := []PlanAccount{
		{Code: "320.01.002", Name: "DENİZ AMBALAJ LTD. ŞTİ.", IsLeaf: true},
		{Code: "120.01.006", Name: "KORKMAZ GIDA SAN. VE TİC. A.Ş.", IsLeaf: true},
	}
	for _, name := range []string{"Deniz Ambalaj Ltd.Şti.", "Deniz  Ambalaj LTD ŞTİ", "deniz ambalaj ltd. şti."} {
		if p := ProposeCounterparty("320", name, plan); !p.Existing || p.AccountCode != "320.01.002" {
			t.Errorf("%q = %+v, want 320.01.002", name, p)
		}
	}
	if p := ProposeCounterparty("120", "Korkmaz Gıda San. ve Tic. A.Ş.", plan); !p.Existing || p.AccountCode != "120.01.006" {
		t.Errorf("Korkmaz = %+v", p)
	}
	// Different words stay different (no fuzzy match).
	if p := ProposeCounterparty("320", "Deniz Ambalaj Sanayi A.Ş.", plan); p.Existing {
		t.Errorf("Deniz Ambalaj Sanayi matched %+v", p)
	}
}

func TestPickEngagementRuleBeatsTemplate(t *testing.T) {
	t.Parallel()
	x := Context{Direction: "incoming", CounterpartyTaxID: "2981056178", ItemName: "Koli"}
	rules := append([]Rule{
		// Office template copied into the engagement, a low priority number.
		{ID: 1, Role: RoleLine, Priority: 10, Origin: OriginTemplate, Conditions: Conditions{Direction: "incoming"}, AccountCode: "770"},
		// Promoted from the accountant's decisions, default priority 100.
		{ID: 2, Role: RoleLine, Priority: 100, Origin: OriginCandidate, Conditions: Conditions{CounterpartyTaxID: "2981056178"}, AccountCode: "150.01"},
	}, Defaults...)
	if a, _ := Pick(rules, RoleLine, x); a.AccountCode != "150.01" || a.RuleID != 2 {
		t.Fatalf("engagement rule must win over the template: %+v", a)
	}
	// Without an engagement rule the template still beats the defaults.
	if a, _ := Pick(append([]Rule{rules[0]}, Defaults...), RoleLine, x); a.AccountCode != "770" {
		t.Fatalf("template over default: %+v", a)
	}
}

func TestNameKeyAbbreviations(t *testing.T) {
	t.Parallel()
	same := [][2]string{
		{"KORKMAZ GIDA SAN. VE TİC. A.Ş.", "Korkmaz Gıda Sanayi ve Ticaret Anonim Şirketi"},
		{"DENİZ AMBALAJ LTD. ŞTİ.", "Deniz Ambalaj Limited Şirketi"},
		{"Deniz Ambalaj Ltd.Şti.", "DENIZ AMBALAJ LTD STI"},
		{"Yeni Lojistik Taşımacılık A.S.", "YENİ LOJİSTİK TAŞIMACILIK AŞ"},
		{"Atlas İnş. Paz. Tic. Ltd. Şti.", "ATLAS İNŞAAT PAZARLAMA TİCARET LİMİTED ŞİRKETİ"},
	}
	for _, p := range same {
		if NameKey(p[0]) != NameKey(p[1]) {
			t.Errorf("%q / %q: %q != %q", p[0], p[1], NameKey(p[0]), NameKey(p[1]))
		}
	}
	if NameKey("Deniz Ambalaj Ltd. Şti.") == NameKey("Deniz Kağıt Ltd. Şti.") {
		t.Error("different words must not match")
	}
}

func TestVATSubAccount(t *testing.T) {
	t.Parallel()
	plan := []PlanAccount{
		{Code: "191", Name: "İNDİRİLECEK KDV"},
		{Code: "191.01", Name: "İNDİRİLECEK KDV %20", IsLeaf: true},
		{Code: "191.02", Name: "İndirilecek KDV % 10", IsLeaf: true},
		{Code: "191.03", Name: "KDV 1%", IsLeaf: true},
		{Code: "191.09", Name: "Diğer KDV", IsLeaf: true},
	}
	for rate, want := range map[int64]string{20: "191.01", 10: "191.02", 1: "191.03"} {
		a, ok := VATSubAccount("191", decimal.NewFromInt(rate), plan)
		if !ok || a.Code != want {
			t.Errorf("rate %d: %+v %v", rate, a, ok)
		}
	}
	if _, ok := VATSubAccount("191", decimal.NewFromInt(8), plan); ok {
		t.Error("no sub-account for 8%: stay on the main account")
	}
	// Two leaves with the same rate: ambiguous, stay on the main account.
	dup := append(plan, PlanAccount{Code: "191.04", Name: "KDV %20 (ithalat)", IsLeaf: true})
	if _, ok := VATSubAccount("191", decimal.NewFromInt(20), dup); ok {
		t.Error("ambiguous rate must not map")
	}
	if r, ok := RateInName("Hesaplanan KDV yüzde 10"); !ok || !r.Equal(decimal.NewFromInt(10)) {
		t.Errorf("yüzde: %v %v", r, ok)
	}
}

func TestDescribe(t *testing.T) {
	r := Rule{Name: "Ticari mal alımı", AccountCode: "153", Ref: "global:line_goods"}
	if got, want := Describe(r, []string{"direction=incoming"}), "Sistem kuralı: Ticari mal alımı → 153 · gelen faturalarda"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	r = Rule{ID: 7, Origin: OriginTemplate, Name: "Kumaş", AccountCode: "153.01"}
	got := Describe(r, []string{"item_name~kumaş", "tax_rate=20", "line_type=goods"})
	if want := "Ofis kuralı: Kumaş → 153.01 · satırda “kumaş” geçiyorsa, KDV %20, mal satırlarında"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if got := Describe(Rule{ID: 3, AccountCode: "770"}, nil); got != "Mükellef kuralı: Adsız kural → 770" {
		t.Fatalf("got %q", got)
	}
	for _, s := range []string{Describe(r, []string{"direction=outgoing"})} {
		if strings.Contains(s, "global:") || strings.Contains(s, "=") {
			t.Fatalf("technical text leaked: %q", s)
		}
	}
}

func TestHumanizeRationale(t *testing.T) {
	in := `Kural "Ticari mal alımı" (global:line_goods) → 153; koşullar: direction=incoming; hesap planında %20 oranlı alt hesap: 191.01 İndirilecek KDV`
	want := "Sistem kuralı: Ticari mal alımı → 153 · gelen faturalarda; hesap planında %20 oranlı alt hesap: 191.01 İndirilecek KDV"
	if got := HumanizeRationale(in); got != want {
		t.Fatalf("got %q", got)
	}
	if got := HumanizeRationale(`Kural "account_rule:4@v1" (account_rule:4@v1) → 770; koşullar: always`); got != "Kural: Adsız kural → 770" {
		t.Fatalf("got %q", got)
	}
	if s := "Bu karşı tarafın önceki 3 satırı 770 hesabına işlendi"; HumanizeRationale(s) != s {
		t.Fatal("non-rule text changed")
	}
}

// #569: kalem adı açık bir gider söylüyorsa son çare ticari mal (153) değil.
func TestDefaultsExpenseKeywords(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"Kira bedeli":               "770",
		"Ofis kirası":               "770",
		"İş makinesi kirası":        "770",
		"Elektrik bedeli":           "770",
		"Doğalgaz bedeli":           "770",
		"İnternet hizmeti":          "770",
		"Aylık danışmanlık hizmeti": "770",
		"Kargo hizmeti":             "760",
		"Reklam hizmeti":            "760",
		"Pazaryeri komisyonu":       "760",
		// Mal kalır.
		"Kiraz":              "153",
		"Elektrik malzemesi": "153",
		"Ambalaj malzemesi":  "153",
		"Sebze meyve":        "153",
	} {
		a, _ := Pick(Defaults, RoleLine, Context{Direction: "incoming", ItemName: name, LineType: "goods"})
		if a.AccountCode != want {
			t.Errorf("%s = %s, want %s", name, a.AccountCode, want)
		}
	}
	// Satış tarafı etkilenmez.
	if a, _ := Pick(Defaults, RoleLine, Context{Direction: "outgoing", ItemName: "Kargo hizmeti"}); a.AccountCode != "600" {
		t.Errorf("outgoing kargo = %s", a.AccountCode)
	}
}

// A rule may point at a Luca sub-account with Turkish letters.
func TestValidCodeTurkishLetters(t *testing.T) {
	for _, ok := range []string{"120.01.Ç001", "320.01.İ004", "770.01.ş1"} {
		if !ValidCode(ok) {
			t.Errorf("%q must be valid", ok)
		}
	}
	if ValidCode("120.01.Ç 1") || ValidCode("Ç20") {
		t.Error("invalid codes accepted")
	}
}

// TestOfficeTaxIDList (#1167): an office-wide rule with a VKN list matches
// any listed counterparty; the taxpayer's own rule wins over it and it wins
// over the platform defaults.
func TestOfficeTaxIDList(t *testing.T) {
	t.Parallel()
	c := Conditions{Direction: "incoming", CounterpartyTaxIDs: []string{" 1111111111", "", "2222222222", "1111111111"}}
	if err := c.Validate(); err != nil || len(c.CounterpartyTaxIDs) != 2 {
		t.Fatalf("validate = %v %+v", err, c)
	}
	if err := (&Conditions{CounterpartyTaxIDs: []string{"12AB"}}).Validate(); err == nil {
		t.Fatal("bad VKN accepted")
	}
	office := Rule{ID: 7, Version: 1, Role: RoleLine, Priority: 100, Name: "Elektrik", Conditions: c, AccountCode: "770.03", Office: true, Ref: "account_rule:7@v1"}
	x := Context{Direction: "incoming", CounterpartyTaxID: "2222222222", ItemName: "Ekim tüketimi", LineType: "goods"}
	rules := append([]Rule{office}, Defaults...)
	a, ok := Pick(rules, RoleLine, x)
	if !ok || a.AccountCode != "770.03" || a.Tier != 1 || a.RuleName != "Elektrik" {
		t.Fatalf("office pick = %+v", a)
	}
	if !strings.HasPrefix(a.Rationale, "Ofis kuralı: Elektrik → 770.03") || !strings.Contains(a.Rationale, "VKN/TCKN listesinde") {
		t.Fatalf("rationale = %q", a.Rationale)
	}
	// Not in the list: the platform default answers.
	if a, _ := Pick(rules, RoleLine, Context{Direction: "incoming", CounterpartyTaxID: "3333333333", LineType: "goods"}); a.RuleID != 0 {
		t.Fatalf("unlisted VKN = %+v", a)
	}
	// Outgoing invoices are not touched by an incoming rule.
	if a, _ := Pick(rules, RoleLine, Context{Direction: "outgoing", CounterpartyTaxID: "2222222222"}); a.RuleID != 0 {
		t.Fatalf("outgoing = %+v", a)
	}
	// The taxpayer's own rule wins, even with a worse priority.
	own := Rule{ID: 8, Version: 1, Role: RoleLine, Priority: 500, Conditions: Conditions{CounterpartyTaxID: "2222222222"}, AccountCode: "760.01", Ref: "account_rule:8@v1"}
	if a, _ := Pick(append([]Rule{own}, rules...), RoleLine, x); a.RuleID != 8 || a.Tier != 0 {
		t.Fatalf("taxpayer rule = %+v", a)
	}
}

func TestResolvePlanCode(t *testing.T) {
	t.Parallel()
	plan := []PlanAccount{
		{Code: "770", Name: "GENEL YÖNETİM GİDERLERİ"},
		{Code: "770.01", Name: "GİDERLER"},
		{Code: "770.01.001", Name: "KİRA GİDERİ", IsLeaf: true},
		{Code: "770.01.002", Name: "ELEKTRİK GİDERİ", IsLeaf: true},
		{Code: "770.01.003", Name: "SU GİDERİ", IsLeaf: true},
		{Code: "770.05", Name: "KARGO"},
		{Code: "770.05.001", Name: "KARGO GİDERİ", IsLeaf: true},
	}
	cases := []struct {
		code, hint, want string
		exact, inPlan    bool
	}{
		{"770.01.002", "Elektrik", "770.01.002", true, true},
		{"770.05", "Kargo", "770.05.001", false, true},            // the only leaf under the code
		{"770.09", "Elektrik", "770.01.002", false, true},         // up to 770, by name
		{"770.01.099", "Yemek kartı", "770.01.001", false, true},  // no name match: the lowest leaf
		{"760.01", "Pazaryeri komisyonu", "760.01", false, false}, // nothing under 760 in this plan
	}
	for _, c := range cases {
		got := ResolvePlanCode(c.code, c.hint, plan)
		if got.Code != c.want || got.Exact != c.exact || got.InPlan != c.inPlan {
			t.Errorf("ResolvePlanCode(%q, %q) = %+v, want %s exact=%v inPlan=%v", c.code, c.hint, got, c.want, c.exact, c.inPlan)
		}
	}
	if got := ResolvePlanCode("770.01", "x", nil); got.Code != "770.01" || !got.Exact {
		t.Errorf("no plan = %+v", got)
	}
}

// #1167: a rule's keywords can search the line description, the invoice
// note or the counterparty name instead of the item name; the default stays
// the item name.
func TestKeywordField(t *testing.T) {
	t.Parallel()
	x := Context{Direction: "incoming", CounterpartyName: "Örnek Lojistik A.Ş.", ItemName: "Hizmet bedeli",
		LineDescription: "Kargo gönderimi Ekim", InvoiceNote: "Sipariş no 42 · KİRA farkı"}
	for _, tc := range []struct {
		field, kw string
		want      bool
		reason    string
	}{
		{"", "hizmet", true, "item_name~hizmet"},
		{"", "kargo", false, ""},
		{KeywordItemName, "hizmet", true, "item_name~hizmet"},
		{KeywordDescription, "KARGO", true, "description~KARGO"},
		{KeywordDescription, "hizmet", false, ""},
		{KeywordNote, "kira", true, "note~kira"},
		{KeywordCounterparty, "lojistik", true, "counterparty_name~lojistik"},
	} {
		c := Conditions{KeywordField: tc.field, ItemNameContains: []string{tc.kw}}
		if err := c.Validate(); err != nil {
			t.Fatalf("%+v: %v", tc, err)
		}
		ok, why := c.Match(x)
		if ok != tc.want || (ok && (len(why) != 1 || why[0] != tc.reason)) {
			t.Errorf("%+v: match = %v %v", tc, ok, why)
		}
	}
	c := Conditions{KeywordField: KeywordItemName}
	if err := c.Validate(); err != nil || c.KeywordField != "" {
		t.Fatalf("item_name must normalise to the default: %+v %v", c, err)
	}
	if err := (&Conditions{KeywordField: "body"}).Validate(); err == nil {
		t.Fatal("unknown keyword field must be invalid")
	}
	r := Rule{ID: 7, Role: RoleLine, Name: "Kargo", AccountCode: "760", Conditions: Conditions{KeywordField: KeywordNote, ItemNameContains: []string{"kira"}}}
	if _, why := r.Conditions.Match(x); !strings.Contains(Describe(r, why), "fatura notunda") {
		t.Fatalf("describe = %q", Describe(r, why))
	}
}
