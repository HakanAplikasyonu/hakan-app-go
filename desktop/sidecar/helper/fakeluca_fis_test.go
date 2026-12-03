package helper

// Sahte Luca'nın Excel Veri Aktarımı ekranı, Luca'nın kılavuzundaki gerçek
// sırayla (#1031): alttaki Fiş Kes baştan beri ekranda, satırlar Yükle'den
// SONRA ve gecikmeyle gelir, pencere sayfada gizli durur ve alttaki düğmeyle
// görünür olur, fişi penceredeki ikinci Fiş Kes keser, fiş Fiş Listesi'nde
// görünür.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

type fakeFisKes struct{ FisTipi, BelgeTuru string }

// fakeFis ekranın davranışı ve olanlar (fl.mu).
type fakeFis struct {
	rowDelay  time.Duration
	rows      int    // dosyadan gelen satır
	status    string // satırın durumu
	noWindow  bool   // alttaki Fiş Kes pencereyi açmaz
	keepRows  bool   // pencere kapanır, satırlar kalır
	noVoucher bool   // satırlar gider, fiş listede görünmez
	noOption  bool   // Belge Türü'nde görevin değeri yok
	confirm   bool   // penceredeki Fiş Kes önce confirm() sorar

	readyAt  time.Time
	list     []string
	vouchers []string
	uploads  int
	opened   int // alttaki Fiş Kes basışı
	cut      []fakeFisKes
	early    int // satır gelmeden alttaki Fiş Kes'e basılmış
}

func (fl *fakeLuca) fisRoutes(mux *http.ServeMux) {
	do := func(path string, fn func(f *fakeFis, r *http.Request) any) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			fl.mu.Lock()
			defer fl.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(fn(&fl.fis, r))
		})
	}
	shown := func(f *fakeFis) []string {
		out := []string{"ESKI-1 01.10.2026 Dengeli 10,00"} // başka bir aktarımdan kalan
		if !f.readyAt.IsZero() && time.Now().After(f.readyAt) {
			out = append(out, f.list...)
		}
		return out
	}
	do("/fis-aktarim/yukle", func(f *fakeFis, r *http.Request) any {
		file, _, err := r.FormFile("fisAktarim")
		if err != nil {
			return "dosya yok"
		}
		_, _ = io.Copy(io.Discard, file)
		f.uploads++
		f.list, f.readyAt = nil, time.Now().Add(f.rowDelay)
		for i := range f.rows {
			f.list = append(f.list, fmt.Sprintf("YENI-%d 02.10.2026 %s 1.250,00", i+1, f.status))
		}
		return "tamam"
	})
	do("/fis-aktarim/liste", func(f *fakeFis, _ *http.Request) any { return shown(f) })
	do("/fis-aktarim/pencere", func(f *fakeFis, _ *http.Request) any {
		f.opened++
		if len(shown(f)) == 1 {
			f.early++
		}
		return !f.noWindow
	})
	do("/fis-aktarim/kes", func(f *fakeFis, r *http.Request) any {
		f.cut = append(f.cut, fakeFisKes{r.FormValue("tip"), r.FormValue("tur")})
		if !f.noVoucher && !f.keepRows {
			f.vouchers = append(f.vouchers, f.list...)
		}
		if !f.keepRows {
			f.list = nil
		}
		return "tamam"
	})
	mux.HandleFunc("/fis-listesi", func(w http.ResponseWriter, _ *http.Request) {
		fl.mu.Lock()
		defer fl.mu.Unlock()
		b := `<div id="fis-listesi"><table><tbody><tr><td>000001 AÇILIŞ</td></tr>`
		for _, v := range fl.fis.vouchers {
			b += `<tr><td>` + v + `</td></tr>`
		}
		htmlPage(w, b+`</tbody></table></div>`)
	})
	// Ekran gerçek Luca gibi bir çerçevenin (frm3) içindedir.
	mux.HandleFunc("/fis-aktarim", func(w http.ResponseWriter, r *http.Request) {
		if !loggedIn(r) {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		htmlPage(w, `<div id="oturum">Luca</div><iframe id="frm3" src="/fis-aktarim/ekran" style="width:900px;height:600px"></iframe>`)
	})
	mux.HandleFunc("/fis-aktarim/ekran", func(w http.ResponseWriter, _ *http.Request) {
		fl.mu.Lock()
		f := fl.fis
		fl.mu.Unlock()
		tur := `<option value="fatura">Fatura</option>`
		if f.noOption {
			tur = ""
		}
		ask := "true"
		if f.confirm {
			ask = `confirm("Fiş kesilecek, emin misiniz? Firma 1234567890")`
		}
		htmlPage(w, `<form id="form"><input type="file" name="fisAktarim"><button type="button" id="yukle">Yükle</button></form>
<table id="liste"><tbody></tbody></table>
<button type="button" id="fis-kes-btn">Fiş Kes</button>
<div id="pencere" style="display:none">
<select id="tip"><option value="">Seçiniz</option><option value="mahsup">Mahsup</option></select>
<select id="tur"><option value="">Seçiniz</option>`+tur+`</select>
<button type="button" id="pencere-fis-kes">Fiş Kes</button></div>
<script>
var q=function(s){return document.querySelector(s)};
function liste(){return fetch("/fis-aktarim/liste").then(function(r){return r.json()}).then(function(rows){
 q("#liste tbody").innerHTML="";rows.forEach(function(t){var tr=document.createElement("tr");var td=document.createElement("td");td.textContent=t;tr.appendChild(td);q("#liste tbody").appendChild(tr)})})}
liste();setInterval(liste,150);
q("#yukle").onclick=function(){fetch("/fis-aktarim/yukle",{method:"POST",body:new FormData(q("#form"))})};
q("#fis-kes-btn").onclick=function(){fetch("/fis-aktarim/pencere").then(function(r){return r.json()}).then(function(ok){if(ok)setTimeout(function(){q("#pencere").style.display="block"},200)})};
q("#pencere-fis-kes").onclick=function(){if(!(`+ask+`))return;
 fetch("/fis-aktarim/kes?tip="+q("#tip").value+"&tur="+q("#tur").value,{method:"POST"}).then(function(){q("#pencere").style.display="none"})};
</script>`)
	})
}

