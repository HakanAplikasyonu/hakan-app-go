package helper

// Luca'nın giriş kodunu HAKAN'da sormak. Yardımcı kodu çözmez ve tahmin etmez:
// Luca'nın resmini olduğu gibi gösterir, insanın yazdığını Luca'nın alanına
// yazıp onaylar. Kod saklanmaz, günlüğe ve sunucuya gitmez.
//
// Görev girişi beklerken sayfa kilidi (ops) onundadır; bu yüzden burası kilidi
// beklemez, yalnız kod alanına dokunur.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/chromedp/chromedp"
)

const (
	// lucaCodeImage, lucaCodeSubmit, lucaCodeNew kod sayfasının resmi, "Tamam"ı
	// ve yeni resim düğmesi.
	lucaCodeImage  = "#captcha"
	lucaCodeSubmit = "input[type='button']:text('Tamam')"
	lucaCodeNew    = "i[title='Yenile']"
	maxCodeImage   = 512 << 10
	maxCodeLen     = 16
)

// ErrNoCode Luca şu an kod istemiyor.
var ErrNoCode = errors.New("luca şu an kod istemiyor")

// ErrCodeStale resim değişti: yazılan kod eski resmindir, gönderilmedi.
var ErrCodeStale = errors.New("luca'nın resmi değişti; yeni resimdeki kodu yazın")

// ErrCodeInvalid yazılan kod boş ya da harf ve rakam dışında işaret içeriyor.
var ErrCodeInvalid = errors.New("kod yalnız harf ve rakamdan oluşur")

// CodeAsk Luca'nın istediği kod.
type CodeAsk struct {
	// Kind: picture (resimdeki kod) | otp (telefondaki doğrulama kodu)
	Kind string `json:"kind"`
	// ID gösterilen resmin izi; yanıt bu resme verilir.
	ID string `json:"id"`
	// Image resim (data: adresi); otp'de boş.
	Image string `json:"image,omitempty"`
}

// Kod yanıtının sonuçları.
const (
	CodeAccepted = "accepted"
	CodeWrong    = "wrong"
)

// CodeAnswer kodun sonucu; yanlışsa yeni resim.
type CodeAnswer struct {
	Result string   `json:"result"`
	Next   *CodeAsk `json:"next,omitempty"`
}

func (l LoginMap) codeImage() string  { return nonEmptyStr(l.CaptchaImage, lucaCodeImage) }
func (l LoginMap) codeSubmit() string { return nonEmptyStr(l.CaptchaSubmit, lucaCodeSubmit) }
func (l LoginMap) codeNew() string    { return nonEmptyStr(l.CaptchaNew, lucaCodeNew) }

// codeField görünen kod alanı.
func (h *Helper) codeField(ctx context.Context) (kind, sel string) {
	l := h.CurrentMap().Session.Login
	if focusShown(ctx, l.captcha(), false) {
		return "picture", l.captcha()
	}
	if focusShown(ctx, l.OTP, false) {
		return "otp", l.OTP
	}
	return "", ""
}

// codePage kod sayfasının bağlamı (ops kilidi alınmadan).
func (h *Helper) codePage(parent context.Context) (context.Context, func(), error) {
	h.mu.Lock()
	tab := h.tab
	if h.page != nil && h.page.Err() == nil {
		tab = h.page
	}
	h.mu.Unlock()
	if tab == nil {
		return nil, nil, ErrNoCode
	}
	ctx, cancel := context.WithTimeout(tab, h.Opts.ReadyTimeout+5*time.Second)
	stop := context.AfterFunc(parent, cancel)
	return ctx, func() { stop(); cancel() }, nil
}

// LoginCode Luca'nın şu an istediği kod; istemiyorsa ErrNoCode.
func (h *Helper) LoginCode(parent context.Context) (CodeAsk, error) {
	ctx, done, err := h.codePage(parent)
	if err != nil {
		return CodeAsk{}, err
	}
	defer done()
	return h.askCode(ctx)
}

