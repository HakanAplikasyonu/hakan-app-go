package guide

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/helper"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/sampleluca"
)

// "Raporu kopyala" (#1036) panoya yalnız yapıyı yazar: gösterinin adı ve
// düğme düğme adım adları (ui-react/src/live/guideReport.ts). Arayüz
// sonucun durum ve adım adı dışındaki alanlarını (görülen, ileti) rapora
// koymaz; bu alanların ekran yazısı taşımaması burada denetlenir.

// reportFields kopyalanan rapora giren, sidecar'dan gelen alanlar.
func reportFields(d Status) []string {
	out := []string{d.Title}
	if d.Result != nil {
		for _, it := range d.Result.Items {
			out = append(out, it.Title, it.Field, it.Kind, it.State)
		}
	}
	return out
}

var (
	// Vergi no / TC kimlik no biçiminde sayı ve tutar biçiminde sayı.
	reportTaxID  = regexp.MustCompile(`\d{10,11}`)
	reportAmount = regexp.MustCompile(`\d{1,3}(\.\d{3})*,\d{2}|\d+[.,]\d{2}\b`)
)

// screenValues örnek Luca'nın ekranında görünen uydurma değerler: firma
// adları ve numaraları, giriş bilgisi, aktarılan dosyanın hesap adları.
func screenValues() []string {
	out := []string{sampleluca.Password, sampleluca.CustomerNo}
	for _, c := range sampleluca.Companies {
		out = append(out, c.Name, c.VKN)
	}
	_, data, _ := sampleluca.VoucherFile()
	for i, line := range strings.Split(strings.TrimSpace(string(data)), "\r\n") {
		if cols := strings.Split(line, ";"); i > 0 && len(cols) > 3 && len(cols[3]) > 3 {
			out = append(out, cols[3])
		}
	}
	return out
}

// screenDataIn rapor alanında ekrandan gelmiş olabilecek ilk değer ("": yok).
func screenDataIn(s string) string {
	if m := reportTaxID.FindString(s); m != "" {
		return m
	}
	if m := reportAmount.FindString(s); m != "" {
		return m
	}
	for _, v := range screenValues() {
		if strings.Contains(s, v) {
			return v
		}
	}
	return ""
}

// reportLeaks kopyalanan rapor alanlarındaki ekran yazıları.
func reportLeaks(d Status) []string {
	var out []string
	for _, f := range reportFields(d) {
		if v := screenDataIn(f); v != "" {
			out = append(out, fmt.Sprintf("%q (%q)", v, f))
		}
	}
	return out
}

// reportClean biten gösterinin kopyalanan rapor alanları ekran yazısı taşımaz.
func reportClean(t *testing.T, d Status) {
	t.Helper()
	if d.Result == nil || len(d.Result.Items) == 0 {
		t.Errorf("raporun adımı yok: %+v", d)
		return
	}
	for _, l := range reportLeaks(d) {
		t.Errorf("kopyalanan raporda ekran yazısı: %s", l)
	}
}

// Denetimin kendisi: ekrandan gelen firma adı, vergi no, tutar ve hesap adı
// yakalanır; adım adları ve alan adları geçer.
func TestReportFieldsHaveNoScreenData(t *testing.T) {
	for _, bad := range []string{
		sampleluca.Taxpayer.Name, "Firma: " + sampleluca.Companies[0].Name, "VKN " + sampleluca.Taxpayer.VKN, "12345678950",
		"Toplam 1.200,00", "600,00 TL", "Uydurma satıcı", sampleluca.Password,
	} {
		if screenDataIn(bad) == "" {
			t.Errorf("yakalanmadı: %q", bad)
		}
	}
	for _, lang := range []string{"tr", "en"} {
		for k, v := range LoadTexts(lang) {
			if x := screenDataIn(v.Title); x != "" {
				t.Errorf("%s %s başlığı ekran yazısı sanılıyor: %q", lang, k, x)
			}
		}
	}
	var keys []string
	for _, s := range Scenarios {
		keys = append(keys, s.Plan...)
	}
	for _, p := range Parts {
		keys = append(keys, p.plan...)
	}
	for _, k := range keys {
		if x := screenDataIn(k); x != "" {
			t.Errorf("adım anahtarı ekran yazısı sanılıyor: %s (%q)", k, x)
		}
	}
	// Ekrandan bir değer adım adına sızarsa rapor denetimi kırılır.
	leaked := Status{Title: "Yanlış firmada dur", Result: &Result{Items: []helper.ShowItem{
		{Field: "company.header", Kind: helper.ActSee, Title: sampleluca.Companies[0].Name, State: helper.StepStopped},
	}}}
	if len(reportLeaks(leaked)) != 1 {
		t.Error("sızan firma adı rapor denetiminden geçti")
	}
}
