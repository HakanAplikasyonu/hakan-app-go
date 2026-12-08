package helper

// Luca Excel Veri Aktarımı'nda Yükle'den sonrası (#1031, #1080). Gerçek
// ekranda ayrı bir Fiş Kes penceresi yoktur: yüklenen her fiş listede kendi
// bloğunda gelir (başında işaret kutusu), alttaki "Fiş Kes" işaretli fişleri
// doğrudan keser ve sonuç "İşlem Takip" bildirimine satır satır yazılır.
// Kesilmeyen kayıtlar 24 saat sonra silinir. Adımlar ve kanıtları:
//
//	upload      → listedeki fiş sayısı dosyadaki fiş sayısına eşit
//	select_all  → "Tümünü Seç"; işaret kutuları biliniyorsa sayısı doğru
//	post        → "Fiş Kes", bir kez; İşlem Takip'te sonuç yazısı
//
// "Tümünü Seç" listedeki BÜTÜN fişleri işaretler. Bu yüzden yardımcı yalnız
// liste yüklemeden önce boşsa ve yüklemeden sonra tam dosyadaki kadar fiş
// varsa keser; değilse dosyayı yükler, Fiş Kes'i müşavire bırakır. Haritada
// adımın öğelerinden biri yer tutucuysa da öyle.

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/notes"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// todoMark haritadaki yer tutucu seçicinin işareti.
const todoMark = "hakan-todo"

// uploadProofTimeout Yükle'den sonra fişlerin listeye gelmesi için süre.
const uploadProofTimeout = 3 * time.Minute

// Testte kısalır.
var (
	// leftScreenAfter elle tamamlarken aktarım ekranından bu kadar süre
	// çıkılmışsa müşavir işini bitirmiş sayılır (Yükle'den sonraki yenilenme
	// sayılmaz).
	leftScreenAfter = 5 * time.Second
	// cutSettle listedeki fiş sayısı bu kadar süre değişmeden yanlış kalırsa
	// beklenmez: Fiş Kes müşavire bırakılır.
	cutSettle = 10 * time.Second
	// cutTimeout Fiş Kes'e basıldıktan sonra sonucun yazılması için süre.
	cutTimeout = 5 * time.Minute
)

// keyUploadSeen Yükle'ye basıldığını gören adım (basan da, gören de olabilir).
const keyUploadSeen = "upload_press"

// Haritada yoksa kullanılan sonuç kalıpları (pilot ekranda görülen yazılar).
const (
	defaultCutLine = `\[(\d+)/(\d+)\][ \t]*([^\n\[]*)`
	defaultLineOK  = "başarıyla kesildi"
	defaultNone    = "muhasebeleşecek fişleri seç"
)

func realSel(sel string) bool {
	return strings.TrimSpace(sel) != "" && !strings.Contains(sel, todoMark)
}

// Known Fiş Kes adımının zorunlu öğeleri gerçek mi: fişlerin sayılacağı
// alan, Tümünü Seç, Fiş Kes ve sonuç kalıpları. Değilse Fiş Kes'e yardımcı
// basmaz. İşaret kutusu, sayfa düğmesi ve sonuç alanı isteğe bağlıdır.
func (au *AfterUploadMap) Known() bool {
	if au == nil || !realSel(au.List) || (!realSel(au.Voucher) && strings.TrimSpace(au.VoucherMark) == "") {
		return false
	}
	seen := map[string]bool{}
	for _, sel := range []string{au.SelectAllButton, au.CutButton} {
		for _, alt := range strings.Split(sel, selAlt) {
			alt = strings.Join(strings.Fields(alt), " ")
			if !realSel(alt) || seen[alt] {
				return false
			}
			seen[alt] = true
		}
	}
	_, ok := au.patterns()
	return ok
}

// cutPatterns sonuç yazısının kalıpları.
type cutPatterns struct {
	done, failed, line *regexp.Regexp
	lineOK, none       string
}

