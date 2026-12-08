package helper

// Luca'nın kendi içe aktarma ekranına dosya yükleme (yöntem (a), tasarım §3;
// akış §2.3 adım 5–7). Yardımcı dosyayı dosya alanına verir ve haritadaki
// seçimleri yapar. Ekranda doğrulama kodu varsa kodu kullanıcı yazar,
// "Yükle"ye kullanıcı basar. Kod yoksa (Rahat Aktarım gibi) ve ofis izni
// varsa (AutoClick) "Yükle"ye yardımcı basar; izin yoksa kullanıcı basar.
// Sonra sonuç alanı okunur. "Yükle"ye basıldıktan sonra sonuç
// okunamazsa sonuç "unknown" olur: görev needs_check'e düşer ve asla
// otomatik tekrar denenmez (§2.1).
//
// Haritada after_upload varsa (Luca Excel Veri Aktarımı) Yükle'den sonrası
// adım adım ve kanıtla yürür: post.go.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/notes"
	"github.com/chromedp/chromedp"
)

// Ekranlar.
const (
	ScreenVoucher = "fis"  // Excel Veri Aktarımı
	ScreenPlan    = "plan" // Hesap Planı aktarımı
)

// Dosya sonucu durumları (tasarım §2.4).
const (
	FileOK      = "ok"
	FilePartial = "partial"
	FileFailed  = "failed"
	FileUnknown = "unknown"
)

// ImportRequest bir dosyanın yüklenmesi.
type ImportRequest struct {
	Screen string
	Path   string
	Params map[string]string
	// Message kod istenirken gösterilen bekleme metni ("Dosya 2/4 …").
	Message string
	// ConfirmMessage kod istenmeyen ekranda, AutoClick kapalıyken "Yükle"ye
	// basılması beklenirken gösterilen metin.
	ConfirmMessage string
	// PostMessage after_upload penceresinde, AutoClick kapalıyken "Fiş
	// Kes"e basılması beklenirken gösterilen metin.
	PostMessage string
	// ManualMessage Fiş Kes'in öğeleri haritada yokken müşavire gösterilen
	// metin.
	ManualMessage string
	// Entries dosyadaki fiş sayısı (0: bilinmiyor); listeye gelen satır ve
	// Fiş Listesi'ndeki yeni fiş buna göre doğrulanır.
	Entries int
	// AutoClick ofis izni var: ekranda doğrulama kodu yoksa "Yükle"ye
	// yardımcı basar; öğeleri biliniyorsa "Fiş Kes"e de yardımcı basar.
	AutoClick bool
	// OnArmed "Yükle" düğmesi izlenmeye başlamadan hemen önce çağrılır;
	// çalıştırıcı yerel kayda "yükleme başlayabilir" yazar.
	OnArmed func() error
}

// RowError Luca'nın bir hata satırı.
type RowError struct {
	Line    string `json:"line,omitempty"`
	Ref     string `json:"ref,omitempty"`
	Message string `json:"message"`
}

// ImportResult sonuç ekranından okunan.
type ImportResult struct {
	Status       string     `json:"status"`
	Clicked      bool       `json:"clicked"`
	SuccessCount int        `json:"success_count"`
	Errors       []RowError `json:"errors,omitempty"`
	Message      string     `json:"message,omitempty"`
}

func (h *Helper) screen(name string) (ImportMap, error) {
	switch name {
	case ScreenVoucher:
		return h.CurrentMap().Import, nil
	case ScreenPlan:
		return h.CurrentMap().PlanImport, nil
	}
	return ImportMap{}, fmt.Errorf("bilinmeyen içe aktarma ekranı: %s", name)
}

// checkRate saatlik yükleme sınırı.
func (h *Helper) checkRate(now time.Time) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	keep := h.uploads[:0]
	for _, t := range h.uploads {
		if now.Sub(t) < time.Hour {
			keep = append(keep, t)
		}
	}
	h.uploads = keep
	if len(h.uploads) >= h.Opts.MaxUploadsPerHour {
		return ErrRateLimit
	}
	return nil
}

func (h *Helper) noteUpload(now time.Time) {
	h.mu.Lock()
	h.uploads = append(h.uploads, now)
	h.mu.Unlock()
}

