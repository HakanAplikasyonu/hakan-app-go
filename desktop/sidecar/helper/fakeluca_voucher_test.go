package helper

// Sahte Luca'nın Excel Veri Aktarımı ekranı, pilot bilgisayarda görülen
// gerçek sırayla (#1080): fişler Yükle'den SONRA ve gecikmeyle, her biri
// kendi bloğunda ve başında işaret kutusuyla gelir; "Tümünü Seç" hepsini
// işaretler, "Fiş Kes" işaretlileri doğrudan keser, sonuç "İşlem Takip"
// bildirimine satır satır yazılır. Ayrı bir pencere yoktur. İşaret
// kutularının ve bildirimin seçicisi haritada YOKTUR (gerçekte de bilinmiyor).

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

// fakeVoucher ekranın davranışı ve olanlar (fl.mu).
type fakeVoucher struct {
	rowDelay  time.Duration
	rows      int  // dosyadan gelen fiş
	pending   int  // yüklemeden önce listede bekleyen fiş
	pages     bool // "Sonraki Sayfa" etkin
	noMark    bool // Tümünü Seç hiçbir kutuyu işaretlemez
	inPage    bool // "fişleri seçiniz" uyarısı kutu değil, sayfada yazı
	cutErrors int  // kesilirken hata veren fiş (ilk fişler)
	silent    bool // fişler kesilir, İşlem Takip'e hiçbir şey yazılmaz
	stale     bool // ekranda önceki kesimin bildirimi duruyor
	topNotice bool // bildirim çerçevenin dışında, üst belgede
	confirm   bool // Fiş Kes önce confirm() sorar

	readyAt    time.Time
	list       []string // listedeki fişlerin kimlikleri
	incoming   []string
	next       int
	uploads    int
	selectAlls int
	posts      int // işaretli fişle gelen Fiş Kes
	empty      int // işaretli fiş yokken basılan Fiş Kes
	cut        int // kesilen fiş
}

const fakeNone = "Lütfen muhasebeleşecek fişleri seçiniz"

