package gateway

// Testler gerçek Luca'da görülen yanıt BİÇİMLERİYLE çalışır; içerik uydurmadır.

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	firmA, perA25, perA26 = "100000001", "20000001", "20000002"
	firmB, perB26         = "100000002", "20000003"
	vknA, vknB            = "1111111111", "2222222222"
)

type page struct {
	company, period string
	begun           bool
	busy            error
	switches        int
	calls           []string
	stuck           bool   // "Tamam" işe yaramıyor
	moveAfter       string // bu yoldan sonra kullanıcı başka şirkete geçer
	override        map[string]string
	forms           map[string]map[string]any
	last            string
	polls           int
	vouchers        int
	pageSize        int
	total           int
}

func newPage() *page {
	return &page{company: firmA, period: perA26, override: map[string]string{}, forms: map[string]map[string]any{}, vouchers: 3, pageSize: 10000, total: 4}
}

func (p *page) Begin(context.Context) (func(), error) {
	if p.begun {
		panic("iç içe işlem")
	}
	if p.busy != nil {
		return nil, p.busy
	}
	p.begun = true
	return func() { p.begun = false }, nil
}

func (p *page) Firms(context.Context) ([][]string, error) {
	return [][]string{
		{"0", "", "0", ""},
		{firmA, "ÖRNEK A", "1", "", "", perA25, "01/01/2025", "31/12/2025", "1", perA26, "01/01/2026", "31/12/2026", "1"},
		{firmB, "ÖRNEK B", "2", "", "", perB26, "01/01/2026", "31/12/2026", "2"},
	}, nil
}

func (p *page) Switch(_ context.Context, c, d string) error {
	p.switches++
	if !p.stuck {
		p.company, p.period = c, d
	}
	return nil
}

func (p *page) identity() string {
	vkn, year, class := vknA, "2026", "1"
	if p.company == firmB {
		vkn, class = vknB, "2"
	}
	if p.period == perA25 {
		year = "2025"
	}
	return fmt.Sprintf(`<html><script>var __SESSION = {"CARI_DONEM_BAS": "01/01/%[1]s","DONEM_BAS": "01/01/%[1]s","DONEM_BIT": "31/12/%[1]s","KULLANICI_HAK": "0","DONEM_ID": "%[2]s","SIRKET_ID": "%[3]s","SINIF": "%[4]s"}</script>
<p>Şu an <b>ÖRNEK SANAYİ A.Ş.</b> şirketinin <b><NOBR>01/01/%[1]s-31/12/%[1]s</nobr></b> döneminde çalışıyorsunuz! Vergi No: <b>%[5]s</b>`, year, p.period, p.company, class, vkn)
}