func (au *AfterUploadMap) patterns() (cutPatterns, bool) {
	p := cutPatterns{lineOK: nonEmptyStr(au.LineOK, defaultLineOK), none: nonEmptyStr(au.NoneText, defaultNone)}
	if strings.TrimSpace(au.DonePattern) == "" || strings.TrimSpace(au.ErrorPattern) == "" {
		return p, false
	}
	var err error
	if p.done, err = regexp.Compile(au.DonePattern); err != nil || p.done.NumSubexp() < 1 {
		return p, false
	}
	if p.failed, err = regexp.Compile(au.ErrorPattern); err != nil || p.failed.NumSubexp() < 1 {
		return p, false
	}
	if p.line, err = regexp.Compile(nonEmptyStr(au.LinePattern, defaultCutLine)); err != nil || p.line.NumSubexp() < 3 {
		return p, false
	}
	return p, true
}

// cutLine sonuçtaki bir fiş satırı: "[2/5] … alt hesap değildir."
type cutLine struct {
	seq, text string
	ok        bool
}

// cutOutcome sonuç yazısından okunan.
type cutOutcome struct {
	// found "N adet fiş kesildi" ya da "N adet fiş kesilirken hata alındı".
	found   bool
	ok, bad int
	lines   []cutLine
	// none Luca "işaretli fiş yok" dedi: hiçbir fiş kesilmedi.
	none bool
}

type cutMark struct {
	at   int
	kind byte // d: kesildi, e: hata, l: satır
	m    []string
}

func (m cutMark) id() string { return string(m.kind) + strings.Join(strings.Fields(m.m[0]), " ") }

func (p cutPatterns) marks(text string) []cutMark {
	var out []cutMark
	add := func(re *regexp.Regexp, kind byte) {
		for _, loc := range re.FindAllStringSubmatchIndex(text, -1) {
			m := make([]string, 0, len(loc)/2)
			for i := 0; i+1 < len(loc); i += 2 {
				if loc[i] < 0 {
					m = append(m, "")
					continue
				}
				m = append(m, text[loc[i]:loc[i+1]])
			}
			out = append(out, cutMark{loc[0], kind, m})
		}
	}
	add(p.done, 'd')
	add(p.failed, 'e')
	add(p.line, 'l')
	sort.SliceStable(out, func(i, j int) bool { return out[i].at < out[j].at })
	return out
}

// read basmadan önceki yazıya (before) göre YENİ sonucu okur. İşlem Takip
// öncekilerin altına ekliyorsa yalnız eklenen kısım, yenisiyle değiştiriyorsa
// tamamı okunur; yazı hiç değişmediyse sonuç yoktur (eski bildirim yeni
// sonuç sanılmaz).
func (p cutPatterns) read(before, now string) cutOutcome {
	was, is := p.marks(before), p.marks(now)
	fresh := is
	if len(is) >= len(was) {
		prefix := true
		for i := range was {
			if was[i].id() != is[i].id() {
				prefix = false
				break
			}
		}
		if prefix {
			fresh = is[len(was):]
		}
	}
	var o cutOutcome
	for _, m := range fresh {
		switch m.kind {
		case 'd':
			o.found = true
			o.ok, _ = strconv.Atoi(m.m[1])
		case 'e':
			o.found = true
			o.bad, _ = strconv.Atoi(m.m[1])
		case 'l':
			text := m.m[3]
			// Satırlar aynı satırda yazılmışsa ileti özet cümlesinde biter.
			for _, re := range []*regexp.Regexp{p.done, p.failed} {
				if loc := re.FindStringIndex(text); loc != nil {
					text = text[:loc[0]]
				}
			}
			o.lines = append(o.lines, cutLine{seq: m.m[1], text: strings.TrimSpace(text), ok: strings.Contains(text, p.lineOK)})
		}
	}
	o.none = !o.found && strings.Count(now, p.none) > strings.Count(before, p.none)
	return o
}

