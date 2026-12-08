package helper

// Adım motoru (#1031). Luca'ya yazan her aksiyon dört soruya bağlanır:
//
//	önce   basmadan önce ne doğru olmalı
//	aksiyon  bir kez ne yapılacak
//	kanıt  olduğunu ekranda ne gösterir
//	yoksa  dur; hangi adımda kaldığını ve ne görüldüğünü söyle
//
// Bir adımın kanıtı gelmeden sonraki adıma geçilmez; bir kanıt iki adım için
// kullanılmaz; kanıt aksiyondan önce zaten ekrandaysa aksiyon yapılmaz (eski
// ekran yeni sonuç sanılmaz). Hiçbir aksiyon yinelenmez.
//
// Her adım olay yayınlar (StepEvent): başladı, ne bekliyor, ne gördü, bitti.
// Adımların ARASINDA duraklatılabilir (PauseSteps); bir aksiyonla kanıtının
// arasında duraklatılmaz.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/notes"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// Adım olayı durumları.
const (
	StepStarted = "started" // adım başladı
	StepWaiting = "waiting" // aksiyon yapıldı, kanıt bekleniyor
	StepPaused  = "paused"  // kullanıcı duraklattı
	StepDone    = "done"    // kanıt görüldü
	StepStopped = "stopped" // kanıt yok; akış durdu
)

// StepEvent bir adımın bir anı. Metinler Türkçe ve maskelidir (vergi no,
// tutar, IBAN, e-posta, telefon); ekrandaki ham yazı taşınmaz.
type StepEvent struct {
	Seq   int    `json:"seq"`
	Key   string `json:"key"`
	Title string `json:"title"`
	// TitleNote, ExpectNote, SawNote metnin kodu; arayüz kendi dilinde yazar.
	TitleNote *notes.Note `json:"title_note,omitempty"`
	State     string      `json:"state"`
	// Expect beklenen kanıt, Saw ekranda görülen.
	Expect     string      `json:"expect,omitempty"`
	ExpectNote *notes.Note `json:"expect_note,omitempty"`
	Saw        string      `json:"saw,omitempty"`
	SawNote    *notes.Note `json:"saw_note,omitempty"`
	// Target adımın öğesi (haritadaki seçici).
	Target string `json:"target,omitempty"`
	// Explain gösteride tek cümlelik açıklama; Place adımın gösteri
	// planındaki yeri (1'den; 0: planda yok).
	Explain string    `json:"explain,omitempty"`
	Place   int       `json:"place,omitempty"`
	At      time.Time `json:"at"`
	// item sonuç listesindeki anahtar (show.go).
	item string
}

// stepLogLimit bellekte tutulan son adım olayı.
const stepLogLimit = 300

// StepError bir adımın kanıtı gelmedi.
type StepError struct {
	Key, Title, Expect, Saw string
	// Acted aksiyon yapıldı (Luca'da bir şey değişmiş olabilir).
	Acted bool
}

func (e *StepError) Error() string {
	s := fmt.Sprintf("%s: beklenen görülmedi (%s)", e.Title, e.Expect)
	if e.Saw != "" {
		s += "; görülen: " + e.Saw
	}
	return s
}

// proofFn kanıtı bir kez yoklar: görülen yazı ve kanıt tamam mı.
type proofFn func(ctx context.Context) (saw string, ok bool, err error)

// step bir aksiyon ve kanıtı.
type step struct {
	key, title string
	// target olayda gösterilen öğe.
	target string
	expect string
	// before sağlanmazsa aksiyon yapılmaz; yazı nedenidir.
	before proofFn
	// act en çok bir kez çalışır; boşsa yalnız kanıt beklenir.
	act func(ctx context.Context) error
	// proofID kanıtın kimliği: aynı akışta ikinci kez kullanılamaz.
	proofID string
	proof   proofFn
	// fresh kanıt aksiyondan önce zaten ekrandaysa dur.
	fresh   bool
	timeout time.Duration
}

// stepRun bir akışın adımları.
type stepRun struct {
	h      *Helper
	proofs map[string]string
}

func (h *Helper) newRun() *stepRun { return &stepRun{h: h, proofs: map[string]string{}} }