func (p *page) Fetch(_ context.Context, r Request) (Response, error) {
	path := pathOnly(r.Path)
	p.calls = append(p.calls, path)
	defer func() {
		if p.moveAfter == path {
			p.company, p.period = firmB, perB26
		}
	}()
	ok := func(body, ct string) (Response, error) {
		return Response{Status: 200, ContentType: ct, Body: []byte(body)}, nil
	}
	if o, has := p.override[path]; has {
		return ok(o, "text/html; charset=UTF-8")
	}
	form, _ := url.ParseQuery(r.Body)
	switch path {
	case IdentityPath:
		return ok(p.identity(), "text/html; charset=UTF-8")
	case "genel/donem_getir.jq":
		return ok(fmt.Sprintf(`{"sirket_id":%s,"donem_id":%s,"donem":2026,"kisa_ad":"ÖRNEK"}`, p.company, p.period), typeJSON)
	case "jasper.jq":
		var in struct{ Form, Donem, Donem_id string }
		if err := json.Unmarshal([]byte(r.Body), &in); err != nil {
			return Response{}, err
		}
		f := map[string]any{}
		if err := json.Unmarshal([]byte(in.Form), &f); err != nil {
			return Response{}, err
		}
		p.last = fmt.Sprint(f["tur"])
		p.forms[p.last], p.polls = f, 0
		return ok(`{"success":"Rapor talebi başarıyla alındı."}`, typeJSON)
	case "genel/rapor_takip.jq":
		if p.polls++; p.polls < 2 {
			return ok(`{"durum":100,"durumAciklama":"Rapor oluşturuluyor."}`, typeJSON)
		}
		return ok(`{"durum":150,"durumAciklama":"Rapor başarılı bir şekilde oluşturuldu."}`, typeJSON)
	case "genel/rapor_indir.jq":
		return ok(string(xlsx(p.report())), "application/xlsx")
	case "muhasebe/hesap_plani_listesi.jq":
		return ok(fmt.Sprintf(`{"totalRecords":%d,"value":[]}`, p.total), typeJSON)
	case "listFisParametreAction.do":
		n, _ := strconv.Atoi(form.Get("sayfaNo"))
		var b strings.Builder
		from := (n - 1) * p.pageSize
		count := max(0, min(p.pageSize, p.vouchers-from))
		for i := from + 1; i <= from+count; i++ {
			fmt.Fprintf(&b, "<input type=\"checkbox\" class=\"spacekey-toggle-checked fis-sec-check\" name=\"C_FIS_ID\" value='%d' fis_kodu='' fis_aciklama='Örnek &amp; açıklama' fis_tarihi='31/10/2026' fis_durum='1' fis_tipi='3' fis_id='%d' fis_no='%05d' dengeli='1' fis_kategori='10' />", i, i, i)
		}
		fmt.Fprintf(&b, `<input type="hidden" name="sayfaBasinaKayitSayisi" value="%d"><input type="hidden" name="sayfadakiKayitSayisi" value="%d">`, p.pageSize, count)
		return ok(b.String(), "text/html; charset=UTF-8")
	case "muhasebe/fis_getir.jq":
		_, q, _ := strings.Cut(r.Path, "?")
		v, _ := url.ParseQuery(q)
		return ok(`{"fis_id":`+v.Get("fis_id")+`,"fis_no":"00001","unique_id":"u1"}`, typeJSON)
	case "muhasebe/fis_detay_listesi.jq":
		return ok(`[{"hesap_kodu":"100.01","hesap_adi":"KASA","borc":1234567890123.45,"alacak":0}]`, typeJSON)
	}
	return ok(`{"error":"jq_x query tanımlı değil."}`, typeJSON)
}

func (p *page) report() [][]string {
	f := p.forms[p.last]
	switch p.last {
	case "hesap_plani_listesi":
		return [][]string{{}, {" HESAP KODU", "HESAP ADI", "DÖVİZ KODU", "HESAP TİPİ", "BORÇ", "ALACAK"},
			{"1", "DÖNEN VARLIKLAR", "TL", "Ana"}, {"100", "KASA", "TL", "Ana"}, {"100.01", "MERKEZ KASA", "TL", "Alt"}, {"320.01", "ÖRNEK SATICI", "TL", "Alt"}}
	case "cari_hesap_plani_listesi":
		rows := [][]string{{"#", "HESAP KODU", "HESAP ADI", "KDV HESAP KODU", "KDV ORANI", "CARİ HESAP KODU", "VERGİ NO", "VERGİ DAİRESİ", "T.C KİMLİK NUMARASI"}}
		if f["HKTEKSECILI"] == "3" {
			rows = append(rows, []string{"1", "320.01", "ÖRNEK SATICI", "", "", "", "3333333333", "ÖRNEK VD", ""})
		}
		return rows
	case "mizan":
		return [][]string{{"MİZAN"}, {"ÖRNEK"}, {"Dönem :", "01/01/2026-31/12/2026"}, {"Tarih Aralığı :", fmt.Sprint(f["tarih_ilk"], "-", f["tarih_son"])}, {},
			{"HESAP KODU", "HESAP ADI", "BORÇ", "ALACAK", "BORÇ BAKİYESİ", "ALACAK BAKİYESİ", ""},
			{"100", "KASA", "1500.5", "500", "1000.5", ""}, {"GENEL TOPLAM :", "", "1500.5", "500", "", ""}}
	}
	return nil
}