const frm = "#frm3 >> "

// fisAfterUpload sahte ekranın bütün öğeleri.
func fisAfterUpload() *AfterUploadMap {
	return &AfterUploadMap{
		Row: frm + "#liste tbody tr", OpenButton: frm + "#fis-kes-btn", Ready: frm + "#pencere",
		Selects: []SelectStep{{Selector: frm + "#tip", Param: "fis_tipi"}, {Selector: frm + "#tur", Param: "belge_turu"}},
		Button:  frm + "#pencere-fis-kes", Verify: "#fis-listesi tbody tr",
	}
}

type fisEnv struct {
	fl   *fakeLuca
	h    *Helper
	ctx  context.Context
	seen chan Event
}

func fisSetup(t *testing.T, set func(f *fakeFis)) fisEnv {
	t.Helper()
	fl := newFakeLuca(t)
	fl.fis = fakeFis{rowDelay: 700 * time.Millisecond, rows: 2, status: "Dengeli"}
	if set != nil {
		set(&fl.fis)
	}
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	h.Opts.ReadyTimeout = 4 * time.Second
	h.Map.Import = ImportMap{
		URL: "/fis-aktarim", Ready: frm + "#yukle", FileInput: frm + "input[name='fisAktarim']",
		UploadButton: frm + "#yukle", Result: frm + "body", AfterUpload: fisAfterUpload(),
	}
	h.Map.FisExport = &ListScreenMap{URL: "/fis-listesi", Ready: "#fis-listesi"}
	ctx := testCtx(t)
	seen := recordEvents(h, events)
	autoUser(ctx, t, h, events, nil)
	startSession(ctx, t, h)
	return fisEnv{fl, h, ctx, seen}
}

func (e fisEnv) state() fakeFis {
	e.fl.mu.Lock()
	defer e.fl.mu.Unlock()
	return e.fl.fis
}

func (e fisEnv) send(t *testing.T) (ImportResult, error) {
	t.Helper()
	return e.h.Import(e.ctx, ImportRequest{Screen: ScreenFis, Path: writeTemp(t, "banka.xlsx", []byte("x")), AutoClick: true, Entries: 2,
		Params: map[string]string{"fis_tipi": "mahsup", "belge_turu": "fatura"}})
}

// stepsOf biten ve duran adımlar, sırayla ("yukle:done").
func stepsOf(h *Helper) string {
	var out []string
	for _, ev := range h.Steps(0) {
		if ev.State == StepDone || ev.State == StepStopped {
			out = append(out, ev.Key+":"+ev.State)
		}
	}
	return strings.Join(out, " ")
}

