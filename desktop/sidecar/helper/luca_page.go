package helper

// Ara katmanın (gateway) Luca penceresi: giriş yapılmış oturumun içinden
// istek gönderir, şirket listesini okur, şirketi değiştirir. Ekran açmaz;
// pencere görünmeden de çalışır.
//
// Luca'da bir oturumun tek etkin şirketi vardır. Görev Luca'ya yazarken ara
// katman şirketi değiştirirse kayıt yanlış mükellefe gider; bu yüzden görev ile
// ara katmanın bir işi asla iç içe geçmez (Helper.Hold).

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/gateway"
)

const (
	// lucaBase Luca uygulamasının yolu; ara katmanın istekleri bunun altındadır.
	lucaBase = "/Luca/"
	// lucaTop şirket ve dönem kutularının olduğu çerçeve.
	lucaTop = "#frm4"
	// lucaConfirm şirket ya da dönem seçilince çıkan "Tamam". Seçim tek başına
	// Luca'nın sunucusunda hiçbir şeyi değiştirmez.
	lucaConfirm = "#frm4 >> #SirName button.green"
	// holdWait sürmekte olan işi bekleme üst süresi (ara katman).
	holdWait = 5 * time.Second
	// fetchTimeout tek isteğin üst süresi.
	fetchTimeout = 2 * time.Minute
)

// Hold Luca'yı tek bir işe ayırır: görev boyunca ya da ara katmanın bir işlemi
// boyunca. Başka iş sürüyorsa en çok wait kadar bekler (0: bağlam bitene kadar),
// sonra ErrBusy.
func (h *Helper) Hold(ctx context.Context, wait time.Duration) (release func(), err error) {
	start := time.Now()
	for !h.work.TryLock() {
		if wait > 0 && time.Since(start) > wait {
			return nil, ErrBusy
		}
		if err := sleep(ctx, 50*time.Millisecond); err != nil {
			return nil, err
		}
	}
	return h.work.Unlock, nil
}

// LucaPage ara katmanın gördüğü Luca penceresi (gateway.Page).
type LucaPage struct {
	H *Helper
	// Enter oturum yoksa Luca'yı açıp kayıtlı hesapla girer; kod gerekiyorsa
	// beklemeden döner (Runner.EnterLuca). Boşsa yalnız açık oturum kullanılır.
	Enter func(ctx context.Context) error
}

var _ gateway.Page = LucaPage{}

// Begin Luca'yı bu işleme ayırır ve oturumun açık olduğunu görür.
func (p LucaPage) Begin(ctx context.Context) (func(), error) {
	// Kılavuz pencereyi kullanıyor: araya girilmez.
	if p.H.showing() != nil {
		return nil, pageErr(ErrBusy)
	}
	release, err := p.H.Hold(ctx, holdWait)
	if err != nil {
		return nil, pageErr(err)
	}
	in, err := p.H.inLuca(ctx)
	if err == nil && !in && p.Enter != nil {
		if err = p.Enter(ctx); err == nil {
			in, err = p.H.inLuca(ctx)
		}
	}
	if err == nil && !in {
		err = &gateway.Error{Code: gateway.CodeLoginRequired}
	}
	if err != nil {
		release()
		return nil, pageErr(err)
	}
	return release, nil
}

// inLuca çalışılan sayfa giriş yapılmış Luca mı.
func (h *Helper) inLuca(ctx context.Context) (bool, error) {
	var in bool
	err := h.withOp(ctx, func(ctx context.Context) error {
		if !h.onLuca(ctx) {
			return nil
		}
		var err error
		in, err = h.loggedIn(ctx)
		return err
	})
	if errors.Is(err, ErrNotOpen) {
		return false, nil
	}
	return in, err
}

// onLuca sayfanın adresi izinli alan adında ve Luca uygulamasında mı.
func (h *Helper) onLuca(ctx context.Context) bool {
	loc, err := chromedp.Run(ctx, chromedp.Location())
	if err != nil || !urlAllowed(h.CurrentMap().AllowedHosts, loc) {
		return false
	}
	u, err := url.Parse(loc)
	return err == nil && strings.HasPrefix(u.Path, lucaBase)
}

