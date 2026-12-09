// Package guide "Neler yapabiliyorum?": HAKAN'ın işini kullanıcının gerçek
// Luca'sında, kayıtlı hesabıyla gösterir (#1036).
//
// Üç biçim:
//
//	demo   örnek Luca (sampleluca paketi): bu bilgisayarda açılan, gerçek olmayan
//	       Luca'da her düğmeye basılır; gerçek Luca'ya hiç gidilmez (demo.go)
//	check  Luca'yı açar, girer, ekranları gezer; kayıt değiştiren düğme yalnız gösterilir
//	real   sıradaki gerçek aktarım; başlamadan ne yazılacağı gösterilir ve onay alınır
//
// Testler örnek Luca senaryolarını (Scenarios) aynı listeden çalıştırır.
package guide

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
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/sampleluca"
)

//go:embed texts_tr.json texts_en.json
var textFiles embed.FS

// Texts senaryo ve adım metinleri: anahtar → başlık, açıklama.
type Texts map[string]helper.ShowText

// LoadTexts dilin metinleri (bilinmeyen dil: Türkçe).
func LoadTexts(lang string) Texts {
	if !strings.HasPrefix(lang, "en") {
		lang = "tr"
	} else {
		lang = "en"
	}
	raw, err := textFiles.ReadFile("texts_" + lang + ".json")
	if err != nil {
		return Texts{}
	}
	m := Texts{}
	_ = json.Unmarshal(raw, &m)
	return m
}

func (m Texts) find(key string) (helper.ShowText, bool) {
	t, ok := m[key]
	return t, ok
}

// Hatalar (arayüz koduna göre çevirir).
var (
	ErrBusy     = errors.New("başka bir gösteri sürüyor")
	ErrUnknown  = errors.New("bilinmeyen senaryo")
	ErrEnded    = errors.New("süren gösteri yok")
	ErrNoLuca   = errors.New("luca bu bilgisayarda açılamıyor")
	ErrNoMap    = errors.New("gerçek Luca ekranları henüz tanıtılmadı")
	ErrNoReview = errors.New("onay bekleyen iş yok")
	// ErrNotSample gösterinin haritası örnek Luca'dan başka bir yeri gösteriyor.
	ErrNotSample = errors.New("gösteri yalnız örnek Luca'da çalışır")
)

// Hızlar: öğe çerçevelendikten sonra basmadan önce beklenen süre.
var dwells = map[string]time.Duration{"normal": 1100 * time.Millisecond, "slow": 2800 * time.Millisecond}

// StepInfo plandaki bir adım.
type StepInfo struct {
	Key string `json:"key"`
	helper.ShowText
}

// Screen gerçek Luca'da gösterilebilen bir ekran.
type Screen struct {
	ID string `json:"id"`
	helper.ShowText
	// Known ekran gerçek Luca'dan tanındı.
	Known bool `json:"known"`
}

// SignInScreen yalnız Luca'ya giren tur.
const SignInScreen = "session"

// Result biten gösteri.
type Result struct {
	// Outcome: ok | stopped (kanıt gelmedi) | cancelled (kullanıcı durdurdu) |
	// closed (pencere kapandı)
	Outcome string `json:"outcome"`
	Message string `json:"message,omitempty"`
	// Written durdurulan işte Luca'da kalmış olabilecek şey: "" | uploaded | cut
	Written string            `json:"written,omitempty"`
	Items   []helper.ShowItem `json:"items"`
	At      time.Time         `json:"at"`
}