// Import dosyayı Luca ekranına verir, kullanıcının kodu girip "Yükle"ye
// basmasını bekler ve sonucu okur.
//
// Dönüş: err doluysa dosya Luca'ya gitmedi (Clicked=false). err boşsa
// sonuç Status'ta; FileUnknown "basıldı ama sonuç okunamadı" demektir.
func (h *Helper) Import(ctx context.Context, req ImportRequest) (ImportResult, error) {
	im, err := h.screen(req.Screen)
	if err != nil {
		return ImportResult{}, err
	}
	if err := h.checkRate(time.Now()); err != nil {
		return ImportResult{}, err
	}
	var res ImportResult
	err = h.withOp(ctx, func(ctx context.Context) error {
		r, err := h.importOn(ctx, im, req)
		res = r
		return err
	})
	if res.Clicked {
		// "Yükle"ye basıldıysa hata da olsa sonuç belirsizdir: needs_check.
		if err != nil || res.Status == "" {
			res.Status = FileUnknown
		}
		return res, nil
	}
	return res, err
}

func (h *Helper) importOn(ctx context.Context, im ImportMap, req ImportRequest) (ImportResult, error) {
	ready := im.Ready
	if ready == "" {
		ready = im.FileInput
	}
	h.resetDialog()
	var base postBase
	if im.AfterUpload.Known() {
		// Fiş Listesi'ndeki fişler Yükle'den önce okunur: yeni fiş bunlarla
		// ayırt edilir. Liste açılamazsa doğrulanamayacak fiş hiç yüklenmez.
		var err error
		if base.vouchers, err = h.openVouchers(ctx, im.AfterUpload.Verify); err != nil {
			return ImportResult{}, err
		}
	}
	if err := h.openScreen(ctx, im.URL, im.Open, ready); err != nil {
		return ImportResult{}, err
	}
	if im.OpenButton != "" {
		// Dosya alanını gösteren pencere (ör. "Fiş Aktarım"). Pencere zaten
		// açıksa düğmeye yine basılır; yalnızca pencere açar.
		if err := h.click(ctx, im.OpenButton); err != nil {
			return ImportResult{}, err
		}
		if err := h.waitFor(ctx, im.FileInput); err != nil {
			return ImportResult{}, err
		}
	}
	// Dosya alanı gerçekten dosya alanı mı (başka bir alana değer yazılmaz).
	ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`(function(){var e=`+jsEl(im.FileInput)+
		`;return !!e&&e.tagName==="INPUT"&&e.type==="file"})()`))
	if err != nil {
		return ImportResult{}, err
	}
	if !ok {
		return ImportResult{}, fmt.Errorf("%w (%s)", ErrScreenChanged, im.FileInput)
	}
	if err := h.pace(ctx); err != nil {
		return ImportResult{}, err
	}
	if err = h.act(ctx, ActFile, im.FileInput, func() error {
		fctx, cancel := context.WithTimeout(ctx, h.Opts.ReadyTimeout)
		defer cancel()
		return setFiles(fctx, im.FileInput, []string{req.Path})
	}); err != nil {
		return ImportResult{}, fmt.Errorf("dosya Luca ekranına verilemedi: %w", err)
	}
	for _, s := range im.Selects {
		if err := h.choose(ctx, s, req.Params); err != nil {
			return ImportResult{}, err
		}
	}
	before, _ := textOf(ctx, im.Result)
	if im.AfterUpload.Known() {
		if base.rows, err = shownTexts(ctx, im.AfterUpload.Row); err != nil {
			return ImportResult{}, err
		}
	}
	if req.OnArmed != nil {
		if err := req.OnArmed(); err != nil {
			return ImportResult{}, err
		}
	}
	// Doğrulama kodu alanı haritada yoksa ya da ekranda görünmüyorsa bu
	// aktarım kod istemiyor.
	needCode := false
	if im.CodeInput != "" {
		needCode, _ = exists(ctx, im.CodeInput)
	}
	h.arm(true)
	defer h.arm(false)
	// "Yükle" düğmesine ve formun gönderilmesine dinleyici; doğrulama kodu
	// alanına yalnızca odaklanılır.
	hooked, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`(function(){var b=`+jsEl(im.UploadButton)+
		`;if(!b)return false;var f=function(){try{if(window.`+exposeName+`)window.`+exposeName+`()}catch(e){}};`+
		`b.addEventListener("click",f,true);var fm=b.form||b.closest("form");if(fm)fm.addEventListener("submit",f,true);`+
		`var c=`+js(im.CodeInput)+`?`+jsEl(im.CodeInput)+`:null;if(c&&c.type!=="password")c.focus();return true})()`))
	if err != nil {
		return ImportResult{}, err
	}
	if !hooked {
		return ImportResult{}, fmt.Errorf("%w (%s)", ErrScreenChanged, im.UploadButton)
	}
	switch {
	case needCode:
		msg := req.Message
		if msg == "" {
			msg = "Luca'da doğrulama kodunu yazıp Yükle'ye basın."
		}
		h.setWaiting("upload_code", msg)
	case req.AutoClick:
		// Kod yok, ofis izni var: "Yükle"ye yardımcı basar. Basıldı kaydı
		// tıklamadan ÖNCE düşülür; sonuç okunamazsa dosya needs_check olur,
		// asla ikinci kez yüklenmez.
		if err := h.pace(ctx); err != nil {
			return ImportResult{}, err
		}
		var pressed bool
		err := h.act(ctx, ActPress, im.UploadButton, func() (err error) {
			h.markClicked()
			pressed, err = chromedp.Run(ctx, chromedp.Evaluate[bool](`(function(){var b=`+jsEl(im.UploadButton)+
				`;if(!b)return false;b.click();return true})()`))
			return err
		})
		if err != nil && !h.wasClicked() {
			// Basmadan önce durduruldu: dosya Luca'ya gitmedi.
			h.arm(false)
			return ImportResult{}, err
		}
		if err == nil && !pressed {
			h.arm(false)
			return ImportResult{}, fmt.Errorf("%w (%s)", ErrScreenChanged, im.UploadButton)
		}
	default:
		msg := req.ConfirmMessage
		if msg == "" {
			msg = "Luca'da Yükle'ye basın."
		}
		h.setWaiting("upload_confirm", msg)
	}
	defer h.setWaiting("", notes.Say("result_reading"))

	if im.AfterUpload != nil {
		return h.afterUpload(ctx, im, req, base)
	}

	deadline := time.Now().Add(h.Opts.UserTimeout)
	// Sonuç alanı haritada henüz yer tutucuysa (ekran tanıtılmamış) Yükle'den
	// sonra sonuç yazısı hiç görülemez. Basıldıktan sonra ekranın yüklenme
	// süresi kadar beklenir, dosya "unknown" döner; çağıran Luca'yı yeniden
	// okuyup doğrular. Kullanıcı süresi boşuna doldurulmaz.
	resultUnknown := strings.Contains(im.Result, todoMark)
	var clickedAt time.Time
	for {
		clicked := h.wasClicked()
		if clicked && clickedAt.IsZero() {
			clickedAt = time.Now()
		}
		if err := h.guardErr(); err != nil {
			return ImportResult{Clicked: clicked}, err
		}
		cur, err := textOf(ctx, im.Result)
		if err == nil && cur != nil && strings.TrimSpace(*cur) != "" && (clicked || before == nil || *cur != *before) {
			r, perr := h.readResult(ctx, im, *cur)
			_ = h.see(ctx, im.Result)
			r.Clicked = true
			h.noteUpload(time.Now())
			return r, perr
		}
		if ctx.Err() != nil {
			// Tarayıcı kapandı ya da görev iptal edildi.
			if clicked {
				h.noteUpload(time.Now())
				return ImportResult{Clicked: true, Status: FileUnknown}, nil
			}
			return ImportResult{}, ErrNotUploaded
		}
		if resultUnknown && clicked && time.Since(clickedAt) > h.Opts.ReadyTimeout {
			h.noteUpload(time.Now())
			return ImportResult{Clicked: true, Status: FileUnknown}, nil
		}
		if time.Now().After(deadline) {
			if clicked {
				h.noteUpload(time.Now())
				return ImportResult{Clicked: true, Status: FileUnknown}, nil
			}
			return ImportResult{}, ErrNotUploaded
		}
		if err := sleep(ctx, h.Opts.PollEvery); err != nil && !h.wasClicked() {
			return ImportResult{}, ErrNotUploaded
		}
	}
}

