package helper

// Luca Excel Veri Aktarımı'nda Yükle'den sonrası (#1031). Luca'nın kılavuzuna
// göre fiş iki basışla oluşur: listenin altındaki "Fiş Kes" bir pencere açar,
// fişi o penceredeki ikinci "Fiş Kes" keser. Kesilmeyen kayıtlar 24 saat
// sonra silinir. Adımlar ve kanıtları:
//
//	upload       → listeye yeni satır geldi, sayısı doğru, hepsi "Dengeli"
//	row          → (haritada varsa) satırın ayrıntısı açıldı
//	post_window  → alttaki Fiş Kes; pencere GÖRÜNÜR oldu
//	select_*     → Fiş Tipi ve Belge Türü kutuda; seçilemezse durulur
//	post         → penceredeki Fiş Kes, bir kez; pencere kapandı, satırlar gitti
//	verify       → fiş Fiş Listesi'nde; "aktarıldı" yalnız bundan sonra
//
// Adımın öğeleri gerçek ekran kaydından gelir. Haritada biri bile yer
// tutucuysa yardımcı dosyayı yükler, Fiş Kes'e DOKUNMAZ; müşavir tamamlar.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/notes"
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
const keyUploadSeen = "upload_press"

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
var (
	msgPostManual  = notes.Say("post_manual")
	msgPostNotDone = notes.Say("post_not_done")
	msgPostUnsure  = notes.Say("post_unsure")
)

// postBase Yükle'den ÖNCE ekranda olanlar: yeni gelen bunlarla ayırt edilir.
type postBase struct {
	rows     []string // aktarım listesindeki satırlar
	vouchers []string // Fiş Listesi'ndeki fişler
}

// openVouchers Fiş Listesi'ni açar ve görünen fişleri okur (yalnız okuma).
func (h *Helper) openVouchers(ctx context.Context, row string) ([]string, error) {
	l := h.CurrentMap().VoucherExport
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
		return h.manualPost(ctx, im, req)
	}
	h.setWaiting("", notes.Say("post_waiting_rows"))
	n, pressed, err := h.postSteps(ctx, run, *au, req, base)
	if err == nil {
		return ImportResult{Clicked: true, Status: FileOK, SuccessCount: n,
			Message: notes.Say("post_seen", "count", n)}, nil
	}
	if gerr := h.guardErr(); gerr != nil {
		return ImportResult{Clicked: true, Status: FileUnknown, Message: msgPostUnsure}, gerr
	}
	var se *StepError
	stopped := errors.As(err, &se)
	var msg string
	switch {
	case pressed && stopped:
		msg = notes.Say("post_unsure_at", "step", se)
	case pressed:
		msg = msgPostUnsure
	case stopped:
		msg = notes.Say("post_not_done_at", "step", se)
	default:
		msg = msgPostNotDone
	}
	return ImportResult{Clicked: true, Status: FileUnknown, Message: clip(msg, 900)}, nil
}

// manualPost Fiş Kes'in öğeleri bilinmiyor: müşavir tamamlar. Yardımcı
// ekrana dokunmadan bekler; sıradaki görev müşavirin işini bölmesin.
func (h *Helper) manualPost(ctx context.Context, im ImportMap, req ImportRequest) (ImportResult, error) {
	res := ImportResult{Clicked: true, Status: FileUnknown, Message: msgPostManual}
	msg := req.ManualMessage
	if msg == "" {
		msg = notes.Say("post_by_hand")
	}
	h.emitStep(StepEvent{Key: "manual", Title: notes.Say("step_manual"), State: StepWaiting, Expect: notes.Say("proof_left_screen")})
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
				h.emitStep(StepEvent{Key: "manual", Title: notes.Say("step_manual"), State: StepDone, Saw: notes.Say("proof_left_screen")})
				return res, nil
			}
		}
		if sleep(ctx, h.Opts.PollEvery) != nil {
			break
		}
	}
	return res, nil
}