// Bütün sıra: satırlar gecikmeyle gelir, pencere sonradan açılır, iki ayrı
// Fiş Kes'e birer kez basılır, sonuç Fiş Listesi'nden okunur.
func TestFisKesFullOrder(t *testing.T) {
	e := fisSetup(t, nil)
	res, err := e.send(t)
	if err != nil || res.Status != FileOK || res.SuccessCount != 2 || res.Message == "" {
		t.Fatalf("sonuç %+v %v\n%s", res, err, stepsOf(e.h))
	}
	f := e.state()
	if f.uploads != 1 || f.opened != 1 || f.early != 0 || len(f.cut) != 1 || f.cut[0] != (fakeFisKes{"mahsup", "fatura"}) {
		t.Fatalf("basışlar %+v", f)
	}
	if got, want := stepsOf(e.h), "yukle_bas:done yukle:done pencere:done secim_fis_tipi:done secim_belge_turu:done fis_kes:done dogrula:done"; got != want {
		t.Fatalf("adımlar\n%s\nbeklenen\n%s", got, want)
	}
	for _, ev := range e.h.Steps(0) {
		if strings.Contains(ev.Saw, "1.250") || strings.Contains(ev.Saw, "YENI-") {
			t.Errorf("adım kaydında satır yazısı var: %+v", ev)
		}
	}
	if _, ok := waitedFor(e.seen, "fis_kes_confirm"); ok {
		t.Error("ofis izni varken Fiş Kes için kullanıcı beklenmemeli")
	}
}

// Kanıtı gelmeyen adımda durulur; sonraki düğmeye basılmaz, hiçbir şey
// yinelenmez, dosya "aktarıldı" sayılmaz.
func TestFisKesStopsWithoutProof(t *testing.T) {
	for name, c := range map[string]struct {
		set     func(f *fakeFis)
		stop    string
		opened  int
		cut     int
		message string
	}{
		"satır gelmedi":        {func(f *fakeFis) { f.rows = 0 }, "yukle:stopped", 0, 0, msgFisKesNotDone},
		"eksik satır":          {func(f *fakeFis) { f.rows = 1 }, "yukle:stopped", 0, 0, msgFisKesNotDone},
		"dengesiz satır":       {func(f *fakeFis) { f.status = "Dengesiz" }, "yukle:stopped", 0, 0, msgFisKesNotDone},
		"pencere açılmadı":     {func(f *fakeFis) { f.noWindow = true }, "pencere:stopped", 1, 0, msgFisKesNotDone},
		"belge türü yok":       {func(f *fakeFis) { f.noOption = true }, "secim_belge_turu:stopped", 1, 0, msgFisKesNotDone},
		"satırlar kaldı":       {func(f *fakeFis) { f.keepRows = true }, "fis_kes:stopped", 1, 1, msgFisKesUnsure},
		"fiş listede görünmez": {func(f *fakeFis) { f.noVoucher = true }, "dogrula:stopped", 1, 1, msgFisKesUnsure},
	} {
		t.Run(name, func(t *testing.T) {
			e := fisSetup(t, c.set)
			e.h.Opts.UserTimeout, e.h.Opts.ReadyTimeout = 3*time.Second, 3*time.Second
			res, err := e.send(t)
			if err != nil || !res.Clicked || res.Status != FileUnknown || !strings.HasPrefix(res.Message, c.message) {
				t.Fatalf("sonuç %+v %v", res, err)
			}
			if got := stepsOf(e.h); !strings.HasSuffix(got, c.stop) {
				t.Errorf("adımlar %s, son %s olmalı", got, c.stop)
			}
			if f := e.state(); f.uploads != 1 || f.opened != c.opened || len(f.cut) != c.cut {
				t.Errorf("basışlar: yükle %d, alttaki %d, penceredeki %d", f.uploads, f.opened, len(f.cut))
			}
		})
	}
}