// xlsx Luca'nınki gibi sharedStrings'li küçük çalışma kitabı.
func xlsx(rows [][]string) []byte {
	var shared, sheet bytes.Buffer
	n := 0
	for i, r := range rows {
		fmt.Fprintf(&sheet, `<row r="%d">`, i+1)
		for j, v := range r {
			if v == "" {
				continue
			}
			ref := string(rune('A'+j)) + strconv.Itoa(i+1)
			if _, err := strconv.ParseFloat(v, 64); err == nil && strings.Contains(v, ".") && j > 1 {
				fmt.Fprintf(&sheet, `<c r="%s"><v>%s</v></c>`, ref, v)
				continue
			}
			fmt.Fprintf(&sheet, `<c r="%s" t="s"><v>%d</v></c>`, ref, n)
			shared.WriteString("<si><t>")
			_ = xml.EscapeText(&shared, []byte(v))
			shared.WriteString("</t></si>")
			n++
		}
		sheet.WriteString("</row>")
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for name, body := range map[string]string{
		"xl/sharedStrings.xml":     "<sst>" + shared.String() + "</sst>",
		"xl/worksheets/sheet1.xml": "<worksheet><sheetData>" + sheet.String() + "</sheetData></worksheet>",
	} {
		w, _ := z.Create(name)
		_, _ = w.Write([]byte(body))
	}
	_ = z.Close()
	return out.Bytes()
}

func client(p *page) *Client { return &Client{Page: p, Wait: time.Millisecond} }

var tgtA = Target{CompanyID: firmA, PeriodID: perA26, TaxID: vknA}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if CodeOf(err) != code {
		t.Fatalf("hata kodu %q bekleniyordu, gelen: %v", code, err)
	}
}

func TestCompaniesReadsEveryPeriod(t *testing.T) {
	got, err := client(newPage()).Companies(t.Context())
	if err != nil || len(got) != 2 || len(got[0].Periods) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	if p := got[0].Periods[0]; p != (Period{ID: perA25, Start: "2025-01-01", End: "2025-12-31", Ledger: "bilanco"}) {
		t.Fatalf("%+v", p)
	}
	if got[1].Periods[0].Ledger != "isletme" {
		t.Fatalf("%+v", got[1])
	}
}

func TestReadsOnlyFromTheRequestedCompany(t *testing.T) {
	t.Run("aynı şirkette geçiş yapılmaz", func(t *testing.T) {
		p := newPage()
		got, err := client(p).TrialBalance(t.Context(), tgtA, Range{})
		if err != nil || p.switches != 0 {
			t.Fatalf("%v geçiş=%d", err, p.switches)
		}
		want := BalanceRow{Code: "100", Name: "KASA", Debit: "1500.50", Credit: "500.00", DebitBalance: "1000.50", CreditBalance: "0.00"}
		if len(got) != 1 || got[0] != want {
			t.Fatalf("%+v", got)
		}
	})
	t.Run("başka şirkete geçer ve doğrular", func(t *testing.T) {
		p := newPage()
		if _, err := client(p).Vouchers(t.Context(), Target{CompanyID: firmB, PeriodID: perB26, TaxID: vknB}, VoucherQuery{}); err != nil || p.switches != 1 {
			t.Fatalf("%v geçiş=%d", err, p.switches)
		}
	})
	t.Run("geçiş olmadıysa veri okunmaz", func(t *testing.T) {
		p := newPage()
		p.stuck = true
		_, err := client(p).Vouchers(t.Context(), Target{CompanyID: firmB, PeriodID: perB26}, VoucherQuery{})
		wantCode(t, err, CodeCompanyMismatch)
		for _, c := range p.calls {
			if c == "listFisParametreAction.do" {
				t.Fatal("yanlış şirketten fiş okundu")
			}
		}
	})
	t.Run("vergi no tutmazsa veri okunmaz", func(t *testing.T) {
		tg := tgtA
		tg.TaxID = vknB
		_, err := client(newPage()).Accounts(t.Context(), tg)
		wantCode(t, err, CodeCompanyMismatch)
	})
	t.Run("okurken şirket değişirse sonuç atılır", func(t *testing.T) {
		p := newPage()
		p.moveAfter = "listFisParametreAction.do"
		_, err := client(p).Vouchers(t.Context(), tgtA, VoucherQuery{})
		wantCode(t, err, CodeCompanyMismatch)
	})
	t.Run("olmayan dönem", func(t *testing.T) {
		_, err := client(newPage()).Vouchers(t.Context(), Target{CompanyID: firmB, PeriodID: perA25}, VoucherQuery{})
		wantCode(t, err, CodePeriodNotFound)
	})
}