func (fl *fakeLuca) voucherRoutes(mux *http.ServeMux) {
	do := func(path string, fn func(f *fakeVoucher, r *http.Request) any) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			fl.mu.Lock()
			defer fl.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(fn(&fl.voucher, r))
		})
	}
	shown := func(f *fakeVoucher) []string {
		if f.incoming != nil && !time.Now().Before(f.readyAt) {
			f.list, f.incoming = append(f.list, f.incoming...), nil
		}
		return append([]string{}, f.list...)
	}
	do("/fis-aktarim/yukle", func(f *fakeVoucher, r *http.Request) any {
		file, _, err := r.FormFile("fisAktarim")
		if err != nil {
			return "dosya yok"
		}
		_, _ = io.Copy(io.Discard, file)
		f.uploads++
		f.incoming, f.readyAt = []string{}, time.Now().Add(f.rowDelay)
		for range f.rows {
			f.next++
			f.incoming = append(f.incoming, fmt.Sprint("y", f.next))
		}
		return "tamam"
	})
	do("/fis-aktarim/liste", func(f *fakeVoucher, _ *http.Request) any { return shown(f) })
	do("/fis-aktarim/sec", func(f *fakeVoucher, _ *http.Request) any {
		f.selectAlls++
		return !f.noMark
	})
	do("/fis-aktarim/kes", func(f *fakeVoucher, r *http.Request) any {
		marked := map[string]bool{}
		for _, id := range strings.Split(r.FormValue("ids"), ",") {
			marked[id] = id != ""
		}
		var cut, kept []string
		for _, id := range shown(f) {
			if marked[id] {
				cut = append(cut, id)
			} else {
				kept = append(kept, id)
			}
		}
		if len(cut) == 0 {
			f.empty++
			return []string{}
		}
		f.posts++
		lines := []string{}
		ok, bad := 0, 0
		for i, id := range cut {
			if i < f.cutErrors {
				bad++
				kept = append(kept, id)
				lines = append(lines, fmt.Sprintf("[%d/%d] 770.01.001 alt hesap değildir.", i+1, len(cut)))
				continue
			}
			ok++
			lines = append(lines, fmt.Sprintf("[%d/%d] %05d numaralı fiş başarıyla kesildi.", i+1, len(cut), 2+f.cut+ok))
		}
		if ok > 0 {
			lines = append(lines, fmt.Sprintf("%d adet fiş kesildi.", ok))
		}
		if bad > 0 {
			lines = append(lines, fmt.Sprintf("%d adet fiş kesilirken hata alındı.", bad))
		}
		lines = append(lines, "Başarılı olan fişlerin seçimleri kaldırıldı hatalı fişleri düzeltip tekrar fiş kesebilirsiniz.")
		f.cut += ok
		f.list, f.incoming = kept, nil
		if f.silent {
			return []string{}
		}
		return lines
	})
	mux.HandleFunc("/fis-listesi", func(w http.ResponseWriter, _ *http.Request) {
		htmlPage(w, `<div id="fis-listesi"><table><tbody><tr><td>000001 AÇILIŞ</td></tr></tbody></table></div>`)
	})
	// Ekran gerçek Luca gibi bir çerçevenin (frm3) içindedir.
	mux.HandleFunc("/fis-aktarim", func(w http.ResponseWriter, r *http.Request) {
		if !loggedIn(r) {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		htmlPage(w, `<div id="oturum">Luca</div><div id="ust-bildirim"></div><iframe id="frm3" src="/fis-aktarim/ekran" style="width:900px;height:600px"></iframe>`)
	})
	mux.HandleFunc("/fis-aktarim/ekran", func(w http.ResponseWriter, _ *http.Request) {
		fl.mu.Lock()
		f := fl.voucher
		fl.mu.Unlock()
		ask, old, next := "true", "", " disabled"
		if f.confirm {
			ask = `confirm("Fiş kesilecek, emin misiniz? Firma 1234567890")`
		}
		if f.stale {
			old = `<div>[1/1] 00002 numaralı fiş başarıyla kesildi.</div><div>1 adet fiş kesildi.</div>`
		}
		if f.pages {
			next = ""
		}
		htmlPage(w, fmt.Sprintf(`<form id="form"><input type="file" name="fisAktarim"><button type="button" id="yukle">Yükle</button></form>
<div id="liste"></div><div id="gizli" style="display:none">gizli</div>
<button type="button">Fiş Aktarım</button><button type="button">Tümünü Seç</button><button type="button">Tümünü Kaldır</button>
<button type="button" title="Önceki Sayfa" disabled>&lt;</button><button type="button" title="Sonraki Sayfa"%s>&gt;</button>
<button type="button" id="fis-kes-btn">Fiş Kes</button>
<div id="bildirim"><b>İşlem Takip</b>%s</div>
<script>
var q=function(s){return document.querySelector(s)},cur=null,top_=%v,noMark=%v,inPage=%v;
var boxes=function(){return Array.from(document.querySelectorAll("#liste input"))};
function notice(lines){var d=top_?parent.document.querySelector("#ust-bildirim"):q("#bildirim");
 lines.forEach(function(t){var e=d.ownerDocument.createElement("div");e.textContent=t;d.appendChild(e)})}
function liste(){return fetch("/fis-aktarim/liste").then(function(r){return r.json()}).then(function(rows){
 var ids=rows.join(",");if(ids===cur)return;cur=ids;var on={};boxes().forEach(function(c){if(c.checked)on[c.value]=1});q("#liste").innerHTML="";
 rows.forEach(function(id){var b=document.createElement("div");
  b.innerHTML='<input type="checkbox"> Fiş No: &nbsp; Fiş Tarihi: 02.10.2026 Fiş Tipi: <select><option>Mahsup</option></select><table><tr><td>120.01.001</td><td>1.250,00</td></tr></table>';
  var c=b.querySelector("input");c.value=id;c.checked=!!on[id];q("#liste").appendChild(b)})})}
liste();setInterval(liste,150);
q("#yukle").onclick=function(){fetch("/fis-aktarim/yukle",{method:"POST",body:new FormData(q("#form"))})};
document.querySelectorAll("button").forEach(function(b){if(b.textContent==="Tümünü Seç")b.onclick=function(){
 fetch("/fis-aktarim/sec").then(function(){if(!noMark)boxes().forEach(function(c){c.checked=true})})}});
q("#fis-kes-btn").onclick=function(){var ids=boxes().filter(function(c){return c.checked}).map(function(c){return c.value});
 if(!ids.length){fetch("/fis-aktarim/kes",{method:"POST"});if(inPage)notice([%q]);else alert(%q);return}
 if(!(%s))return;
 fetch("/fis-aktarim/kes?ids="+ids.join(","),{method:"POST"}).then(function(r){return r.json()}).then(function(lines){
  boxes().forEach(function(c){c.checked=false});notice(lines);liste()})};
</script>`, next, old, f.topNotice, f.noMark, f.inPage, fakeNone, fakeNone, ask))
	})
}

