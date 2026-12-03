package tur

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/helper"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/ornek"
)

//go:embed metin_tr.json metin_en.json
var metinler embed.FS

// Metin senaryo ve adım metinleri: anahtar → başlık, açıklama.
type Metin map[string]helper.ShowText

// Metinler dilin metinleri (bilinmeyen dil: Türkçe).
func Metinler(dil string) Metin {
	if !strings.HasPrefix(dil, "en") {
		dil = "tr"
	} else {
		dil = "en"
	}
	raw, err := metinler.ReadFile("metin_" + dil + ".json")
	if err != nil {
		return Metin{}
	}
	m := Metin{}
	_ = json.Unmarshal(raw, &m)
	return m
}

func (m Metin) bul(key string) (helper.ShowText, bool) {
	t, ok := m[key]
	return t, ok
}

// Hatalar (arayüz koduna göre çevirir).
var (
	ErrSuruyor   = errors.New("başka bir gösteri sürüyor")
	ErrBilinmez  = errors.New("bilinmeyen senaryo")
	ErrBitti     = errors.New("süren gösteri yok")
	ErrLucaYok   = errors.New("luca penceresi ve oturumu açık değil")
	ErrHaritaYok = errors.New("gerçek Luca ekranları henüz tanıtılmadı")
	ErrOnayYok   = errors.New("onay bekleyen iş yok")
)

// Hızlar: öğe çerçevelendikten sonra basmadan önce beklenen süre.
var hizlar = map[string]time.Duration{"normal": 1100 * time.Millisecond, "yavas": 2800 * time.Millisecond}

// AdimBilgi plandaki bir adım.
type AdimBilgi struct {
	Key string `json:"key"`
	helper.ShowText
}

// Kart senaryo kartı.
type Kart struct {
	ID string `json:"id"`
	helper.ShowText
	Seconds int         `json:"seconds"`
	Plan    []AdimBilgi `json:"plan"`
	// Sample ekranlar örnek Luca'dadır; gerçek Luca kaydıyla doğrulanmadı.
	Sample bool `json:"sample"`
	// LastOK son başarılı Gösterim.
	LastOK *time.Time `json:"last_ok,omitempty"`
}

// Ekran tam turda seçilebilen ekran.
type Ekran struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Sonuc biten gösteri.
type Sonuc struct {
	// Outcome: ok | stopped (kanıt gelmedi) | cancelled (kullanıcı durdurdu) |
	// closed (pencere kapandı)
	Outcome string `json:"outcome"`
	Message string `json:"message,omitempty"`
	// Written durdurulan işte Luca'da kalmış olabilecek şey: "" | uploaded | cut
	Written string            `json:"written,omitempty"`
	Items   []helper.ShowItem `json:"items"`
	At      time.Time         `json:"at"`
}

// Durum arayüze giden özet.
type Durum struct {
	Active   bool        `json:"active"`
	Mode     string      `json:"mode,omitempty"`
	Scenario string      `json:"scenario,omitempty"`
	Title    string      `json:"title,omitempty"`
	Screen   string      `json:"screen,omitempty"`
	Speed    string      `json:"speed"`
	Paused   bool        `json:"paused"`
	Plan     []AdimBilgi `json:"plan"`
	// Waiting gerçek iş beklenirken: "task" (sıradaki iş), "approval" (onay).
	Waiting string             `json:"waiting,omitempty"`
	Review  *helper.ReviewTask `json:"review,omitempty"`
	Result  *Sonuc             `json:"result,omitempty"`
	// WindowOpen gösteri penceresi hâlâ açık (bitince kullanıcı bakabilsin).
	WindowOpen bool `json:"window_open"`
}

// Istek başlatma isteği.
type Istek struct {
	Scenario string       `json:"scenario"`
	Screen   string       `json:"screen"`
	Mode     string       `json:"mode"`
	Speed    string       `json:"speed"`
	Lang     string       `json:"lang"`
	Window   *helper.Rect `json:"window"`
}