func TestAccounts(t *testing.T) {
	got, err := client(newPage()).Accounts(t.Context(), tgtA)
	if err != nil || len(got) != 4 {
		t.Fatalf("%+v %v", got, err)
	}
	if got[0].Leaf || !got[2].Leaf || got[3].VKN != "3333333333" || got[3].TaxOffice != "ÖRNEK VD" {
		t.Fatalf("%+v", got)
	}
	p := newPage()
	p.total = 5
	_, err = client(p).Accounts(t.Context(), tgtA)
	wantCode(t, err, CodeIncomplete)
}

func TestVouchersPaging(t *testing.T) {
	p := newPage()
	p.vouchers, p.pageSize = 5, 2
	got, err := client(p).Vouchers(t.Context(), tgtA, VoucherQuery{})
	if err != nil || len(got) != 5 {
		t.Fatalf("%d %v", len(got), err)
	}
	want := Voucher{ID: "1", No: "00001", Date: "2026-10-31", Type: "3", Category: "10", Description: "Örnek & açıklama", Balanced: true, Active: true}
	if got[0] != want {
		t.Fatalf("%+v", got[0])
	}
	// Son sayfa tam doluysa boş sayfa listeyi bitirir.
	p = newPage()
	p.vouchers, p.pageSize = 4, 2
	if got, err = client(p).Vouchers(t.Context(), tgtA, VoucherQuery{}); err != nil || len(got) != 4 {
		t.Fatalf("%d %v", len(got), err)
	}
	// Luca 3 kayıt diyor, satırlar okunamadı: "fiş yok" sanılmaz.
	p = newPage()
	p.override["listFisParametreAction.do"] = `<input type="hidden" name="sayfaBasinaKayitSayisi" value="10000"><input type="hidden" name="sayfadakiKayitSayisi" value="3">`
	_, err = client(p).Vouchers(t.Context(), tgtA, VoucherQuery{})
	wantCode(t, err, CodeIncomplete)
	p.override["listFisParametreAction.do"] = `<html>değişmiş ekran</html>`
	_, err = client(p).Vouchers(t.Context(), tgtA, VoucherQuery{})
	wantCode(t, err, CodeUnexpected)
}

func TestVoucherKeepsExactAmounts(t *testing.T) {
	d, err := client(newPage()).Voucher(t.Context(), tgtA, "7")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(d)
	if !strings.Contains(string(b), `"borc":1234567890123.45`) {
		t.Fatalf("tutar yuvarlandı: %s", b)
	}
}

func TestLucaRefusals(t *testing.T) {
	for _, tc := range []struct{ body, code string }{
		{`<html><h1>LUCA HATA</h1>Bu modülü sadece Admin kullanıcıları kullanabilir.</html>`, CodeAdminOnly},
		{`<html><h1>ERİŞİM ENGELLENDİ</h1>Bu işlemi yapmaya yetkiniz yok veya çalışma saatleriniz kısıtlanmış.</html>`, CodeNotPermitted},
		{`<html><form name="girisForm"></form></html>`, CodeLoginRequired},
	} {
		p := newPage()
		p.override["listFisParametreAction.do"] = tc.body
		_, err := client(p).Vouchers(t.Context(), tgtA, VoucherQuery{})
		wantCode(t, err, tc.code)
	}
	p := newPage()
	p.override["jasper.jq"] = `{"error":"Rapor <b>alınamadı</b>."}`
	_, err := client(p).TrialBalance(t.Context(), tgtA, Range{})
	wantCode(t, err, CodeRejected)
	var ge *Error
	if !errors.As(err, &ge) || ge.Detail != "Rapor alınamadı ." && ge.Detail != "Rapor alınamadı." {
		t.Fatalf("%q", ge.Detail)
	}
	p = newPage()
	p.override["genel/rapor_takip.jq"] = `{"durum":999,"durumAciklama":"Hata"}`
	_, err = client(p).TrialBalance(t.Context(), tgtA, Range{})
	wantCode(t, err, CodeReportFailed)
}

