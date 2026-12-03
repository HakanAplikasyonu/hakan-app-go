package helper

// Luca'dan rapor indirme (luca-ajan-sozlesme.md 1.6): mizan ve bordro.
// Akış: firma doğrulanır (VerifyCompany) → rapor ekranı açılır → dönem
// alanları doldurulur → "Listele" → "Excel'e aktar" → dosya HAKAN profil
// klasöründeki indirme klasörüne iner → HAKAN'a yüklenir → indirilen dosya
// silinir.
//
// Yardımcı bu ekranlarda yalnızca dönem alanlarını doldurur ve haritadaki
// Listele ile Excel'e aktar düğmelerine basar. Luca'da kayıt değiştiren
// (kaydet, sil, fiş kes, onay) hiçbir düğmeye basmaz; yalnızca rapor üretir
// ve indirir.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/notes"
	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/chromedp"
)

// Rapor indirme sınırları.
const (
	defaultDownloadTimeout = 120 * time.Second
	// maxReportBytes sunucunun rapor dosyası sınırı (20 MB).
	maxReportBytes = 20 << 20
	// downloadDirName HAKAN profil klasörü altındaki indirme klasörü.
	downloadDirName = "hakan-indirilen"
)

var (
	// ErrDownloadTimeout Excel dosyası süre içinde inmedi.
	ErrDownloadTimeout = errors.New("luca'dan excel dosyası süre içinde inmedi")
	// ErrReportTooLarge inen dosya sunucunun sınırından büyük.
	ErrReportTooLarge = errors.New("luca'dan inen dosya 20 MB'tan büyük")
	// ErrNoReportScreen ekran haritasında bu raporun ekranı yok.
	ErrNoReportScreen = errors.New("ekran haritasında bu raporun ekranı tanımlı değil")
)

// ReportRequest bir raporun indirilmesi. Start ve End "YYYY-MM"; bordroda
// Start boştur (End ayı).
type ReportRequest struct {
	Kind  string
	Start string
	End   string
}

// reportScreen görev türünün rapor ekranı.
func (m *Map) reportScreen(kind string) (*ReportMap, error) {
	var rm *ReportMap
	switch kind {
	case KindTrialBalanceExport:
		rm = m.Exports.TrialBalance
	case KindPayrollExport:
		rm = m.Exports.Payroll
	default:
		return nil, fmt.Errorf("bilinmeyen rapor türü: %s", kind)
	}
	if rm == nil {
		return nil, ErrNoReportScreen
	}
	return rm, nil
}

// reportDates dönemin ilk günü (Start ayının 1'i) ve son günü (End ayının
// son günü). Start boşsa End ayının ilk günü.
func reportDates(start, end string) (time.Time, time.Time, error) {
	e, err := time.Parse("2006-01", end)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("dönem geçersiz: %q", end)
	}
	s := e
	if strings.TrimSpace(start) != "" {
		if s, err = time.Parse("2006-01", start); err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("başlangıç ayı geçersiz: %q", start)
		}
	}
	if s.After(e) {
		return time.Time{}, time.Time{}, errors.New("başlangıç ayı bitiş ayından sonra")
	}
	last := time.Date(e.Year(), e.Month()+1, 0, 0, 0, 0, 0, time.UTC)
	return s, last, nil
}

// fieldValue alanın yazılacak değeri.
func fieldValue(f PeriodField, start, end time.Time) string {
	if f.Value == PeriodStartValue {
		return start.Format(f.Layout)
	}
	return end.Format(f.Layout)
}