// Fetch isteği sayfanın içinden gönderir: çerezler tarayıcıda kalır.
func (p LucaPage) Fetch(ctx context.Context, r gateway.Request) (gateway.Response, error) {
	if !localPath(r.Path) {
		return gateway.Response{}, &gateway.Error{Code: gateway.CodeInvalidParams, Detail: "path"}
	}
	var out gateway.Response
	err := p.H.withOp(ctx, func(ctx context.Context) error {
		if !p.H.onLuca(ctx) {
			return &gateway.Error{Code: gateway.CodeLoginRequired}
		}
		var err error
		if out, err = lucaFetch(ctx, r); err == nil && gateway.SessionEnded(out) {
			p.H.sessionEnded(true)
			return &gateway.Error{Code: gateway.CodeLoginRequired}
		}
		return err
	})
	return out, pageErr(err)
}

// localPath göreli yol: başka bir alana ya da Luca'nın dışına çıkamaz.
func localPath(p string) bool {
	u, err := url.Parse(p)
	return err == nil && p != "" && u.Scheme == "" && u.Host == "" && !strings.HasPrefix(u.Path, "/") &&
		!strings.Contains(u.Path, "..") && !strings.Contains(p, `\`) && u.Fragment == ""
}

const fetchJS = `(async function(r){` +
	`var o={method:r.Method||"GET",credentials:"same-origin",cache:"no-store",redirect:"follow",headers:{"X-Requested-With":"XMLHttpRequest"}};` +
	`if(r.ContentType)o.headers["Content-Type"]=r.ContentType;if(r.Body)o.body=r.Body;` +
	`var a=await fetch(r.Path,o);var b=await a.blob();` +
	`var d=await new Promise(function(ok,no){var f=new FileReader();f.onload=function(){ok(String(f.result))};f.onerror=function(){no(f.error)};f.readAsDataURL(b)});` +
	`return {s:a.status,c:a.headers.get("content-type")||"",b:d.slice(d.indexOf(",")+1)}})`

// lucaFetch ops kilidi tutulurken, Luca sayfasında.
func lucaFetch(ctx context.Context, r gateway.Request) (gateway.Response, error) {
	r.Path = lucaBase + r.Path
	arg, err := json.Marshal(r)
	if err != nil {
		return gateway.Response{}, err
	}
	fctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	res, err := chromedp.Run(fctx, chromedp.Evaluate[struct {
		S int    `json:"s"`
		C string `json:"c"`
		B string `json:"b"`
	}](fetchJS+`(`+string(arg)+`)`, chromedp.EvalAwaitPromise))
	if err != nil {
		return gateway.Response{}, err
	}
	b, err := base64.StdEncoding.DecodeString(res.B)
	if err != nil {
		return gateway.Response{}, err
	}
	return gateway.Response{Status: res.S, ContentType: res.C, Body: b}, nil
}

// Firms üst çerçevedeki şirket ve dönem dizisi.
func (p LucaPage) Firms(ctx context.Context) ([][]string, error) {
	var out [][]string
	err := p.H.withOp(ctx, func(ctx context.Context) (err error) {
		out, err = chromedp.Run(ctx, chromedp.Evaluate[[][]string](`(function(){var f=document.querySelector(`+js(lucaTop)+
			`);var w=f&&f.contentWindow;if(!w||!w.sirketDonem)return [];return Array.from(w.sirketDonem).map(function(r){return Array.from(r).map(String)})})()`))
		return err
	})
	return out, pageErr(err)
}

// Switch şirketi ve dönemi seçip "Tamam"a basar, üst çerçeve yenilenene kadar
// bekler. Doğru şirkete geçildiğini gateway Luca'nın sunucusundan doğrular.
func (p LucaPage) Switch(ctx context.Context, companyID, periodID string) error {
	return pageErr(p.H.withOp(ctx, func(ctx context.Context) error {
		if err := p.H.pace(ctx); err != nil {
			return err
		}
		res, err := chromedp.Run(ctx, chromedp.Evaluate[string](`(function(c,d){`+
			`var f=document.querySelector(`+js(lucaTop)+`),w=f&&f.contentWindow;if(!w)return "screen";var q=w.document;`+
			`function set(id,v){var e=q.getElementById(id);if(!e)return "screen";`+
			`if(!Array.from(e.options).some(function(o){return o.value===v}))return id==="SirketCombo"?"company":"period";`+
			`e.value=v;e.dispatchEvent(new w.Event("change",{bubbles:true}));return ""}`+
			`return set("SirketCombo",c)||set("DonemCombo",d)||"ok"})(`+js(companyID)+`,`+js(periodID)+`)`))
		if err != nil {
			return err
		}
		switch res {
		case "ok":
		case "company":
			return &gateway.Error{Code: gateway.CodeCompanyNotFound}
		case "period":
			return &gateway.Error{Code: gateway.CodePeriodNotFound}
		default:
			return fmt.Errorf("%w (%s)", ErrScreenChanged, lucaTop)
		}
		return p.H.confirmFirm(ctx)
	}))
}

// confirmFirm seçimden sonra çıkan "Tamam"a basar ve üst çerçevenin yenilenmesini
// bekler. Düğme yoksa (seçim zaten geçerli) hiçbir şey yapmaz.
func (h *Helper) confirmFirm(ctx context.Context) error {
	sel := h.CurrentMap().Company.confirm()
	ok, err := exists(ctx, sel)
	if err != nil || !ok {
		return err
	}
	// Çerçevenin belgesine konan iz yenilenince kaybolur.
	if err := h.act(ctx, ActPress, sel, func() error {
		_, err := chromedp.Run(ctx, chromedp.Evaluate[chromedp.Void](`(function(){var e=`+jsEl(sel)+
			`;if(!e)return;e.ownerDocument.hakanEski=true;e.click()})()`))
		return err
	}); err != nil {
		return err
	}
	deadline := time.Now().Add(h.Opts.ReadyTimeout)
	for {
		fresh, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`(function(){var f=document.querySelector(`+js(frameOf(sel))+
			`),d=f&&f.contentDocument;return !!d&&!d.hakanEski&&d.readyState==="complete"&&!!d.querySelector("select")})()`))
		if err == nil && fresh {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if gerr := h.guardErr(); gerr != nil {
			return gerr
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%w (%s)", ErrScreenChanged, sel)
		}
		if err := sleep(ctx, h.Opts.PollEvery); err != nil {
			return err
		}
	}
}

// frameOf "#frm4 >> …" seçicisinin çerçevesi.
func frameOf(sel string) string {
	f, _, _ := strings.Cut(sel, selFrame)
	return strings.TrimSpace(f)
}

func (c CompanyMap) confirm() string { return nonEmptyStr(c.Confirm, lucaConfirm) }

// pageErr yardımcının hatasını ara katmanın koduna çevirir.
func pageErr(err error) error {
	var ge *gateway.Error
	switch {
	case err == nil || errors.As(err, &ge):
		return err
	case errors.Is(err, ErrBusy):
		return &gateway.Error{Code: gateway.CodeBusy}
	case errors.Is(err, ErrNotOpen), errors.Is(err, ErrLoginTimeout):
		return &gateway.Error{Code: gateway.CodeLoginRequired}
	case errors.Is(err, ErrNoBrowser), errors.Is(err, ErrProfileLocked):
		return &gateway.Error{Code: gateway.CodeBrowser}
	case errors.Is(err, ErrScreenChanged):
		return &gateway.Error{Code: gateway.CodeUnexpected, Detail: "ekran"}
	}
	return err
}

// serverHeader seçili firma ve dönemi Luca'nın sunucusundan okur.
func (h *Helper) serverHeader(ctx context.Context) (LucaHeader, bool) {
	r, err := lucaFetch(ctx, gateway.Request{Method: "GET", Path: gateway.IdentityPath})
	if err != nil {
		return LucaHeader{}, false
	}
	if gateway.SessionEnded(r) {
		h.sessionEnded(true)
		return LucaHeader{}, false
	}
	a, err := gateway.ParseIdentity(r)
	if err != nil {
		return LucaHeader{}, false
	}
	start, err1 := time.Parse(time.DateOnly, a.Start)
	end, err2 := time.Parse(time.DateOnly, a.End)
	if err1 != nil || err2 != nil {
		return LucaHeader{}, false
	}
	return LucaHeader{Company: a.CompanyName, Start: start, End: end, VKN: a.VKN, TCKN: a.TCKN}, true
}
