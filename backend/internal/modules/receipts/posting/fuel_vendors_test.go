package posting

import "testing"

func TestFuelVendors(t *testing.T) {
	t.Parallel()
	def := FuelVendorsFrom(nil)
	office := FuelVendorsFrom([]byte(`{"fuel_vendor_keywords": ["Kuzey Enerji", "", 5], "fuel_vendor_tax_ids": ["1234567890", "x"]}`))
	cases := []struct {
		f     FuelVendors
		name  string
		taxID string
		want  bool
	}{
		{def, "Örnek Petrol Ltd. Şti.", "", true},
		{def, "PO Akaryakıt", "", true},
		{def, "Postane Kırtasiye", "", false}, // "po" is a whole word only
		{def, "Kuzey Enerji Dağıtım A.Ş.", "", false},
		{office, "Kuzey Enerji Dağıtım A.Ş.", "", true},
		{office, "KUZEY ENERJİ", "", true},
		{office, "Kuzeyenerji", "", false},
		{office, "Bilinmeyen Satıcı", "1234567890", true},
		{office, "Bilinmeyen Satıcı", "1234567891", false},
		{office, "Örnek Petrol", "", true}, // the defaults stay
	}
	for _, c := range cases {
		if got := c.f.Match(c.name, c.taxID); got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.name, c.taxID, got, c.want)
		}
	}
	if len(office.Extra) != 1 || office.Extra[0] != "Kuzey Enerji" {
		t.Fatalf("extra = %v", office.Extra)
	}
}

func TestWithFuelKeywords(t *testing.T) {
	t.Parallel()
	cats := WithFuelKeywords(DefaultCategories, []string{"Kuzey Enerji"})
	if c, ok := PickKeyword(cats, "Kuzey Enerji Dağıtım", ""); !ok || c.Code != "akaryakit" {
		t.Fatalf("pick = %+v %v", c, ok)
	}
	if _, ok := PickKeyword(DefaultCategories, "Kuzey Enerji Dağıtım", ""); ok {
		t.Fatal("the defaults must not change")
	}
}