const frm = "#frm3 >> "

// voucherAfterUpload sahte ekranın haritası: gerçek haritadaki gibi yalnız
// bilinenler. İşaret kutusu ve İşlem Takip seçicisi yok.
func voucherAfterUpload() *AfterUploadMap {
	return &AfterUploadMap{
		List: frm + "body", VoucherMark: "Fiş No:", SelectAllButton: frm + "button:text('Tümünü Seç')",
		NextPage: frm + "button[title='Sonraki Sayfa']", CutButton: frm + "#fis-kes-btn",
		DonePattern: `(\d+) adet fiş kesildi`, ErrorPattern: `(\d+) adet fiş kesilirken hata alındı`,
	}
}

type voucherEnv struct {
	fl   *fakeLuca
	h    *Helper
	ctx  context.Context
	seen chan Event
}

func voucherSetup(t *testing.T, set func(f *fakeVoucher)) voucherEnv {
	t.Helper()
	fl := newFakeLuca(t)
	fl.voucher = fakeVoucher{rowDelay: 700 * time.Millisecond, rows: 2}
	if set != nil {
		set(&fl.voucher)
	}
	for i := range fl.voucher.pending {
		fl.voucher.list = append(fl.voucher.list, fmt.Sprint("eski", i+1))
	}
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	h.Opts.ReadyTimeout = 4 * time.Second
	h.Map.Import = ImportMap{
		URL: "/fis-aktarim", Ready: frm + "#yukle", FileInput: frm + "input[name='fisAktarim']",
		UploadButton: frm + "#yukle", Result: frm + "body", AfterUpload: voucherAfterUpload(),
	}
	ctx := testCtx(t)
	seen := recordEvents(h, events)
	autoUser(ctx, t, h, events, nil)
	startSession(ctx, t, h)
	return voucherEnv{fl, h, ctx, seen}
}

func (e voucherEnv) state() fakeVoucher {
	e.fl.mu.Lock()
	defer e.fl.mu.Unlock()
	return e.fl.voucher
}

func (e voucherEnv) send(t *testing.T) (ImportResult, error) {
	t.Helper()
	return e.h.Import(e.ctx, ImportRequest{Screen: ScreenVoucher, Path: writeTemp(t, "banka.xlsx", []byte("x")), AutoClick: true, Entries: 2})
}

// leaveWhenManual müşavir gibi: elle bekleme başlayınca bir süre sonra
// aktarım ekranından çıkar.
func (e voucherEnv) leaveWhenManual(t *testing.T) {
	go func() {
		for e.h.State().Waiting != "fis_kes_manual" && e.ctx.Err() == nil {
			time.Sleep(50 * time.Millisecond)
		}
		time.Sleep(time.Second)
		userJS(t, e.h, `document.querySelector("#frm3").src="/fis-listesi"`)
	}()
}

func quickManual(t *testing.T) {
	oldLeft, oldSettle := leftScreenAfter, cutSettle
	leftScreenAfter, cutSettle = 500*time.Millisecond, time.Second
	t.Cleanup(func() { leftScreenAfter, cutSettle = oldLeft, oldSettle })
}