// Fiş Kes adımının belirsiz sonuç metinleri (dosya needs_check olur).
var (
	msgPostManual = notes.Say("post_manual")
	msgPostUnsure = notes.Say("post_unsure")
)

// postBase Yükle'den ÖNCE ekranda olanlar.
type postBase struct {
	// counted liste okunabildi; pending listede bekleyen fiş sayısı.
	counted bool
	pending int
}

// readBase Yükle'den önce listede bekleyen fişleri sayar. Okunamazsa
// counted=false kalır ve Fiş Kes müşavire bırakılır.
func (au *AfterUploadMap) readBase(ctx context.Context) postBase {
	if !au.Known() {
		return postBase{}
	}
	pctx, cancel := context.WithTimeout(ctx, proofTimeout)
	defer cancel()
	n, err := au.countVouchers(pctx)
	return postBase{counted: err == nil, pending: n}
}

// countVouchers listedeki fiş sayısı: blok seçicisi biliniyorsa görünen
// bloklar, bilinmiyorsa alanın yazısında işaret yazısının geçtiği yer.
// Boş liste ekranda yer kaplamayabilir: görünmeyen ama sayfada duran liste
// de okunur (içindeki fiş sayılır; bu yalnız "elle" yönüne yanıltabilir).
func (au *AfterUploadMap) countVouchers(ctx context.Context) (int, error) {
	if realSel(au.Voucher) {
		l, err := lookAt(ctx, au.Voucher)
		return l.Shown, err
	}
	n, err := chromedp.Run(ctx, chromedp.Evaluate[int](jsShown(au.List,
		`var e=es[0];for(var k=0;!e&&k<ls.length;k++)e=ls[k][0];if(!e)return -1;var t=e.innerText||e.textContent||"",m=`+js(strings.TrimSpace(au.VoucherMark))+`,n=0,i=0;`+
			`while((i=t.indexOf(m,i))>=0){n++;i+=m.length}return n`)))
	if err == nil && n < 0 {
		err = errors.New(notes.Say("proof_missing"))
	}
	return max(n, 0), err
}

// checkedCount işaretli görünen kutular.
func checkedCount(ctx context.Context, sel string) (int, error) {
	return chromedp.Run(ctx, chromedp.Evaluate[int](jsShown(sel, `return es.filter(function(e){return !!e.checked}).length`)))
}

// pageTexts sayfanın ve erişilebilen bütün çerçevelerinin görünen yazısı
// (satır sonları korunur). İşlem Takip'in öğesi bilinmediğinde sonuç burada
// aranır.
func pageTexts(ctx context.Context) (string, error) {
	return chromedp.Run(ctx, chromedp.Evaluate[string](`(function(){var out=[],n=0;function walk(d){if(!d||!d.body||n++>40)return;`+
		`out.push(d.body.innerText||"");var fs=d.querySelectorAll("iframe,frame");for(var i=0;i<fs.length;i++){var c=null;`+
		`try{c=fs[i].contentDocument}catch(x){}walk(c)}}walk(document);return out.join("\n").slice(0,400000)})()`))
}

// cutText sonucun okunacağı yazı: haritadaki sonuç alanı (varsa), yoksa
// sayfanın yazısı; ayrıca Luca'nın bu aktarımda gösterdiği uyarı kutuları.
func (h *Helper) cutText(ctx context.Context, au *AfterUploadMap) (string, error) {
	var text string
	var err error
	if realSel(au.Outcome) {
		var parts []string
		parts, err = chromedp.Run(ctx, chromedp.Evaluate[[]string](jsShown(au.Outcome,
			`return es.slice(0,50).map(function(e){return e.innerText||e.textContent||""})`)))
		text = strings.Join(parts, "\n")
	} else {
		text, err = pageTexts(ctx)
	}
	return text + "\n" + h.dialogsSeen(), err
}