// choose haritadaki bir seçim kutusunu ayarlar. Seçenek yoksa tahmin etmez.
func (h *Helper) choose(ctx context.Context, s SelectStep, params map[string]string) error {
	v := s.Value
	if s.Param != "" {
		if pv, ok := params[s.Param]; ok {
			v = pv
		}
	}
	if v == "" {
		if s.Optional {
			return nil
		}
		return fmt.Errorf("görevde %q değeri yok", s.Param)
	}
	if err := h.pace(ctx); err != nil {
		return err
	}
	var res string
	err := h.act(ctx, ActChoose, s.Selector, func() (err error) {
		res, err = chooseValue(ctx, s.Selector, v)
		return err
	})
	if err != nil {
		return err
	}
	switch res {
	case "ok":
		return nil
	case "missing":
		if s.Optional {
			return nil
		}
	}
	return fmt.Errorf("%w (%s = %s)", ErrScreenChanged, s.Selector, v)
}

// chooseValue kutuda değeri ya da yazısı v olan seçeneği seçer.
func chooseValue(ctx context.Context, sel, v string) (string, error) {
	return chromedp.Run(ctx, chromedp.Evaluate[string](`(function(){var e=`+jsEl(sel)+
		`;if(!e||e.tagName!=="SELECT")return "missing";var v=`+js(v)+
		`;var o=Array.from(e.options).find(function(o){return o.value===v})||Array.from(e.options).find(function(o){return (o.text||"").trim()===v});`+
		`if(!o)return "nooption";e.value=o.value;e.dispatchEvent(new Event("input",{bubbles:true}));e.dispatchEvent(new Event("change",{bubbles:true}));return "ok"})()`))
}