// Tur gösterileri yönetir; aynı anda bir gösteri.
type Tur struct {
	// Dir son başarı kaydının ve geçici gösteri klasörünün yeri.
	Dir string
	// Luca gerçek çalıştırıcı (Kontrol ve Gerçek biçimleri).
	Luca *helper.Runner
	// Emit durum, EmitStep adım olayı.
	Emit     func(Durum)
	EmitStep func(helper.StepEvent)
	// Opts gösterim tarayıcısının ayarları (testte başsız).
	Opts helper.Options

	mu     sync.Mutex
	d      Durum
	h      *helper.Helper // süren (ya da penceresi açık) gösterinin tarayıcısı
	show   *helper.Show
	stop   context.CancelFunc
	halted bool
	onay   chan bool
	temiz  func()
	done   chan struct{}

	// boz testte örnek Luca'nın davranışını değiştirir; luca son örnek Luca.
	boz  func(*ornek.Ayar)
	luca *ornek.Luca
}

// Kartlar senaryo listesi ve tam turun ekranları.
func (t *Tur) Kartlar(dil string) ([]Kart, []Ekran) {
	m, son := Metinler(dil), t.sonlar()
	kart := func(s Senaryo) Kart {
		k := Kart{ID: s.Kimlik, ShowText: m["senaryo."+s.Kimlik], Seconds: s.Saniye, Sample: s.Ornekten, Plan: planBilgi(m, s.Plan)}
		if at, ok := son[s.Kimlik]; ok {
			k.LastOK = &at
		}
		return k
	}
	out := make([]Kart, 0, len(Senaryolar)+1)
	for _, s := range Senaryolar {
		out = append(out, kart(s))
	}
	tam, _ := senaryo(TamTur, "")
	out = append(out, kart(tam))
	var ek []Ekran
	for _, p := range Parcalar {
		ek = append(ek, Ekran{p.kimlik, m["ekran."+p.kimlik].Title})
	}
	return out, ek
}

func planBilgi(m Metin, plan []string) []AdimBilgi {
	out := make([]AdimBilgi, 0, len(plan))
	for _, k := range plan {
		out = append(out, AdimBilgi{k, m[k]})
	}
	return out
}

// Durum özet.
func (t *Tur) Durum() Durum {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.durumLocked()
}

func (t *Tur) durumLocked() Durum {
	d := t.d
	if d.Speed == "" {
		d.Speed = "normal"
	}
	if d.Plan == nil {
		d.Plan = []AdimBilgi{}
	}
	if t.h != nil {
		d.Paused = d.Active && t.h.StepsPaused()
		d.WindowOpen = d.Mode == helper.ShowDemo && t.h.State().Open
	}
	return d
}

// Adimlar süren ya da son gösterinin adım olayları.
func (t *Tur) Adimlar(after int) []helper.StepEvent {
	t.mu.Lock()
	h := t.h
	t.mu.Unlock()
	if h == nil {
		return []helper.StepEvent{}
	}
	return h.Steps(after)
}

func (t *Tur) bildir() {
	if t.Emit != nil {
		t.Emit(t.Durum())
	}
}

// Baslat gösteriyi başlatır; sonuç olaylarla gelir.
func (t *Tur) Baslat(req Istek) error {
	if _, ok := hizlar[req.Speed]; !ok {
		req.Speed = "normal"
	}
	m := Metinler(req.Lang)
	t.mu.Lock()
	if t.d.Active {
		t.mu.Unlock()
		return ErrSuruyor
	}
	t.mu.Unlock()
	t.PencereyiKapat()
	show := &helper.Show{Mode: req.Mode, Banner: m["bicim."+req.Mode].Title, Dwell: hizlar[req.Speed], Text: m.bul,
		Extra: map[string]string{"#gonder": "hakan.gonder", "#is-durum": "hakan.is", "#belgeler": "hakan.belgeler"}}
	d := Durum{Active: true, Mode: req.Mode, Scenario: req.Scenario, Screen: req.Screen, Speed: req.Speed, Title: m["senaryo."+req.Scenario].Title}
	switch req.Mode {
	case helper.ShowDemo:
		return t.gosterim(req, m, show, d)
	case helper.ShowCheck:
		return t.kontrol(req, m, show, d)
	case helper.ShowReal:
		return t.gercek(req, m, show, d)
	}
	return ErrBilinmez
}