// downloadDir indirme klasörü (HAKAN profil klasörünün altında, 0700).
func (h *Helper) downloadDir() (string, error) {
	if h.Opts.ProfileDir == "" {
		return "", errors.New("yardımcı profil klasörü verilmedi")
	}
	dir := filepath.Join(h.Opts.ProfileDir, downloadDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// partialDownload tarayıcının yarım indirme dosyası mı.
func partialDownload(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".crdownload") || strings.HasSuffix(name, ".tmp") ||
		strings.HasSuffix(name, ".part")
}

// clearDownloads indirme klasöründe önceki yarım kalmış görevlerden kalan
// dosyaları siler. Klasöre yalnızca yardımcının kendi indirmeleri düşer.
func clearDownloads(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.Type().IsRegular() {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// ExportReport rapor ekranını açar, dönemi yazar, Listele ve Excel'e aktar'a
// basar ve inen dosyanın yolunu döner. Dosyayı çağıran siler.
func (h *Helper) ExportReport(ctx context.Context, req ReportRequest) (string, error) {
	rm, err := h.CurrentMap().reportScreen(req.Kind)
	if err != nil {
		return "", err
	}
	start, end, err := reportDates(req.Start, req.End)
	if err != nil {
		return "", err
	}
	dir, err := h.downloadDir()
	if err != nil {
		return "", err
	}
	timeout := defaultDownloadTimeout
	if rm.DownloadTimeoutSeconds > 0 {
		timeout = time.Duration(rm.DownloadTimeoutSeconds) * time.Second
	}
	var path string
	err = h.withOp(ctx, func(ctx context.Context) error {
		if len(rm.Open) > 0 {
			if err := h.openScreen(ctx, rm.URL, rm.Open, rm.Ready); err != nil {
				return err
			}
		} else if err := h.visit(ctx, rm.URL, menuOrReady(rm)); err != nil {
			return err
		}
		for _, sel := range rm.Menu {
			if err := h.waitFor(ctx, sel); err != nil {
				return err
			}
			if err := h.click(ctx, sel); err != nil {
				return err
			}
		}
		if err := h.waitFor(ctx, rm.Ready); err != nil {
			return err
		}
		for _, f := range rm.Fields {
			if err := h.fill(ctx, f, fieldValue(f, start, end)); err != nil {
				return err
			}
		}
		for _, s := range rm.Selects {
			if err := h.choose(ctx, s, nil); err != nil {
				return err
			}
		}
		if rm.ListButton != "" {
			if err := h.click(ctx, rm.ListButton); err != nil {
				return err
			}
			if rm.ListReady != "" {
				if err := h.waitFor(ctx, rm.ListReady); err != nil {
					return err
				}
				if err := h.see(ctx, rm.ListReady); err != nil {
					return err
				}
			}
		}
		clearDownloads(dir)
		if _, err := chromedp.CallBrowser(ctx, browser.SetDownloadBehavior, browser.SetDownloadBehaviorParams{
			Behavior: browser.SetDownloadBehaviorBehaviorAllow, DownloadPath: dir,
		}); err != nil {
			return err
		}
		// İş bitince indirme yeniden kapanır: başka ekranda dosya inmez.
		defer func() {
			_, _ = chromedp.CallBrowser(context.WithoutCancel(ctx), browser.SetDownloadBehavior,
				browser.SetDownloadBehaviorParams{Behavior: browser.SetDownloadBehaviorBehaviorDeny})
		}()
		if err := h.click(ctx, rm.ExcelButton); err != nil {
			return err
		}
		p, err := h.waitDownload(ctx, dir, timeout)
		path = p
		return err
	})
	if err != nil && path != "" {
		_ = os.Remove(path)
		path = ""
	}
	return path, err
}

func menuOrReady(rm *ReportMap) string {
	if len(rm.Menu) > 0 {
		return rm.Menu[0]
	}
	return rm.Ready
}

// click haritadaki bir düğmeye basar (yalnızca Listele, Excel'e aktar ve
// menü öğeleri için çağrılır).
func (h *Helper) click(ctx context.Context, sel string) error {
	if err := h.pace(ctx); err != nil {
		return err
	}
	return h.act(ctx, ActPress, sel, func() error {
		ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`(function(){var e=`+jsEl(sel)+`;if(!e)return false;e.click();return true})()`))
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%w (%s)", ErrScreenChanged, sel)
		}
		return nil
	})
}

// fill dönem alanını doldurur: <select> ise değeri ya da metni tutan
// seçenek seçilir, değilse değer yazılır.
func (h *Helper) fill(ctx context.Context, f PeriodField, v string) error {
	if err := h.pace(ctx); err != nil {
		return err
	}
	return h.act(ctx, ActFill, f.Selector, func() error { return fillPeriod(ctx, f, v) })
}