// stepsOf biten ve duran adımlar, sırayla ("upload:done").
func stepsOf(h *Helper) string {
	var out []string
	for _, ev := range h.Steps(0) {
		if ev.State == StepDone || ev.State == StepStopped {
			out = append(out, ev.Key+":"+ev.State)
		}
	}
	return strings.Join(out, " ")
}

// Bütün sıra: fişler gecikmeyle gelir, Tümünü Seç ve Fiş Kes'e birer kez
// basılır, sonuç İşlem Takip yazısından okunur.
func TestCutFullOrder(t *testing.T) {
	for name, set := range map[string]func(f *fakeVoucher){
		"bildirim çerçevede":    nil,
		"bildirim üst belgede":  func(f *fakeVoucher) { f.topNotice = true },
		"eski bildirim duruyor": func(f *fakeVoucher) { f.stale = true },
		// Luca "Sonraki Sayfa"yı tek sayfada da etkin bırakır: kesime engel değil.
		"sonraki sayfa etkin": func(f *fakeVoucher) { f.pages = true },
	} {
		t.Run(name, func(t *testing.T) {
			e := voucherSetup(t, set)
			res, err := e.send(t)
			if err != nil || res.Status != FileOK || res.SuccessCount != 2 || res.Message == "" || len(res.Errors) != 0 {
				t.Fatalf("sonuç %+v %v\n%s", res, err, stepsOf(e.h))
			}
			if f := e.state(); f.uploads != 1 || f.selectAlls != 1 || f.posts != 1 || f.empty != 0 || f.cut != 2 {
				t.Fatalf("basışlar %+v", f)
			}
			if got, want := stepsOf(e.h), "upload_press:done upload:done select_all:done post:done"; got != want {
				t.Fatalf("adımlar\n%s\nbeklenen\n%s", got, want)
			}
			for _, ev := range e.h.Steps(0) {
				if strings.Contains(ev.Saw, "1.250") || strings.Contains(ev.Saw, "120.01") {
					t.Errorf("adım kaydında fiş yazısı var: %+v", ev)
				}
			}
			if _, ok := waitedFor(e.seen, "fis_kes_confirm"); ok {
				t.Error("ofis izni varken Fiş Kes için kullanıcı beklenmemeli")
			}
		})
	}
}

// Luca bazı fişleri kesmezse dosya "kısmi", hiçbirini kesmezse "başarısız"
// olur; hata satırları sırasıyla ve maskeli gelir. Fiş Kes yinelenmez.
func TestCutErrors(t *testing.T) {
	for name, c := range map[string]struct {
		errs   int
		status string
		ok     int
	}{
		"biri hatalı":  {1, FilePartial, 1},
		"hepsi hatalı": {2, FileFailed, 0},
	} {
		t.Run(name, func(t *testing.T) {
			e := voucherSetup(t, func(f *fakeVoucher) { f.cutErrors = c.errs })
			res, err := e.send(t)
			if err != nil || res.Status != c.status || res.SuccessCount != c.ok || len(res.Errors) != c.errs {
				t.Fatalf("sonuç %+v %v\n%s", res, err, stepsOf(e.h))
			}
			if first := res.Errors[0]; first.Line != "1" || !strings.Contains(first.Message, "alt hesap değildir") {
				t.Errorf("hata satırı %+v", first)
			}
			if f := e.state(); f.posts != 1 || f.selectAlls != 1 {
				t.Errorf("basışlar %+v", f)
			}
		})
	}
}

