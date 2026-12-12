package ublmap

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/model"
)

// listXLSX builds a synthetic workbook: every value is made up.
func listXLSX(t *testing.T, rows [][]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	sheet := f.GetSheetName(0)
	for i := range rows {
		cell, err := excelize.CoordinatesToCellName(1, i+1)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.SetSheetRow(sheet, cell, &rows[i]); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// portalList looks like the GİB portal's export: a title above the
// header, Turkish headers, one makbuz on two rows, TR-formatted text next
// to raw numbers, a date as an Excel serial, bad rows, a total row and a
// note under the list.
func portalList(t *testing.T) []byte {
	return listXLSX(t, [][]any{
		{"e-Müstahsil Makbuz Listesi"},
		{"Sorgu: 01.11.2026 - 30.11.2026"},
		{""},
		{"Sıra No", "Makbuz No", "Makbuz Tarihi", "Satıcı Adı Soyadı", "Satıcı TCKN/VKN", "Malın Cinsi", "Miktarı", "Birim",
			"Birim Fiyatı", "Brüt Tutar", "G.V. Stopaj Oranı (%)", "Gelir Vergisi Stopajı", "SGK / Bağ-Kur Kesintisi",
			"Borsa Tescil Ücreti", "Mera Fonu", "Net Ödenen Tutar"},
		{1, "MM12026000000101", "05.11.2026", "Deneme Üretici", "10000000146", "Buğday", 1000, "KG", 10, 10000, 2, 200, 0, 20, 0, 9780},
		{2, "MM12026000000101", "05.11.2026", "Deneme Üretici", "10000000146", "Arpa", 500, "KG", 8, 4000, 2, 80, 0, 8, 0, 3912},
		{3, "MM12026000000102", 46332, "Deneme Kooperatif", "1234567890", "Pamuk", 1000, "KG", "25,50", "25.500,00", "",
			"510,00", "255,00", "51,00", "25,50", "24.658,50"},
		{4, "MM12026000000103", "31.11.2026", "Deneme Üretici", "10000000146", "Mısır", 100, "KG", 10, 1000, 2, 20, 0, 0, 0, 980},
		{5, "MM12026000000104", "07.11.2026", "Deneme Üretici", "123", "Mısır", 100, "KG", 10, 1000, 2, 20, 0, 0, 0, 980},
		{6, "", "07.11.2026", "Deneme Üretici", "10000000146", "Mısır", 50, "KG", 10, 500, 2, 10, 0, 0, 0, 490},
		{7, "MM12026000000105", "07.11.2026", "Deneme Üretici", "10000000146", "Nohut", 10, "KG", 10, "on bin", 2, 20, 0, 0, 0, 980},
		{"Toplam", "", "", "", "", "", "", "", "", 41000},
		{"Bu liste bilgi amaçlıdır."},
	})
}

func byNumber(list []ListMakbuz) map[string]ListMakbuz {
	out := map[string]ListMakbuz{}
	for _, mk := range list {
		out[mk.Number] = mk
	}
	return out
}

// deductionsOf adds a makbuz's line deductions: the fiş books them, and
// they must be gross − net (posting refuses the makbuz otherwise).
func deductionsOf(inv model.Invoice) decimal.Decimal {
	var s decimal.Decimal
	for _, it := range inv.Items {
		for _, b := range it.TaxBreakdowns {
			s = s.Add(decOrZero(b.TaxAmount))
		}
	}
	return s
}

func TestMapMustahsilListPortalExport(t *testing.T) {
	list, err := MapMustahsilList(portalList(t), Options{OwnTaxID: ownVKN})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 6 {
		t.Fatalf("makbuzlar = %d, want 6: %+v", len(list), list)
	}
	got := byNumber(list)

	// Two rows, one makbuz.
	mk := got["MM12026000000101"]
	if mk.Result == nil || len(mk.Rows) != 2 || mk.Rows[0] != 5 || mk.Rows[1] != 6 {
		t.Fatalf("101: %+v", mk)
	}
	if len(mk.Result.Warnings) != 0 {
		t.Fatalf("101 warnings: %v", codes(mk.Result.Warnings))
	}
	inv := mk.Result.Invoice
	if inv.DocumentClass != DocumentClassMustahsil || inv.Direction != model.DirectionIncoming || inv.Type != model.TypeAlis ||
		inv.CaptureMethod != model.CaptureExcelImport || inv.TypeCodeRaw != MustahsilTypeCode {
		t.Fatalf("101 class / direction / type / capture = %s / %s / %s / %s", inv.DocumentClass, inv.Direction, inv.Type, inv.CaptureMethod)
	}
	if inv.UUID != "" || inv.SourceID != "excel:MM12026000000101|10000000146|2026-11-05" || inv.Period != "2026-11" {
		t.Fatalf("101 uuid / source id / period = %q / %q / %q", inv.UUID, inv.SourceID, inv.Period)
	}
	if inv.Counterparty.IdentityNumber != "10000000146" || inv.Counterparty.Name != "Deneme Üretici" || inv.Counterparty.LegalType != "individual" {
		t.Fatalf("101 producer = %+v", inv.Counterparty)
	}
	a := inv.Amounts
	eq(t, "101 gross", a.TaxExclusiveAmount, "14000")
	eq(t, "101 total", a.TaxInclusiveAmount, "14000")
	eq(t, "101 stopaj", a.IncomeTaxWithholdingAmount, "280")
	eq(t, "101 net", a.PayableAmount, "13692")
	eq(t, "101 deductions", deductionsOf(inv), "308")
	if inv.IncomeTaxWithholdingRate == nil || !inv.IncomeTaxWithholdingRate.Equal(d("2")) {
		t.Fatalf("101 stopaj rate = %v", inv.IncomeTaxWithholdingRate)
	}
	if len(inv.Items) != 2 {
		t.Fatalf("101 items = %d", len(inv.Items))
	}
	it := inv.Items[0]
	if it.Name != "Buğday" || it.UnitCode != "KGM" || it.LineNo != 1 {
		t.Fatalf("101 line 1 = %+v", it)
	}
	eq(t, "101 line 1 quantity", it.Quantity, "1000")
	eq(t, "101 line 1 price", it.UnitPrice, "10")
	eq(t, "101 line 1 gross", it.TaxExclusiveAmount, "10000")
	eq(t, "101 line 1 stopaj", it.IncomeTaxWithholdingAmount, "200")
	// Zero deductions (SGK, mera fonu) leave no breakdown.
	if len(it.TaxBreakdowns) != 2 || it.TaxBreakdowns[0].TaxTypeCode != "0003" || it.TaxBreakdowns[0].Percent != "2" ||
		it.TaxBreakdowns[1].TaxTypeCode != "8001" || it.TaxBreakdowns[1].TaxAmount != "20.00" {
		t.Fatalf("101 line 1 deductions = %+v", it.TaxBreakdowns)
	}

	// TR-formatted text, an Excel serial date, a VKN, every deduction.
	mk = got["MM12026000000102"]
	if mk.Result == nil {
		t.Fatalf("102: %+v", mk)
	}
	inv = mk.Result.Invoice
	if !inv.IssueDate.Equal(time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("102 date = %s", inv.IssueDate)
	}
	if inv.Counterparty.TaxNumber != "1234567890" || inv.Counterparty.LegalType != "corporate" {
		t.Fatalf("102 producer = %+v", inv.Counterparty)
	}
	eq(t, "102 gross", inv.Amounts.TaxExclusiveAmount, "25500")
	eq(t, "102 stopaj", inv.Amounts.IncomeTaxWithholdingAmount, "510")
	eq(t, "102 net", inv.Amounts.PayableAmount, "24658.5")
	eq(t, "102 deductions", deductionsOf(inv), "841.5")
	bs := inv.Items[0].TaxBreakdowns
	if len(bs) != 4 || bs[0].Percent != "2" || bs[1].Name != "SGK / Bağ-Kur prim kesintisi" ||
		bs[2].TaxTypeCode != "8001" || bs[3].TaxTypeCode != "9040" || bs[3].TaxAmount != "25.50" {
		t.Fatalf("102 deductions = %+v", bs)
	}

	// Bad rows: each is reported with its row and why.
	for number, want := range map[string]struct {
		row  int
		code string
	}{
		"MM12026000000103": {8, ListRowDate},
		"MM12026000000104": {9, ListRowProducer},
		"":                 {10, ListRowNumber},
		"MM12026000000105": {11, ListRowAmount},
	} {
		mk := got[number]
		if mk.Result != nil || mk.Code != want.code || len(mk.Rows) != 1 || mk.Rows[0] != want.row {
			t.Fatalf("%q: %+v, want row %d %s", number, mk, want.row, want.code)
		}
	}
}

func TestMapMustahsilListFewColumnsAndConflict(t *testing.T) {
	data := listXLSX(t, [][]any{
		{"Belge No", "Tarih", "Müstahsil Adı", "TC Kimlik No", "Ürün", "Tutar", "Stopaj", "Ödenecek Tutar"},
		// No column for the other deductions: what the net leaves out is
		// one "other" deduction.
		{"MM1", "05.11.2026", "Deneme Üretici", "10000000146", "Buğday", 1000, 20, 978},
		{"MM2", "05.11.2026", "Deneme Üretici", "10000000146", "Arpa", 1000, 20, 980},
		{"MM2", "06.11.2026", "Deneme Üretici", "10000000146", "Arpa", 1000, 20, 980},
	})
	list, err := MapMustahsilList(data, Options{OwnTaxID: ownVKN})
	if err != nil {
		t.Fatal(err)
	}
	got := byNumber(list)
	mk := got["MM1"]
	if mk.Result == nil || len(mk.Result.Warnings) != 0 {
		t.Fatalf("MM1: %+v", mk)
	}
	inv := mk.Result.Invoice
	eq(t, "MM1 net", inv.Amounts.PayableAmount, "978")
	eq(t, "MM1 deductions", deductionsOf(inv), "22")
	bs := inv.Items[0].TaxBreakdowns
	if len(bs) != 2 || bs[1].Name != "Diğer kesintiler" || bs[1].TaxAmount != "2.00" || bs[1].TaxTypeCode != "" {
		t.Fatalf("MM1 deductions = %+v", bs)
	}
	// One makbuz number on two dates: not read at all.
	mk = got["MM2"]
	if mk.Result != nil || mk.Code != ListRowConflict || len(mk.Rows) != 2 {
		t.Fatalf("MM2: %+v", mk)
	}
}

func TestMapMustahsilListNotAList(t *testing.T) {
	data := listXLSX(t, [][]any{
		{"Hesap Kodu", "Hesap Adı", "Borç", "Alacak"},
		{"100", "Kasa", 1000, 0},
	})
	if _, err := MapMustahsilList(data, Options{OwnTaxID: ownVKN}); !errors.Is(err, ErrNoListHeader) {
		t.Fatalf("err = %v, want ErrNoListHeader", err)
	}
	if _, err := MapMustahsilList(portalList(t), Options{}); !errors.Is(err, ErrNoOwnTaxID) {
		t.Fatalf("no own tax id: err = %v", err)
	}
}

func TestIsWorkbook(t *testing.T) {
	if !IsWorkbook(portalList(t)) {
		t.Fatal("xlsx is a workbook")
	}
	xml := fixture(t, "e-mustahsil.xml")
	if IsWorkbook(xml) {
		t.Fatal("XML is not a workbook")
	}
}

func TestListHeaderSynonyms(t *testing.T) {
	for h, want := range map[string]listField{
		"Makbuz No":                             lfNumber,
		"MAKBUZ NUMARASI":                       lfNumber,
		"Belge No":                              lfNumber,
		"Sıra No":                               lfNone,
		"Makbuz Tarihi":                         lfDate,
		"Düzenleme Tarihi":                      lfDate,
		"ETTN":                                  lfETTN,
		"Satıcı (Müstahsil) Adı":                lfProducer,
		"Ad Soyad / Unvan":                      lfProducer,
		"Satıcı TCKN/VKN":                       lfTaxID,
		"T.C. Kimlik No":                        lfTaxID,
		"Vergi Kimlik No":                       lfTaxID,
		"Ürün / Mal Cinsi":                      lfProduct,
		"Malın Cinsi":                           lfProduct,
		"Miktar":                                lfQuantity,
		"Birim":                                 lfUnit,
		"Birim Fiyat":                           lfPrice,
		"Brüt Tutar":                            lfGross,
		"Mal Bedeli":                            lfGross,
		"Gelir Vergisi Stopajı":                 lfStopaj,
		"GV Stopajı Tutarı":                     lfStopaj,
		"Stopaj Oranı":                          lfRate,
		"SGK / Bağ-Kur Kesintisi":               lfSocial,
		"Bağkur Primi":                          lfSocial,
		"Borsa / Mera Fonu ve Diğer Kesintiler": lfOther,
		"Toplam Kesinti":                        lfNone,
		"Net Ödenen":                            lfNet,
		"NET TUTAR":                             lfNet,
		"Makbuz Durumu":                         lfStatus,
	} {
		if got := listHeader(h); got != want {
			t.Errorf("%q = %d, want %d", h, got, want)
		}
	}
}
