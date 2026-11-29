package posting

import "testing"

// #780: hesap önerisi sırası — aynı satıcının son hesabı; belirgin kategori
// (satıcı adındaki anahtar kelime ya da fiş türü) için mükellefin o
// kategorideki son hesabı ya da kategorinin hesabı; genel fişte mükellefin
// genel ya da son kullandığı hesap.
func TestSuggestWithTaxpayerMemory(t *testing.T) {
	cats := Merge(DefaultCategories, nil, nil)
	vendor := &Memory{CategoryCode: "yemek", AccountCode: "770.05.001"}
	tp := &TaxpayerMemory{
		Last:       &Memory{CategoryCode: "yemek", AccountCode: "770.05.002"},
		ByCategory: map[string]string{"yemek": "770.05.002", "akaryakit": "770.03.001"},
	}

	s, ok := SuggestWith(cats, "okc_receipt", "Demo Market", "", vendor, tp, nil)
	if !ok || s.AccountCode != "770.05.001" || s.Source != SourceVendorMemory {
		t.Fatalf("vendor memory first: %+v", s)
	}

	// Anahtar kelime: mükellefin akaryakıt alt hesabı.
	s, ok = SuggestWith(cats, "okc_receipt", "OPET Petrolcülük", "", nil, tp, nil)
	if !ok || s.CategoryCode != "akaryakit" || s.AccountCode != "770.03.001" || s.Source != SourceTaxpayerMemory {
		t.Fatalf("keyword category uses the taxpayer's account in that category: %+v", s)
	}

	// Fiş türü akaryakıt, satıcı adında anahtar kelime yok: son kullanılan
	// yemek hesabı değil, akaryakıt alt hesabı.
	s, ok = SuggestWith(cats, "fuel_receipt", "Yıldız Ltd", "", nil, tp, nil)
	if !ok || s.CategoryCode != "akaryakit" || s.AccountCode != "770.03.001" {
		t.Fatalf("receipt type beats the last account of another category: %+v", s)
	}

	// Akaryakıt geçmişi yok: kategorinin kendi hesabı, başka kategorinin hesabı değil.
	onlyMeal := &TaxpayerMemory{Last: &Memory{CategoryCode: "yemek", AccountCode: "770.05.002"}, ByCategory: map[string]string{"yemek": "770.05.002"}}
	s, ok = SuggestWith(cats, "fuel_receipt", "Yıldız Ltd", "", nil, onlyMeal, nil)
	if !ok || s.CategoryCode != "akaryakit" || s.AccountCode == "770.05.002" || s.Source == SourceTaxpayerMemory {
		t.Fatalf("no fuel history: the fuel category's own account expected, got %+v", s)
	}

	// Genel fiş: mükellefin son kullandığı hesap (eski davranış korunur).
	s, ok = SuggestWith(cats, "okc_receipt", "Demo Market", "", nil, onlyMeal, nil)
	if !ok || s.AccountCode != "770.05.002" || s.Source != SourceTaxpayerMemory || s.CategoryCode != "yemek" {
		t.Fatalf("generic receipt uses the taxpayer's last account: %+v", s)
	}

	// Genel fiş, genel kategoride geçmiş var: o hesap önce gelir.
	withGeneral := &TaxpayerMemory{Last: onlyMeal.Last, ByCategory: map[string]string{"yemek": "770.05.002", FallbackCategory: "770.99.001"}}
	s, ok = SuggestWith(cats, "okc_receipt", "Demo Market", "", nil, withGeneral, nil)
	if !ok || s.AccountCode != "770.99.001" || s.CategoryCode != FallbackCategory {
		t.Fatalf("generic receipt prefers the taxpayer's general account: %+v", s)
	}

	s, ok = SuggestWith(cats, "okc_receipt", "Demo Market", "", nil, nil, nil)
	if !ok || s.Source == SourceTaxpayerMemory {
		t.Fatalf("no memory: category suggestion expected, got %+v", s)
	}
}
