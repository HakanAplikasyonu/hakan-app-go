package helper

// Gösteri katmanı (#1036): "Neler yapabiliyorum?" ve canlı izleme. Yardımcı
// aynı işi aynı kodla yapar; gösteri açıkken her basıştan, yazıştan ve
// seçimden ÖNCE öğe Luca penceresinde çerçevelenir, imleç oraya gider ve ne
// yapılacağı tek cümleyle yazılır. Adım olayları (StepEvent) aynı motordan
// çıkar; duraklat ve sonraki adım burada da geçerlidir.
//
// Katman sayfanın formlarına dokunmaz: gölge kök içinde, tıklamayı geçiren
// (pointer-events: none) bir örtüdür.
//
// Kontrol biçiminde (gerçek Luca) yalnız safePress listesindeki düğmelere
// basılır. Listede olmayan her düğme "veri değiştirir" sayılır: çerçevelenir,
// basılmaz (ErrShowOnly). Denetim act'te, bütün basışların geçtiği yerdedir.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/notes"
)

// Çalışma biçimleri.
const (
	ShowDemo  = "demo"  // örnek Luca: her düğmeye basılır
	ShowCheck = "check" // gerçek Luca: veri değiştirmeyenlere basılır
	ShowReal  = "real"  // gerçek görev: onaylanan işin düğmeleri
)

// StepSkipped basılmadan geçilen adım (Kontrol biçimi, haritada olmayan öğe).
const StepSkipped = "skipped"

// Eylem türleri. Adım anahtarı "tür:alan"dır ("press:import.open_button").
const (
	ActPress  = "press"
	ActFill   = "fill"
	ActChoose = "choose"
	ActFile   = "file"
	ActOpen   = "open"
	ActSee    = "see"
)

// ErrShowOnly Kontrol biçiminde basılmayan düğme.
var ErrShowOnly = errors.New(notes.Say("proof_show_only"))

// safePress gerçek Luca'da Kontrol biçiminde basılabilen öğeler: ekran açan
// menü yolları, dosya penceresini açan düğme ve rapor listeleme. Buraya
// yalnız kayıt değiştirmediği bilinen öğe eklenir.
func safePress(field string) bool {
	if strings.HasSuffix(field, ".open.menu") || strings.HasSuffix(field, ".menu") {
		return true
	}
	switch field {
	case "session.portal", "session.login.submit", // kullanıcının kayıtlı hesabıyla giriş
		"import.open_button", "plan_import.open_button",
		"exports.trial_balance.list_button", "exports.payroll.list_button":
		return true
	}
	return false
}

// ShowText bir adımın adı ve tek cümlelik açıklaması.
type ShowText struct {
	Title   string `json:"title"`
	Explain string `json:"explain"`
}

// Show açık bir gösteri.
type Show struct {
	Mode string
	// Banner her an ekranda duran biçim yazısı.
	Banner string
	// Dwell bir öğe çerçevelendikten sonra basmadan önce beklenen süre;
	// gösteri sürerken SetDwell ile değişir.
	Dwell time.Duration
	// Text adım anahtarının metni (ok=false: harita alanının adı gösterilir).
	Text func(key string) (ShowText, bool)
	// Extra haritada olmayan öğeler (örnek HAKAN sayfası): seçici → alan.
	Extra map[string]string

	mu     sync.Mutex
	plan   []string
	cursor int
	// open başlamış, bitmemiş adımların plandaki yeri.
	open  map[string]int
	items map[string]*ShowItem
	order []string
}