// afterUpload Yükle'den sonrası. Yükle'ye basılmadıysa dosya Luca'ya
// gitmemiştir: ErrNotUploaded. Basıldıysa bundan sonraki her aksaklık dosyayı
// "unknown" yapar; hiçbir adım yinelenmez.
func (h *Helper) afterUpload(ctx context.Context, im ImportMap, req ImportRequest, base postBase) (ImportResult, error) {
	au := im.AfterUpload
	run := h.newRun()
	err := run.do(ctx, step{
		key: keyUploadSeen, title: notes.Say("step_upload_press"), target: im.UploadButton, expect: notes.Say("proof_upload_pressed"),
		proofID: "click:upload", timeout: h.Opts.UserTimeout,
		proof: func(ctx context.Context) (string, bool, error) {
			if h.wasClicked() {
				return notes.Say("proof_upload_pressed"), true, nil
			}
			return notes.Say("proof_upload_waiting"), false, nil
		},
	})
	if err != nil && !h.wasClicked() {
		if gerr := h.guardErr(); gerr != nil {
			return ImportResult{}, gerr
		}
		return ImportResult{}, ErrNotUploaded
	}
	h.noteUpload(time.Now())
	if !au.Known() {
		return h.manualPost(ctx, im, req, base)
	}
	if why := cutBlocked(req, base); why != "" {
		h.emitStep(StepEvent{Key: "cut_check", Title: notes.Say("step_cut_check"), State: StepStopped,
			Expect: notes.Say("proof_list_empty"), Saw: why, Target: au.List})
		return h.manualPost(ctx, im, req, base)
	}
	h.setWaiting("", notes.Say("post_waiting_rows"))
	res, pressed, err := h.cutSteps(ctx, run, au, req)
	if err == nil {
		return res, nil
	}
	if gerr := h.guardErr(); gerr != nil {
		return ImportResult{Clicked: true, Status: FileUnknown, Message: msgPostUnsure}, gerr
	}
	if !pressed {
		// Fiş Kes'e basılmadı: hiçbir fiş kesilmedi, müşavir tamamlayabilir.
		return h.manualPost(ctx, im, req, base)
	}
	msg := msgPostUnsure
	var se *StepError
	if errors.As(err, &se) {
		msg = notes.Say("post_unsure_at", "step", se)
	}
	return ImportResult{Clicked: true, Status: FileUnknown, Message: clip(msg, 900)}, nil
}

// cutBlocked Fiş Kes'in neden müşavire bırakıldığı; boşsa yardımcı keser.
func cutBlocked(req ImportRequest, base postBase) string {
	switch {
	case req.Entries <= 0:
		return notes.Say("proof_no_count")
	case !base.counted:
		return notes.Say("proof_list_unread")
	case base.pending > 0:
		return notes.Say("proof_pending_before", "count", base.pending)
	}
	return ""
}

// errNothingMarked Fiş Kes'e basıldı ama Luca işaretli fiş bulamadı.
var errNothingMarked = errors.New(notes.Say("proof_cut_none"))