// Status arayüze giden özet.
type Status struct {
	Active   bool   `json:"active"`
	Mode     string `json:"mode,omitempty"`
	Scenario string `json:"scenario,omitempty"`
	Title    string `json:"title,omitempty"`
	// MustStop örnek Luca gösterisinde doğru sonuç durmaktır (yanlış firma).
	MustStop bool       `json:"must_stop,omitempty"`
	Screen   string     `json:"screen,omitempty"`
	Speed    string     `json:"speed"`
	Paused   bool       `json:"paused"`
	Plan     []StepInfo `json:"plan"`
	// Waiting gerçek iş beklenirken: "task" (sıradaki iş), "approval" (onay).
	Waiting string             `json:"waiting,omitempty"`
	Review  *helper.ReviewTask `json:"review,omitempty"`
	Result  *Result            `json:"result,omitempty"`
	// WindowOpen gösteri penceresi hâlâ açık (bitince kullanıcı bakabilsin).
	WindowOpen bool `json:"window_open"`
}

// Request başlatma isteği.
type Request struct {
	Scenario string       `json:"scenario"`
	Screen   string       `json:"screen"`
	Mode     string       `json:"mode"`
	Speed    string       `json:"speed"`
	Lang     string       `json:"lang"`
	Window   *helper.Rect `json:"window"`
}

// Guide gösterileri yönetir; aynı anda bir gösteri.
type Guide struct {
	// Luca günlük işin çalıştırıcısı.
	Luca *helper.Runner
	// Emit durum, EmitStep adım olayı.
	Emit     func(Status)
	EmitStep func(helper.StepEvent)

	mu       sync.Mutex
	d        Status
	h        *helper.Helper // süren (ya da penceresi açık) gösterinin tarayıcısı
	show     *helper.Show
	stop     context.CancelFunc
	halted   bool
	approval chan bool
	cleanup  func()
	done     chan struct{}

	// Dir örnek Luca gösterisinin geçici klasörlerinin yeri; Browser onun
	// tarayıcı ayarları (profil her gösteride geçici klasörde açılır).
	Dir     string
	Browser helper.Options

	// adjust testte örnek Luca'nın davranışını değiştirir; onSample açılan
	// örnek Luca'yı teste verir.
	adjust   func(*sampleluca.Options)
	onSample func(*sampleluca.Luca)
}

// Screens Luca'da gösterilebilen ekranlar, gezilme sırasıyla.
func (t *Guide) Screens(lang string) []Screen {
	m := LoadTexts(lang)
	out := []Screen{{SignInScreen, m["screen."+SignInScreen], true}}
	if t.Luca == nil {
		return out
	}
	for _, sc := range helper.TourScreens(t.Luca.Helper.CurrentMap()) {
		out = append(out, Screen{sc.Name, m["screen."+sc.Name], sc.Known})
	}
	return out
}

func planInfo(m Texts, plan []string) []StepInfo {
	out := make([]StepInfo, 0, len(plan))
	for _, k := range plan {
		out = append(out, StepInfo{k, m[k]})
	}
	return out
}

// Status özet.
func (t *Guide) Status() Status {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.statusLocked()
}

func (t *Guide) statusLocked() Status {
	d := t.d
	if d.Speed == "" {
		d.Speed = "normal"
	}
	if d.Plan == nil {
		d.Plan = []StepInfo{}
	}
	if t.h != nil {
		d.Paused = d.Active && t.h.StepsPaused()
		d.WindowOpen = d.Mode == helper.ShowDemo && t.h.State().Open
	}
	return d
}

// Steps süren ya da son gösterinin adım olayları.
func (t *Guide) Steps(after int) []helper.StepEvent {
	t.mu.Lock()
	h := t.h
	t.mu.Unlock()
	if h == nil {
		return []helper.StepEvent{}
	}
	return h.Steps(after)
}

func (t *Guide) notify() {
	if t.Emit != nil {
		t.Emit(t.Status())
	}
}