// ShowItem turun sonunda düğme düğme sonuç.
type ShowItem struct {
	Field string `json:"field"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	// State: done | stopped | skipped
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	Count  int    `json:"count"`
}

// SetPlan beklenen adımların anahtarları, sırayla.
func (s *Show) SetPlan(keys []string) {
	s.mu.Lock()
	s.plan, s.cursor, s.open = keys, 0, map[string]int{}
	s.mu.Unlock()
}

// SetDwell hızı değiştirir.
func (s *Show) SetDwell(d time.Duration) {
	s.mu.Lock()
	s.Dwell = d
	s.mu.Unlock()
}

func (s *Show) dwell() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Dwell
}

// Items denenen öğeler, ilk deneniş sırasıyla.
func (s *Show) Items() []ShowItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ShowItem, 0, len(s.order))
	for _, k := range s.order {
		out = append(out, *s.items[k])
	}
	return out
}

// place adımın plandaki yeri (1'den; 0: planda yok). Aynı adım bitene kadar
// yerinde kalır.
func (s *Show) place(key string, end bool) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.open[key]
	if !ok {
		for i := s.cursor; i < len(s.plan) && n == 0; i++ {
			if s.plan[i] == key {
				n = i + 1
			}
		}
		if n == 0 {
			return 0
		}
		s.cursor, s.open[key] = n, n
	}
	if end {
		delete(s.open, key)
	}
	return n
}

func (s *Show) note(key, sel, title, state, reason string) {
	kind, field, ok := strings.Cut(key, ":")
	if !ok {
		return
	}
	// Planın aynı öğeye birden çok bakması listede tek satırdır.
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.items == nil {
		s.items = map[string]*ShowItem{}
	}
	id := key + "|" + sel
	it := s.items[id]
	if it == nil {
		it = &ShowItem{Field: field, Kind: kind, Title: title}
		s.items[id] = it
		s.order = append(s.order, id)
	}
	it.Count++
	// Bir kez olmayan öğe listede "olmadı" kalır.
	if it.State != StepStopped {
		it.State, it.Reason = state, reason
	}
}

func (s *Show) text(key, fallback string) ShowText {
	if s != nil && s.Text != nil {
		if t, ok := s.Text(key); ok {
			return t
		}
	}
	return ShowText{Title: fallback}
}

// SetShow gösteriyi açar (nil: kapatır). Adım kaydı baştan başlar.
func (h *Helper) SetShow(s *Show) {
	h.smu.Lock()
	h.show = s
	if s != nil {
		h.stepLog = nil
	}
	h.stepsPaused, h.stepOnce = false, false
	h.smu.Unlock()
}

func (h *Helper) showing() *Show {
	h.smu.Lock()
	defer h.smu.Unlock()
	return h.show
}

// NextStep duraklatılmışken yalnız bir adım ilerler.
func (h *Helper) NextStep() {
	h.smu.Lock()
	h.stepOnce = h.stepsPaused
	h.smu.Unlock()
}

// fieldOf seçicinin haritadaki alanı ("import.upload_button").
func (h *Helper) fieldOf(sel string) string {
	if s := h.showing(); s != nil && s.Extra[sel] != "" {
		return s.Extra[sel]
	}
	h.fieldMu.Lock()
	defer h.fieldMu.Unlock()
	m := h.CurrentMap()
	if h.fieldMap != m {
		h.fieldMap, h.fields, h.sameSel = m, map[string]string{}, map[string][]string{}
		for _, part := range []struct {
			name string
			v    any
		}{
			{"session", m.Session}, {"company", m.Company}, {"accounts", m.Accounts}, {"import", m.Import},
			{"plan_import", m.PlanImport}, {"fis_export", m.VoucherExport}, {"exports.trial_balance", m.Exports.TrialBalance},
			{"exports.payroll", m.Exports.Payroll}, {"logout", m.Logout},
		} {
			for _, sel := range openMenus(part.v, true) {
				h.fields[sel] = "luca.open.menu"
			}
			for _, f := range mapFields(part.v) {
				h.sameSel[f[1]] = append(h.sameSel[f[1]], part.name+"."+f[0])
				if _, ok := h.fields[f[1]]; !ok {
					h.fields[f[1]] = part.name + "." + f[0]
				}
			}
		}
		for _, p := range m.Popups {
			h.fields[p] = "popups"
		}
		unsafeWins(h.fields, m)
	}
	switch sel {
	case m.Session.portal():
		return "session.portal"
	case m.Company.confirm():
		return "company.confirm"
	}
	if f, ok := h.fields[sel]; ok {
		return f
	}
	return sel
}

// nameOf adımın gösterilen alanı. Aynı öğeyi birden çok alan kullanıyorsa
// (ekranın hazır işareti ile ilk dönem alanı, firma adı ile firma seçimi)
// yapılan işe uyan alanın adı yazılır. Basış izni buna değil fieldOf'a bakar.
func (h *Helper) nameOf(kind, sel string) string {
	field := h.fieldOf(sel)
	if !strings.Contains(field, ".") || actKind(field) == kind {
		return field
	}
	h.fieldMu.Lock()
	defer h.fieldMu.Unlock()
	for _, f := range h.sameSel[sel] {
		if actKind(f) == kind {
			return f
		}
	}
	return field
}

// unsafeWins aynı seçiciyi (ya da seçeneklerinden birini) hem ekran açan hem
// kayıt değiştiren bir alan kullanıyorsa öğeyi kayıt değiştiren sayar: yanlış
// yazılmış bir tanım Kontrol biçiminde gerçek kayda dokunamaz.
func unsafeWins(fields map[string]string, m *Map) {
	unsafe := map[string]string{}
	for _, sc := range m.tourScreens() {
		for _, f := range selectorsOf(sc.part) {
			if field := sc.name + "." + f[0]; actKind(field) == ActPress && !safePress(field) {
				for _, alt := range strings.Split(f[1], selAlt) {
					unsafe[strings.Join(strings.Fields(alt), " ")] = field
				}
			}
		}
	}
	for sel, field := range fields {
		if !safePress(field) {
			continue
		}
		for _, alt := range strings.Split(sel, selAlt) {
			if u := unsafe[strings.Join(strings.Fields(alt), " ")]; u != "" {
				fields[sel] = u
			}
		}
	}
}

// act yardımcının sayfada yaptığı her eylemin geçtiği yer. Gösteri kapalıysa
// eylemi yapar; açıksa önce öğeyi gösterir, duraklatmayı bekler, sonra yapar
// ve sonucunu bildirir. Kontrol biçiminde izinli olmayan eylem YAPILMAZ.
func (h *Helper) act(ctx context.Context, kind, sel string, fn func() error) error {
	s := h.showing()
	if s == nil {
		h.settle(ctx, sel)
		return fn()
	}
	field := h.fieldOf(sel)
	key := kind + ":" + h.nameOf(kind, sel)
	if err := h.present(ctx, key, sel, ""); err != nil {
		return err
	}
	if err := s.allowed(kind, field); err != nil {
		h.emitShow(key, StepEvent{State: StepSkipped, Target: sel, Saw: err.Error()})
		return err
	}
	h.settle(ctx, sel)
	err := fn()
	switch {
	case err == nil:
		h.emitShow(key, StepEvent{State: StepDone, Target: sel})
	case ctx.Err() != nil:
	default:
		h.emitShow(key, StepEvent{State: StepStopped, Target: sel, Saw: mask(err.Error(), 200)})
	}
	return err
}

// settleMax settle'ın en uzun beklemesi.
const settleMax = 5 * time.Second

// settle eylemden önce sayfanın (ve seçicinin çerçevesinin) yüklenmesinin
// bitmesini bekler. Öğe ekranda görünür görünmez basılırsa sayfanın betiği
// henüz çalışmamış olabilir: basış ya da seçim sessizce boşa gider (firma /
// dönem seçiminden sonra sayfa yenilenirken görüldü). En iyi çabadır: süre
// dolarsa ya da sayfa yanıt vermezse (uyarı kutusu) eylem yine yapılır.
func (h *Helper) settle(ctx context.Context, sel string) {
	frame := "null"
	if first, _, _ := strings.Cut(sel, selAlt); strings.Contains(first, selFrame) {
		frame = "document.querySelector(" + js(frameOf(first)) + ")"
	}
	loaded := `(function(){if(document.readyState!=="complete")return false;var f=null,d=null;try{f=` + frame +
		`;d=f&&f.contentDocument}catch(x){}return !d||d.readyState==="complete"})()`
	deadline := time.Now().Add(min(h.Opts.ReadyTimeout, settleMax))
	for ctx.Err() == nil {
		if _, open := h.dialog(); open {
			return
		}
		pctx, cancel := context.WithTimeout(ctx, time.Second)
		ok, err := chromedp.Run(pctx, chromedp.Evaluate[bool](loaded))
		cancel()
		if (err == nil && ok) || time.Now().After(deadline) {
			return
		}
		if sleep(ctx, 50*time.Millisecond) != nil {
			return
		}
	}
}

// allowed Kontrol biçiminin basış kuralı.
func (s *Show) allowed(kind, field string) error {
	if s.Mode != ShowCheck || kind == ActSee || kind == ActOpen || (kind == ActPress && safePress(field)) ||
		(kind == ActFill && strings.HasPrefix(field, "session.login.")) {
		return nil
	}
	return ErrShowOnly
}

// present adımı başlatır: başladı olayı, çerçeve, cümle, bekleme, duraklatma.
func (h *Helper) present(ctx context.Context, key, sel, expect string) error {
	s := h.showing()
	if s == nil {
		return nil
	}
	h.emitShow(key, StepEvent{State: StepStarted, Target: sel, Expect: expect})
	t := s.text(key, h.titleFor(key))
	h.point(ctx, s, sel, t, "")
	if err := sleep(ctx, s.dwell()); err != nil {
		return err
	}
	return h.waitUnpaused(ctx, func() { h.emitShow(key, StepEvent{State: StepPaused, Target: sel, Expect: expect}) })
}

// see öğenin göründüğünü çerçeveyle gösterir (hiçbir şeye basmaz).
func (h *Helper) see(ctx context.Context, sel string) error {
	return h.act(ctx, ActSee, sel, func() error { return nil })
}

// ShowDo harita dışı bir adım (senaryonun kendi sayfaları). sel boşsa yalnız
// cümle gösterilir. fn gördüğünü döner.
func (h *Helper) ShowDo(ctx context.Context, key, sel, expect string, fn func(ctx context.Context) (string, error)) error {
	return h.runOp(ctx, func(ctx context.Context) error {
		if err := h.present(ctx, key, sel, expect); err != nil {
			return err
		}
		saw, err := fn(ctx)
		state := StepDone
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			state, saw = StepStopped, nonEmptyStr(saw, err.Error())
		}
		h.emitShow(key, StepEvent{State: state, Target: sel, Expect: expect, Saw: mask(saw, 200)})
		return err
	})
}

// ShowPress örnek HAKAN sayfasındaki bir düğmeye gösterip basar.
func (h *Helper) ShowPress(ctx context.Context, sel string) error {
	return h.runOp(ctx, func(ctx context.Context) error { return h.click(ctx, sel) })
}

// ShowVisit örnek sayfaya gider ve hazır işaretini bekler.
func (h *Helper) ShowVisit(ctx context.Context, path, ready string) error {
	return h.runOp(ctx, func(ctx context.Context) error { return h.visit(ctx, path, ready) })
}

// ShowHome Luca'nın başlangıç sayfasına döner (örnek HAKAN sayfasından sonra).
func (h *Helper) ShowHome(ctx context.Context) error {
	return h.runOp(ctx, func(ctx context.Context) error {
		m := h.CurrentMap()
		start, err := m.Resolve(m.StartURL)
		if err != nil {
			return err
		}
		return chromedp.Do(ctx, chromedp.Navigate(start))
	})
}

// ShowWait seçicinin yazısında want görünene kadar bekler.
func (h *Helper) ShowWait(ctx context.Context, sel, want string) (string, error) {
	deadline := time.Now().Add(h.Opts.ReadyTimeout)
	for {
		t, err := textOf(ctx, sel)
		if err == nil && t != nil && strings.Contains(*t, want) {
			return want, nil
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("%w (%s)", ErrScreenChanged, sel)
		}
		if err := sleep(ctx, h.Opts.PollEvery); err != nil {
			return "", err
		}
	}
}

// ShowEnd sayfadaki örtüyü kaldırır; message doluysa son cümle kalır.
func (h *Helper) ShowEnd(ctx context.Context, message string, ok bool) {
	s := h.showing()
	if s == nil {
		return
	}
	_ = h.runOp(ctx, func(ctx context.Context) error {
		tone := "ok"
		if !ok {
			tone = "dur"
		}
		h.point(ctx, s, "", ShowText{Title: message}, tone)
		return nil
	})
}

// Snapshot pencerenin o anki görüntüsü (PNG). Testte duran adımın ekranı CI
// artefaktı olur (örnek Luca: uydurma veri). Ops kilidini beklemez: takılan
// bir adımın ekranı da alınabilir.
func (h *Helper) Snapshot(parent context.Context) ([]byte, error) {
	tab := h.workPage()
	if tab == nil {
		return nil, ErrNotOpen
	}
	ctx, cancel := context.WithTimeout(tab, 10*time.Second)
	defer cancel()
	defer context.AfterFunc(parent, cancel)()
	return chromedp.Run(ctx, chromedp.CaptureScreenshot())
}

func (h *Helper) titleFor(key string) string {
	if _, f, ok := strings.Cut(key, ":"); ok {
		return f
	}
	return key
}

// emitShow gösteri adımının olayı: metin ve plandaki yer eklenir.
func (h *Helper) emitShow(key string, ev StepEvent) {
	ev.Key = key
	h.emitStep(ev)
}

// decorate adım olayına gösterinin metnini ve plandaki yerini ekler; biten
// öğeyi sonuç listesine yazar.
func (s *Show) decorate(ev *StepEvent, fallback string) {
	end := ev.State == StepDone || ev.State == StepStopped || ev.State == StepSkipped
	t := s.text(ev.Key, nonEmptyStr(ev.Title, fallback))
	ev.Title, ev.Explain = t.Title, t.Explain
	ev.Place = s.place(ev.Key, end)
	if end {
		s.note(ev.item, ev.Target, ev.Title, ev.State, ev.Saw)
	}
}

// itemKey sonuç listesindeki anahtar: adım motorunun adımları (upload,
// post_window, post …) haritadaki öğelerine bağlanır.
func (h *Helper) itemKey(ev StepEvent) string {
	if strings.Contains(ev.Key, ":") || ev.Target == "" || ev.Key == keyUploadSeen {
		return ev.Key
	}
	kind := ActPress
	switch {
	case strings.HasPrefix(ev.Key, "select_"):
		kind = ActChoose
	case ev.Key == "upload" || ev.Key == "cut_check":
		kind = ActSee
	}
	return kind + ":" + h.fieldOf(ev.Target)
}

// point örtüyü çizer. Hata gösteriyi durdurmaz: örtü çizilemeyen sayfada iş
// yine adım listesinden izlenir.
func (h *Helper) point(ctx context.Context, s *Show, sel string, t ShowText, tone string) {
	pctx, cancel := context.WithTimeout(ctx, proofTimeout)
	defer cancel()
	el := "null"
	if strings.TrimSpace(sel) != "" {
		el = jsShown(sel, `return es[0]||null`)
	}
	_, _ = chromedp.Run(pctx, chromedp.Evaluate[chromedp.Void](`(function(){try{`+showJS+`(`+el+`,`+js(s.Banner)+`,`+js(s.Mode)+`,`+
		js(t.Title)+`,`+js(t.Explain)+`,`+js(tone)+`)}catch(e){}})()`))
}

// showJS örtü: en üstteki erişilebilir belgeye (frameset değilse) tek bir
// gölge köklü öğe koyar. Öğenin yeri çerçeveler boyunca toplanır.
const showJS = `(function(el,banner,mode,title,explain,tone){` +
	`var d=document;var host=d.getElementById("hakan-gosteri");` +
	`if(!host){host=d.createElement("div");host.id="hakan-gosteri";host.setAttribute("aria-hidden","true");` +
	`host.style.cssText="all:initial;position:fixed;inset:0;z-index:2147483647;pointer-events:none";` +
	`(d.body||d.documentElement).appendChild(host);var r=host.attachShadow({mode:"open"});` +
	`r.innerHTML="<style>*{box-sizing:border-box;font-family:Inter,system-ui,-apple-system,Segoe UI,sans-serif}` +
	`.b{position:fixed;top:0;left:50%;transform:translateX(-50%);padding:7px 16px;border-radius:0 0 10px 10px;background:#0d0d0d;color:#fff;font-size:13px;font-weight:700;white-space:nowrap}` +
	`.b.kontrol{background:#1b4fd6}.b.gercek{background:#b42318}` +
	`.f{position:fixed;border:3px solid #58e03a;border-radius:8px;box-shadow:0 0 0 2px #0d0d0d,0 0 0 9999px rgba(13,13,13,.34);transition:all .45s cubic-bezier(.2,.8,.2,1)}` +
	`.c{position:fixed;width:26px;height:26px;transition:all .45s cubic-bezier(.2,.8,.2,1);filter:drop-shadow(0 2px 3px rgba(0,0,0,.4))}` +
	`.k{position:fixed;max-width:380px;padding:12px 16px;border-radius:12px;background:#0d0d0d;color:#fff;transition:all .45s cubic-bezier(.2,.8,.2,1)}` +
	`.k b{display:block;font-size:15px;line-height:1.3}.k span{display:block;margin-top:4px;font-size:13px;line-height:1.45;color:#d6d6d6}.k span:empty{display:none}` +
	`.k.ok{background:#14651f}.k.dur{background:#8f1d13}.gizli{display:none}` +
	`@media (prefers-reduced-motion:reduce){.f,.c,.k{transition:none}}</style>` +
	`<div class=b></div><div class=f></div><svg class=c viewBox='0 0 24 24'><path d='M5 2l14 11-6.4.8L16 21l-3 1.3-3.3-7L5 19z' fill='#fff' stroke='#0d0d0d' stroke-width='1.6' stroke-linejoin='round'/></svg><div class=k><b></b><span></span></div>"}` +
	`var q=function(s){return host.shadowRoot.querySelector(s)};` +
	`q(".b").textContent=banner;q(".b").className="b "+mode;var f=q(".f"),c=q(".c"),k=q(".k");` +
	`k.querySelector("b").textContent=title;k.querySelector("span").textContent=explain;k.className="k "+tone;k.classList.toggle("gizli",!title);` +
	`var W=innerWidth,H=innerHeight;f.classList.toggle("gizli",!el);c.classList.toggle("gizli",!el);` +
	`if(!el){k.style.left=Math.max(12,(W-k.offsetWidth)/2)+"px";k.style.top=(H-k.offsetHeight-28)+"px";return}` +
	`try{el.scrollIntoView({block:"center",inline:"nearest"})}catch(e){}` +
	`var b=el.getBoundingClientRect(),x=b.left,y=b.top,w=el.ownerDocument.defaultView;` +
	// Çerçevenin (iframe) dışında kalan bölüm kırpılır: üst menü boyanmaz.
	`var r=x+b.width,o=y+b.height;` +
	`while(w&&w!==window){var fr=null;try{fr=w.frameElement}catch(e){}if(!fr)break;var p=fr.getBoundingClientRect(),dx=p.left+fr.clientLeft,dy=p.top+fr.clientTop;` +
	`x=Math.max(x+dx,p.left);y=Math.max(y+dy,p.top);r=Math.min(r+dx,p.right);o=Math.min(o+dy,p.bottom);w=fr.ownerDocument.defaultView}` +
	`x=Math.max(8,Math.min(x,W-24));y=Math.max(8,Math.min(y,H-24));var bw=Math.max(16,Math.min(r,W-8)-x),bh=Math.max(16,Math.min(o,H-8)-y);` +
	`f.style.left=(x-6)+"px";f.style.top=(y-6)+"px";f.style.width=(bw+12)+"px";f.style.height=(bh+12)+"px";` +
	`c.style.left=(x+Math.min(bw*.6,bw-6))+"px";c.style.top=(y+Math.min(bh*.55,60))+"px";` +
	`var ky=y+bh+26;if(ky+k.offsetHeight>H-8)ky=y-k.offsetHeight-22;if(ky<44)ky=Math.max(44,H-k.offsetHeight-20);` +
	`k.style.left=Math.max(12,Math.min(x,W-k.offsetWidth-12))+"px";k.style.top=ky+"px"})`

// mapFields haritanın bir bölümündeki bütün seçiciler: (alan yolu, seçici).
// selectorsOf'tan farkı: ekran açma menüleri de vardır (".open.menu").
func mapFields(part any) [][2]string {
	out := selectorsOf(part)
	for _, sel := range openMenus(part, false) {
		out = append(out, [2]string{"open.menu", sel})
	}
	return out
}

// openMenus ekranı açan menü öğeleri. top: yalnız üst menüler (alt öğesi
// olanlar); değilse yalnız ekranın kendi öğesi.
func openMenus(part any, top bool) []string {
	var steps []OpenStep
	var out []string
	switch p := part.(type) {
	case AccountsMap:
		steps = p.Open
	case ImportMap:
		steps = p.Open
	case *ListScreenMap:
		if p != nil {
			steps = p.Open
		}
	case *ReportMap:
		if p != nil {
			steps = p.Open
			steps = append(append([]OpenStep(nil), steps...), OpenStep{Menu: p.Menu})
		}
	}
	for _, s := range steps {
		n := len(s.Menu) - 1
		switch {
		case n < 0:
		case top:
			out = append(out, s.Menu[:n]...)
		default:
			out = append(out, s.Menu[n])
		}
	}
	return out
}