// cutSteps yüklenen fişleri keser. pressed Fiş Kes'e basıldı ve fiş kesilmiş
// olabilir; hata varken pressed=false ise hiçbir fiş kesilmemiştir.
func (h *Helper) cutSteps(ctx context.Context, run *stepRun, au *AfterUploadMap, req ImportRequest) (res ImportResult, pressed bool, err error) {
	pat, _ := au.patterns()
	want := notes.Say("proof_listed_want", "count", req.Entries)

	// 1. Fişler listeye geldi: sayı dosyadakiyle aynı ve iki yoklamada da öyle.
	uctx, giveUp := context.WithCancel(ctx)
	defer giveUp()
	last, lastSaw, since, wrong := -1, "", time.Now(), false
	err = run.do(uctx, step{
		key: "upload", title: notes.Say("step_upload"), target: au.List, expect: want,
		proofID: "listed:" + au.List, timeout: min(h.Opts.UserTimeout, uploadProofTimeout),
		proof: func(ctx context.Context) (string, bool, error) {
			n, err := au.countVouchers(ctx)
			if err != nil {
				return "", false, err
			}
			same := n == last
			if !same {
				last, since = n, time.Now()
			}
			lastSaw = notes.Say("proof_listed", "count", n)
			if n > 0 && n != req.Entries && time.Since(since) >= cutSettle {
				wrong = true
				giveUp()
			}
			return lastSaw, same && n == req.Entries, nil
		},
	})
	if wrong {
		h.emitStep(StepEvent{Key: "upload", Title: notes.Say("step_upload"), State: StepStopped, Expect: want, Saw: lastSaw, Target: au.List})
		return res, false, &StepError{Key: "upload", Title: notes.Say("step_upload"), Expect: want, Saw: lastSaw}
	}
	if err != nil {
		return res, false, err
	}

	// 2. Tümünü Seç. "Sonraki Sayfa" düğmesine bakılmaz: Luca onu tek
	// sayfada da etkin bırakır (pilotta 27 fişlik tek sayfalık liste bu
	// yüzden müşavire kalmıştı). Güvence sayılardadır: liste yüklemeden önce
	// boştu ve şimdi tam dosyadaki kadar fiş var; sonuçta kesilen + hatalı
	// fiş dosyadaki sayıyı vermezse dosya "kontrol gerekli" olur.
	marked := notes.Say("proof_marked_want", "count", req.Entries)
	if err = run.do(ctx, step{
		key: "select_all", title: notes.Say("step_select_all"), target: au.SelectAllButton, expect: marked,
		before: func(ctx context.Context) (string, bool, error) {
			return oneButton(au.SelectAllButton)(ctx)
		},
		proofID: "marked:" + au.SelectAllButton,
		act:     func(ctx context.Context) error { return pressOnce(ctx, au.SelectAllButton) },
		proof: func(ctx context.Context) (string, bool, error) {
			if !realSel(au.Checkbox) {
				// İşaret kutuları tanıtılmadı: sayılamaz. Hiçbiri işaretlenmediyse
				// Luca Fiş Kes'te "fişleri seçiniz" der ve hiçbir fiş kesilmez.
				return notes.Say("proof_marked_unknown"), true, nil
			}
			n, err := checkedCount(ctx, au.Checkbox)
			return notes.Say("proof_marked", "count", n), n == req.Entries, err
		},
	}); err != nil {
		return res, false, err
	}

	// 3. Fiş Kes: en çok bir kez. Dinleyici kullanıcının basmasını da görür;
	// yardımcı basacaksa işaret basmadan ÖNCE düşülür.
	h.armPost(true)
	defer h.armPost(false)
	if err = hookPost(ctx, au.CutButton); err != nil {
		return res, false, err
	}
	timeout := min(h.Opts.UserTimeout, cutTimeout)
	if !req.AutoClick {
		timeout = h.Opts.UserTimeout
	}
	var before string
	var out cutOutcome
	pctx, noneMarked := context.WithCancel(ctx)
	defer noneMarked()
	err = run.do(pctx, step{
		key: "post", title: notes.Say("step_post"), target: au.CutButton, expect: notes.Say("proof_cut_want"),
		before: func(ctx context.Context) (string, bool, error) {
			var err error
			if before, err = h.cutText(ctx, au); err != nil {
				return "", false, err
			}
			return oneButton(au.CutButton)(ctx)
		},
		proofID: "cut:" + au.CutButton, timeout: timeout, alerts: true,
		act: func(ctx context.Context) error {
			if !req.AutoClick {
				msg := req.PostMessage
				if msg == "" {
					msg = notes.Say("post_press")
				}
				h.setWaiting("fis_kes_confirm", msg)
				return nil
			}
			h.markPost()
			return pressOnce(ctx, au.CutButton)
		},
		proof: func(ctx context.Context) (string, bool, error) {
			now, err := h.cutText(ctx, au)
			if err != nil {
				return "", false, err
			}
			out = pat.read(before, now)
			switch {
			case out.found:
				return notes.Say("proof_cut_seen", "ok", out.ok, "bad", out.bad), true, nil
			case out.none && h.wasPostClicked():
				// Luca "fişleri seçiniz" dedi: beklemenin anlamı yok.
				noneMarked()
				return notes.Say("proof_cut_none"), false, nil
			}
			return notes.Say("proof_cut_waiting"), false, nil
		},
	})
	if out.none && !out.found && ctx.Err() == nil {
		h.dismissAlert()
		h.emitStep(StepEvent{Key: "post", Title: notes.Say("step_post"), State: StepStopped, Expect: notes.Say("proof_cut_want"),
			Saw: notes.Say("proof_cut_none"), Target: au.CutButton})
		return res, false, errNothingMarked
	}
	pressed = h.wasPostClicked()
	if err != nil {
		return res, pressed, err
	}
	return cutResult(out, req.Entries), true, nil
}