// Gerçek Luca'nın oturum bitince verdiği iki yanıt. Servis yanıtı geçerli bir
// JSON nesnesidir: tanınmazsa "hesap planı boş" gibi yanlış veri çıkar.
const (
	endedService = `{"online": "ok", "session": "err", "kullanici_id": null, "musteri_id": null}`
	endedScreen  = "<HTML><HEAD>\n<script type=\"text/javascript\">\ntop.location = \"giris.do\";\n</script></HEAD><BODY></BODY></HTML>"
)

func TestEndedSessionIsNotEmptyData(t *testing.T) {
	calls := map[string]func(c *Client) error{
		"accounts": func(c *Client) error { _, err := c.Accounts(t.Context(), tgtA); return err },
		"balance":  func(c *Client) error { _, err := c.TrialBalance(t.Context(), tgtA, Range{}); return err },
		"list":     func(c *Client) error { _, err := c.Vouchers(t.Context(), tgtA, VoucherQuery{}); return err },
		"voucher":  func(c *Client) error { _, err := c.Voucher(t.Context(), tgtA, "7"); return err },
		"active":   func(c *Client) error { _, err := c.Active(t.Context()); return err },
	}
	paths := []string{IdentityPath, "genel/donem_getir.jq", "muhasebe/hesap_plani_listesi.jq", "jasper.jq", "genel/rapor_takip.jq",
		"genel/rapor_indir.jq", "listFisParametreAction.do", "muhasebe/fis_getir.jq", "muhasebe/fis_detay_listesi.jq"}
	for name, call := range calls {
		// Hiçbir şey açık değilken.
		p := newPage()
		for _, path := range paths {
			body := endedService
			if strings.HasSuffix(path, ".do") {
				body = endedScreen
			}
			p.override[path] = body
		}
		if err := call(client(p)); CodeOf(err) != CodeLoginRequired {
			t.Errorf("%s: %v", name, err)
		}
		// Oturum işin ortasında bitince: hangi adımda olursa olsun aynı kod.
		for _, path := range paths {
			p := newPage()
			p.override[path] = endedService
			if err := call(client(p)); err != nil && CodeOf(err) != CodeLoginRequired {
				t.Errorf("%s, %s: %v", name, path, err)
			}
		}
	}
}

func TestSessionEnded(t *testing.T) {
	for body, want := range map[string]bool{
		endedService: true,
		endedScreen:  true,
		`{"online":"ok","session":"ok","kullanici_id":1}`: false,
		`{"value":[{"ad":"session","session":"err"}]}`:    false,
		`[]`: false,
		`<script>location = "musteriBilgileri.do"</script>`: false,
		endedScreen + strings.Repeat("x", 5000):             false,
	} {
		if got := SessionEnded(Response{Status: 200, Body: []byte(body)}); got != want {
			t.Errorf("%.60s: %v", body, got)
		}
	}
}

func TestRangeStaysInPeriod(t *testing.T) {
	for _, r := range []Range{{From: "2025-12-31"}, {To: "2027-01-01"}, {From: "2026-05-01", To: "2026-04-01"}, {From: "01/01/2026"}} {
		_, err := client(newPage()).TrialBalance(t.Context(), tgtA, r)
		wantCode(t, err, CodeInvalidParams)
	}
}
