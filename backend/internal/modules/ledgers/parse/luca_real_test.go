package parse

import (
	"testing"
)

// The layouts below follow real Luca exports checked in December 2026
// (mizan .xlsx, ücret bordrosu .xls, fiş dökümü .xlsx); every firm, person,
// account name and amount is made up.

// realMizanRows: Luca's mizan with the group rows ("1", "10"), the currency
// column, sub-accounts with Turkish letters and a GENEL TOPLAM row whose
// sums carry float noise.
func realMizanRows() [][]any {
	return [][]any{
		{"MİZAN", " ", " ", " ", " ", " ", " "},
		{"ÖRNEK GIDA SANAYİ VE TİCARET ANONİM ŞİRKETİ", " "},
		{"Dönem :", "01.01.2026-31.12.2026"},
		{"Tarih Aralığı :", "01.01.2026-31.10.2026"},
		{},
		{"HESAP KODU", "HESAP ADI", " ", "BORÇ", "ALACAK", "BORÇ BAKİYESİ", "ALACAK BAKİYESİ"},
		{"1", "DÖNEN VARLIKLAR", "", 9000.0, 3500.0, 5500.0, ""},
		{"10", "HAZIR DEĞERLER", "", 4000.0, 1500.0, 2500.0, ""},
		{"100", "KASA", "", 4000.0, 1500.0, 2500.0, ""},
		{"100.01", "KASA", "", 4000.0, 1500.0, 2500.0, ""},
		{"100.01.001", "MERKEZ KASA", "TL", 4000.0, 1500.0, 2500.0, ""},
		{"12", "TİCARİ ALACAKLAR", "", 5000.0, 2000.0, 3000.0, ""},
		{"120", "ALICILAR", "", 5000.0, 2000.0, 3000.0, ""},
		{"120.01", "ALICILAR", "", 5000.0, 2000.0, 3000.0, ""},
		{"120.01.A001", "ALTIN DENEME LTD.", "TL", 2000.0, 2000.0, "", ""},
		{"120.01.Ç001", "ÇINAR ÖRNEK A.Ş.", "TL", 1000.0, "", 1000.0, ""},
		{"120.01.İ001", "İLKE DENEME", "TL", 2000.0, "", 2000.0, ""},
		{"6", "GELİR TABLOSU HESAPLARI", "", "", 5500.0, "", 5500.0},
		{"60", "BRÜT SATIŞLAR", "", "", 5500.0, "", 5500.0},
		{"600", "YURT İÇİ SATIŞLAR", "", "", 5500.0, "", 5500.0},
		{"600.01", "YURT İÇİ SATIŞLAR", "", "", 5500.0, "", 5500.0},
		{"600.01.001", "YURT İÇİ SATIŞLAR %20", "TL", "", 5500.0, "", 5500.0},
		{"GENEL TOPLAM :", " ", " ", 9000.000000000002, 8999.999999999998, 5500.0, 5500.0},
	}
}

func TestMizanLucaRealLayout(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
	}{{"mizan_ornek.xlsx", xlsxOf(t, realMizanRows())}, {"mizan_ornek.xls", xlsOf(realMizanRows())}} {
		if k := DetectKind(tc.name, tc.data); k != KindMizan {
			t.Fatalf("%s kind = %s", tc.name, k)
		}
		s := Summarize(KindMizan, tc.name, tc.data)
		if !s.Readable || s.Mizan == nil {
			t.Fatalf("%s summary = %+v", tc.name, s)
		}
		m := s.Mizan
		// Group rows (1, 10, 12, 6, 60) and GENEL TOPLAM are not accounts;
		// the sub-accounts with Ç and İ are.
		if m.HeaderRow != 6 || m.Period != "2026-10" || m.Accounts != 11 || len(m.Lines) != 3 {
			t.Fatalf("%s mizan: %+v", tc.name, m)
		}
		if m.DebitTotal != "9000.00" || m.CreditTotal != "9000.00" || m.DebitBalance != "5500.00" || m.CreditBalance != "5500.00" || !m.Balanced {
			t.Fatalf("%s totals: %+v", tc.name, m)
		}
	}
}

