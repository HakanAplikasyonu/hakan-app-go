package helper

// "Luca ekranlarını tanıt" (keşif) testleri: sahte Luca sayfasında yalnızca
// yapı okunur; değerler, td metinleri, sayılar alınmaz; etiketlerdeki VKN,
// IBAN, e-posta ve tutar maskelenir; çerçeve ağacı ve seçici önerisi çıkar;
// yardımcı hiçbir olay tetiklemez (sahte sunucunun tıklama sayacı 0).

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// discoveryWatch sayfadaki her kullanıcı olayını sahte sunucuya bildirir.
const discoveryWatch = `<script>["click","dblclick","mousedown","mouseup","input","change","focusin","focus","keydown","keyup","submit","reset"].forEach(function(t){document.addEventListener(t,function(){new Image().src="/tik?"+t},true)});</script>`

func (fl *fakeLuca) discoveryPage(w http.ResponseWriter, _ *http.Request) {
	htmlPage(w, discoveryWatch+`<h1>Fiş Aktarımı</h1>
<nav><ul><li><a id="menu-muhasebe" href="/kesif">Muhasebe</a></li><li><a role="menuitem" href="#">Destek: destek@luca.test</a></li></ul></nav>
<form id="aktarim-formu" action="/tik" method="post">
<label for="vkn">Vergi No 1234567890</label><input id="vkn" name="vkn" value="1234567890" oninput="new Image().src='/tik?oninput'">
<label for="iban">IBAN</label><input id="iban" name="iban" value="TR330006100519786457841326">
<input id="eposta" type="email" name="eposta" value="ofis@ornek.com.tr" placeholder="E-posta adresi">
<input id="parola" type="password" name="parola" value="GizliDeger">
<input type="hidden" name="csrf" value="belirtec-degeri">
<select id="fis-tipi" name="fis_tipi"><option>Mahsup</option><option>Açılış</option></select>
<input id="dosya" type="file" name="dosya">
<button id="yukle" type="button" onclick="new Image().src='/tik?yukle'">Yükle</button>
<span class="ikon" onclick="new Image().src='/tik?span'">x</span>
</form>
<table><tr><th>Fiş No</th><th>Tutar 12.345,67</th></tr>
<tr><td>Fiş 9876</td><td>1.250,00</td><td><a href="#" class="satir-sil">Sil 5555555555</a></td></tr></table>
<div><button class="btn">Kaydet</button></div><div><button class="btn">Kaydet</button></div>
<iframe id="icerik" name="icerik" src="/kesif/cerceve;jsessionid=ABC123?firma=1234567890"></iframe>`)
}

func (fl *fakeLuca) discoveryFrame(w http.ResponseWriter, _ *http.Request) {
	htmlPage(w, discoveryWatch+`<h2>Fiş Listesi</h2><input id="fis-no" name="fis_no" value="000123"><button id="listele" type="button">Listele</button>`)
}

func (fl *fakeLuca) clickCount() []string {
	fl.mu.Lock()
	defer fl.mu.Unlock()
	return append([]string{}, fl.clicks...)
}

// userNavigate kullanıcının yardımcı pencerede bir ekrana gitmesi.
func userNavigate(t *testing.T, h *Helper, u string) {
	t.Helper()
	h.mu.Lock()
	tab := h.tab
	h.mu.Unlock()
	if tab == nil {
		t.Fatal("tarayıcı açık değil")
	}
	ctx, cancel := context.WithTimeout(tab, 10*time.Second)
	defer cancel()
	if err := chromedp.Do(ctx, chromedp.Navigate(u)); err != nil {
		t.Fatal(err)
	}
}