// postSteps Yükle'den sonraki altı adım. pressed penceredeki Fiş Kes'e
// basıldı (fiş oluşmuş olabilir).
func (h *Helper) postSteps(ctx context.Context, run *stepRun, au AfterUploadMap, req ImportRequest, base postBase) (n int, pressed bool, err error) {
	okText := nonEmptyStr(au.RowOK, rowOKText)
	var rows []string
	wantRows, wantVouchers := notes.Say("proof_rows_any", "text", okText), notes.Say("proof_vouchers_any")
	if req.Entries > 0 {
		wantRows = notes.Say("proof_rows_count", "count", req.Entries, "text", okText)
		wantVouchers = notes.Say("proof_vouchers_count", "count", req.Entries)
	}
	enough := func(got int) bool {
		if req.Entries > 0 {
			return got == req.Entries
		}
		return got > 0
	}
	if err = run.do(ctx, step{
		key: "upload", title: notes.Say("step_upload"), target: au.Row, expect: wantRows,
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
			return notes.Say("proof_rows_seen", "count", len(rows), "ready", ready, "text", okText), enough(len(rows)) && ready == len(rows), nil
		},
	}); err != nil {
		return 0, false, err
	}

	if realSel(au.RowDetail) {
		first := rows[0]
		if err = run.do(ctx, step{
			key: "row", title: notes.Say("step_row"), target: au.Row, expect: notes.Say("proof_row_detail"),
			proofID: "shown:" + au.RowDetail, proof: isShown(au.RowDetail, true), fresh: true,
			act: func(ctx context.Context) error { return pressRow(ctx, au.Row, first) },
		}); err != nil {
			return 0, false, err
		}
	}

	if err = run.do(ctx, step{
		key: "post_window", title: notes.Say("step_post_window"), target: au.OpenButton, expect: notes.Say("proof_post_window"),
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
			key: "select_" + s.Param, title: selectTitle(s.Param), target: s.Selector, expect: notes.Say("proof_select_want", "value", v),
			before: func(ctx context.Context) (string, bool, error) {
				if v == "" {
					return notes.Say("proof_select_empty"), false, nil
				}
				return isShown(s.Selector, true)(ctx)
			},
			proofID: "value:" + s.Selector,
			proof: func(ctx context.Context) (string, bool, error) {
				got, err := selectedIs(ctx, s.Selector, v)
				if got {
					return notes.Say("proof_selected"), err == nil, err
				}
				return notes.Say("proof_not_selected"), false, err
			},
			act: func(ctx context.Context) error { return h.setSelect(ctx, s.Selector, v) },
		}); err != nil {
			return 0, false, err
		}
	}

	// Penceredeki Fiş Kes: en çok bir kez. Dinleyici kullanıcının basmasını
	// da görür; yardımcı basacaksa işaret basmadan ÖNCE düşülür.
	h.armPost(true)
	defer h.armPost(false)
	if err = hookPost(ctx, au.Button); err != nil {
		return 0, false, err
	}
	timeout := h.Opts.ReadyTimeout
	if !req.AutoClick {
		timeout = h.Opts.UserTimeout
	}
	err = run.do(ctx, step{
		key: "post", title: notes.Say("step_post"), target: au.Button, expect: notes.Say("proof_post_done"),
		before: oneButton(au.Button), proofID: "gone:" + au.Ready, timeout: timeout,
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
			if win.Shown > 0 {
				return notes.Say("proof_window_open", "count", left), false, nil
			}
			return notes.Say("proof_window_closed", "count", left), left == 0, nil
		},
	})
	pressed = h.wasPostClicked()
	if err != nil {
		return 0, pressed, err
	}
	pressed = true
	h.setWaiting("", notes.Say("post_checking"))

	if err = run.do(ctx, step{
		key: "verify", title: notes.Say("step_verify"), target: au.Verify, expect: wantVouchers,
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
			return notes.Say("proof_vouchers_seen", "count", n), n >= max(req.Entries, 1), nil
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
		return notes.Say("step_select_type")
	case "belge_turu":
		return notes.Say("step_select_document")
	}
	return notes.Say("step_select_other", "field", param)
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
		return errors.New(notes.Say("proof_option_missing"))
	case res != "ok":
		return errors.New(notes.Say("proof_box_missing"))
	}
	return nil
}

// hookPost penceredeki düğmeye basılınca haber veren dinleyici.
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