// A mizan without the bakiye columns is read (it used to panic and come
// back as "unsupported").
func TestMizanWithoutBalanceColumns(t *testing.T) {
	data := xlsxOf(t, [][]any{
		{"HESAP KODU", "HESAP ADI", "BORÇ", "ALACAK"},
		{"100", "KASA", 500.0, 200.0},
		{"600", "YURT İÇİ SATIŞLAR", 200.0, 500.0},
	})
	s := Summarize(KindMizan, "mizan.xlsx", data)
	if !s.Readable || s.Mizan == nil || s.Mizan.Accounts != 2 || s.Mizan.DebitTotal != "700.00" || s.Mizan.DebitBalance != "0.00" {
		t.Fatalf("summary = %+v %+v", s, s.Mizan)
	}
}

// realFisRows: Luca's fiş dökümü of one mahsup fişi.
func realFisRows() [][]any {
	return [][]any{
		{},
		{"", "MAHSUP  FİŞİ"},
		{},
		{"", "Şirket", ":", "ÖRNEK GIDA SANAYİ VE TİCARET ANONİM ŞİRKETİ"},
		{"", "Dönem", ":", 2026.0},
		{},
		{"", "Tarih", ":", "04.10.2026", "", "Belge Düzenleme Nedeni", "", ":", "VERGİ ÖDEMELERİ"},
		{"", "Fiş No", ":", 12.0, "", "Yevmiye Madde No", "", ":", 240.0},
		{},
		{"", "HESAP KODU", "", "", "HESAP ADI", "", "AÇIKLAMA", "", "", "BORÇ", "ALACAK"},
		{"", "689.01.001", "", "", "KKEG", "", "ÖRNEK CEZA ÖDEMESİ", "", "", 150.0, ""},
		{"", "331.01.001", "", "", "ORTAKLARA BORÇLAR", "", "ÖRNEK CEZA ÖDEMESİ", "", "", "", 150.0},
		{"", "FİŞ TOPLAM : ", "", "", "", "", "", "", "", 150.0, 150.0},
	}
}

// A fiş dökümü is not taken for a mizan, by its content or when the office
// picks the mizan kind for it.
func TestFisDokumuNotMizan(t *testing.T) {
	data := xlsxOf(t, realFisRows())
	if k := DetectKind("fis_listesi_1.xlsx", data); k != KindOther {
		t.Fatalf("kind = %s", k)
	}
	if s := Summarize(KindMizan, "fis_listesi_1.xlsx", data); s.Readable || s.Reason != ReasonNoMizanHeader {
		t.Fatalf("as mizan: %+v", s)
	}
}

