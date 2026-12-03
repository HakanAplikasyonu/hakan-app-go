package helper

// Luca Excel Veri Aktarımı'nda Yükle'den sonrası (#1031). Luca'nın kılavuzuna
// göre fiş iki basışla oluşur: listenin altındaki "Fiş Kes" bir pencere açar,
// fişi o penceredeki ikinci "Fiş Kes" keser. Kesilmeyen kayıtlar 24 saat
// sonra silinir. Adımlar ve kanıtları:
//
//	yukle    → listeye yeni satır geldi, sayısı doğru, hepsi "Dengeli"
//	satir    → (haritada varsa) satırın ayrıntısı açıldı
//	pencere  → alttaki Fiş Kes; pencere GÖRÜNÜR oldu
//	secim    → Fiş Tipi ve Belge Türü kutuda; seçilemezse durulur
//	fis_kes  → penceredeki Fiş Kes, bir kez; pencere kapandı, satırlar gitti
//	dogrula  → fiş Fiş Listesi'nde; "aktarıldı" yalnız bundan sonra
//
// Adımın öğeleri gerçek ekran kaydından gelir. Haritada biri bile yer
// tutucuysa yardımcı dosyayı yükler, Fiş Kes'e DOKUNMAZ; müşavir tamamlar.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

// todoMark haritadaki yer tutucu seçicinin işareti.
const todoMark = "hakan-todo"

// rowOKText satırın kesilmeye hazır olduğunu gösteren yazı (Luca kılavuzu).
const rowOKText = "Dengeli"

// uploadProofTimeout Yükle'den sonra satırların listeye gelmesi için süre.
const uploadProofTimeout = 3 * time.Minute

// leftScreenAfter elle tamamlarken aktarım ekranından bu kadar süre çıkılmışsa
// müşavir işini bitirmiş sayılır (Yükle'den sonraki yenilenme sayılmaz).
var leftScreenAfter = 5 * time.Second

// keyUploadSeen Yükle'ye basıldığını gören adım (basan da, gören de olabilir).
const keyUploadSeen = "yukle_bas"

func realSel(sel string) bool {
	return strings.TrimSpace(sel) != "" && !strings.Contains(sel, todoMark)
}

// Known adımın bütün öğeleri gerçek ve birbirinden farklı mı. Değilse Fiş
// Kes'e yardımcı basmaz.
func (au *AfterUploadMap) Known() bool {
	if au == nil || len(au.Selects) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, sel := range []string{au.Row, au.OpenButton, au.Ready, au.Button} {
		for _, alt := range strings.Split(sel, selAlt) {
			alt = strings.Join(strings.Fields(alt), " ")
			if !realSel(alt) || seen[alt] {
				return false
			}
			seen[alt] = true
		}
	}
	for _, s := range au.Selects {
		if !realSel(s.Selector) || s.Optional {
			return false
		}
	}
	return realSel(au.Verify)
}

// Fiş Kes adımının belirsiz sonuç metinleri (dosya needs_check olur).
const (
	msgFisKesManual  = "Dosya Luca'ya yüklendi. Excel Veri Aktarımı ekranında gelen satırları kontrol edip Fiş Kes'i siz tamamlayın; kesilmeyen kayıtlar 24 saat içinde silinir. Dosya yeniden yüklenmez."
	msgFisKesNotDone = "Dosya Luca'ya yüklendi ama Fiş Kes yapılmadı. Luca'da Excel Veri Aktarımı ekranına bakın ve Fiş Kes'i tamamlayın; kesilmeyen kayıtlar 24 saat içinde silinir."
	msgFisKesUnsure  = "Fiş Kes'e basıldı ama fişin oluştuğu görülemedi. Luca'da Fiş Listesi'ne bakın; yardımcı yeniden basmadı, dosyayı yeniden yüklemedi."
)

// fisKesBase Yükle'den ÖNCE ekranda olanlar: yeni gelen bunlarla ayırt edilir.
type fisKesBase struct {
	rows     []string // aktarım listesindeki satırlar
	vouchers []string // Fiş Listesi'ndeki fişler
}