// cutResult İşlem Takip'ten okunan sonucun dosya durumu. Sayılar dosyadaki
// fiş sayısıyla tutmuyorsa sonuç belirsizdir (needs_check).
func cutResult(o cutOutcome, entries int) ImportResult {
	res := ImportResult{Clicked: true, SuccessCount: o.ok}
	for _, l := range o.lines {
		if !l.ok {
			res.Errors = append(res.Errors, RowError{Line: l.seq, Message: mask(l.text, 300)})
		}
	}
	switch {
	case o.ok+o.bad != entries:
		res.Status, res.Message = FileUnknown, notes.Say("post_count_differs", "ok", o.ok, "bad", o.bad, "count", entries)
	case o.bad == 0:
		res.Status, res.Message = FileOK, notes.Say("post_cut", "count", o.ok)
	case o.ok == 0:
		res.Status, res.Message = FileFailed, notes.Say("post_failed", "bad", o.bad)
	default:
		res.Status, res.Message = FilePartial, notes.Say("post_partial", "ok", o.ok, "bad", o.bad)
	}
	if o.bad > 0 && len(res.Errors) == 0 {
		// Hata satırı okunamadı: sunucu "hata yok" sanmasın.
		res.Errors = []RowError{{Message: notes.Say("post_error_unread", "bad", o.bad)}}
	}
	return res
}

// manualPost Fiş Kes müşavirde: yardımcı ekrana dokunmadan bekler; sıradaki
// görev müşavirin işini bölmesin. Bekleme en geç UserTimeout'ta biter. Sonuç
// kalıpları biliniyorsa müşavirin kestiği fişlerin sonucu da okunur: böylece
// dosya "aktarıldı" olur ve sıradaki dosyaya geçilir.
func (h *Helper) manualPost(ctx context.Context, im ImportMap, req ImportRequest, base postBase) (ImportResult, error) {
	res := ImportResult{Clicked: true, Status: FileUnknown, Message: msgPostManual}
	msg := req.ManualMessage
	if msg == "" {
		msg = notes.Say("post_by_hand")
	}
	h.emitStep(StepEvent{Key: "manual", Title: notes.Say("step_manual"), State: StepWaiting, Expect: notes.Say("proof_left_screen")})
	h.setWaiting("fis_kes_manual", msg)
	done := func(saw string) {
		h.emitStep(StepEvent{Key: "manual", Title: notes.Say("step_manual"), State: StepDone, Saw: saw})
	}
	au := im.AfterUpload
	pat, readable := cutPatterns{}, false
	before := ""
	if au.Known() && req.Entries > 0 {
		pat, _ = au.patterns()
		pctx, cancel := context.WithTimeout(ctx, proofTimeout)
		var err error
		before, err = h.cutText(pctx, au)
		cancel()
		readable = err == nil
	}
	ready := nonEmptyStr(im.Ready, im.FileInput)
	deadline, gone := time.Now().Add(h.Opts.UserTimeout), time.Time{}
	for ctx.Err() == nil && h.guardErr() == nil && time.Now().Before(deadline) {
		// Luca'nın uyarı kutusu açıkken sayfa yanıt vermez: kutuyu müşavir
		// yanıtlar, yoklama yapılmaz; süre işlemeye devam eder.
		if _, open := h.dialog(); !open {
			pctx, cancel := context.WithTimeout(ctx, proofTimeout)
			l, err := lookAt(pctx, ready)
			var got *ImportResult
			if err == nil && l.Shown > 0 && readable {
				got = h.manualOutcome(pctx, au, pat, before, req.Entries, base)
			}
			cancel()
			switch {
			case got != nil:
				done(got.Message)
				return *got, nil
			case err != nil || l.Shown > 0:
				gone = time.Time{}
			case gone.IsZero():
				gone = time.Now()
			case time.Since(gone) >= leftScreenAfter:
				done(notes.Say("proof_left_screen"))
				return res, nil
			}
		}
		if sleep(ctx, h.Opts.PollEvery) != nil {
			break
		}
	}
	return res, nil
}