func (h *Helper) askCode(ctx context.Context) (CodeAsk, error) {
	kind, _ := h.codeField(ctx)
	switch kind {
	case "":
		return CodeAsk{}, ErrNoCode
	case "otp":
		return CodeAsk{Kind: kind, ID: kind}, nil
	}
	sel := h.CurrentMap().Session.Login.codeImage()
	// Resim sayfadan kopyalanır: pencere küçük ya da gizliyken de okunur, Luca'dan
	// ikinci kez istenmez (istenirse resim değişir).
	deadline := time.Now().Add(h.Opts.ReadyTimeout)
	for {
		src, err := chromedp.Run(ctx, chromedp.Evaluate[string](`(function(){var e=`+jsEl(sel)+
			`;if(!e||e.tagName!=="IMG"||!e.complete||!e.naturalWidth)return "";var c=document.createElement("canvas");`+
			`c.width=e.naturalWidth;c.height=e.naturalHeight;try{c.getContext("2d").drawImage(e,0,0);return c.toDataURL("image/png")}catch(x){return ""}})()`))
		if err == nil && strings.HasPrefix(src, "data:image/png;base64,") && len(src) <= maxCodeImage {
			return pictureAsk(src), nil
		}
		if ctx.Err() != nil {
			return CodeAsk{}, ctx.Err()
		}
		if time.Now().After(deadline) {
			break
		}
		if err := sleep(ctx, h.Opts.PollEvery); err != nil {
			return CodeAsk{}, err
		}
	}
	img, err := chromedp.Run(ctx, chromedp.Screenshot(chromedp.CSS(sel)))
	if err != nil || len(img) == 0 || len(img) > maxCodeImage/2 {
		return CodeAsk{}, fmt.Errorf("%w (%s)", ErrScreenChanged, sel)
	}
	return pictureAsk("data:image/png;base64," + base64.StdEncoding.EncodeToString(img)), nil
}

func pictureAsk(src string) CodeAsk {
	sum := sha256.Sum256([]byte(src))
	return CodeAsk{Kind: "picture", ID: hex.EncodeToString(sum[:8]), Image: src}
}

// NewLoginCode Luca'dan yeni resim ister (okunmayan resim).
func (h *Helper) NewLoginCode(parent context.Context) (CodeAsk, error) {
	ctx, done, err := h.codePage(parent)
	if err != nil {
		return CodeAsk{}, err
	}
	defer done()
	old, err := h.askCode(ctx)
	if err != nil || old.Kind != "picture" {
		return old, err
	}
	if err := clickJS(ctx, h.CurrentMap().Session.Login.codeNew()); err != nil {
		return CodeAsk{}, err
	}
	for until := time.Now().Add(h.Opts.ReadyTimeout); time.Now().Before(until); {
		if err := sleep(ctx, h.Opts.PollEvery); err != nil {
			return CodeAsk{}, err
		}
		if now, err := h.askCode(ctx); err == nil && now.ID != old.ID {
			return now, nil
		}
	}
	return old, nil
}

// AnswerLoginCode insanın yazdığı kodu Luca'nın alanına yazıp onaylar; sonucu
// görene kadar bekler.
func (h *Helper) AnswerLoginCode(parent context.Context, id, code string) (CodeAnswer, error) {
	code = strings.TrimSpace(code)
	if code == "" || len(code) > maxCodeLen || strings.ContainsFunc(code, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		return CodeAnswer{}, ErrCodeInvalid
	}
	ctx, done, err := h.codePage(parent)
	if err != nil {
		return CodeAnswer{}, err
	}
	defer done()
	old, err := h.askCode(ctx)
	if err != nil {
		return CodeAnswer{}, err
	}
	if old.ID != id {
		return CodeAnswer{Next: &old}, ErrCodeStale
	}
	_, sel := h.codeField(ctx)
	if err := fillField(ctx, sel, code, h.Opts.ReadyTimeout); err != nil {
		return CodeAnswer{}, fmt.Errorf("%w (%s)", ErrScreenChanged, sel)
	}
	submit := h.CurrentMap().Session.Login.codeSubmit()
	// Belgeye konan iz sayfa yenilenince kaybolur: yanlış kodda Luca sayfayı yeni
	// resimle yeniden açar.
	clicked, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`(function(){var b=`+jsEl(submit)+`,f=`+jsEl(sel)+
		`;if(!b){b=f&&f.form&&f.form.querySelector("button[type=submit],input[type=submit]")}if(!b)return false;document.hakanKod=true;b.click();return true})()`))
	if err != nil || !clicked {
		return CodeAnswer{}, fmt.Errorf("%w (%s)", ErrScreenChanged, submit)
	}
	for until := time.Now().Add(h.Opts.ReadyTimeout); time.Now().Before(until); {
		if err := sleep(ctx, h.Opts.PollEvery); err != nil {
			return CodeAnswer{}, err
		}
		state, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.readyState!=="complete"?"loading":(document.hakanKod?"same":"new")`))
		if err != nil || state == "loading" {
			continue
		}
		kind, _ := h.codeField(ctx)
		if kind == "" {
			h.markEntering()
			return CodeAnswer{Result: CodeAccepted}, nil
		}
		now, err := h.askCode(ctx)
		if err != nil || (state == "same" && now.ID == old.ID) {
			continue
		}
		if now.Kind != old.Kind {
			// Resimden sonra telefon kodu: ilki doğruydu.
			return CodeAnswer{Result: CodeAccepted, Next: &now}, nil
		}
		return CodeAnswer{Result: CodeWrong, Next: &now}, nil
	}
	return CodeAnswer{}, ErrLoginTimeout
}