// Yardımcı yanlış fişi kesmez: liste yüklemeden önce boş değilse, gelen fiş
// sayısı dosyayla tutmuyorsa ya da fiş sayısı
// bilinmiyorsa dosyayı yükler, Fiş Kes'i müşavire bırakır.
func TestCutLeftToAccountant(t *testing.T) {
	quickManual(t)
	for name, c := range map[string]struct {
		set        func(f *fakeVoucher)
		entries    int
		selectAlls int
		empty      int
	}{
		"önceden bekleyen fiş":      {func(f *fakeVoucher) { f.pending = 1 }, 2, 0, 0},
		"eksik fiş geldi":           {func(f *fakeVoucher) { f.rows = 1 }, 2, 0, 0},
		"fazla fiş geldi":           {func(f *fakeVoucher) { f.rows = 3 }, 2, 0, 0},
		"fiş sayısı bilinmiyor":     {nil, 0, 0, 0},
		"işaretlenmedi, uyarı kutu": {func(f *fakeVoucher) { f.noMark = true }, 2, 1, 1},
		"işaretlenmedi, uyarı yazı": {func(f *fakeVoucher) { f.noMark, f.inPage = true, true }, 2, 1, 1},
	} {
		t.Run(name, func(t *testing.T) {
			e := voucherSetup(t, c.set)
			e.leaveWhenManual(t)
			start := time.Now()
			res, err := e.h.Import(e.ctx, ImportRequest{Screen: ScreenVoucher, Path: writeTemp(t, "banka.xlsx", []byte("x")), AutoClick: true, Entries: c.entries})
			if err != nil || !res.Clicked || res.Status != FileUnknown || res.Message != msgPostManual {
				t.Fatalf("sonuç %+v %v\n%s", res, err, stepsOf(e.h))
			}
			if time.Since(start) > 25*time.Second {
				t.Error("müşavir ekrandan çıkınca bekleme bitmeli")
			}
			f := e.state()
			if f.uploads != 1 || f.posts != 0 || f.cut != 0 || f.selectAlls != c.selectAlls || f.empty != c.empty {
				t.Errorf("yardımcı fiş kesmemeli, Fiş Kes'i yinelememeli: %+v", f)
			}
			if _, ok := waitedFor(e.seen, "fis_kes_manual"); !ok {
				t.Error("müşavire söylenmeli")
			}
			if _, open := e.h.dialog(); open {
				t.Error("uyarı kutusu açık kaldı")
			}
		})
	}
}

// Fiş Kes'e basıldı ama Luca sonuç yazmadı: dosya "kontrol gerekli" olur,
// yardımcı yeniden basmaz ve müşaviri bekletmez.
func TestCutUnreadResultIsUnknown(t *testing.T) {
	old := cutTimeout
	cutTimeout = 3 * time.Second
	t.Cleanup(func() { cutTimeout = old })
	e := voucherSetup(t, func(f *fakeVoucher) { f.silent = true })
	res, err := e.send(t)
	if err != nil || !res.Clicked || res.Status != FileUnknown || !strings.HasPrefix(res.Message, msgPostUnsure[:20]) {
		t.Fatalf("sonuç %+v %v", res, err)
	}
	if got := stepsOf(e.h); !strings.HasSuffix(got, "post:stopped") {
		t.Errorf("adımlar %s", got)
	}
	if f := e.state(); f.posts != 1 || f.selectAlls != 1 {
		t.Errorf("basışlar %+v", f)
	}
	if _, ok := waitedFor(e.seen, "fis_kes_manual"); ok {
		t.Error("basıldıktan sonra müşaviri bekletmemeli")
	}
}