// Öğeleri bilinmeyen adım (sunucudaki revizyon 9, eski revizyon 8): yardımcı
// yükler, Fiş Kes'in hiçbirine basmaz, müşavire söyler.
func TestFisKesUnknownStepIsManual(t *testing.T) {
	old := leftScreenAfter
	leftScreenAfter = 500 * time.Millisecond
	t.Cleanup(func() { leftScreenAfter = old })
	for name, au := range map[string]*AfterUploadMap{
		"yer tutucu": {Row: "[data-hakan-todo='a']", OpenButton: "[data-hakan-todo='b']", Ready: "[data-hakan-todo='c']", Button: "[data-hakan-todo='d']",
			Selects: []SelectStep{{Selector: "[data-hakan-todo='e']", Param: "fis_tipi"}}, Verify: "[data-hakan-todo='f']"},
		"tek düğme": {Ready: frm + "#fis-kes-btn", Button: frm + "#fis-kes-btn"},
	} {
		t.Run(name, func(t *testing.T) {
			e := fisSetup(t, nil)
			e.h.Map.Import.AfterUpload = au
			// Müşavir bir süre sonra işini bitirip ekrandan çıkar.
			go func() {
				for e.h.State().Waiting != "fis_kes_manual" && e.ctx.Err() == nil {
					time.Sleep(50 * time.Millisecond)
				}
				time.Sleep(time.Second)
				userJS(t, e.h, `document.querySelector("#frm3").src="/fis-listesi"`)
			}()
			start := time.Now()
			res, err := e.send(t)
			if err != nil || !res.Clicked || res.Status != FileUnknown || res.Message != msgFisKesManual {
				t.Fatalf("sonuç %+v %v", res, err)
			}
			if time.Since(start) > 20*time.Second {
				t.Error("ekrandan çıkılınca bekleme bitmeli")
			}
			if f := e.state(); f.uploads != 1 || f.opened != 0 || len(f.cut) != 0 {
				t.Errorf("yardımcı Fiş Kes'e basmamalı: %+v", f)
			}
			if _, ok := waitedFor(e.seen, "fis_kes_manual"); !ok {
				t.Error("müşavire söylenmeli")
			}
		})
	}
}

// Ofis izni yoksa penceredeki Fiş Kes'e kullanıcı basar.
func TestFisKesUserPresses(t *testing.T) {
	e := fisSetup(t, nil)
	res, err := func() (ImportResult, error) {
		go func() {
			for _, reason := range []string{"upload_confirm", "fis_kes_confirm"} {
				for e.h.State().Waiting != reason && e.ctx.Err() == nil {
					time.Sleep(50 * time.Millisecond)
				}
				sel := map[string]string{"upload_confirm": "#yukle", "fis_kes_confirm": "#pencere-fis-kes"}[reason]
				userJS(t, e.h, `document.querySelector("#frm3").contentDocument.querySelector("`+sel+`").click()`)
			}
		}()
		return e.h.Import(e.ctx, ImportRequest{Screen: ScreenFis, Path: writeTemp(t, "banka.xlsx", []byte("x")), Entries: 2,
			Params: map[string]string{"fis_tipi": "mahsup", "belge_turu": "fatura"}})
	}()
	if err != nil || res.Status != FileOK {
		t.Fatalf("sonuç %+v %v\n%s", res, err, stepsOf(e.h))
	}
	if f := e.state(); len(f.cut) != 1 {
		t.Fatalf("Fiş Kes %+v", f.cut)
	}
}

// Luca'nın confirm() kutusu: yardımcı dokunmaz, yazısını maskeleyip gösterir;
// kullanıcı yanıtlayınca akış sürer, Fiş Kes yinelenmez.
func TestFisKesLucaDialog(t *testing.T) {
	e := fisSetup(t, func(f *fakeFis) { f.confirm = true })
	var waited string
	go func() {
		for e.h.State().Waiting != "luca_dialog" && e.ctx.Err() == nil {
			time.Sleep(50 * time.Millisecond)
		}
		// Kutu, beklenen süreden uzun açık kalır: süre işlememeli.
		time.Sleep(e.h.Opts.ReadyTimeout + time.Second)
		waited, _ = e.h.dialog()
		if f := e.state(); len(f.cut) != 0 {
			t.Error("kutu yanıtlanmadan Fiş Kes yapılmamalı")
		}
		e.h.mu.Lock()
		tab := e.h.tab
		e.h.mu.Unlock()
		if _, err := chromedp.Call(tab, page.HandleJavaScriptDialog, page.HandleJavaScriptDialogParams{Accept: true}); err != nil {
			t.Errorf("kutu yanıtlanamadı: %v", err)
		}
	}()
	res, err := e.send(t)
	if err != nil || res.Status != FileOK {
		t.Fatalf("sonuç %+v %v\n%s", res, err, stepsOf(e.h))
	}
	if !strings.Contains(waited, "emin misiniz") || strings.Contains(waited, "1234567890") {
		t.Errorf("kutu yazısı maskeli gösterilmeli: %q", waited)
	}
	if f := e.state(); len(f.cut) != 1 {
		t.Errorf("Fiş Kes bir kez: %+v", f.cut)
	}
}