// manualOutcome müşavirin Fiş Kes'inin sonucu; dosyaya güvenle bağlanamıyorsa
// nil (beklemeye devam). Liste yüklemeden önce boşsa sayılar dosyanındır.
// Boş değilse yalnız hepsi hatasız kesilmiş ve listede fiş kalmamışsa dosya
// aktarılmış sayılır.
func (h *Helper) manualOutcome(ctx context.Context, au *AfterUploadMap, pat cutPatterns, before string, entries int, base postBase) *ImportResult {
	now, err := h.cutText(ctx, au)
	if err != nil {
		return nil
	}
	o := pat.read(before, now)
	if !o.found {
		return nil
	}
	if base.counted && base.pending == 0 {
		if o.ok+o.bad != entries {
			return nil
		}
		r := cutResult(o, entries)
		return &r
	}
	if o.bad > 0 || o.ok < entries {
		return nil
	}
	if left, err := au.countVouchers(ctx); err != nil || left != 0 {
		return nil
	}
	return &ImportResult{Clicked: true, Status: FileOK, SuccessCount: entries, Message: notes.Say("post_cut", "count", entries)}
}

// hookPost Fiş Kes düğmesine basılınca haber veren dinleyici.
func hookPost(ctx context.Context, sel string) error {
	ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](jsShown(sel,
		`var b=es[0];if(!b)return false;b.addEventListener("click",function(){try{if(window.`+exposeName+`)window.`+exposeName+`(`+js(exposePost)+`)}catch(e){}},true);return true`)))
	if err != nil {
		return err
	}
	if !ok {
		return &StepError{Key: "post", Title: notes.Say("step_post"), Expect: notes.Say("proof_button_visible"), Saw: notes.Say("proof_missing")}
	}
	return nil
}

// dismissAlert açık kutu yalnız "Tamam"ı olan bir uyarıysa (alert) kapatır:
// tek yanıtı vardır, hiçbir işlemi onaylamaz. Onay (confirm) ve soru
// (prompt) kutularına dokunulmaz; onları müşavir yanıtlar.
func (h *Helper) dismissAlert() {
	h.smu.Lock()
	open, kind := h.dialogOpen, h.dialogKind
	h.smu.Unlock()
	tab := h.workPage()
	if !open || kind != page.DialogTypeAlert || tab == nil {
		return
	}
	ctx, cancel := context.WithTimeout(tab, aliveTimeout)
	defer cancel()
	_, _ = chromedp.Call(ctx, page.HandleJavaScriptDialog, page.HandleJavaScriptDialogParams{Accept: true})
}