// do adımı çalıştırır. Kanıt gelmezse *StepError döner.
func (r *stepRun) do(ctx context.Context, s step) error {
	h := r.h
	emit := func(state, saw string) {
		h.emitStep(StepEvent{Key: s.key, Title: s.title, State: state, Expect: s.expect, Saw: mask(saw, 200), Target: s.target})
	}
	acted := false
	stop := func(saw string) error {
		emit(StepStopped, saw)
		return &StepError{Key: s.key, Title: s.title, Expect: s.expect, Saw: mask(saw, 200), Acted: acted}
	}
	if s.proofID == "" || s.proof == nil {
		return fmt.Errorf("adım %s: kanıt tanımlı değil", s.key)
	}
	if first, used := r.proofs[s.proofID]; used {
		return fmt.Errorf("adım %s: kanıt %q %s adımında kullanıldı", s.key, s.proofID, first)
	}
	r.proofs[s.proofID] = s.key
	show := h.showing()
	if show != nil && s.key != keyUploadSeen {
		if err := h.present(ctx, s.key, s.target, s.expect); err != nil {
			return err
		}
		if s.act != nil {
			if err := show.allowed(ActPress, h.fieldOf(s.target)); err != nil {
				emit(StepSkipped, err.Error())
				return err
			}
		}
	} else if show == nil {
		if err := h.waitUnpaused(ctx, func() { emit(StepPaused, "") }); err != nil {
			return err
		}
		emit(StepStarted, "")
	}
	if s.before != nil {
		saw, ok, err := s.before(ctx)
		if err != nil {
			return err
		}
		if !ok {
			return stop(saw)
		}
	}
	if s.fresh {
		if saw, ok, err := s.proof(ctx); err != nil {
			return err
		} else if ok {
			return stop(notes.Say("proof_before", "saw", saw))
		}
	}
	if s.act != nil {
		if err := h.pace(ctx); err != nil {
			return err
		}
		acted = true
		if err := s.act(ctx); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return stop(err.Error())
		}
	}
	emit(StepWaiting, "")
	timeout := s.timeout
	if timeout <= 0 {
		timeout = h.Opts.ReadyTimeout
	}
	left, last, saw := timeout, time.Now(), ""
	for {
		if err := h.guardErr(); err != nil {
			return err
		}
		now := time.Now()
		if msg, open := h.dialog(); open {
			// Luca'nın uyarı kutusu açıkken sayfa yanıt vermez; kutuyu
			// kullanıcı yanıtlar, süre işlemez.
			saw = notes.Say("proof_luca_warning", "text", msg)
		} else {
			left -= now.Sub(last)
			pctx, cancel := context.WithTimeout(ctx, proofTimeout)
			got, ok, err := s.proof(pctx)
			cancel()
			if err == nil {
				saw = got
				if ok {
					emit(StepDone, saw)
					return nil
				}
			}
		}
		last = now
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if left <= 0 {
			if msg := h.lastDialog(); msg != "" {
				saw = strings.TrimSpace(saw + " " + notes.Say("proof_luca_warning", "text", msg))
			}
			return stop(saw)
		}
		if err := sleep(ctx, h.Opts.PollEvery); err != nil {
			return err
		}
	}
}

// proofTimeout tek yoklamanın üst süresi: yoklama sırasında açılan uyarı
// kutusu sayfayı durdurur.
const proofTimeout = 5 * time.Second

func (h *Helper) emitStep(ev StepEvent) {
	if s := h.showing(); s != nil {
		// Yükle'nin kendisi act'te gösterildi; ikinci kaydı izlemede yok.
		if ev.Key == keyUploadSeen && ev.State != StepStopped {
			return
		}
		ev.item = h.itemKey(ev)
		s.decorate(&ev, h.titleFor(ev.Key))
	}
	ev.TitleNote, ev.ExpectNote, ev.SawNote = notes.Find(ev.Title), notes.Find(ev.Expect), notes.Find(ev.Saw)
	logStopped(ev)
	h.smu.Lock()
	h.stepSeq++
	ev.Seq, ev.At = h.stepSeq, time.Now().UTC()
	h.stepLog = append(h.stepLog, ev)
	if n := len(h.stepLog); n > stepLogLimit {
		h.stepLog = append([]StepEvent(nil), h.stepLog[n-stepLogLimit:]...)
	}
	fn := h.OnStep
	h.smu.Unlock()
	if fn != nil {
		fn(ev)
	}
}