var firstInt = regexp.MustCompile(`\d+`)

// readResult sonuç alanından başarı sayısını ve hata satırlarını okur.
func (h *Helper) readResult(ctx context.Context, im ImportMap, text string) (ImportResult, error) {
	r := ImportResult{Message: mask(text, 500)}
	countFound := false
	if im.SuccessCount != "" {
		if t, err := textOf(ctx, im.SuccessCount); err == nil && t != nil {
			if m := firstInt.FindString(*t); m != "" {
				r.SuccessCount, _ = strconv.Atoi(m)
				countFound = true
			}
		}
	}
	if !countFound && im.SuccessPattern != "" {
		if re, err := regexp.Compile("(?i)" + im.SuccessPattern); err == nil {
			if m := re.FindStringSubmatch(text); len(m) > 1 {
				r.SuccessCount, _ = strconv.Atoi(m[1])
				countFound = true
			}
		}
	}
	if im.ErrorRow != "" {
		rows, err := chromedp.Run(ctx, chromedp.Evaluate[[]RowError](`(function(){function t(r,s){if(!s)return "";var e=r.querySelector(s);return e?(e.innerText||e.textContent||"").trim():""}`+
			`return Array.from(`+jsAll(im.ErrorRow)+`).map(function(r){var m=t(r,`+js(im.ErrorMessage)+
			`);return {line:t(r,`+js(im.ErrorLine)+`),ref:t(r,`+js(im.ErrorRef)+`),message:m||(r.innerText||"").trim()}})})()`))
		if err == nil {
			for _, e := range rows {
				r.Errors = append(r.Errors, RowError{Line: clip(e.Line, 20), Ref: clip(e.Ref, 64), Message: mask(e.Message, 300)})
			}
		}
	}
	failed := false
	if im.FailurePattern != "" {
		if re, err := regexp.Compile("(?i)" + im.FailurePattern); err == nil && re.MatchString(text) {
			failed = true
		}
	}
	r.Status = resultStatus(countFound, r.SuccessCount, len(r.Errors), failed)
	return r, nil
}

// resultStatus sonuç ekranının yorumu. Ne başarı sayısı ne hata okunabildiyse
// sonuç belirsizdir (needs_check).
func resultStatus(countFound bool, ok, errs int, failureText bool) string {
	switch {
	case countFound && ok > 0 && errs == 0:
		return FileOK
	case ok > 0 && errs > 0:
		return FilePartial
	case errs > 0 || (countFound && ok == 0 && failureText):
		return FileFailed
	}
	return FileUnknown
}

// IsUserCancel kullanıcı yüklemeyi yapmadı mı.
func IsUserCancel(err error) bool { return errors.Is(err, ErrNotUploaded) }