// kur süren gösteriyi kaydeder.
func (t *Tur) kur(h *helper.Helper, show *helper.Show, d Durum, temiz func()) (context.Context, error) {
	ctx, cancel := context.WithCancel(context.Background())
	t.mu.Lock()
	if t.d.Active {
		t.mu.Unlock()
		cancel()
		return nil, ErrSuruyor
	}
	t.h, t.show, t.d, t.stop, t.halted, t.temiz = h, show, d, cancel, false, temiz
	t.done = make(chan struct{})
	t.mu.Unlock()
	t.bildir()
	return ctx, nil
}

func (t *Tur) gosterim(req Istek, m Metin, show *helper.Show, d Durum) error {
	s, ok := senaryo(req.Scenario, req.Screen)
	if !ok {
		return ErrBilinmez
	}
	if t.Opts.ExecPath == "" {
		if _, err := helper.FindBrowser(); err != nil {
			return err
		}
	}
	dir, err := os.MkdirTemp(t.gecici(), "gosteri-")
	if err != nil {
		return err
	}
	if t.boz != nil {
		t.boz(&s.ayar)
	}
	l, err := ornek.Baslat(s.ayar)
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	hm, err := helper.ParseMap(l.Harita())
	if err != nil {
		l.Kapat()
		_ = os.RemoveAll(dir)
		return err
	}
	o := t.Opts
	o.ProfileDir, o.Window = filepath.Join(dir, "profil"), req.Window
	if o.ReadyTimeout == 0 {
		o.ReadyTimeout = 12 * time.Second
	}
	if s.Dur {
		o.ReadyTimeout = min(o.ReadyTimeout, 4*time.Second)
	}
	if o.UserTimeout == 0 {
		o.UserTimeout = 45 * time.Second
	}
	o.LoginTimeout = o.UserTimeout
	o.PollEvery = 200 * time.Millisecond
	h := helper.New(hm, o, nil)
	h.OnStep = t.EmitStep
	show.SetPlan(s.Plan)
	h.SetShow(show)
	d.Plan = planBilgi(m, s.Plan)
	temiz := func() {
		h.Close()
		l.Kapat()
		_ = os.RemoveAll(dir)
	}
	t.luca = l
	ctx, err := t.kur(h, show, d, temiz)
	if err != nil {
		temiz()
		return err
	}
	go func() {
		err := h.Open()
		if err == nil {
			err = s.calis(ctx, &oyun{h: h, luca: l, dir: dir})
		}
		if err == nil {
			t.basariYaz(s, req.Screen)
		}
		t.bitir(err, m, h)
	}()
	return nil
}

func (t *Tur) kontrol(req Istek, m Metin, show *helper.Show, d Durum) error {
	r := t.Luca
	if r == nil {
		return ErrLucaYok
	}
	if r.Helper.CurrentMap().Placeholder {
		return ErrHaritaYok
	}
	ok, err := r.Helper.SessionOpen(context.Background())
	if err != nil || !ok {
		return ErrLucaYok
	}
	if err := r.HoldForGuide(true); err != nil {
		return err
	}
	ctx, err := t.kur(r.Helper, show, d, nil)
	if err != nil {
		_ = r.HoldForGuide(false)
		return err
	}
	r.Helper.SetShow(show)
	go func() {
		r.Helper.PlaceWindow(req.Window)
		err := r.Helper.CheckTour(ctx, req.Screen)
		t.bitir(err, m, r.Helper)
		r.Helper.SetShow(nil)
		_ = r.HoldForGuide(false)
		r.Kick()
	}()
	return nil
}