// openVouchers Fiş Listesi'ni açar ve görünen fişleri okur (yalnız okuma).
func (h *Helper) openVouchers(ctx context.Context, row string) ([]string, error) {
	l := h.CurrentMap().FisExport
	if l == nil {
		return nil, fmt.Errorf("%w (fis_export)", ErrScreenChanged)
	}
	if err := h.openScreen(ctx, l.URL, l.Open, l.Ready); err != nil {
		return nil, err
	}
	return shownTexts(ctx, row)
}

// afterUpload Yükle'den sonrası. Yükle'ye basılmadıysa dosya Luca'ya
// gitmemiştir: ErrNotUploaded. Basıldıysa bundan sonraki her aksaklık dosyayı
// "unknown" yapar; hiçbir adım yinelenmez.
func (h *Helper) afterUpload(ctx context.Context, im ImportMap, req ImportRequest, base fisKesBase) (ImportResult, error) {
	au := im.AfterUpload
	run := h.newRun()
	err := run.do(ctx, step{
		key: keyUploadSeen, title: "Yükle'ye basma", target: im.UploadButton, expect: "Yükle'ye basıldı",
		proofID: "click:upload", timeout: h.Opts.UserTimeout,
		proof: func(ctx context.Context) (string, bool, error) {
			if h.wasClicked() {
				return "basıldı", true, nil
			}
			return "basılmadı", false, nil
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
		return h.manualFisKes(ctx, im, req)
	}
	h.setWaiting("", "Dosya yüklendi; satırların gelmesi bekleniyor.")
	n, pressed, err := h.fisKesSteps(ctx, run, *au, req, base)
	if err == nil {
		return ImportResult{Clicked: true, Status: FileOK, SuccessCount: n,
			Message: fmt.Sprintf("%d fiş Luca'nın Fiş Listesi'nde görüldü.", n)}, nil
	}
	if gerr := h.guardErr(); gerr != nil {
		return ImportResult{Clicked: true, Status: FileUnknown, Message: msgFisKesUnsure}, gerr
	}
	msg := msgFisKesNotDone
	if pressed {
		msg = msgFisKesUnsure
	}
	var se *StepError
	if errors.As(err, &se) {
		msg += " Durduğu adım: " + se.Error() + "."
	}
	return ImportResult{Clicked: true, Status: FileUnknown, Message: clip(msg, 900)}, nil
}

// manualFisKes Fiş Kes'in öğeleri bilinmiyor: müşavir tamamlar. Yardımcı
// ekrana dokunmadan bekler; sıradaki görev müşavirin işini bölmesin.
func (h *Helper) manualFisKes(ctx context.Context, im ImportMap, req ImportRequest) (ImportResult, error) {
	res := ImportResult{Clicked: true, Status: FileUnknown, Message: msgFisKesManual}
	msg := req.ManualMessage
	if msg == "" {
		msg = "Luca'da gelen satırları kontrol edip Fiş Kes'i siz tamamlayın."
	}
	h.emitStep(StepEvent{Key: "elle", Title: "Fiş Kes'i müşavir tamamlıyor", State: StepWaiting, Expect: "Aktarım ekranından çıkıldı"})
	h.setWaiting("fis_kes_manual", msg)
	ready := nonEmptyStr(im.Ready, im.FileInput)
	deadline, gone := time.Now().Add(h.Opts.UserTimeout), time.Time{}
	for ctx.Err() == nil && h.guardErr() == nil && time.Now().Before(deadline) {
		if _, open := h.dialog(); !open {
			pctx, cancel := context.WithTimeout(ctx, proofTimeout)
			l, err := lookAt(pctx, ready)
			cancel()
			switch {
			case err != nil || l.Shown > 0:
				gone = time.Time{}
			case gone.IsZero():
				gone = time.Now()
			case time.Since(gone) >= leftScreenAfter:
				h.emitStep(StepEvent{Key: "elle", Title: "Fiş Kes'i müşavir tamamlıyor", State: StepDone, Saw: "aktarım ekranından çıkıldı"})
				return res, nil
			}
		}
		if sleep(ctx, h.Opts.PollEvery) != nil {
			break
		}
	}
	return res, nil
}

// fisKesSteps Yükle'den sonraki altı adım. pressed penceredeki Fiş Kes'e
// basıldı (fiş oluşmuş olabilir).
func (h *Helper) fisKesSteps(ctx context.Context, run *stepRun, au AfterUploadMap, req ImportRequest, base fisKesBase) (n int, pressed bool, err error) {
	okText := nonEmptyStr(au.RowOK, rowOKText)
	var rows []string
	want := "en az 1 yeni satır"
	if req.Entries > 0 {
		want = fmt.Sprintf("%d yeni satır", req.Entries)
	}
	enough := func(got int) bool {
		if req.Entries > 0 {
			return got == req.Entries
		}
		return got > 0
	}
	if err = run.do(ctx, step{
		key: "yukle", title: "Dosyanın listeye gelmesi", target: au.Row, expect: want + ", hepsi \"" + okText + "\"",
		proofID: "rows:" + au.Row, timeout: min(h.Opts.UserTimeout, uploadProofTimeout),
		proof: func(ctx context.Context) (string, bool, error) {
			now, err := shownTexts(ctx, au.Row)
			if err != nil {
				return "", false, err
			}
			rows = newRows(base.rows, now)
			ready := 0
			for _, r := range rows {
				if strings.Contains(r, okText) {
					ready++
				}
			}
			return fmt.Sprintf("%d yeni satır, %d tanesi \"%s\"", len(rows), ready, okText), enough(len(rows)) && ready == len(rows), nil
		},
	}); err != nil {
		return 0, false, err
	}

	if realSel(au.RowDetail) {
		first := rows[0]
		if err = run.do(ctx, step{
			key: "satir", title: "Satırı seçme", target: au.Row, expect: "satırın ayrıntısı görünüyor",
			proofID: "shown:" + au.RowDetail, proof: isShown(au.RowDetail, true), fresh: true,
			act: func(ctx context.Context) error { return pressRow(ctx, au.Row, first) },
		}); err != nil {
			return 0, false, err
		}
	}

	if err = run.do(ctx, step{
		key: "pencere", title: "Fiş Kes penceresini açma", target: au.OpenButton, expect: "Fiş Kes penceresi görünüyor",
		before: oneButton(au.OpenButton), proofID: "shown:" + au.Ready, proof: isShown(au.Ready, true), fresh: true,
		act: func(ctx context.Context) error { return pressOnce(ctx, au.OpenButton) },
	}); err != nil {
		return 0, false, err
	}

	for _, s := range au.Selects {
		v := s.Value
		if pv, ok := req.Params[s.Param]; ok && s.Param != "" {
			v = pv
		}
		if err = run.do(ctx, step{
			key: "secim_" + s.Param, title: "Seçim: " + selectTitle(s.Param), target: s.Selector, expect: "kutuda \"" + v + "\" seçili",
			before: func(ctx context.Context) (string, bool, error) {
				if v == "" {
					return "görevde değer yok", false, nil
				}
				return isShown(s.Selector, true)(ctx)
			},
			proofID: "value:" + s.Selector,
			proof: func(ctx context.Context) (string, bool, error) {
				got, err := selectedIs(ctx, s.Selector, v)
				if got {
					return "seçili", err == nil, err
				}
				return "seçili değil", false, err
			},
			act: func(ctx context.Context) error { return h.setSelect(ctx, s.Selector, v) },
		}); err != nil {
			return 0, false, err
		}
	}

	// Penceredeki Fiş Kes: en çok bir kez. Dinleyici kullanıcının basmasını
	// da görür; yardımcı basacaksa işaret basmadan ÖNCE düşülür.
	h.armFisKes(true)
	defer h.armFisKes(false)
	if err = hookFisKes(ctx, au.Button); err != nil {
		return 0, false, err
	}
	timeout := h.Opts.ReadyTimeout
	if !req.AutoClick {
		timeout = h.Opts.UserTimeout
	}
	err = run.do(ctx, step{
		key: "fis_kes", title: "Penceredeki Fiş Kes", target: au.Button, expect: "pencere kapandı ve satırlar listeden çıktı",
		before: oneButton(au.Button), proofID: "gone:" + au.Ready, timeout: timeout,
		act: func(ctx context.Context) error {
			if !req.AutoClick {
				msg := req.FisKesMessage
				if msg == "" {
					msg = "Luca'da Fiş Kes'e basın."
				}
				h.setWaiting("fis_kes_confirm", msg)
				return nil
			}
			h.markFisKes()
			return pressOnce(ctx, au.Button)
		},
		proof: func(ctx context.Context) (string, bool, error) {
			win, err := lookAt(ctx, au.Ready)
			if err != nil {
				return "", false, err
			}
			now, err := shownTexts(ctx, au.Row)
			if err != nil {
				return "", false, err
			}
			left := len(rows) - len(newRows(now, rows))
			state := "pencere kapandı"
			if win.Shown > 0 {
				state = "pencere açık"
			}
			return fmt.Sprintf("%s, %d satır listede", state, left), win.Shown == 0 && left == 0, nil
		},
	})
	pressed = h.wasFisKesClicked()
	if err != nil {
		return 0, pressed, err
	}
	pressed = true
	h.setWaiting("", "Fiş Listesi kontrol ediliyor.")

	if err = run.do(ctx, step{
		key: "dogrula", title: "Fiş Listesi'nde doğrulama", target: au.Verify, expect: "Fiş Listesi'nde " + strings.Replace(want, "satır", "fiş", 1),
		proofID: "list:" + au.Verify,
		act: func(ctx context.Context) error {
			_, err := h.openVouchers(ctx, au.Verify)
			return err
		},
		proof: func(ctx context.Context) (string, bool, error) {
			now, err := shownTexts(ctx, au.Verify)
			if err != nil {
				return "", false, err
			}
			n = len(newRows(base.vouchers, now))
			// Aynı anda Luca'da elle kesilen fiş de yeni görünür: en az.
			return fmt.Sprintf("%d yeni fiş", n), n >= max(req.Entries, 1), nil
		},
	}); err != nil {
		return 0, pressed, err
	}
	if req.Entries > 0 {
		n = req.Entries
	}
	return n, pressed, nil
}

func selectTitle(param string) string {
	switch param {
	case "fis_tipi":
		return "Fiş Tipi"
	case "belge_turu":
		return "Belge Türü"
	}
	return param
}

// pressRow listedeki satıra (yazısıyla) bir kez basar.
func pressRow(ctx context.Context, sel, text string) error {
	ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](jsShown(sel,
		`var t=`+js(text)+`;var r=es.filter(function(e){return (e.innerText||e.textContent||"").replace(/\s+/g," ").trim()===t})[0];`+
			`if(!r)return false;setTimeout(function(){r.click()},0);return true`)))
	if err != nil {
		return err
	}
	if !ok {
		return errNotPressed
	}
	return nil
}