// Start gösteriyi başlatır; sonuç olaylarla gelir.
func (t *Guide) Start(req Request) error {
	if _, ok := dwells[req.Speed]; !ok {
		req.Speed = "normal"
	}
	m := LoadTexts(req.Lang)
	t.mu.Lock()
	if t.d.Active {
		t.mu.Unlock()
		return ErrBusy
	}
	t.mu.Unlock()
	t.CloseWindow()
	show := &helper.Show{Mode: req.Mode, Banner: m["mode."+req.Mode].Title, Dwell: dwells[req.Speed], Text: m.find,
		Extra: map[string]string{"#gonder": "office.send", "#is-durum": "office.job", "#belgeler": "office.documents"}}
	d := Status{Active: true, Mode: req.Mode, Scenario: req.Scenario, Screen: req.Screen, Speed: req.Speed, Title: m["screen."+req.Screen].Title}
	switch req.Mode {
	case helper.ShowDemo:
		return t.demo(req, m, show, d)
	case helper.ShowCheck:
		return t.check(req, m, show, d)
	case helper.ShowReal:
		return t.real(req, m, show, d)
	}
	return ErrUnknown
}

// begin süren gösteriyi kaydeder.
func (t *Guide) begin(h *helper.Helper, show *helper.Show, d Status, cleanup func()) (context.Context, error) {
	ctx, cancel := context.WithCancel(context.Background())
	t.mu.Lock()
	if t.d.Active {
		t.mu.Unlock()
		cancel()
		return nil, ErrBusy
	}
	t.h, t.show, t.d, t.stop, t.halted, t.cleanup = h, show, d, cancel, false, cleanup
	t.done = make(chan struct{})
	t.mu.Unlock()
	t.notify()
	return ctx, nil
}

// check Luca'yı açar, kayıtlı hesapla girer (kod istenirse kullanıcıyı
// bekler) ve ekranları gezer.
func (t *Guide) check(req Request, m Texts, show *helper.Show, d Status) error {
	r := t.Luca
	if r == nil {
		return ErrNoLuca
	}
	if r.Helper.CurrentMap().Placeholder {
		return ErrNoMap
	}
	if err := r.HoldForGuide(true); err != nil {
		return err
	}
	ctx, err := t.begin(r.Helper, show, d, nil)
	if err != nil {
		_ = r.HoldForGuide(false)
		return err
	}
	r.Helper.SetShow(show)
	r.Helper.RetryLogin()
	go func() {
		defer r.Helper.PinMap()()
		r.Helper.NeedWindow()
		err := r.Helper.Open()
		if err == nil {
			r.Helper.PlaceWindow(req.Window)
			err = r.Helper.EnsureSession(ctx)
		}
		if err == nil && req.Screen != SignInScreen {
			err = r.Helper.CheckTour(ctx, req.Screen)
		}
		t.finish(err, m, r.Helper)
		r.Helper.SetShow(nil)
		_ = r.HoldForGuide(false)
		r.Helper.ReleaseWindow()
		r.Kick()
	}()
	return nil
}

// real sıradaki gerçek işi bekler, göstermeden ve onay almadan başlatmaz.
func (t *Guide) real(req Request, m Texts, show *helper.Show, d Status) error {
	r := t.Luca
	if r == nil {
		return ErrNoLuca
	}
	if r.Helper.CurrentMap().Placeholder {
		return ErrNoMap
	}
	if r.Status().Current != nil {
		return helper.ErrBusy
	}
	r.Helper.PlaceWindow(req.Window)
	d.Waiting = "task"
	wasOn := r.Polling()
	ctx, err := t.begin(r.Helper, show, d, nil)
	if err != nil {
		return err
	}
	var once sync.Once
	end := func(err error) {
		once.Do(func() {
			if !wasOn {
				r.StopPolling()
			}
			r.SetReview(nil)
			t.finish(err, m, r.Helper)
		})
	}
	r.SetReview(&helper.Review{
		Show: show,
		Ask: func(tctx context.Context, rt helper.ReviewTask) bool {
			c := make(chan bool, 1)
			t.mu.Lock()
			t.approval, t.d.Waiting, t.d.Review = c, "approval", &rt
			t.mu.Unlock()
			t.notify()
			yes := false
			select {
			case yes = <-c:
			case <-ctx.Done():
			case <-tctx.Done():
			}
			t.mu.Lock()
			t.approval, t.d.Waiting = nil, ""
			t.mu.Unlock()
			if !yes {
				end(context.Canceled)
				return false
			}
			t.notify()
			return true
		},
		Done: func(ev helper.TaskEvent) bool {
			switch ev.Outcome {
			case helper.OutcomeDone, helper.OutcomeNothing:
				end(nil)
			default:
				end(errors.New(nonEmpty(ev.Reason, "iş tamamlanmadı")))
			}
			return !wasOn
		},
	})
	go func() {
		<-ctx.Done()
		end(context.Canceled)
	}()
	return r.Enable()
}