// gercek sıradaki gerçek işi bekler, göstermeden ve onay almadan başlatmaz.
func (t *Tur) gercek(req Istek, m Metin, show *helper.Show, d Durum) error {
	r := t.Luca
	if r == nil {
		return ErrLucaYok
	}
	if r.Helper.CurrentMap().Placeholder {
		return ErrHaritaYok
	}
	if r.Status().Current != nil {
		return helper.ErrBusy
	}
	r.Helper.PlaceWindow(req.Window)
	d.Waiting = "task"
	acikti := r.Polling()
	ctx, err := t.kur(r.Helper, show, d, nil)
	if err != nil {
		return err
	}
	var once sync.Once
	son := func(err error) {
		once.Do(func() {
			if !acikti {
				r.StopPolling()
			}
			r.SetReview(nil)
			t.bitir(err, m, r.Helper)
		})
	}
	r.SetReview(&helper.Review{
		Show: show,
		Ask: func(tctx context.Context, rt helper.ReviewTask) bool {
			c := make(chan bool, 1)
			t.mu.Lock()
			t.onay, t.d.Waiting, t.d.Review = c, "approval", &rt
			t.mu.Unlock()
			t.bildir()
			evet := false
			select {
			case evet = <-c:
			case <-ctx.Done():
			case <-tctx.Done():
			}
			t.mu.Lock()
			t.onay, t.d.Waiting = nil, ""
			t.mu.Unlock()
			if !evet {
				son(context.Canceled)
				return false
			}
			t.bildir()
			return true
		},
		Done: func(ev helper.TaskEvent) bool {
			switch ev.Outcome {
			case helper.OutcomeDone, helper.OutcomeNothing:
				son(nil)
			default:
				son(errors.New(nonEmpty(ev.Reason, "iş tamamlanmadı")))
			}
			return !acikti
		},
	})
	go func() {
		<-ctx.Done()
		son(context.Canceled)
	}()
	return r.Enable()
}

// Onay gösterilen işi başlatır ya da bırakır.
func (t *Tur) Onay(evet bool) error {
	t.mu.Lock()
	c := t.onay
	t.mu.Unlock()
	if c == nil {
		return ErrOnayYok
	}
	select {
	case c <- evet:
	default:
	}
	return nil
}

// bitir sonucu yazar; gösterim penceresi açık kalır.
func (t *Tur) bitir(err error, m Metin, h *helper.Helper) {
	t.mu.Lock()
	if !t.d.Active {
		t.mu.Unlock()
		return
	}
	show, halted, stop, demo := t.show, t.halted, t.stop, t.d.Mode == helper.ShowDemo
	t.mu.Unlock()
	res := &Sonuc{Outcome: "ok", Items: show.Items(), At: time.Now().UTC()}
	switch {
	case err == nil:
	case halted:
		res.Outcome = "cancelled"
	case demo && !h.State().Open:
		res.Outcome = "closed"
	default:
		res.Outcome, res.Message = "stopped", helper.MaskText(err.Error(), 400)
		slog.Info("gösteri durdu", "err", res.Message)
	}
	if res.Outcome != "ok" {
		res.Written = yazilmis(res.Items)
	}
	if !halted || demo {
		ectx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		h.ShowEnd(ectx, m["bitti."+res.Outcome].Title, res.Outcome == "ok")
		cancel()
	}
	h.PauseSteps(false)
	stop()
	t.mu.Lock()
	t.d.Active, t.d.Waiting, t.d.Result = false, "", res
	done := t.done
	t.mu.Unlock()
	close(done)
	t.bildir()
}