// resetSteps yeni görevin adım kaydı baştan başlar.
func (h *Helper) resetSteps() {
	h.smu.Lock()
	h.stepLog = nil
	h.smu.Unlock()
}

// Steps after'dan sonraki adım olayları (en çok son stepLogLimit).
func (h *Helper) Steps(after int) []StepEvent {
	h.smu.Lock()
	defer h.smu.Unlock()
	out := []StepEvent{}
	for _, ev := range h.stepLog {
		if ev.Seq > after {
			out = append(out, ev)
		}
	}
	return out
}

// PauseSteps sonraki adımın başında durdurur ya da sürdürür. Yapılmış bir
// aksiyonun kanıtı beklenirken etkisizdir.
func (h *Helper) PauseSteps(on bool) {
	h.smu.Lock()
	h.stepsPaused, h.stepOnce = on, false
	h.smu.Unlock()
}

// takeOnce "Sonraki adım" istendi mi; istek bir kez kullanılır.
func (h *Helper) takeOnce() bool {
	h.smu.Lock()
	defer h.smu.Unlock()
	once := h.stepOnce
	h.stepOnce = false
	return once
}

// StepsPaused duraklatıldı mı.
func (h *Helper) StepsPaused() bool {
	h.smu.Lock()
	defer h.smu.Unlock()
	return h.stepsPaused
}

func (h *Helper) waitUnpaused(ctx context.Context, onPause func()) error {
	told := false
	for h.StepsPaused() && !h.takeOnce() {
		if !told {
			told = true
			onPause()
		}
		if err := sleep(ctx, h.Opts.PollEvery); err != nil {
			return err
		}
	}
	return nil
}

// --- Luca'nın uyarı kutuları (alert / confirm) ---------------------------------

// onDialog olay döngüsünde çalışır: yazıyı saklar, kutuya DOKUNMAZ. "Tamam"
// demek Luca'da bir işlemi onaylamak olabilir; kutuyu kullanıcı yanıtlar.
func (h *Helper) onDialog(ev any) bool {
	switch e := ev.(type) {
	case *page.EventJavascriptDialogOpening:
		msg := mask(e.Message, 300)
		h.smu.Lock()
		h.dialogOpen, h.dialogText = true, msg
		h.smu.Unlock()
		h.setWaiting("luca_dialog", notes.Say("luca_dialog", "text", msg))
		return true
	case *page.EventJavascriptDialogClosed:
		h.smu.Lock()
		h.dialogOpen = false
		h.smu.Unlock()
		h.clearWaiting("luca_dialog")
		return true
	}
	return false
}

// clearWaiting yalnız hâlâ bu neden bekleniyorsa beklemeyi kaldırır.
func (h *Helper) clearWaiting(reason string) {
	h.mu.Lock()
	same := h.waiting == reason
	h.mu.Unlock()
	if same {
		h.setWaiting("", notes.Say("luca_dialog_done"))
	}
}

func (h *Helper) dialog() (string, bool) {
	h.smu.Lock()
	defer h.smu.Unlock()
	return h.dialogText, h.dialogOpen
}

func (h *Helper) lastDialog() string {
	h.smu.Lock()
	defer h.smu.Unlock()
	return h.dialogText
}

func (h *Helper) resetDialog() {
	h.smu.Lock()
	h.dialogText = ""
	h.smu.Unlock()
}

// --- Görünürlük ----------------------------------------------------------------

// shownJS öğe kullanıcının gördüğü bir yerde mi: boyutu var, gizli değil ve
// içinde olduğu çerçeveler de görünür.
const shownJS = `function shown(e){var w=e.ownerDocument.defaultView;if(!w||!e.getClientRects().length)return false;` +
	`var r=e.getBoundingClientRect();if(r.width<=0||r.height<=0||w.getComputedStyle(e).visibility!=="visible")return false;` +
	`var f=null;try{f=w.frameElement}catch(x){}return f?shown(f):true}`