func fillPeriod(ctx context.Context, f PeriodField, v string) error {
	res, err := chromedp.Run(ctx, chromedp.Evaluate[string](`(function(){var e=`+jsEl(f.Selector)+
		`;if(!e)return "missing";var v=`+js(v)+`;`+
		`if(e.tagName==="SELECT"){var o=Array.from(e.options).find(function(o){return o.value===v||(o.text||"").trim()===v});`+
		`if(!o)return "nooption";e.value=o.value}else if(e.tagName==="INPUT"||e.tagName==="TEXTAREA"){e.focus();e.value=v}else{return "missing"}`+
		`e.dispatchEvent(new Event("input",{bubbles:true}));e.dispatchEvent(new Event("change",{bubbles:true}));if(e.blur)e.blur();return "ok"})()`))
	if err != nil {
		return err
	}
	if res == "ok" || (res == "missing" && f.Optional) {
		return nil
	}
	return fmt.Errorf("%w (%s = %s)", ErrScreenChanged, f.Selector, v)
}

// waitDownload klasörde yeni ve tamamlanmış bir dosya görünene kadar
// bekler. Boyut iki yoklamada değişmezse dosya tamam sayılır.
func (h *Helper) waitDownload(ctx context.Context, dir string, timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	last := map[string]int64{}
	for {
		if err := h.guardErr(); err != nil {
			return "", err
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return "", err
		}
		for _, e := range entries {
			if !e.Type().IsRegular() || partialDownload(e.Name()) {
				continue
			}
			info, err := e.Info()
			if err != nil || info.Size() == 0 {
				continue
			}
			p := filepath.Join(dir, e.Name())
			if prev, ok := last[e.Name()]; ok && prev == info.Size() {
				if info.Size() > maxReportBytes {
					return p, ErrReportTooLarge
				}
				return p, nil
			}
			last[e.Name()] = info.Size()
		}
		if time.Now().After(deadline) {
			return "", ErrDownloadTimeout
		}
		if err := sleep(ctx, h.Opts.PollEvery); err != nil {
			return "", err
		}
	}
}

// report luca_trial_balance_export / luca_payroll_export: raporu indirip
// HAKAN'a yükler. sent=true ise sunucu görevi kendisi bitirdi; /result
// gönderilmez. Sunucu dosyayı reddederse failed sonucu döner. retry=true ise görev üstlenilmiş kalır,
// sonraki turda yeniden denenir.
func (r *Runner) report(ctx context.Context, agent string, t Task, pos, total int) (res TaskResult, sent, retry bool) {
	end, start := "", ""
	if t.Period != nil {
		end = *t.Period
	}
	if t.PeriodStart != nil && t.Kind == KindTrialBalanceExport {
		start = *t.PeriodStart
	}
	name := "Mizan"
	if t.Kind == KindPayrollExport {
		name = "Bordro"
	}
	label := notes.Say("report_step", "n", pos, "total", total, "name", name)
	r.progress(ctx, agent, 1, 2, notes.Say("report_preparing", "label", label))
	path, err := r.Helper.ExportReport(ctx, ReportRequest{Kind: t.Kind, Start: start, End: end})
	if err != nil {
		return failure(err, r.Helper), false, false
	}
	defer func() { _ = os.Remove(path) }()
	data, err := os.ReadFile(path) //nolint:gosec // yardımcının kendi indirme klasörü
	if err != nil {
		return TaskResult{Outcome: OutcomeFailed, ErrorCode: CodeDownload, ErrorMessage: notes.Say("report_unread")}, false, false
	}
	r.progress(ctx, agent, 2, 2, notes.Say("report_sending", "label", label))
	out, err := r.API.ReportFile(ctx, t.UUID, agent, filepath.Base(path), data)
	switch {
	case errors.Is(err, ErrNoUploader):
		return TaskResult{Outcome: OutcomeFailed, ErrorCode: CodeScreen, ErrorMessage: notes.Say("report_unsupported")}, false, false
	case err != nil && isFinal(err):
		// Sunucu dosyayı kesin olarak reddetti: görev failed sonucuyla
		// kapatılır; yoksa her turda Luca'dan yeniden rapor alınırdı. Görev
		// artık açık değilse /result da reddedilir ve bırakılır.
		// Sunucunun kodu kullanıcıya gösterilmez (denetim O9).
		msg := notes.Say("report_refused")
		return TaskResult{Outcome: OutcomeFailed, ErrorCode: "REPORT_REJECTED", ErrorMessage: msg}, false, false
	case err != nil:
		return TaskResult{}, false, true
	}
	reason := out.ErrorCode
	if out.Status == "" {
		out.Status = OutcomeDone
	}
	r.record(t, out.Status, reason)
	return TaskResult{}, true, false
}
