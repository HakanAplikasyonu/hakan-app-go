// Package tur "Neler yapabiliyorum?": HAKAN'ın işini kullanıcının gerçek
// Luca'sında, kayıtlı hesabıyla gösterir (#1036).
//
// İki biçim:
//
//	kontrol  Luca'yı açar, girer, ekranları gezer; kayıt değiştiren düğme yalnız gösterilir
//	gercek   sıradaki gerçek aktarım; başlamadan ne yazılacağı gösterilir ve onay alınır
//
// Örnek Luca (ornek paketi) üründe yoktur: aynı motorun sınamasıdır ve yalnız
// test dosyalarından kullanılır (senaryo_test.go).
package tur

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/helper"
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
	ErrLucaYok   = errors.New("luca bu bilgisayarda açılamıyor")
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

// Ekran gerçek Luca'da gösterilebilen bir ekran.
type Ekran struct {
	ID string `json:"id"`
	helper.ShowText
	// Known ekran gerçek Luca'dan tanındı.
	Known bool `json:"known"`
}

// Giris yalnız Luca'ya giren tur.
const Giris = "session"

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
	// Luca günlük işin çalıştırıcısı.
	Luca *helper.Runner
	// Emit durum, EmitStep adım olayı.
	Emit     func(Durum)
	EmitStep func(helper.StepEvent)

	mu     sync.Mutex
	d      Durum
	h      *helper.Helper // süren (ya da penceresi açık) gösterinin tarayıcısı
	show   *helper.Show
	stop   context.CancelFunc
	halted bool
	onay   chan bool
	temiz  func()
	done   chan struct{}

	// deneme testte örnek Luca'lı gösterim; üründe yoktur.
	deneme func(req Istek, m Metin, show *helper.Show, d Durum) error
}

// Ekranlar Luca'da gösterilebilen ekranlar, gezilme sırasıyla.
func (t *Tur) Ekranlar(dil string) []Ekran {
	m := Metinler(dil)
	out := []Ekran{{Giris, m["ekran."+Giris], true}}
	if t.Luca == nil {
		return out
	}
	for _, sc := range helper.TourScreens(t.Luca.Helper.CurrentMap()) {
		out = append(out, Ekran{sc.Name, m["ekran."+sc.Name], sc.Known})
	}
	return out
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
	d := Durum{Active: true, Mode: req.Mode, Scenario: req.Scenario, Screen: req.Screen, Speed: req.Speed, Title: m["ekran."+req.Screen].Title}
	switch req.Mode {
	case helper.ShowDemo:
		if t.deneme == nil {
			return ErrBilinmez
		}
		return t.deneme(req, m, show, d)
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

// kontrol Luca'yı açar, kayıtlı hesapla girer (kod istenirse kullanıcıyı
// bekler) ve ekranları gezer.
func (t *Tur) kontrol(req Istek, m Metin, show *helper.Show, d Durum) error {
	r := t.Luca
	if r == nil {
		return ErrLucaYok
	}
	if r.Helper.CurrentMap().Placeholder {
		return ErrHaritaYok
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
	r.Helper.RetryLogin()
	go func() {
		defer r.Helper.PinMap()()
		err := r.Helper.NeedWindow(ctx)
		if err == nil {
			err = r.Helper.Open()
		}
		if err == nil {
			r.Helper.PlaceWindow(req.Window)
			err = r.Helper.EnsureSession(ctx)
		}
		if err == nil && req.Screen != Giris {
			err = r.Helper.CheckTour(ctx, req.Screen)
		}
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
	case !h.State().Open:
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

func nonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