// captureWhenReady çerçeve yüklenene kadar okumayı yineler.
func captureWhenReady(ctx context.Context, t *testing.T, h *Helper, step string) Screen {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		sc, err := h.CaptureScreen(ctx, SiteLuca, step)
		if err == nil {
			for _, e := range sc.Elements {
				if e.Frame == "0.0" && e.ID == "listele" {
					return sc
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("ekran okunamadı: %v %+v", err, sc)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func findElement(sc Screen, frame, id string) *ScreenElement {
	for i := range sc.Elements {
		if sc.Elements[i].Frame == frame && sc.Elements[i].ID == id {
			return &sc.Elements[i]
		}
	}
	return nil
}

func TestDiscoveryCaptureStructureOnly(t *testing.T) {
	fl := newFakeLuca(t)
	h := newTestHelper(t, fl, make(chan Event, 64))
	ctx := testCtx(t)
	if err := h.Open(); err != nil {
		t.Fatal(err)
	}
	userNavigate(t, h, fl.srv.URL+"/kesif")
	sc := captureWhenReady(ctx, t, h, "import")

	host := strings.TrimPrefix(fl.srv.URL, "http://")
	if sc.Step != "import" || sc.URLPath != host+"/kesif" || sc.Title != "Sahte Luca" {
		t.Fatalf("ekran = %q %q %q", sc.Step, sc.URLPath, sc.Title)
	}
	rawJSON, err := json.Marshal(sc)
	if err != nil {
		t.Fatal(err)
	}
	// Sunucu adresindeki port numarası denetimi yanıltmasın.
	raw := strings.ReplaceAll(string(rawJSON), host, "SUNUCU")
	for _, leak := range []string{
		"1234567890", "TR33", "6457841326", "ofis@ornek", "destek@luca", "GizliDeger", "belirtec", "csrf",
		"12.345,67", "1.250,00", "9876", "5555555555", "000123", "jsessionid", "ABC123", "firma=", `"value"`,
	} {
		if strings.Contains(raw, leak) {
			t.Errorf("rapor %q içeriyor: %s", leak, raw)
		}
	}

	// Çerçeve ağacı: üst belge ve onun ilk çerçevesi (sorgu ve jsessionid yok).
	if len(sc.Frames) != 2 || sc.Frames[0].Path != "0" || !sc.Frames[0].Accessible {
		t.Fatalf("çerçeveler = %+v", sc.Frames)
	}
	if f := sc.Frames[1]; f.Path != "0.0" || f.Parent != "0" || f.Name != "icerik" || f.ID != "icerik" || f.URLPath != host+"/kesif/cerceve" || !f.Accessible {
		t.Fatalf("iç çerçeve = %+v", f)
	}

	// Seçici önerileri.
	if e := findElement(sc, "0", "yukle"); e == nil || e.Selector != "#yukle" || !e.Unique || e.Text != "Yükle" || e.Tag != "button" {
		t.Fatalf("yükle = %+v", e)
	}
	if e := findElement(sc, "0.0", "listele"); e == nil || e.Selector != "#listele" || !e.Unique || e.Text != "Listele" {
		t.Fatalf("listele = %+v", e)
	}
	if e := findElement(sc, "0.0", "fis-no"); e == nil || e.Name != "fis_no" || e.Text != "" {
		t.Fatalf("fiş no = %+v", e)
	}
	if e := findElement(sc, "0", "fis-tipi"); e == nil || strings.Join(e.Options, ",") != "Mahsup,Açılış" {
		t.Fatalf("fiş tipi = %+v", e)
	}
	if e := findElement(sc, "0", "parola"); e == nil || e.Type != "password" {
		t.Fatalf("parola alanı (yalnızca yapı) = %+v", e)
	}
	if e := findElement(sc, "0", "eposta"); e == nil || e.Placeholder != "E-posta adresi" || e.Type != "email" {
		t.Fatalf("e-posta alanı = %+v", e)
	}
	var save []ScreenElement
	var menu, remove, span bool
	for _, e := range sc.Elements {
		switch {
		case e.Text == "Kaydet":
			save = append(save, e)
		case e.Role == "menuitem":
			menu = e.Text == "Destek: <e-posta>"
		case e.Class == "satir-sil":
			remove = e.Text == ""
		case e.Class == "ikon":
			span = e.Tag == "span" && e.Unique
		}
		if e.Type == "hidden" {
			t.Errorf("gizli alan kaydedildi: %+v", e)
		}
	}
	if len(save) != 2 || !save[0].Unique || !save[1].Unique || save[0].Selector == save[1].Selector {
		t.Fatalf("aynı sınıflı iki düğme ayrı seçici almalı: %+v", save)
	}
	if !menu || !remove || !span {
		t.Fatalf("menü (maskeli) %v, td bağlantısı metinsiz %v, onclick öğesi %v", menu, remove, span)
	}
	labels := map[string]string{}
	for _, l := range sc.Labels {
		labels[l.Tag+":"+l.Text] = l.For
	}
	for _, want := range []string{"label:Vergi No <vkn>", "label:IBAN", "h1:Fiş Aktarımı", "th:Fiş No", "th:Tutar <tutar>", "h2:Fiş Listesi"} {
		if _, ok := labels[want]; !ok {
			t.Errorf("etiket yok: %s (%v)", want, labels)
		}
	}
	if labels["label:Vergi No <vkn>"] != "vkn" {
		t.Errorf("label for = %q", labels["label:Vergi No <vkn>"])
	}

	// Hiçbir tıklama, yazma, odak ya da form gönderimi olmadı.
	time.Sleep(500 * time.Millisecond)
	if clicks := fl.clickCount(); len(clicks) != 0 {
		t.Fatalf("keşif sayfada olay tetikledi: %v", clicks)
	}
}

func TestDiscoveryRefusesNonLucaPage(t *testing.T) {
	fl := newFakeLuca(t)
	h := newTestHelper(t, fl, make(chan Event, 64))
	ctx := testCtx(t)
	if err := h.Open(); err != nil {
		t.Fatal(err)
	}
	userNavigate(t, h, "about:blank")
	if _, err := h.CaptureScreen(ctx, SiteLuca, "home"); !errors.Is(err, ErrNotLuca) {
		t.Fatalf("about:blank: %v", err)
	}
	if _, err := h.CaptureScreen(ctx, SiteLuca, "olmayan"); err == nil {
		t.Fatal("bilinmeyen adım kabul edildi")
	}
	if _, err := h.CaptureScreen(ctx, "gib", "home"); !errors.Is(err, ErrUnknownSite) {
		t.Fatalf("bilinmeyen site: %v", err)
	}
}

// Yer tutucu haritada da çalışır; keşif açıkken görev alınmaz; Gönder ofis
// ucuna gider; dosya çıktısı aynı rapordur; sayfada olay tetiklenmez.
func TestRunnerDiscoverySendAndExport(t *testing.T) {
	fl := newFakeLuca(t)
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	h.Map.Placeholder = true
	api := &fakeAPI{}
	r, _ := newTestRunner(t, h, api, events)
	ctx := testCtx(t)

	if _, err := r.SummarizeDiscovery(); !errors.Is(err, ErrDiscoveryOff) {
		t.Fatalf("keşif kapalıyken özet: %v", err)
	}
	// Tarayıcı önce açılır: keşfin açılış gezinmesi kullanıcının gezinmesiyle
	// yarışmasın (Open açıksa bir şey yapmaz).
	if err := h.Open(); err != nil {
		t.Fatal(err)
	}
	if err := r.StartDiscovery(""); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(30 * time.Second)
	for !h.State().Open {
		if time.Now().After(deadline) {
			t.Fatal("tarayıcı açılmadı")
		}
		time.Sleep(100 * time.Millisecond)
	}
	st := r.Status()
	if st.Discovery == nil || st.Discovery.Site != SiteLuca || len(st.Discovery.Steps) != len(DiscoverySteps) || st.Discovery.Steps[0].Captured {
		t.Fatalf("kontrol listesi = %+v", st.Discovery)
	}
	var keys []string
	for _, s := range st.Discovery.Steps {
		keys = append(keys, s.Key)
	}
	if got := strings.Join(keys, ","); got != "home,company,accounts,import,plan_import,fatura_aktarim,edefter_uyumsuz,edefter_toplu,mizan,bordro,fis_export,fis_export_dialog,logout" {
		t.Fatalf("adımlar = %s", got)
	}
	if _, err := r.SummarizeDiscovery(); !errors.Is(err, ErrDiscoveryEmpty) {
		t.Fatalf("boş özet: %v", err)
	}

	// Adreste sorgu dizesi var: önizlemede ve raporda görünmez.
	userNavigate(t, h, fl.srv.URL+"/kesif?firma=1234567890&oturum=gizli")
	captureWhenReady(ctx, t, h, "import")
	// Önce önizleme: salt okur, kaydetmez.
	prev, err := r.PreviewDiscovery(ctx, "import")
	if err != nil {
		t.Fatal(err)
	}
	if prev.Token == "" || prev.Step != "import" || prev.StepTitle != DiscoverySteps[3].Title || prev.Recapture || prev.DuplicateOf != "" {
		t.Fatalf("önizleme = %+v", prev)
	}
	if !strings.HasSuffix(prev.URLPath, "/kesif") || strings.ContainsAny(prev.URLPath, "?#=") {
		t.Fatalf("önizleme adresi yalnız alan adı + yol olmalı: %q", prev.URLPath)
	}
	if raw, _ := json.Marshal(prev); strings.Contains(string(raw), "1234567890") || strings.Contains(string(raw), "gizli") || strings.Contains(string(raw), "120.01") {
		t.Fatalf("önizlemede değer var: %s", raw)
	}
	if r.Status().Discovery.Steps[3].Captured {
		t.Fatal("önizleme kaydetmemeli")
	}
	if _, err := r.CaptureDiscovery(ctx, "accounts", prev.Token); !errors.Is(err, ErrPreviewStale) {
		t.Fatalf("başka maddenin önizlemesiyle kayıt: %v", err)
	}
	if _, err := r.CaptureDiscovery(ctx, "import", prev.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CaptureDiscovery(ctx, "import", prev.Token); !errors.Is(err, ErrPreviewStale) {
		t.Fatalf("aynı önizleme iki kez kaydedilmemeli: %v", err)
	}
	// Aynı ekran başka maddeye: uyarı; aynı maddeye: yeniden kaydet.
	dup, err := r.PreviewDiscovery(ctx, "accounts")
	if err != nil {
		t.Fatal(err)
	}
	if dup.DuplicateOf != "import" || !strings.Contains(dup.Warning, DiscoverySteps[3].Title) || dup.Recapture {
		t.Fatalf("aynı ekran uyarısı = %+v", dup)
	}
	again, err := r.PreviewDiscovery(ctx, "import")
	if err != nil {
		t.Fatal(err)
	}
	if !again.Recapture || again.DuplicateOf != "" || again.Warning != "" {
		t.Fatalf("aynı maddeye yeniden kayıt = %+v", again)
	}
	if row := r.Status().Discovery.Steps[3]; !row.Captured || row.Elements == 0 || row.Frames != 2 {
		t.Fatalf("adım durumu = %+v", row)
	}

	r.RunOnce(ctx)
	if len(api.openPaths) != 0 || !strings.Contains(r.Status().Note, "tanıtma") {
		t.Fatalf("keşif açıkken görev yoklandı: %v %q", api.openPaths, r.Status().Note)
	}

	sum, err := r.SummarizeDiscovery()
	if err != nil || sum.Screens != 1 || sum.Bytes == 0 || !strings.Contains(sum.Preview, ScreenReportFormat) || strings.Contains(sum.Preview, "1234567890") {
		t.Fatalf("özet = %+v, %v", sum, err)
	}
	if _, err := r.SendDiscovery(ctx); err != nil {
		t.Fatal(err)
	}
	var body struct {
		AgentUUID string       `json:"agent_uuid"`
		Report    ScreenReport `json:"report"`
	}
	lastBody(t, api, screenReportsPath, &body)
	if body.AgentUUID != "ajan-1" || body.Report.Format != ScreenReportFormat || body.Report.Site != SiteLuca || len(body.Report.Screens) != 1 || body.Report.Screens[0].Step != "import" {
		t.Fatalf("gönderilen = %+v", body)
	}
	file, err := r.ExportDiscovery()
	if err != nil {
		t.Fatal(err)
	}
	var fromFile ScreenReport
	if err := json.Unmarshal(file, &fromFile); err != nil || len(fromFile.Screens) != 1 || fromFile.MapVersion != h.Map.Version {
		t.Fatalf("dosya = %s, %v", file, err)
	}

	r.StopDiscovery()
	if r.Status().Discovery != nil {
		t.Fatal("keşif kapanmadı")
	}
	time.Sleep(500 * time.Millisecond)
	if clicks := fl.clickCount(); len(clicks) != 0 {
		t.Fatalf("keşif sayfada olay tetikledi: %v", clicks)
	}
}

func TestCleanURLPath(t *testing.T) {
	for in, want := range map[string]string{
		"https://agiris.luca.com.tr/LUCASSO/giris.erp;jsessionid=AbC!-231647142?x=1#y": "agiris.luca.com.tr/LUCASSO/giris.erp",
		"https://a.luca.com.tr/LUCA/fis.erp;JSESSIONID=zz/alt?firma=1234567890":        "a.luca.com.tr/LUCA/fis.erp/alt",
		"https://a.luca.com.tr/firma/1234567890/kart":                                  "a.luca.com.tr/firma/#/kart",
		"about:blank": "about:",
		"":            "",
	} {
		if got := cleanURLPath(in); got != want {
			t.Errorf("cleanURLPath(%q) = %q, istenen %q", in, got, want)
		}
	}
	if got := discLabel("Toplam 12 kayıt · 1.250,00 TL · TR33 0006 1005 1978 6457 8413 26"); got != "Toplam # kayıt · <tutar> TL · <iban>" {
		t.Errorf("discLabel = %q", got)
	}
	// SGK işyeri sicil numarası (23 hane; bitişik ya da gruplu).
	for in, want := range map[string]string{
		"İşyeri Sicil No 12345678901234567890123":      "İşyeri Sicil No <sicil>",
		"Sicil:  46201 0101 1234567 034 1234 · Merkez": "Sicil: <sicil> · Merkez",
		"Sicil 4.6201.01.01.1234567.034.12.34":         "Sicil <sicil>",
	} {
		if got := discLabel(in); got != want {
			t.Errorf("discLabel(%q) = %q, istenen %q", in, got, want)
		}
	}
	if got := discAttr("isyeri-12345678901234567890123", maxDiscAttr); got != "isyeri-<sicil>" {
		t.Errorf("discAttr sicil = %q", got)
	}
}