// selectedIs görünen seçim kutusunda v (değer ya da yazı) seçili mi.
func selectedIs(ctx context.Context, sel, v string) (bool, error) {
	return chromedp.Run(ctx, chromedp.Evaluate[bool](jsShown(sel,
		`var e=es[0];if(!e||e.tagName!=="SELECT")return false;var o=e.options[e.selectedIndex];var v=`+js(v)+
			`;return !!o&&(o.value===v||(o.text||"").trim()===v)`)))
}

// setSelect görünen seçim kutusunda v'yi seçer; seçenek yoksa tahmin etmez.
func (h *Helper) setSelect(ctx context.Context, sel, v string) error {
	res, err := chromedp.Run(ctx, chromedp.Evaluate[string](jsShown(sel,
		`var e=es[0];if(!e||e.tagName!=="SELECT")return "missing";var v=`+js(v)+`,os=Array.from(e.options);`+
			`var o=os.find(function(o){return o.value===v})||os.find(function(o){return (o.text||"").trim()===v});`+
			`if(!o)return "nooption";e.value=o.value;e.dispatchEvent(new Event("input",{bubbles:true}));e.dispatchEvent(new Event("change",{bubbles:true}));return "ok"`)))
	switch {
	case err != nil:
		return err
	case res == "nooption":
		return errors.New("kutuda bu seçenek yok")
	case res != "ok":
		return errors.New("seçim kutusu bulunamadı")
	}
	return nil
}

// hookFisKes penceredeki düğmeye basılınca haber veren dinleyici.
func hookFisKes(ctx context.Context, sel string) error {
	ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](jsShown(sel,
		`var b=es[0];if(!b)return false;b.addEventListener("click",function(){try{if(window.`+exposeName+`)window.`+exposeName+`(`+js(exposeFisKes)+`)}catch(e){}},true);return true`)))
	if err != nil {
		return err
	}
	if !ok {
		return &StepError{Key: "fis_kes", Title: "Penceredeki Fiş Kes", Expect: "düğme görünüyor", Saw: "öğe yok"}
	}
	return nil
}