// realBordroSummaryRows: the bottom blocks of Luca's ücret bordrosu as the
// real export writes them: "Toplam Kişi Sayısı:" with a colon, "Net Gelir
// Vergisi" / "Net Damga Vergisi" spelled out, "Sigorta Toplam Prim" with
// Emekli / Normal under it and the damga vergisi row carrying a second
// number after the Tutar column.
func realBordroSummaryRows() [][]any {
	return [][]any{
		{},
		{"", "", "", "", "", "", "", "", "ARALIK 2026 ÜCRET BORDROSU", "", "", "", "", "Tarih: 05/01/2027"},
		{},
		{"Listelenen 3 Personel"},
		{},
		{"BRÜT ÖDEMELER", "", "Gün/Saat", "Tutar", "NET ÖDEMELER", "", "", "", "", "Tutar"},
		{},
		{"Normal Kazançlar", "", 90.0, 90000.0, "Gelir Vergisi", "", "", "", "", 9000.0},
		{"Yıllık İzinler", "", "", "", "Gelir Vergisi Teşvikleri", "", "", "", "", 4500.0},
		{"Fazla Mesai Saat", "", "", "", "Net Gelir Vergisi", "", "", "", "", 4500.0},
		{"Fazla Mesai Gün", "", "", "", "Damga Vergisi", "", "", "", "", 683.1, 0.0},
		{"Yol", "", "", "", "Damga Vergisi Teşvikleri", "", "", "", "", 383.1},
		{"Yemek", "", "", "", "Net Damga Vergisi", "", "", "", "", 300.0},
		{"Kıdem", "", "", "", "Sigorta Toplam Prim", "", "", "", "", 12600.0},
		{"İhbar", "", "", "", "Emekli"},
		{"Gece Mesaisi", "", "", "", "Normal"},
		{"Diğer", "", "", "", "İşsizlik Sigortası", "", "", "", "", 900.0},
		{"Toplam Kişi Sayısı:", "", 3.0},
		{"Toplam SGK Matrahı:", "", "", 90000.0, "Net Ödemeler Toplam", "", "", "", "", 71700.0},
		{"Brüt Kazançlar Toplamı", "", "", 90000.0, "Özel Kesintiler", "", "", "", "", 0.0},
		{"Sigorta İşveren Hissesi", "", "", 19350.0},
		{"SGK İşveren Teşvikleri", "", "", 4500.0},
		{"Net Sigorta İşveren Hissesi", "", "", 14850.0},
		{"İşsizlik İşveren Hissesi", "", "", 1800.0, "Vergi İndirimi(Toplamda yok)", "", "", "", "", 0.0},
		{},
		{"TOPLAM", "", "", 106650.0, "TOPLAM", "", "", "", "", 90000.0},
	}
}

func TestBordroLucaRealSummary(t *testing.T) {
	data := xlsOf(realBordroSummaryRows())
	if k := DetectKind("Bordro.xls", data); k != KindBordro {
		t.Fatalf("kind = %s", k)
	}
	s := Summarize(KindBordro, "Bordro.xls", data)
	if !s.Readable || s.Bordro == nil {
		t.Fatalf("summary = %+v", s)
	}
	b := s.Bordro
	if b.Period != "2026-12" || b.Persons != 3 || !b.FromTotals {
		t.Fatalf("period / persons: %+v", b)
	}
	got := map[string]string{
		"gross": b.Gross, "sgk_base": b.SGKBase, "sgk_employee": b.SGKEmployee, "sgk_employer": b.SGKEmployer,
		"sgk_incentive": b.SGKIncentive, "unemployment_employee": b.UnemploymentEmployee,
		"unemployment_employer": b.UnemploymentEmployer, "income_tax": b.IncomeTax, "stamp_tax": b.StampTax,
		"net": b.Net, "employer_cost": b.EmployerCost,
	}
	// income_tax / stamp_tax are the net amounts after the incentives.
	expect := map[string]string{
		"gross": "90000.00", "sgk_base": "90000.00", "sgk_employee": "12600.00", "sgk_employer": "14850.00",
		"sgk_incentive": "4500.00", "unemployment_employee": "900.00", "unemployment_employer": "1800.00",
		"income_tax": "4500.00", "stamp_tax": "300.00", "net": "71700.00", "employer_cost": "106650.00",
	}
	for k, v := range expect {
		if got[k] != v {
			t.Errorf("%s = %s, want %s", k, got[k], v)
		}
	}
}

// Luca's export of a month with nobody on the payroll: every amount 0,
// "Listelenen 0 Personel". It is read, with zero totals.
func TestBordroLucaRealEmpty(t *testing.T) {
	rows := realBordroSummaryRows()
	for _, r := range rows {
		for j, v := range r {
			if f, ok := v.(float64); ok && f != 0 {
				r[j] = 0.0
			}
		}
	}
	rows[3] = []any{"Listelenen 0 Personel"}
	s := Summarize(KindBordro, "Bordro.xls", xlsOf(rows))
	if !s.Readable || s.Bordro == nil || s.Bordro.Persons != 0 || s.Bordro.Gross != "0.00" || s.Bordro.Net != "0.00" {
		t.Fatalf("summary = %+v %+v", s, s.Bordro)
	}
}