// Duraklatma adımların arasında etkilidir: sonraki düğmeye basılmaz.
func TestFisKesPause(t *testing.T) {
	e := fisSetup(t, nil)
	paused := make(chan struct{})
	e.h.OnStep = func(ev StepEvent) {
		if ev.Key == "yukle" && ev.State == StepWaiting {
			e.h.PauseSteps(true)
		}
		if ev.Key == "pencere" && ev.State == StepPaused {
			close(paused)
		}
	}
	go func() {
		<-paused
		time.Sleep(time.Second)
		if f := e.state(); f.opened != 0 {
			t.Error("duraklatılmışken düğmeye basılmamalı")
		}
		e.h.PauseSteps(false)
	}()
	if res, err := e.send(t); err != nil || res.Status != FileOK {
		t.Fatalf("sürünce tamamlanmalı: %+v %v", res, err)
	}
}

// Motorun kuralları: kanıtsız ya da kanıtı paylaşan adım çalışmaz, kanıt
// önceden ekrandaysa aksiyon yapılmaz, gizli öğe görünür sayılmaz.
func TestStepEngineRules(t *testing.T) {
	e := fisSetup(t, nil)
	if err := e.h.withOp(e.ctx, func(ctx context.Context) error { return e.h.openScreen(ctx, "/fis-aktarim", nil, frm+"#yukle") }); err != nil {
		t.Fatal(err)
	}
	run := e.h.newRun()
	acts := 0
	act := func(context.Context) error { acts++; return nil }
	do := func(s step) error {
		return e.h.withOp(e.ctx, func(ctx context.Context) error { return run.do(ctx, s) })
	}
	if err := do(step{key: "a", act: act}); err == nil || acts != 0 {
		t.Fatalf("kanıtsız adım çalışmamalı: %v %d", err, acts)
	}
	btn := frm + "#fis-kes-btn"
	var se *StepError
	if err := do(step{key: "b", act: act, proofID: "x", proof: isShown(btn, true), fresh: true}); !errors.As(err, &se) || se.Acted || acts != 0 {
		t.Fatalf("baştan ekranda olan öğe kanıt olmamalı: %v %d", err, acts)
	}
	if err := do(step{key: "c", act: act, proofID: "x", proof: isShown(btn, true)}); err == nil || acts != 0 {
		t.Fatalf("aynı kanıt iki adımda kullanılmamalı: %v %d", err, acts)
	}
	err := e.h.withOp(e.ctx, func(ctx context.Context) error {
		l, err := lookAt(ctx, frm+"#pencere")
		if err != nil || l.Found != 1 || l.Shown != 0 {
			t.Errorf("gizli pencere: %+v %v", l, err)
		}
		// Yedek yol: ilk yol gizliyse görünen yol seçilir.
		l, err = lookAt(ctx, frm+"#pencere"+selAlt+btn)
		if err != nil || l.Shown != 1 {
			t.Errorf("yedek yol: %+v %v", l, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Kontrol modu açık ekranı denetler, hiçbir düğmeye basmaz; kapalı ekranın
// öğelerini aramaz.
func TestCheckScreensPressesNothing(t *testing.T) {
	e := fisSetup(t, nil)
	e.h.Map.Import.AfterUpload.Verify = "[data-hakan-todo='v']"
	e.h.Map.Import.CodeInput = frm + "#kod-yok"
	if err := e.h.withOp(e.ctx, func(ctx context.Context) error { return e.h.openScreen(ctx, "/fis-aktarim", nil, frm+"#yukle") }); err != nil {
		t.Fatal(err)
	}
	checks, err := e.h.CheckScreens(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range checks {
		if c.Open != (c.Screen == "import" || c.Screen == "company") {
			t.Errorf("%s açık = %v", c.Screen, c.Open)
		}
		if !c.Open && len(c.Items) > 0 {
			t.Errorf("%s kapalı ama öğeleri arandı", c.Screen)
		}
		for _, it := range c.Items {
			if c.Screen == "import" {
				got[it.Field] = fmt.Sprintf("%s %v", it.State, it.Problem)
			}
		}
	}
	for field, want := range map[string]string{
		"upload_button":                 "tamam false",
		"after_upload.open_button":      "tamam false",
		"after_upload.row":              "tamam false",
		"after_upload.ready":            "gizli false",
		"after_upload.selects.fis_tipi": "gizli false",
		"after_upload.verify":           "yer_tutucu true",
		"code_input":                    "yok true",
	} {
		if got[field] != want {
			t.Errorf("%s = %q, beklenen %q", field, got[field], want)
		}
	}
	if f := e.state(); f.uploads+f.opened+len(f.cut) != 0 {
		t.Errorf("kontrol modu bastı: %+v", f)
	}
}