// Approve gösterilen işi başlatır ya da bırakır.
func (t *Guide) Approve(yes bool) error {
	t.mu.Lock()
	c := t.approval
	t.mu.Unlock()
	if c == nil {
		return ErrNoReview
	}
	select {
	case c <- yes:
	default:
	}
	return nil
}

// finish sonucu yazar; gösterim penceresi açık kalır.
func (t *Guide) finish(err error, m Texts, h *helper.Helper) {
	t.mu.Lock()
	if !t.d.Active {
		t.mu.Unlock()
		return
	}
	show, halted, stop, demo := t.show, t.halted, t.stop, t.d.Mode == helper.ShowDemo
	t.mu.Unlock()
	res := &Result{Outcome: "ok", Items: show.Items(), At: time.Now().UTC()}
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
		res.Written = writtenBy(res.Items)
	}
	if !halted || demo {
		ectx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		h.ShowEnd(ectx, m["end."+res.Outcome].Title, res.Outcome == "ok")
		cancel()
	}
	h.PauseSteps(false)
	stop()
	t.mu.Lock()
	t.d.Active, t.d.Waiting, t.d.Result = false, "", res
	done := t.done
	t.mu.Unlock()
	close(done)
	t.notify()
}

// writtenBy durdurulan işte Luca'ya basılmış olan son yazma düğmesi.
func writtenBy(items []helper.ShowItem) string {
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
		case "import.after_upload.cut_button":
			out = "cut"
		}
	}
	return out
}

// Stop süren gösteriyi bitirir.
func (t *Guide) Stop() error {
	t.mu.Lock()
	if !t.d.Active {
		t.mu.Unlock()
		return ErrEnded
	}
	t.halted = true
	stop, realTask, done := t.stop, t.d.Mode == helper.ShowReal && t.d.Waiting == "", t.done
	t.mu.Unlock()
	if realTask {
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

// Pause sonraki adımın başında durdurur ya da sürdürür.
func (t *Guide) Pause(on bool) error {
	return t.whileActive(func(h *helper.Helper) { h.PauseSteps(on) })
}

// Next duraklatılmışken bir adım ilerler.
func (t *Guide) Next() error { return t.whileActive(func(h *helper.Helper) { h.NextStep() }) }

func (t *Guide) whileActive(fn func(h *helper.Helper)) error {
	t.mu.Lock()
	h, active := t.h, t.d.Active
	t.mu.Unlock()
	if !active {
		return ErrEnded
	}
	fn(h)
	t.notify()
	return nil
}

// SetSpeed gösteri sürerken hızı değiştirir.
func (t *Guide) SetSpeed(speed string) error {
	dw, ok := dwells[speed]
	if !ok {
		return fmt.Errorf("bilinmeyen hız: %s", speed)
	}
	t.mu.Lock()
	t.d.Speed = speed
	if t.show != nil {
		t.show.SetDwell(dw)
	}
	t.mu.Unlock()
	t.notify()
	return nil
}

// CloseWindow biten gösterimin penceresini ve geçici dosyalarını kaldırır.
func (t *Guide) CloseWindow() {
	t.mu.Lock()
	if t.d.Active {
		t.mu.Unlock()
		return
	}
	cleanup := t.cleanup
	t.cleanup = nil
	t.mu.Unlock()
	if cleanup != nil {
		cleanup()
		t.notify()
	}
}

// Close uygulama kapanırken çağrılır.
func (t *Guide) Close() {
	_ = t.Stop()
	t.CloseWindow()
}

func nonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