// yazilmis durdurulan işte Luca'ya basılmış olan son yazma düğmesi.
func yazilmis(items []helper.ShowItem) string {
	out := ""
	for _, it := range items {
		if it.Kind != helper.ActPress || it.State == helper.StepSkipped {
			continue
		}
		switch it.Field {
		case "import.upload_button", "plan_import.upload_button":
			if out == "" {
				out = "uploaded"
			}
		case "import.after_upload.button":
			out = "cut"
		}
	}
	return out
}

// Durdur süren gösteriyi bitirir.
func (t *Tur) Durdur() error {
	t.mu.Lock()
	if !t.d.Active {
		t.mu.Unlock()
		return ErrBitti
	}
	t.halted = true
	stop, gercekIs, done := t.stop, t.d.Mode == helper.ShowReal && t.d.Waiting == "", t.done
	t.mu.Unlock()
	if gercekIs {
		// Çalışan gerçek görev günlük iptal yolundan durur: Yükle'ye
		// basıldıysa görev "kontrol gerekli" kalır.
		if err := t.Luca.CancelCurrent(); err != nil && !errors.Is(err, helper.ErrNoTask) {
			return err
		}
		// Sonuç sunucuya yazılana kadar beklenir.
		select {
		case <-done:
		case <-time.After(15 * time.Second):
		}
	}
	stop()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
	}
	return nil
}

// Duraklat sonraki adımın başında durdurur ya da sürdürür.
func (t *Tur) Duraklat(on bool) error { return t.surerken(func(h *helper.Helper) { h.PauseSteps(on) }) }

// Sonraki duraklatılmışken bir adım ilerler.
func (t *Tur) Sonraki() error { return t.surerken(func(h *helper.Helper) { h.NextStep() }) }

func (t *Tur) surerken(fn func(h *helper.Helper)) error {
	t.mu.Lock()
	h, active := t.h, t.d.Active
	t.mu.Unlock()
	if !active {
		return ErrBitti
	}
	fn(h)
	t.bildir()
	return nil
}

// Hiz gösteri sürerken hızı değiştirir.
func (t *Tur) Hiz(hiz string) error {
	dw, ok := hizlar[hiz]
	if !ok {
		return fmt.Errorf("bilinmeyen hız: %s", hiz)
	}
	t.mu.Lock()
	t.d.Speed = hiz
	if t.show != nil {
		t.show.SetDwell(dw)
	}
	t.mu.Unlock()
	t.bildir()
	return nil
}

// PencereyiKapat biten gösterimin penceresini ve geçici dosyalarını kaldırır.
func (t *Tur) PencereyiKapat() {
	t.mu.Lock()
	if t.d.Active {
		t.mu.Unlock()
		return
	}
	temiz := t.temiz
	t.temiz = nil
	t.mu.Unlock()
	if temiz != nil {
		temiz()
		t.bildir()
	}
}

// Kapat uygulama kapanırken çağrılır.
func (t *Tur) Kapat() {
	_ = t.Durdur()
	t.PencereyiKapat()
}

// gecici gösteri klasörlerinin yeri; çökmeden kalanlar silinir.
func (t *Tur) gecici() string {
	p := filepath.Join(t.Dir, "gosteri")
	_ = os.RemoveAll(p)
	if os.MkdirAll(p, 0o700) != nil {
		return ""
	}
	return p
}

// --- Son başarı kaydı (guide.json): yalnız senaryo adı ve zaman ----------------

func (t *Tur) sonYolu() string { return filepath.Join(t.Dir, "guide.json") }

func (t *Tur) sonlar() map[string]time.Time {
	out := map[string]time.Time{}
	if raw, err := os.ReadFile(t.sonYolu()); err == nil {
		_ = json.Unmarshal(raw, &out)
	}
	return out
}

func (t *Tur) basariYaz(s Senaryo, ekran string) {
	if ekran != "" {
		return
	}
	m := t.sonlar()
	m[s.Kimlik] = time.Now().UTC()
	if raw, err := json.Marshal(m); err == nil {
		_ = os.WriteFile(t.sonYolu(), raw, 0o600)
	}
}
