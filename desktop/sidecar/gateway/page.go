// Package gateway HAKAN ile Luca arasındaki ara katmandır: Luca'nın herkese
// açık bir API'si olmadığı için, giriş yapılmış Luca oturumunun içinden
// Luca'nın kendi isteklerini gönderir ve sonucu sabit, adlı işlemler olarak
// sunar (tasarım: docs/tasarim/luca-gateway.md).
//
// Ekran açılmaz, düğmeye basılmaz; tarayıcı görünmeden çalışabilir. Dışarıdan
// gelen her istek imzalıdır (sign.go): masaüstü arayüzü, ileride tarayıcı
// uzantısı ve sunucu aynı zarfı kullanır. Serbest adres çağrısı yoktur; yalnız
// kataloğdaki işlemler (ops.go) çalışır.
package gateway

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Request Luca'ya giden bir istek. Path "/Luca/" altındaki göreli yoldur.
type Request struct {
	Method      string
	Path        string
	ContentType string
	Body        string
}

// Response Luca'nın yanıtı.
type Response struct {
	Status      int
	ContentType string
	Body        []byte
}

// Page giriş yapılmış Luca penceresi (helper.LucaPage).
type Page interface {
	// Begin oturumu bu işleme ayırır: sürerken görev ya da başka bir işlem
	// şirketi değiştiremez. Oturum yoksa açmayı dener.
	Begin(ctx context.Context) (done func(), err error)
	// Fetch isteği açık oturumun içinden gönderir. Ekran değişmez.
	Fetch(ctx context.Context, r Request) (Response, error)
	// Firms üst çerçevedeki şirket ve dönem listesi.
	Firms(ctx context.Context) ([][]string, error)
	// Switch çalışılan şirketi ve dönemi değiştirir (üst çerçevedeki seçim ve
	// "Tamam"). Sonucu Client doğrular.
	Switch(ctx context.Context, companyID, periodID string) error
}

// Hata kodları: arayüz ve sunucu sade metni kodla seçer.
const (
	CodeLoginRequired    = "LUCA_LOGIN_REQUIRED"
	CodeNotPermitted     = "LUCA_NOT_PERMITTED"
	CodeAdminOnly        = "LUCA_ADMIN_ONLY"
	CodeUnexpected       = "LUCA_UNEXPECTED_ANSWER"
	CodeRejected         = "LUCA_REJECTED"
	CodeCompanyNotFound  = "COMPANY_NOT_FOUND"
	CodePeriodNotFound   = "PERIOD_NOT_FOUND"
	CodeCompanyMismatch  = "COMPANY_MISMATCH"
	CodeReportFailed     = "REPORT_FAILED"
	CodeReportTimeout    = "REPORT_TIMEOUT"
	CodeInvalidParams    = "INVALID_PARAMS"
	CodeUnknownOperation = "UNKNOWN_OPERATION"
	CodeIncomplete       = "INCOMPLETE_DATA"
	// CodeBusy Luca'da başka bir iş sürüyor.
	CodeBusy = "LUCA_BUSY"
	// CodeBrowser tarayıcı açılamadı.
	CodeBrowser = "BROWSER_UNAVAILABLE"
)

// Error kodlu gateway hatası. Detail Luca'nın kendi iletisidir; veri taşımaz.
type Error struct {
	Code   string
	Detail string
}

func (e *Error) Error() string {
	if e.Detail == "" {
		return e.Code
	}
	return e.Code + ": " + e.Detail
}

// Is aynı kod aynı hatadır.
func (e *Error) Is(target error) bool {
	var t *Error
	return errors.As(target, &t) && t.Code == e.Code
}

func fail(code, format string, args ...any) *Error {
	return &Error{Code: code, Detail: fmt.Sprintf(format, args...)}
}

// CodeOf hatanın kodu; gateway hatası değilse boş.
func CodeOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

var (
	tagRe   = regexp.MustCompile(`(?s)<script.*?</script>|<style.*?</style>|<[^>]*>`)
	blankRe = regexp.MustCompile(`[\s\x{00a0}]+`)
)

// pageText HTML'in düz metni (yalnız işaret aramak için).
func pageText(html string) string {
	r := strings.NewReplacer("&nbsp;", " ", "&amp;", "&", "&#39;", "'", "&quot;", `"`)
	return strings.TrimSpace(blankRe.ReplaceAllString(r.Replace(tagRe.ReplaceAllString(html, " ")), " "))
}

// Oturum bitince Luca yine 200 döner: servislerde {"session": "err", …},
// ekranlarda bütün sayfayı giriş adresine yollayan birkaç satırlık HTML.
// Veri yerine geçip "boş liste" sanılmaması için her yanıtta bakılır.
var (
	endedJSON = regexp.MustCompile(`^\s*\{[^{}]*"session"\s*:\s*"err"[^{}]*\}\s*$`)
	endedPage = regexp.MustCompile(`\btop\.location(?:\.href)?\s*=\s*["'][^"']*giris\.(?:do|erp)`)
)

// SessionEnded yanıt "oturum bitti" mi diyor.
func SessionEnded(r Response) bool {
	return len(r.Body) < 4096 && (endedJSON.Match(r.Body) || endedPage.Match(r.Body))
}

// screenProblem Luca'nın "olmaz" sayfalarını tanır: yetki, yönetici, giriş.
// HTTP kodu hep 200 olduğundan metne bakılır.
func screenProblem(html string) error {
	// İşaretler kısa sayfalardadır; uzun listede geçen bir fiş açıklaması
	// hata sanılmasın.
	t := pageText(html)
	if len([]rune(t)) > 1500 {
		return nil
	}
	switch {
	case strings.Contains(t, "Admin kullanıcıları kullanabilir"):
		return fail(CodeAdminOnly, "")
	case strings.Contains(t, "ERİŞİM ENGELLENDİ"), strings.Contains(t, "yetkiniz yok"):
		return fail(CodeNotPermitted, "")
	case strings.Contains(html, `name="girisForm"`), strings.Contains(html, "/LUCASSO/giris"),
		strings.Contains(t, "Oturumunuz sonlan"), strings.Contains(t, "oturum süreniz"):
		return fail(CodeLoginRequired, "")
	}
	return nil
}
