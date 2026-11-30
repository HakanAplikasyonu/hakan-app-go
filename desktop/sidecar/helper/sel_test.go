package helper

// Şema 2 seçici dili (sel.go): çerçeve içi arama, yazıyla seçme, yedek
// seçici; açılır pencere kapatma, seçim kutusu ve çerçevedeki dosya alanı.
// Sahte sayfa klasik Luca gibi çerçevelidir; değerler uydurmadır.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

func TestPlainSelector(t *testing.T) {
	for sel, plain := range map[string]bool{
		"input[name='x']":               true,
		"#a, #b":                        true,
		"#a || #b":                      false,
		"#frm3 >> input":                false,
		"button:text('Yükle')":          false,
		"div > span":                    true,
		"#frm3 >> button:text('Rapor')": false,
	} {
		if plainSelector(sel) != plain {
			t.Errorf("%q: plain = %v", sel, !plain)
		}
	}
	if got := jsEl("#a"); got != `document.querySelector("#a")` {
		t.Errorf("düz seçici eskisi gibi aranmalı: %s", got)
	}
}

func newFakeFrames(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/Luca/luca.do", func(w http.ResponseWriter, r *http.Request) {
		htmlPage(w, `<iframe id="frm3" name="frm3" src="/Luca/ic.do"></iframe><iframe id="frm4" name="frm4" src="/Luca/ust.do"></iframe>`)
	})
	mux.HandleFunc("/Luca/ic.do", func(w http.ResponseWriter, r *http.Request) {
		htmlPage(w, `<script>window.n=0</script>
<div class="duyuru"><button onclick="window.n++">Bir daha gösterme</button></div>
<div class="duyuru"><button onclick="window.n++">Bir daha gösterme</button></div>
<div class="duyuru" style="display:none"><button onclick="window.n++">Bir daha gösterme</button></div>
<div id="pencere"><button type="button"><span>Yükle</span></button><button type="button">Yükle ve Kapat</button></div>
<input type="file" name="dosya">`)
	})
	mux.HandleFunc("/Luca/ust.do", func(w http.ResponseWriter, r *http.Request) {
		htmlPage(w, `<script>window.degisti=0</script>
<select name="SirketCombo" onchange="window.degisti++"><option value="1">ORNEK BIR 1111111111</option><option value="2" selected>ORNEK IKI 2222222222</option></select>`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestSelectorFramesTextAndPopups(t *testing.T) {
	fl := newFakeLuca(t)
	srv := newFakeFrames(t)
	h := newTestHelper(t, fl, make(chan Event, 64))
	if err := h.Open(); err != nil {
		t.Fatal(err)
	}
	userNavigate(t, h, srv.URL+"/Luca/luca.do")
	err := h.withOp(testCtx(t), func(ctx context.Context) error {
		deadline := time.Now().Add(10 * time.Second)
		for {
			if ok, _ := exists(ctx, "#frm4 >> select[name='SirketCombo']"); ok {
				if ok, _ := exists(ctx, "#frm3 >> input[name='dosya']"); ok {
					break
				}
			}
			if time.Now().After(deadline) {
				t.Fatal("çerçeveler yüklenmedi")
			}
			time.Sleep(100 * time.Millisecond)
		}
		if ok, _ := exists(ctx, "input[name='dosya']"); ok {
			t.Error("düz seçici çerçevenin içine bakmamalı")
		}
		if ok, _ := exists(ctx, "#yok || #frm3 >> input[name='dosya']"); !ok {
			t.Error("yedek seçici denenmeli")
		}
		if ok, _ := exists(ctx, "#frm3 >> button:text('Kaydet')"); ok {
			t.Error("yazısı tutmayan düğme bulunmamalı")
		}
		if txt, err := textOf(ctx, "#frm3 >> #pencere button:text('Yükle')"); err != nil || txt == nil || *txt != "Yükle" {
			t.Errorf("yazıyla düğme = %v, %v", txt, err)
		}
		if txt, err := textOf(ctx, "#frm4 >> select[name='SirketCombo']"); err != nil || txt == nil || *txt != "ORNEK IKI 2222222222" {
			t.Errorf("seçili firma yazısı = %v, %v", txt, err)
		}

		n, err := clickAllShown(ctx, "#frm3 >> button:text('Bir daha gösterme')", 20)
		if err != nil || n != 2 {
			t.Errorf("görünen iki pencere kapatılmalı: %d, %v", n, err)
		}
		clicked, err := chromedp.Run(ctx, chromedp.Evaluate[int](`document.getElementById("frm3").contentWindow.n`))
		if err != nil || clicked != 2 {
			t.Errorf("basılan = %d, %v", clicked, err)
		}

		res, err := chooseOption(ctx, "#frm4 >> select[name='SirketCombo']", `(function(t){return /(^|\D)1111111111(\D|$)/.test(t)})`)
		if err != nil || res != "ok" {
			t.Errorf("firma seçimi = %q, %v", res, err)
		}
		if txt, _ := textOf(ctx, "#frm4 >> select[name='SirketCombo']"); txt == nil || *txt != "ORNEK BIR 1111111111" {
			t.Errorf("seçimden sonra = %v", txt)
		}
		changed, err := chromedp.Run(ctx, chromedp.Evaluate[int](`document.getElementById("frm4").contentWindow.degisti`))
		if err != nil || changed != 1 {
			t.Errorf("change olayı = %d, %v", changed, err)
		}
		if res, _ := chooseOption(ctx, "#frm4 >> select[name='SirketCombo']", `(function(t){return t.indexOf("3333333333")>=0})`); res != "none" {
			t.Errorf("olmayan firma = %q", res)
		}

		p := filepath.Join(t.TempDir(), "fis.csv")
		if err := os.WriteFile(p, []byte("a;b\r\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := setFiles(ctx, "#frm3 >> input[name='dosya']", []string{p}); err != nil {
			t.Fatalf("çerçevedeki dosya alanı: %v", err)
		}
		files, err := chromedp.Run(ctx, chromedp.Evaluate[int](`document.getElementById("frm3").contentDocument.querySelector("input[name=dosya]").files.length`))
		if err != nil || files != 1 {
			t.Errorf("dosya sayısı = %d, %v", files, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Şema 2 harita: bilinmeyen (daha yüksek) şema reddedilir; şema 2'de
// list_button isteğe bağlı, open yolları alan listesinde olmalı.
func TestMapSchema2Validate(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "luca-test.json"))
	if err != nil {
		t.Fatal(err)
	}
	load := func(edit func(doc map[string]any)) error {
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		edit(doc)
		b, _ := json.Marshal(doc)
		_, err := ParseMap(b)
		return err
	}
	if err := load(func(doc map[string]any) { doc["schema"] = MapSchema + 1 }); err == nil {
		t.Error("bilinmeyen şema kabul edilmemeli")
	}
	report := map[string]any{
		"open":  []any{map[string]any{"frame": "#frm3", "url": "/rapor"}},
		"ready": "#frm3 >> #rapor", "excel_button": "#frm3 >> button:text('Rapor')",
		"fields": []any{map[string]any{"selector": "#frm3 >> #ilk", "value": "start", "layout": "02.01.2006"}},
	}
	if err := load(func(doc map[string]any) {
		doc["schema"] = 2
		doc["exports"] = map[string]any{"trial_balance": report}
	}); err == nil {
		t.Error("çerçeveli yol app_url olmadan kabul edilmemeli")
	}
	if err := load(func(doc map[string]any) {
		doc["schema"] = 2
		doc["app_url"] = "/"
		doc["exports"] = map[string]any{"trial_balance": report}
	}); err != nil {
		t.Errorf("şema 2 rapor ekranı (Listele yok) kabul edilmeli: %v", err)
	}
	if err := load(func(doc map[string]any) {
		doc["exports"] = map[string]any{"trial_balance": report}
	}); err == nil {
		t.Error("şema 1'de list_button zorunlu kalmalı")
	}
	if err := load(func(doc map[string]any) {
		doc["schema"] = 2
		doc["app_url"] = "/"
		doc["accounts"].(map[string]any)["open"] = []any{map[string]any{"url": "https://baska.example/x"}}
	}); err == nil {
		t.Error("alan listesi dışındaki açma yolu kabul edilmemeli")
	}
}

// Kontrol listesi sunucudaki Luca haritasından gelebilir (beta.11); harita
// listesizse ya da SGK haritasıysa gömülü liste kalır.
func TestDiscoveryStepsFromMap(t *testing.T) {
	t.Cleanup(func() { setServerLucaSteps(nil) })
	raw, err := os.ReadFile(filepath.Join("testdata", "luca-test.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc["discovery_steps"] = []any{
		map[string]any{"key": "home", "title": "Ana sayfa", "hint": "Ana sayfa görünürken kaydedin."},
		map[string]any{"key": "fatura_aktarim", "title": "Fatura Aktarımı", "hint": "Ekran açıkken kaydedin."},
	}
	b, _ := json.Marshal(doc)
	m, err := ParseMap(b)
	if err != nil {
		t.Fatal(err)
	}
	h := &Helper{}
	h.setMapLocked(m, MapInfo{})
	if got := siteSteps(SiteLuca); len(got) != 2 || got[1].Key != "fatura_aktarim" {
		t.Fatalf("sunucudaki liste kullanılmalı: %+v", got)
	}
	if _, ok := discoveryStep(SiteLuca, "mizan"); ok {
		t.Error("haritada olmayan adım kabul edilmemeli")
	}
	if got := siteSteps(SiteSGK); len(got) != len(SGKDiscoverySteps) {
		t.Error("SGK listesi değişmemeli")
	}
	h.setMapLocked(&Map{Name: MapSiteLuca}, MapInfo{})
	if got := siteSteps(SiteLuca); len(got) != len(DiscoverySteps) {
		t.Fatalf("listesiz haritada gömülü liste: %d", len(got))
	}

	doc["discovery_steps"] = []any{
		map[string]any{"key": "home", "title": "A"},
		map[string]any{"key": "home", "title": "B"},
	}
	b, _ = json.Marshal(doc)
	if _, err := ParseMap(b); err == nil {
		t.Error("tekrarlanan adım kabul edilmemeli")
	}
}

// Sunucudaki Luca haritasının kontrol listesi gömülü listeyle aynıdır;
// "import" ipucu müşterinin firmasına yükletmez.
func TestServerDiscoveryStepsMatchEmbedded(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "backend", "internal", "modules", "agenttasks", "helpermaps", "luca.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		DiscoverySteps []DiscoveryStep `json:"discovery_steps"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if len(m.DiscoverySteps) != len(DiscoverySteps) {
		t.Fatalf("sunucu %d, gömülü %d adım", len(m.DiscoverySteps), len(DiscoverySteps))
	}
	for i := range DiscoverySteps {
		if m.DiscoverySteps[i] != DiscoverySteps[i] {
			t.Errorf("adım %d farklı: %+v / %+v", i, m.DiscoverySteps[i], DiscoverySteps[i])
		}
	}
	const want = "Excel Veri Aktarımı ekranı açıkken, dosya seçmeden kaydedin. Yükle'ye yalnız deneme firmasında basın; Fiş Kes'e basmayın."
	if st, ok := discoveryStep(SiteLuca, "import"); !ok || st.Hint != want {
		t.Errorf("import ipucu = %q", st.Hint)
	}
}
