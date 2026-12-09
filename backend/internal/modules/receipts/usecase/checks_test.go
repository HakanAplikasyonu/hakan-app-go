package usecase

import "testing"

// Fiş yapay zekâ kontrolleri: alıcı mükellef mi?
func TestBuyerMatch(t *testing.T) {
	cases := []struct {
		name, buyerID, buyerName, taxID, title, want string
	}{
		{"vkn aynı", "1234567890", "", "1234567890", "Deniz Gıda Ltd. Şti.", "match"},
		{"vkn farklı", "9999999999", "Deniz Gıda", "1234567890", "Deniz Gıda Ltd. Şti.", "mismatch"},
		{"vkn okunmuş, mükellefin yok", "9999999999", "", "", "Deniz", ""},
		{"alıcı yok", "", "", "1234567890", "Deniz Gıda", ""},
		{"ad ortak kelime", "", "DENİZ GIDA SAN. TİC. LTD. ŞTİ.", "1234567890", "Deniz Gıda Ltd. Şti.", "match"},
		{"ad büyük İ/ı", "", "IŞIK İNŞAAT", "1", "Işık İnşaat A.Ş.", "match"},
		{"ad başka", "", "Yıldız Market A.Ş.", "1234567890", "Deniz Gıda Ltd. Şti.", "mismatch"},
		{"yalnız şirket ekleri", "", "LTD. ŞTİ.", "1234567890", "Deniz Gıda Ltd. Şti.", ""},
	}
	for _, c := range cases {
		if got := BuyerMatch(c.buyerID, c.buyerName, c.taxID, c.title); got != c.want {
			t.Errorf("%s: BuyerMatch = %q, want %q", c.name, got, c.want)
		}
	}
}

// Plaka kontrolü (yüklemede ve ofis düzeltmesinden sonra aynı karar).
func TestPlateFindings(t *testing.T) {
	cases := []struct {
		name, plate string
		fuel, reg   bool
		status      string
		code        string
	}{
		{"kayıtlı", "34 AB 1234", true, true, "registered", ""},
		{"kayıtsız", "06 XY 42", false, false, "not_registered", CodePlateNotRegistered},
		{"yakıt fişi plakasız", "", true, false, "unreadable", CodePlateUnreadable},
		{"masraf fişi plakasız", "", false, false, "no_plate", ""},
	}
	for _, c := range cases {
		status, f := PlateFindings(c.plate, c.fuel, c.reg, "2026-10-14")
		code := ""
		if len(f) == 1 {
			code = f[0].Code
			if f[0].Params["date"] != "2026-10-14" {
				t.Errorf("%s: params %v", c.name, f[0].Params)
			}
		}
		if status != c.status || code != c.code || len(f) > 1 {
			t.Errorf("%s: %s %v", c.name, status, f)
		}
	}
}