// Öğeleri bilinmeyen adım: yardımcı yükler, hiçbir düğmeye basmaz, müşavire
// söyler.
func TestPostUnknownStepIsManual(t *testing.T) {
	quickManual(t)
	for name, au := range map[string]*AfterUploadMap{
		"yer tutucu": {List: "[data-hakan-todo='a']", VoucherMark: "Fiş No:", SelectAllButton: "[data-hakan-todo='b']", CutButton: "[data-hakan-todo='c']",
			DonePattern: `(\d+) adet`, ErrorPattern: `(\d+) hata`},
		"eski pencere tanımı": {Row: frm + "#liste div", OpenButton: frm + "#fis-kes-btn", Ready: frm + "#gizli", Button: frm + "#yukle",
			Selects: []SelectStep{{Selector: frm + "select", Param: "fis_tipi"}}, Verify: "#fis-listesi tr"},
		"tek düğme":   {List: frm + "body", VoucherMark: "Fiş No:", SelectAllButton: frm + "#fis-kes-btn", CutButton: frm + "#fis-kes-btn", DonePattern: `(\d+)`, ErrorPattern: `(\d+)`},
		"kalıp yok":   {List: frm + "body", VoucherMark: "Fiş No:", SelectAllButton: frm + "button:text('Tümünü Seç')", CutButton: frm + "#fis-kes-btn"},
		"bozuk kalıp": {List: frm + "body", VoucherMark: "Fiş No:", SelectAllButton: frm + "button:text('Tümünü Seç')", CutButton: frm + "#fis-kes-btn", DonePattern: `adet`, ErrorPattern: `(\d+)`},
	} {
		t.Run(name, func(t *testing.T) {
			if au.Known() {
				t.Fatal("adım bilinmiyor sayılmalı")
			}
			e := voucherSetup(t, nil)
			e.h.Map.Import.AfterUpload = au
			e.leaveWhenManual(t)
			res, err := e.send(t)
			if err != nil || !res.Clicked || res.Status != FileUnknown || res.Message != msgPostManual {
				t.Fatalf("sonuç %+v %v", res, err)
			}
			if f := e.state(); f.uploads != 1 || f.selectAlls != 0 || f.posts+f.empty != 0 {
				t.Errorf("yardımcı hiçbir düğmeye basmamalı: %+v", f)
			}
		})
	}
}

// Elle bekleme en geç UserTimeout'ta biter: müşavir ekranda kalsa da, Luca'nın
// uyarı kutusu açık kalsa da (#1080: bekleme 15 dakikayı geçmişti).
func TestManualWaitEndsAtTimeout(t *testing.T) {
	for name, alert := range map[string]bool{"ekranda kaldı": false, "uyarı kutusu açık kaldı": true} {
		t.Run(name, func(t *testing.T) {
			e := voucherSetup(t, func(f *fakeVoucher) { f.pending = 1 })
			e.h.Opts.UserTimeout = 4 * time.Second
			if alert {
				go func() {
					for e.h.State().Waiting != "fis_kes_manual" && e.ctx.Err() == nil {
						time.Sleep(50 * time.Millisecond)
					}
					// Müşavir hiçbir fişi işaretlemeden Fiş Kes'e bastı.
					userJS(t, e.h, `setTimeout(function(){document.querySelector("#frm3").contentDocument.querySelector("#fis-kes-btn").click()},0)`)
				}()
			}
			start := time.Now()
			res, err := e.send(t)
			took := time.Since(start)
			if err != nil || res.Status != FileUnknown || res.Message != msgPostManual {
				t.Fatalf("sonuç %+v %v", res, err)
			}
			if took > 20*time.Second {
				t.Errorf("bekleme %s sürdü; UserTimeout 4 sn", took)
			}
			if _, open := e.h.dialog(); open != alert {
				t.Errorf("uyarı kutusu açık = %v; müşavirin kutusuna dokunulmaz", open)
			}
			if f := e.state(); f.posts != 0 || f.selectAlls != 0 {
				t.Errorf("yardımcı basmamalı: %+v", f)
			}
		})
	}
}

// Müşavir Fiş Kes'i kendisi tamamlayınca yardımcı İşlem Takip'ten görür:
// dosya "aktarıldı" olur, sıra 15 dakika kilitlenmez (#1080).
func TestManualSeesAccountantCut(t *testing.T) {
	for name, c := range map[string]struct {
		set   func(f *fakeVoucher)
		want  string
		count int
	}{
		"liste doluydu, hepsi kesildi": {func(f *fakeVoucher) { f.pending = 1 }, FileOK, 2},
		"liste doluydu, biri hatalı":   {func(f *fakeVoucher) { f.pending, f.cutErrors = 1, 1 }, FileUnknown, 0},
	} {
		t.Run(name, func(t *testing.T) {
			e := voucherSetup(t, c.set)
			e.h.Opts.UserTimeout = 6 * time.Second
			go func() {
				for e.h.State().Waiting != "fis_kes_manual" && e.ctx.Err() == nil {
					time.Sleep(50 * time.Millisecond)
				}
				// Fişler gelince hepsini işaretleyip Fiş Kes'e basar.
				userJS(t, e.h, `(function(){var d=document.querySelector("#frm3").contentDocument;var t=setInterval(function(){`+
					`var c=d.querySelectorAll("#liste input");if(c.length<3)return;clearInterval(t);`+
					`c.forEach(function(x){x.checked=true});d.querySelector("#fis-kes-btn").click()},100)})()`)
			}()
			res, err := e.send(t)
			if err != nil || res.Status != c.want || res.SuccessCount != c.count {
				t.Fatalf("sonuç %+v %v", res, err)
			}
			if f := e.state(); f.selectAlls != 0 || f.posts != 1 {
				t.Errorf("basışlar %+v", f)
			}
		})
	}
}