// jsShown seçicinin GÖRÜNEN öğeleri (dizi): "A || B" yolunda görünen öğesi
// olan ilk yol. "var all" bulunan (görünmeyenler dahil) sayıdır.
func jsShown(sel, body string) string {
	alts := make([]string, 0, 2)
	for _, a := range strings.Split(sel, selAlt) {
		if strings.TrimSpace(a) != "" {
			alts = append(alts, jsAll(a))
		}
	}
	return `(function(){` + shownJS + `var ls=[` + strings.Join(alts, ",") + `],es=[],all=0;` +
		`for(var i=0;i<ls.length;i++){all+=ls[i].length;es=ls[i].filter(shown);if(es.length)break}` + body + `})()`
}

// look seçicinin ekrandaki durumu.
type look struct {
	Found   int  `json:"found"`
	Shown   int  `json:"shown"`
	Enabled bool `json:"enabled"`
}

func (l look) String() string {
	switch {
	case l.Found == 0:
		return notes.Say("proof_missing")
	case l.Shown == 0:
		return notes.Say("proof_hidden")
	case l.Shown > 1:
		return notes.Say("proof_many", "count", l.Shown)
	case !l.Enabled:
		return notes.Say("proof_disabled")
	}
	return notes.Say("proof_visible")
}

func lookAt(ctx context.Context, sel string) (look, error) {
	if strings.TrimSpace(sel) == "" {
		return look{}, nil
	}
	return chromedp.Run(ctx, chromedp.Evaluate[look](jsShown(sel,
		`return {found:all,shown:es.length,enabled:es.length>0&&!es[0].disabled}`)))
}

// isShown kanıtı: öğe görünüyor (visible) ya da görünmüyor.
func isShown(sel string, visible bool) proofFn {
	return func(ctx context.Context) (string, bool, error) {
		l, err := lookAt(ctx, sel)
		return l.String(), (l.Shown > 0) == visible, err
	}
}

// oneButton ön koşulu: görünen, etkin TEK düğme.
func oneButton(sel string) proofFn {
	return func(ctx context.Context) (string, bool, error) {
		l, err := lookAt(ctx, sel)
		return l.String(), l.Shown == 1 && l.Enabled, err
	}
}

var errNotPressed = errors.New("düğme basılmadan önce ekrandan gitti")

// pressOnce görünen tek düğmeye bir kez basar. Basış sayfanın sırasına
// konur: basınca açılan uyarı kutusu yardımcıyı kilitlemez.
func pressOnce(ctx context.Context, sel string) error {
	ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](jsShown(sel,
		`if(es.length!==1||es[0].disabled)return false;var b=es[0];setTimeout(function(){b.click()},0);return true`)))
	if err != nil {
		return err
	}
	if !ok {
		return errNotPressed
	}
	return nil
}

// shownTexts görünen öğelerin yazıları (en çok 2000), boşluklar sade.
func shownTexts(ctx context.Context, sel string) ([]string, error) {
	return chromedp.Run(ctx, chromedp.Evaluate[[]string](jsShown(sel,
		`return es.slice(0,2000).map(function(e){return (e.innerText||e.textContent||"").replace(/\s+/g," ").trim()})`)))
}

// newRows before'da olmayan satırlar (aynı yazılı satırlar sayılır).
func newRows(before, now []string) []string {
	had := map[string]int{}
	for _, b := range before {
		had[b]++
	}
	var out []string
	for _, n := range now {
		if n == "" {
			continue
		}
		if had[n] > 0 {
			had[n]--
			continue
		}
		out = append(out, n)
	}
	return out
}

// logStopped olmayan adımı günlüğe yazar (#1079): panel kapandıktan sonra da
// neyin, hangi öğede olmadığı bilinsin. Öğe haritanın seçicisidir; beklenen ve
// görülen yazı maskelenir (vergi no, tutar, IBAN, e-posta, telefon).
func logStopped(ev StepEvent) {
	if ev.State != StepStopped {
		return
	}
	stepLogger().Warn("adım olmadı", "adim", ev.Key, "ad", mask(ev.Title, 120), "oge", clip(ev.Target, 200),
		"beklenen", mask(ev.Expect, 200), "gorulen", mask(ev.Saw, 200))
}

// stepLogger testte değişir.
var stepLogger = slog.Default