// Ofis izni yoksa Fiş Kes'e kullanıcı basar; sonucu yardımcı okur.
func TestPostUserPresses(t *testing.T) {
	e := voucherSetup(t, nil)
	go func() {
		for e.h.State().Waiting != "upload_confirm" && e.ctx.Err() == nil {
			time.Sleep(50 * time.Millisecond)
		}
		userJS(t, e.h, `document.querySelector("#frm3").contentDocument.querySelector("#yukle").click()`)
	}()
	res, err := e.h.Import(e.ctx, ImportRequest{Screen: ScreenVoucher, Path: writeTemp(t, "banka.xlsx", []byte("x")), Entries: 2})
	if err != nil || res.Status != FileOK {
		t.Fatalf("sonuç %+v %v\n%s", res, err, stepsOf(e.h))
	}
	if _, ok := waitedFor(e.seen, "fis_kes_confirm"); !ok {
		t.Error("Fiş Kes için kullanıcı beklenmeli")
	}
	if f := e.state(); f.posts != 1 || f.cut != 2 {
		t.Fatalf("Fiş Kes %+v", f)
	}
}

// Luca'nın confirm() kutusu: yardımcı dokunmaz, yazısını maskeleyip gösterir;
// kullanıcı yanıtlayınca akış sürer, Fiş Kes yinelenmez.
func TestPostLucaDialog(t *testing.T) {
	e := voucherSetup(t, func(f *fakeVoucher) { f.confirm = true })
	var waited string
	go func() {
		for e.h.State().Waiting != "luca_dialog" && e.ctx.Err() == nil {
			time.Sleep(50 * time.Millisecond)
		}
		time.Sleep(3 * time.Second)
		var open bool
		if waited, open = e.h.dialog(); !open {
			t.Error("onay kutusunu yardımcı kapatmamalı")
		}
		if f := e.state(); f.posts != 0 {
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
	if f := e.state(); f.posts != 1 {
		t.Errorf("Fiş Kes bir kez: %+v", f)
	}
}

// Duraklatma adımların arasında etkilidir: sonraki düğmeye basılmaz.
func TestPostPause(t *testing.T) {
	e := voucherSetup(t, nil)
	paused := make(chan struct{})
	e.h.OnStep = func(ev StepEvent) {
		if ev.Key == "upload" && ev.State == StepWaiting {
			e.h.PauseSteps(true)
		}
		if ev.Key == "select_all" && ev.State == StepPaused {
			close(paused)
		}
	}
	go func() {
		<-paused
		time.Sleep(time.Second)
		if f := e.state(); f.selectAlls != 0 || f.posts != 0 {
			t.Error("duraklatılmışken düğmeye basılmamalı")
		}
		e.h.PauseSteps(false)
	}()
	if res, err := e.send(t); err != nil || res.Status != FileOK {
		t.Fatalf("sürünce tamamlanmalı: %+v %v", res, err)
	}
}

// Sonuç yazısının okunması: İşlem Takip öncekilerin altına da ekleyebilir,
// eskisini yenisiyle de değiştirebilir; değişmeyen yazı sonuç değildir.
func TestCutOutcomeRead(t *testing.T) {
	pat, ok := voucherAfterUpload().patterns()
	if !ok {
		t.Fatal("kalıplar")
	}
	const closing = "Başarılı olan fişlerin seçimleri kaldırıldı hatalı fişleri düzeltip tekrar fiş kesebilirsiniz."
	one := "İşlem Takip\n[1/1] 00003 numaralı fiş başarıyla kesildi.\n1 adet fiş kesildi.\n" + closing
	mixed := "[1/3] 00004 numaralı fiş başarıyla kesildi.\n[2/3] 770.01.001 alt hesap değildir.\n[3/3] 00005 numaralı fiş başarıyla kesildi.\n" +
		"2 adet fiş kesildi.\n1 adet fiş kesilirken hata alındı.\n" + closing
	for name, c := range map[string]struct {
		before, now   string
		found         bool
		ok, bad, bad1 int
		none          bool
	}{
		"ilk sonuç":           {"İşlem Takip", one, true, 1, 0, 0, false},
		"altına eklendi":      {one, one + "\n" + mixed, true, 2, 1, 1, false},
		"yenisiyle değişti":   {one, mixed, true, 2, 1, 1, false},
		"değişmedi":           {one, one, false, 0, 0, 0, false},
		"aynı satırda":        {"", strings.ReplaceAll(mixed, "\n", " "), true, 2, 1, 1, false},
		"işaretli fiş yok":    {one, one + "\n" + fakeNone, false, 0, 0, 0, true},
		"uyarı önceden vardı": {fakeNone, fakeNone, false, 0, 0, 0, false},
	} {
		t.Run(name, func(t *testing.T) {
			o := pat.read(c.before, c.now)
			var failed []cutLine
			for _, l := range o.lines {
				if !l.ok {
					failed = append(failed, l)
				}
			}
			if o.found != c.found || o.ok != c.ok || o.bad != c.bad || len(failed) != c.bad1 || o.none != c.none {
				t.Fatalf("okunan %+v", o)
			}
			if len(failed) == 1 && (failed[0].seq != "2" || failed[0].text != "770.01.001 alt hesap değildir.") {
				t.Errorf("hata satırı %+v", failed[0])
			}
		})
	}
	if r := cutResult(cutOutcome{found: true, ok: 1}, 2); r.Status != FileUnknown {
		t.Errorf("sayı dosyayla tutmuyorsa belirsiz olmalı: %+v", r)
	}
	if r := cutResult(cutOutcome{found: true, bad: 2}, 2); r.Status != FileFailed || len(r.Errors) != 1 {
		t.Errorf("hata satırı okunamasa da hata bildirilmeli: %+v", r)
	}
}

// Motorun kuralları: kanıtsız ya da kanıtı paylaşan adım çalışmaz, kanıt
// önceden ekrandaysa aksiyon yapılmaz, gizli öğe görünür sayılmaz.
func TestStepEngineRules(t *testing.T) {
	e := voucherSetup(t, nil)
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
		l, err := lookAt(ctx, frm+"#gizli")
		if err != nil || l.Found != 1 || l.Shown != 0 {
			t.Errorf("gizli öğe: %+v %v", l, err)
		}
		// Yedek yol: ilk yol gizliyse görünen yol seçilir.
		l, err = lookAt(ctx, frm+"#gizli"+selAlt+btn)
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
	e := voucherSetup(t, nil)
	e.h.Map.Import.AfterUpload.Checkbox = "[data-hakan-todo='kutu']"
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
		"upload_button":                  "tamam false",
		"after_upload.list":              "tamam false",
		"after_upload.select_all_button": "tamam false",
		"after_upload.cut_button":        "tamam false",
		"after_upload.checkbox":          "yer_tutucu true",
		"code_input":                     "yok true",
	} {
		if got[field] != want {
			t.Errorf("%s = %q, beklenen %q (hepsi: %v)", field, got[field], want, got)
		}
	}
	if f := e.state(); f.uploads+f.selectAlls+f.posts+f.empty != 0 {
		t.Errorf("kontrol modu bastı: %+v", f)
	}
}
