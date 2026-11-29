package helper

// "Luca ekranlarını tanıt" (keşif) modu (luca-ajan-sozlesme.md 1.5). Luca'nın
// giriş sonrası ekranlarının seçicileri bilinmediği için kullanıcı kendi
// Luca hesabıyla ekranları kendisi gezer ve "Bu ekranı kaydet"e basar;
// yardımcı o anki sayfanın YALNIZCA YAPISINI okur. Bu modda yardımcı Luca'da
// hiçbir işlem yapmaz: tıklama, yazma, odaklanma ve yükleme yok; olay
// tetiklenmez. (Kayıtlı giriş varsa ve ofis izin verdiyse giriş formunu
// mevcut kayıtlı giriş akışı doldurabilir; bu, ekran okumadan önceki tek
// adımdır.)
//
// Kaydedilenler: sorgusu ve jsessionid'si temizlenmiş adres yolu, çerçeve
// ağacı, etkileşimli öğelerin (input, select, textarea, button, a, [role],
// [onclick]) tag/type/id/name/class/role/aria-label/title/placeholder
// bilgisi, benzersiz CSS seçici önerisi ve görünür etiket metni (yalnızca
// label, button, menü öğesi, h1–h4, th ve select seçenekleri; 80 karakter).
// Kaydedilmeyenler: alan değerleri (value hiç okunmaz), tablo hücresi (td)
// metinleri, sayılar. Etiketlerde VKN, TCKN, IBAN, e-posta, telefon ve tutar
// maskelenir. Çerez, oturum, token ve şifre okunmaz (document.cookie,
// depolama ve ağ okunmaz).
//
// Aynı mod SGK İşveren Sistemi için de çalışır ("SGK ekranlarını tanıt",
// site=sgk): kontrol listesi SGKDiscoverySteps; alan adları ve giriş
// sayfası SGK ekran haritasından (maps/sgk.json) gelir ve okuma SGK'nın
// kendi tarayıcı profilinde (SGK yardımcısı) yapılır. SGK'da img öğeleri de kaydedilir ama yalnızca seçicisi
// (id, name, class, seçici önerisi): resmin adresi (src), içeriği ve alt
// metni okunmaz; güvenlik kodu resmi böylece yalnızca yeriyle tanınır.
// SGK etiketlerinde 23 haneli işyeri sicil numarası da maskelenir.

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

// ScreenReportFormat sunucunun beklediği biçim.
const ScreenReportFormat = "hakan.luca-screens/1"

// screenReportsPath ofis yöneticisine açık rapor ucu.
const screenReportsPath = "/v1/tenant/luca-screen-reports"

// Keşif sınırları (sunucudakilerle aynı ya da daha dar).
const (
	maxDiscFrames   = 50
	maxDiscElements = 600
	maxDiscLabels   = 400
	maxDiscOptions  = 30
	maxDiscText     = 80
	maxDiscAttr     = 200
	maxDiscSelector = 300
)

// DiscoveryStep kontrol listesindeki bir ekran.
type DiscoveryStep struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Hint  string `json:"hint"`
}

// DiscoverySteps kullanıcının gezeceği Luca ekranları (sırasıyla).
var DiscoverySteps = []DiscoveryStep{
	{"home", "Giriş sonrası ana sayfa", "Luca'ya girdikten sonra açılan ilk sayfa."},
	{"company", "Firma seçimi / firma değiştirme", "Firma listesinin ya da firma değiştirme penceresinin açık olduğu ekran."},
	{"accounts", "Hesap planı listesi", "Hesap planının (120, 320 altı) listelendiği ekran."},
	{"import", "Muhasebe > Fiş İşlemleri > Excel Veri Aktarımı", "Ekranı açın ama dosya SEÇMEYİN ve Yükle'ye basmayın."},
	{"plan_import", "Hesap Planı XML Aktar", "Muhasebe > Hesap Planı > Hesap Planı XML Aktar ekranı; dosya seçmeyin."},
	{"edefter", "Elektronik Defter İşlemleri > E-Defter Oluşturma ve İmzalama", "Ekranı açın; oluşturma ya da imzalama yapmayın."},
	{"mizan", "Mizan raporu", "Dönem seçimi, Listele ve Excel'e aktar düğmelerinin göründüğü ekran; Listele'ye basmanız gerekmez."},
	{"bordro", "Bordro / personel maaş bordrosu", "Dönem seçimi, rapor ve Excel/PDF çıktısı düğmelerinin göründüğü ekran."},
	{"logout", "Çıkış düğmesinin göründüğü yer", "Çıkış düğmesi ekranda görünürken kaydedin; çıkışa basmayın."},
}

// Keşif yapılabilen siteler.
const (
	SiteLuca = "luca"
	SiteSGK  = "sgk"
)

// SGKDiscoverySteps kullanıcının gezeceği SGK İşveren Sistemi ekranları.
var SGKDiscoverySteps = []DiscoveryStep{
	{"login", "Giriş sayfası (İşveren Sistemi)", "Giriş formu ve güvenlik kodu resmi görünürken, giriş yapmadan önce kaydedin. Resmin kendisi alınmaz."},
	{"home", "Giriş sonrası ana sayfa", "İşveren Sistemi'ne girdikten sonra açılan ilk sayfa."},
	{"debt_menu", "e-Borcu Yoktur menüsü", "e-Borcu Yoktur bağlantısının göründüğü menü açıkken kaydedin."},
	{"debt_form", "e-Borcu Yoktur belge oluşturma ekranı", "Ekranı açın; belge oluştur ya da sorgula düğmesine basmanız gerekmez."},
	{"debt_result", "Sonuç / PDF ekranı", "Belgeyi kendiniz oluşturduysanız sonuç ya da PDF indirme bağlantısı görünürken kaydedin; indirmeniz gerekmez."},
	{"logout", "Çıkış düğmesinin göründüğü yer", "Çıkış düğmesi ekranda görünürken kaydedin; çıkışa basmayın."},
}

// ErrUnknownSite keşif için bilinmeyen site.
var ErrUnknownSite = errors.New("bilinmeyen site; luca ya da sgk olmalı")

// NormalizeSite boş değeri luca sayar (eski arayüzler site göndermez).
func NormalizeSite(site string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(site)) {
	case "", SiteLuca:
		return SiteLuca, nil
	case SiteSGK:
		return SiteSGK, nil
	}
	return "", ErrUnknownSite
}

// siteSteps sitenin kontrol listesi.
func siteSteps(site string) []DiscoveryStep {
	if site == SiteSGK {
		return SGKDiscoverySteps
	}
	return DiscoverySteps
}

func discoveryStep(site, key string) (DiscoveryStep, bool) {
	for _, s := range siteSteps(site) {
		if s.Key == key {
			return s, true
		}
	}
	return DiscoveryStep{}, false
}

// notSiteErr sayfa seçilen sitenin alan adlarında değil.
func notSiteErr(site string) error {
	if site == SiteSGK {
		return ErrNotSGK
	}
	return ErrNotLuca
}

// ScreenFrame bir çerçeve ("0" üst belge; "0.1" onun ikinci çerçevesi).
type ScreenFrame struct {
	Path       string `json:"path"`
	Parent     string `json:"parent,omitempty"`
	Name       string `json:"name,omitempty"`
	ID         string `json:"id,omitempty"`
	URLPath    string `json:"url_path,omitempty"`
	Accessible bool   `json:"accessible"`
}

// ScreenElement etkileşimli bir öğe. Değer (value) alanı bilerek yoktur.
type ScreenElement struct {
	Frame       string   `json:"frame"`
	Tag         string   `json:"tag"`
	Type        string   `json:"type,omitempty"`
	ID          string   `json:"id,omitempty"`
	Name        string   `json:"name,omitempty"`
	Class       string   `json:"class,omitempty"`
	Role        string   `json:"role,omitempty"`
	AriaLabel   string   `json:"aria_label,omitempty"`
	Title       string   `json:"title,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Text        string   `json:"text,omitempty"`
	Options     []string `json:"options,omitempty"`
	Selector    string   `json:"selector,omitempty"`
	Unique      bool     `json:"unique"`
}

// ScreenLabel görünür bir etiket (label, h1–h4, th).
type ScreenLabel struct {
	Frame string `json:"frame"`
	Tag   string `json:"tag"`
	Text  string `json:"text"`
	For   string `json:"for,omitempty"`
}

// Screen kaydedilmiş bir Luca ya da SGK ekranı.
type Screen struct {
	Step       string          `json:"step"`
	CapturedAt time.Time       `json:"captured_at"`
	URLPath    string          `json:"url_path"`
	Title      string          `json:"title,omitempty"`
	Frames     []ScreenFrame   `json:"frames"`
	Elements   []ScreenElement `json:"elements"`
	Labels     []ScreenLabel   `json:"labels"`
	Truncated  bool            `json:"truncated"`
	// Source ekranın hangi sayfa / çerçeveden okunduğu (teşhis bilgisi).
	Source *ScreenSource `json:"source,omitempty"`

	// Rapora girmeyen bilgiler (sunucu biçimi sabit): ekran ilk sekmeden
	// başka bir pencereden mi okundu; izinli alan dışındaysa alan adı.
	window  bool
	outside string
	// fp yapı özeti (screenFingerprint); aynı ekran uyarısı için.
	fp string
}

// ScreenSource ekranın okunduğu yer (teşhis): geliştirici sonraki raporda
// Luca'nın gerçek pencere / çerçeve yapısını görür. Değer içermez.
type ScreenSource struct {
	// URLPath okunan sayfa hedefinin (pencere / sekme) adres yolu.
	URLPath string `json:"url_path,omitempty"`
	// Title sayfa hedefinin başlığı (maskeli).
	Title string `json:"title,omitempty"`
	// Window ilk sekmeden başka bir pencere.
	Window bool `json:"window"`
	// Pages okunabilecek açık sayfa sayısı.
	Pages int `json:"pages"`
	// Visible / Focused seçilen sayfa o an görünür / odakta mıydı.
	Visible bool `json:"visible"`
	Focused bool `json:"focused"`
	// PickedBy seçim nedeni: focused (odaklı sayfa) ya da recent (en son
	// etkinleşen / değişen sayfa).
	PickedBy string `json:"picked_by,omitempty"`
	// FrameDepth en derin okunan çerçevenin derinliği (0: yalnız üst belge).
	FrameDepth int `json:"frame_depth"`
	// Unreadable okunamayan çerçeve sayısı; Separate başka süreçten
	// (başka siteden) ayrıca bağlanılarak okunan çerçeve sayısı.
	Unreadable int `json:"unreadable_frames"`
	Separate   int `json:"separate_frames"`
}

// ScreenReport sunucuya ya da dosyaya giden keşif raporu.
type ScreenReport struct {
	Format string `json:"format"`
	// Site "luca" ya da "sgk".
	Site       string    `json:"site"`
	MapVersion string    `json:"map_version"`
	CreatedAt  time.Time `json:"created_at"`
	Screens    []Screen  `json:"screens"`
}

// ErrNotLuca sayfa Luca alan adlarında değil.
var ErrNotLuca = errors.New("yardımcı penceredeki sayfa Luca değil; Luca ekranına dönüp yeniden deneyin")

// ErrNotSGK sayfa SGK İşveren Sistemi alan adlarında değil.
var ErrNotSGK = errors.New("yardımcı penceredeki sayfa SGK İşveren Sistemi değil; SGK ekranına dönüp yeniden deneyin")

// ErrScreenUnreadable ekran okunamadı (teknik neden yalnız günlükte).
var ErrScreenUnreadable = errors.New("ekran okunamadı; sayfanın tamamen açılmasını bekleyip yeniden deneyin")

// ErrUnknownStep adım kontrol listesinde yok (eski arayüz ya da site değişti).
var ErrUnknownStep = errors.New("bu ekran kontrol listesinde yok; tanıtmayı bitirip yeniden açın")

// causeErr kullanıcıya sade metni (msg) gösterir; teknik neden (cause)
// yalnızca günlüğe yazılır (ErrorDetail). errors.Is ikisini de tanır.
type causeErr struct {
	msg, cause error
}

func (e causeErr) Error() string   { return e.msg.Error() }
func (e causeErr) Unwrap() []error { return []error{e.msg, e.cause} }

// withCause sade hatayı teknik nedenle birlikte taşır.
func withCause(msg, cause error) error {
	if cause == nil {
		return msg
	}
	return causeErr{msg: msg, cause: cause}
}

// ErrorDetail günlük için hatanın teknik ayrıntısı (arayüzde gösterilmez).
func ErrorDetail(err error) string {
	var ce causeErr
	if errors.As(err, &ce) {
		return ce.msg.Error() + ": " + ErrorDetail(ce.cause)
	}
	if err == nil {
		return ""
	}
	return err.Error()
}

// frameJS tek bir belgenin (üst belge ya da bir çerçeve) yapısını okur.
// Hiçbir olay tetiklemez, odaklanmaz, değer okumaz (.value, document.cookie,
// localStorage yok). Alt çerçevelere inmez: onları Go tarafı CDP çerçeve
// ağacıyla gezer (captureFrames), böylece başka kökenli (ör. başka bir
// luca.com.tr alt alan adı) çerçeveler de okunur. Alt çerçeve öğelerinin
// yalnızca adı, kimliği ve adresi (sırasıyla) döner. IMG doğruysa (SGK) img
// öğeleri yalnızca seçicileriyle eklenir: src, alt ve resim içeriği okunmaz.
// Betik, sayfanın kendi betiklerinden ayrı bir "isolated world"de çalışır.
const frameJS = `(function(IMG){
var MAXE=600,MAXL=400,MAXO=30,MAXF=50;
var out={url:String(location.href),title:"",elements:[],labels:[],frames:[],truncated:false};
function norm(s){s=(s==null?"":String(s)).replace(/\s+/g," ").trim();return s.length>200?s.slice(0,200):s}
function txt(e){return norm(e.innerText||e.textContent||"")}
function attr(e,n){var v=e.getAttribute(n);return v==null?"":norm(v)}
function safe(v){return !!v&&v.length<120&&!/\d{5,}|@/.test(v)}
function esc(v){try{return CSS.escape(v)}catch(x){return v.replace(/([^A-Za-z0-9_-])/g,"\\$1")}}
function q(v){return '"'+v.replace(/\\/g,"\\\\").replace(/"/g,'\\"')+'"'}
function n(s){try{return document.querySelectorAll(s).length}catch(x){return 0}}
function sel(e){
 var t=e.tagName.toLowerCase(),s;
 if(safe(e.id)){s="#"+esc(e.id);if(n(s)===1)return [s,true]}
 var nm=e.getAttribute("name");if(safe(nm)){s=t+"[name="+q(nm)+"]";if(n(s)===1)return [s,true]}
 var al=e.getAttribute("aria-label");if(safe(al)){s=t+"[aria-label="+q(al)+"]";if(n(s)===1)return [s,true]}
 var cl=(e.getAttribute("class")||"").split(/\s+/).filter(function(c){return c&&safe(c)&&!/^(active|selected|hover|focus|open|disabled)$/i.test(c)}).slice(0,3);
 if(cl.length){s=t+"."+cl.map(function(c){return esc(c)}).join(".");if(n(s)===1)return [s,true]}
 var parts=[],cur=e;
 while(cur&&cur.nodeType===1&&parts.length<10){
  var tg=cur.tagName.toLowerCase();
  if(tg==="body"||tg==="html"){parts.unshift(tg);break}
  if(cur!==e&&safe(cur.id)){parts.unshift("#"+esc(cur.id));break}
  var i=1,sb=cur;while((sb=sb.previousElementSibling))if(sb.tagName===cur.tagName)i++;
  parts.unshift(tg+":nth-of-type("+i+")");cur=cur.parentElement}
 s=parts.join(" > ");return [s,n(s)===1]}
function inTd(e){return !!(e.closest&&e.closest("td"))}
function inMenu(e){return !!(e.closest&&e.closest("nav,menu,ul,ol,[role=menu],[role=menubar],[role=tablist],[role=tree]"))}
var TEXTROLES={menuitem:1,menuitemradio:1,menuitemcheckbox:1,tab:1,treeitem:1,button:1,link:1,option:1};
try{out.title=norm(document.title)}catch(x){}
var els=document.querySelectorAll("input,select,textarea,button,a,[role],[onclick]");
for(var i=0;i<els.length;i++){
 var e=els[i],t=e.tagName.toLowerCase(),ty=(t==="input"?(e.getAttribute("type")||"text"):attr(e,"type")).toLowerCase();
 if(t==="input"&&ty==="hidden")continue;
 if(out.elements.length>=MAXE){out.truncated=true;break}
 var role=attr(e,"role").toLowerCase(),text="";
 if(t==="button"||(t==="a"&&(!inTd(e)||inMenu(e)))||(TEXTROLES[role]&&!inTd(e)))text=txt(e);
 var opts=[];
 if(t==="select"){for(var k=0;k<e.options.length&&k<MAXO;k++)opts.push(norm(e.options[k].text))}
 var sc=sel(e);
 out.elements.push({tag:t,type:ty,id:attr(e,"id"),name:attr(e,"name"),"class":attr(e,"class"),role:role,
  aria_label:attr(e,"aria-label"),title:attr(e,"title"),placeholder:attr(e,"placeholder"),text:text,options:opts,selector:sc[0],unique:sc[1]})}
if(IMG){var ims=document.querySelectorAll("img");
for(var p=0;p<ims.length;p++){
 var im=ims[p];if(im.hasAttribute("role")||im.hasAttribute("onclick"))continue;
 if(out.elements.length>=MAXE){out.truncated=true;break}
 var si=sel(im);
 out.elements.push({tag:"img",type:"",id:attr(im,"id"),name:attr(im,"name"),"class":attr(im,"class"),role:"",
  aria_label:"",title:"",placeholder:"",text:"",options:[],selector:si[0],unique:si[1]})}}
var lbs=document.querySelectorAll("label,h1,h2,h3,h4,th");
for(var j=0;j<lbs.length;j++){
 if(out.labels.length>=MAXL){out.truncated=true;break}
 var l=lbs[j],lt=txt(l);if(!lt)continue;
 out.labels.push({tag:l.tagName.toLowerCase(),text:lt,"for":attr(l,"for")})}
var fr=document.querySelectorAll("iframe,frame");
for(var m=0;m<fr.length&&m<MAXF;m++){
 var f=fr[m],src="";try{src=new URL(f.getAttribute("src")||"",location.href).href}catch(x){}
 out.frames.push({name:attr(f,"name"),id:attr(f,"id"),url:src})}
if(fr.length>MAXF)out.truncated=true;
return out})`

// frameScript tek belge betiği; images yalnızca SGK'da doğru.
func frameScript(images bool) string {
	return frameJS + "(" + strconv.FormatBool(images) + ")"
}

type rawFrame struct {
	Path       string `json:"path"`
	Parent     string `json:"parent"`
	Name       string `json:"name"`
	ID         string `json:"id"`
	URL        string `json:"url"`
	Accessible bool   `json:"accessible"`
}

type rawCapture struct {
	URL       string          `json:"url"`
	Title     string          `json:"title"`
	Frames    []rawFrame      `json:"frames"`
	Elements  []ScreenElement `json:"elements"`
	Labels    []ScreenLabel   `json:"labels"`
	Truncated bool            `json:"truncated"`

	// Teşhis: en derin çerçeve, okunamayan ve ayrıca bağlanılan çerçeveler.
	depth, unreadable, separate int
}

// frameAttacher başka süreçteki bir çerçeveye bağlanır (nil: bağlanılmaz).
// Çerçeve kimliği bilinmiyorsa (ağaçta yok) adresiyle iframe hedefi aranır.
type frameAttacher func(id cdp.FrameID, url string) (context.Context, context.CancelFunc, bool)

// frameRef belgedeki bir alt çerçeve öğesi (iframe / frame), DOM sırasıyla.
type frameRef struct {
	Name string `json:"name"`
	ID   string `json:"id"`
	URL  string `json:"url"`
}

// docCapture frameJS'in tek belge için döndürdüğü yapı.
type docCapture struct {
	URL       string          `json:"url"`
	Title     string          `json:"title"`
	Elements  []ScreenElement `json:"elements"`
	Labels    []ScreenLabel   `json:"labels"`
	Frames    []frameRef      `json:"frames"`
	Truncated bool            `json:"truncated"`
}

var (
	jsessionRe   = regexp.MustCompile(`(?i);jsessionid=[^/?#]*`)
	discDigitsRe = regexp.MustCompile(`\d+`)
	discLongNum  = regexp.MustCompile(`\d{6,}`)
	// discSicil SGK işyeri sicil numarası: 23 hane, arada tek boşluk, nokta,
	// tire ya da eğik çizgi olabilir.
	discSicil = regexp.MustCompile(`\b\d(?:[ ./-]?\d){22}\b`)
)

// maskSicil e-posta ve IBAN'dan sonra 23 haneli işyeri sicil numarasını
// maskeler (diğer sayı maskeleri sicilin parçalarını ayrı ayrı yemesin).
func maskSicil(s string) string {
	s = spaceRe.ReplaceAllString(strings.TrimSpace(s), " ")
	s = maskEmail.ReplaceAllString(s, "<e-posta>")
	s = maskIBAN.ReplaceAllString(s, "<iban>")
	return discSicil.ReplaceAllString(s, "<sicil>")
}

// cleanURLPath adresin yalnızca alan adı + yolunu bırakır: sorgu, #parça,
// jsessionid ve kullanıcı bilgisi atılır; yolda uzun sayı varsa maskelenir.
func cleanURLPath(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		if u.Scheme == "" {
			return ""
		}
		return u.Scheme + ":"
	}
	p := jsessionRe.ReplaceAllString(u.EscapedPath(), "")
	if dp, err := url.PathUnescape(p); err == nil {
		p = dp
	}
	p = jsessionRe.ReplaceAllString(p, "")
	return discAttr(u.Host+p, maxDiscSelector)
}

// discLabel görünür etiket metni: maskelenir, kalan sayılar "#" olur,
// 80 karakterle kesilir.
func discLabel(s string) string {
	s = mask(maskSicil(s), 0)
	s = discDigitsRe.ReplaceAllString(s, "#")
	return clip(s, maxDiscText)
}

// discAttr öznitelik (id, name, class, seçici): e-posta, IBAN, işyeri sicil
// numarası, VKN ve uzun sayılar maskelenir.
func discAttr(s string, limit int) string {
	s = maskSicil(s)
	s = discLongNum.ReplaceAllString(s, "#")
	return clip(s, limit)
}

// sanitizeCapture tarayıcıdan gelen ham yapıyı rapora çevirir.
func sanitizeCapture(step string, raw rawCapture, at time.Time) Screen {
	sc := Screen{
		Step: step, CapturedAt: at.UTC(), URLPath: cleanURLPath(raw.URL), Title: discLabel(raw.Title),
		Frames: []ScreenFrame{}, Elements: []ScreenElement{}, Labels: []ScreenLabel{}, Truncated: raw.Truncated,
	}
	for i, f := range raw.Frames {
		if i >= maxDiscFrames {
			sc.Truncated = true
			break
		}
		sc.Frames = append(sc.Frames, ScreenFrame{
			Path: discAttr(f.Path, 64), Parent: discAttr(f.Parent, 64), Name: discAttr(f.Name, maxDiscAttr),
			ID: discAttr(f.ID, maxDiscAttr), URLPath: cleanURLPath(f.URL), Accessible: f.Accessible,
		})
	}
	for i, e := range raw.Elements {
		if i >= maxDiscElements {
			sc.Truncated = true
			break
		}
		out := ScreenElement{
			Frame: discAttr(e.Frame, 64), Tag: strings.ToLower(discAttr(e.Tag, 32)), Type: strings.ToLower(discAttr(e.Type, 32)),
			ID: discAttr(e.ID, maxDiscAttr), Name: discAttr(e.Name, maxDiscAttr), Class: discAttr(e.Class, maxDiscAttr),
			Role: discAttr(e.Role, 64), AriaLabel: discLabel(e.AriaLabel), Title: discLabel(e.Title),
			Placeholder: discLabel(e.Placeholder), Text: discLabel(e.Text),
			Selector: discAttr(e.Selector, maxDiscSelector), Unique: e.Unique,
		}
		for j, o := range e.Options {
			if j >= maxDiscOptions {
				break
			}
			out.Options = append(out.Options, discLabel(o))
		}
		sc.Elements = append(sc.Elements, out)
	}
	for i, l := range raw.Labels {
		if i >= maxDiscLabels {
			sc.Truncated = true
			break
		}
		t := discLabel(l.Text)
		if t == "" {
			continue
		}
		sc.Labels = append(sc.Labels, ScreenLabel{
			Frame: discAttr(l.Frame, 64), Tag: strings.ToLower(discAttr(l.Tag, 32)), Text: t, For: discAttr(l.For, maxDiscAttr),
		})
	}
	return sc
}

// sitePage adres sitenin izinli alan adında http(s) sayfası mı (about:blank
// ve hata sayfası kaydedilmez).
func sitePage(hosts []string, raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	return urlAllowed(hosts, raw)
}

// CaptureScreen o anki ekranın yapısını okur. Hiçbir tıklama, yazma ya da
// gezinme yapmaz. Okunan sayfa, yardımcı tarayıcıda EN SON açılan ya da
// gezinilen sayfadır: Luca paketi SSO portalından yeni pencerede açılır, o
// pencere okunur (pages.go). Sayfanın bütün çerçeveleri (frameset, iframe;
// başka kökenli olanlar da) CDP çerçeve ağacıyla gezilir. İzinli bir
// sayfanın açtığı pencere başka bir alan adındaysa kayıt reddedilmez: adres
// raporda görünür ve outside dolar. Hiç uygun sayfa yoksa ErrNotLuca /
// ErrNotSGK. Yardımcı başka bir iş yapıyorsa beklemez (ErrBusy).
func (h *Helper) CaptureScreen(ctx context.Context, site, step string) (Screen, error) {
	site, err := NormalizeSite(site)
	if err != nil {
		return Screen{}, err
	}
	if _, ok := discoveryStep(site, step); !ok {
		return Screen{}, ErrUnknownStep
	}
	// Luca keşfi Luca yardımcısında, SGK keşfi SGK yardımcısında çalışır:
	// alan adları yardımcının kendi haritasındandır (Luca: luca.json, SGK:
	// sgk.json).
	hosts := h.CurrentMap().AllowedHosts
	// Kullanıcı ekranları kendisi geziyor: daha önce alan dışına çıkıp
	// döndüyse eski kayıt bu okumayı engellemez; adres aşağıda yeniden
	// denetlenir.
	h.ResetGuard()
	// O an görünen sayfayı bulmak için aday sayfalar hemen yoklanır
	// (pagewatch.go): içeriği aynı adreste değişen pencere öne geçer.
	h.probePages()
	var sc Screen
	// Keşifteki kayıtlı giriş denemesi kilidi tutuyorsa durdurulur; kayıt
	// onu beklemez (yieldOp).
	err = h.yieldOp(ctx, func(octx context.Context) error {
		h.mu.Lock()
		tab, workID, mainID := h.tab, h.pageID, h.mainID
		h.mu.Unlock()
		rctx := octx
		pages := h.pageList()
		cands := captureCandidates(pages, hosts)
		chosen, _ := bestCapturePage(cands)
		id, pageURL, outside := pickCapturePage(pages, hosts)
		working := id == workID || (workID == "" && id == mainID)
		if id != "" && !working && tab != nil {
			// Görev sayfasından başka bir pencere (ör. izinli alan dışındaki
			// bir pencere): yalnızca okumak için bağlanılır, sekme kapanmaz.
			actx, cancel := attachPage(tab, id)
			defer cancel()
			stop := context.AfterFunc(octx, cancel)
			defer stop()
			rctx = actx
		}
		if id == "" {
			// Sayfa listesi henüz boş (ör. ilk sekme hiç gezinmedi): ilk
			// sekmenin adresi denetlenir.
			loc, err := chromedp.Run(rctx, chromedp.Location())
			if err != nil {
				return err
			}
			if !sitePage(hosts, loc) {
				return notSiteErr(site)
			}
		}
		var attach frameAttacher
		if tab != nil {
			attach = func(fid cdp.FrameID, u string) (context.Context, context.CancelFunc, bool) {
				if fid == "" {
					fid = findFrameTarget(octx, tab, u)
					if fid == "" {
						return nil, nil, false
					}
				}
				actx, cancel := attachFrame(tab, fid)
				stop := context.AfterFunc(octx, cancel)
				return actx, func() { stop(); cancel() }, true
			}
		}
		raw, err := captureFrames(rctx, site == SiteSGK, attach)
		if err != nil {
			return withCause(ErrScreenUnreadable, err)
		}
		if !webPage(raw.URL) || (!outside && !sitePage(hosts, raw.URL)) {
			return notSiteErr(site)
		}
		sc = sanitizeCapture(step, raw, time.Now())
		sc.window = id != "" && id != mainID
		if outside {
			sc.outside = hostOf(pageURL)
		}
		sc.Source = captureSource(chosen, id, len(cands), sc.window, raw)
		return nil
	})
	return sc, err
}

// worldName keşif betiğinin çalıştığı ayrı dünya: sayfanın betikleri onu,
// o da sayfanın betik değişkenlerini görmez (DOM ortaktır).
const worldName = "hakan-kesif"

// captureFrames sayfanın çerçeve ağacını gezer ve her belgeyi frameJS ile
// okur. Çerçeve yolları eskisi gibidir: "0" üst belge, "0.1" onun DOM'daki
// ikinci çerçevesi.
func captureFrames(ctx context.Context, images bool, attach frameAttacher) (rawCapture, error) {
	tree, err := chromedp.Call(ctx, page.GetFrameTree, cdp.Empty{})
	if err != nil {
		return rawCapture{}, err
	}
	if tree.FrameTree == nil || tree.FrameTree.Frame == nil {
		return rawCapture{}, errors.New("çerçeve ağacı yok")
	}
	top, err := evalFrame(ctx, tree.FrameTree.Frame.ID, images)
	if err != nil {
		return rawCapture{}, err
	}
	out := rawCapture{URL: top.URL, Title: top.Title}
	addFrame(ctx, &out, tree.FrameTree, top, "0", "", frameRef{}, images, attach)
	return out, nil
}

// captureSource kaydın teşhis bilgisi.
func captureSource(chosen pageCandidate, id target.ID, pages int, window bool, raw rawCapture) *ScreenSource {
	src := &ScreenSource{
		URLPath: cleanURLPath(raw.URL), Title: discLabel(raw.Title), Window: window, Pages: pages,
		FrameDepth: raw.depth, Unreadable: raw.unreadable, Separate: raw.separate,
	}
	if id != "" && chosen.id == id {
		src.URLPath, src.Title = cleanURLPath(chosen.url), discLabel(chosen.title)
		src.Visible, src.Focused = chosen.visible, chosen.focused
		src.PickedBy = "recent"
		if chosen.focused {
			src.PickedBy = "focused"
		}
		if src.Title == "" {
			src.Title = discLabel(raw.Title)
		}
	}
	return src
}

// frameDepth çerçeve yolunun derinliği ("0" → 0, "0.1.0" → 2).
func frameDepth(path string) int {
	return strings.Count(path, ".")
}

// evalSeparate başka süreçteki çerçeveye bağlanıp onu (ve alt
// çerçevelerini) okur.
func evalSeparate(ctx context.Context, attach frameAttacher, id cdp.FrameID, u string, images bool) (context.Context, func(), *page.FrameTree, docCapture, error) {
	if attach == nil {
		return nil, nil, nil, docCapture{}, errors.New("bağlanılamaz")
	}
	actx, cancel, ok := attach(id, u)
	if !ok {
		return nil, nil, nil, docCapture{}, errors.New("çerçeve hedefi yok")
	}
	if !attachReady(actx, cancel, pageAttachTimeout) {
		return nil, nil, nil, docCapture{}, errors.New("çerçeveye bağlanılamadı")
	}
	tctx, tcancel := context.WithTimeout(actx, 5*time.Second)
	done := func() { tcancel(); cancel() }
	stop := context.AfterFunc(ctx, done)
	release := func() { stop(); done() }
	tree, err := chromedp.Call(tctx, page.GetFrameTree, cdp.Empty{})
	if err != nil || tree.FrameTree == nil || tree.FrameTree.Frame == nil {
		release()
		if err == nil {
			err = errors.New("çerçeve ağacı yok")
		}
		return nil, nil, nil, docCapture{}, err
	}
	doc, err := evalFrame(tctx, tree.FrameTree.Frame.ID, images)
	if err != nil {
		release()
		return nil, nil, nil, docCapture{}, err
	}
	return tctx, release, tree.FrameTree, doc, nil
}

// evalFrame tek bir çerçevede, ayrı dünyada frameJS'i çalıştırır.
func evalFrame(ctx context.Context, id cdp.FrameID, images bool) (docCapture, error) {
	w, err := chromedp.Call(ctx, page.CreateIsolatedWorld, page.CreateIsolatedWorldParams{FrameID: id, WorldName: worldName})
	if err != nil {
		return docCapture{}, err
	}
	return chromedp.Run(ctx, chromedp.Evaluate[docCapture](frameScript(images), func(p *runtime.EvaluateParams) {
		p.ContextID = w.ExecutionContextID
	}))
}

// addFrame okunan belgeyi rapora ekler ve alt çerçevelerine iner. DOM'daki
// çerçeve öğeleri (adı, kimliği, adresi) ağaçtaki çerçevelerle eşlenir
// (matchFrames). Okunamayan çerçeve (ör. başka süreçteki) yalnızca adı ve
// adresiyle, accessible=false kaydedilir.
func addFrame(ctx context.Context, out *rawCapture, node *page.FrameTree, doc docCapture, path, parent string, ref frameRef, images bool, attach frameAttacher) {
	if len(out.Frames) >= maxDiscFrames {
		out.Truncated = true
		return
	}
	if d := frameDepth(path); d > out.depth {
		out.depth = d
	}
	out.Frames = append(out.Frames, rawFrame{Path: path, Parent: parent, Name: ref.Name, ID: ref.ID, URL: doc.URL, Accessible: true})
	for _, e := range doc.Elements {
		e.Frame = path
		out.Elements = append(out.Elements, e)
	}
	for _, l := range doc.Labels {
		l.Frame = path
		out.Labels = append(out.Labels, l)
	}
	if doc.Truncated {
		out.Truncated = true
	}
	for i, ch := range matchFrames(doc.Frames, node.ChildFrames) {
		cp := path + "." + strconv.Itoa(i)
		var cd docCapture
		err := errors.New("çerçeve ağaçta yok")
		if ch.node != nil && ch.node.Frame != nil {
			cd, err = evalFrame(ctx, ch.node.Frame.ID, images)
		}
		if err == nil {
			addFrame(ctx, out, ch.node, cd, cp, path, ch.ref, images, attach)
			continue
		}
		// Başka siteden iframe ayrı süreçte çalışır: kendi hedefine
		// bağlanılıp okunur (Target.attachToTarget, flatten).
		var fid cdp.FrameID
		if ch.node != nil && ch.node.Frame != nil {
			fid = ch.node.Frame.ID
		}
		if fid != "" || ch.ref.URL != "" {
			if sctx, release, snode, sd, serr := evalSeparate(ctx, attach, fid, ch.ref.URL, images); serr == nil {
				out.separate++
				addFrame(sctx, out, snode, sd, cp, path, ch.ref, images, attach)
				release()
				continue
			}
		}
		out.unreadable++
		if len(out.Frames) >= maxDiscFrames {
			out.Truncated = true
			return
		}
		u := ch.ref.URL
		if u == "" && ch.node != nil && ch.node.Frame != nil {
			u = ch.node.Frame.URL
		}
		out.Frames = append(out.Frames, rawFrame{Path: cp, Parent: path, Name: ch.ref.Name, ID: ch.ref.ID, URL: u})
	}
}

// frameMatch DOM'daki bir çerçeve öğesi ve (bulunduysa) ağaçtaki çerçevesi.
type frameMatch struct {
	ref  frameRef
	node *page.FrameTree
}

// matchFrames DOM sırasındaki çerçeve öğelerini çerçeve ağacındaki
// çocuklarla eşler: önce ad, sonra adres (#parça hariç), sayılar tutuyorsa
// sıra. Ağaçta eşsiz kalan çocuklar sona eklenir.
func matchFrames(refs []frameRef, nodes []*page.FrameTree) []frameMatch {
	used := make([]bool, len(nodes))
	out := make([]frameMatch, len(refs))
	for i, r := range refs {
		out[i].ref = r
	}
	pick := func(i int, ok func(f *cdp.Frame) bool) {
		if out[i].node != nil {
			return
		}
		for j, n := range nodes {
			if !used[j] && n != nil && n.Frame != nil && ok(n.Frame) {
				used[j], out[i].node = true, n
				return
			}
		}
	}
	for i, r := range refs {
		if r.Name != "" {
			pick(i, func(f *cdp.Frame) bool { return f.Name == r.Name })
		}
	}
	for i, r := range refs {
		if u := stripFragment(r.URL); u != "" {
			pick(i, func(f *cdp.Frame) bool { return stripFragment(f.URL) == u })
		}
	}
	if len(refs) == len(nodes) {
		for i := range refs {
			pick(i, func(*cdp.Frame) bool { return true })
		}
	}
	for j, n := range nodes {
		if !used[j] {
			out = append(out, frameMatch{node: n})
		}
	}
	return out
}

func stripFragment(u string) string {
	if i := strings.IndexByte(u, '#'); i >= 0 {
		return u[:i]
	}
	return u
}

// DiscoveryLogin keşifte kayıtlı girişi bir kez dener: giriş formu
// görünüyorsa mevcut kayıtlı giriş akışı formu doldurur (güvenlik kodu ya da
// Authenticator kodu çıkarsa kodu kullanıcı yazar). Giriş formu yoksa ya da
// kayıtlı giriş yoksa hiçbir şey yapmaz. Ofis iznini çağıran denetler.
func (h *Helper) DiscoveryLogin(ctx context.Context) (string, error) {
	if !h.CurrentMap().Session.Login.auto() {
		return "", nil
	}
	c, ok := h.credentials()
	if !ok {
		return "", nil
	}
	// Ekran kaydı bu denemeyi durdurabilir (yieldOp): giriş yardımı ekran
	// tanıtmayı hiçbir zaman engellemez. Kilit her çıkış yolunda bırakılır.
	ctx, cancel := context.WithCancel(ctx)
	h.mu.Lock()
	h.discLoginCancel = cancel
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		h.discLoginCancel = nil
		h.mu.Unlock()
		cancel()
	}()
	msg := ""
	err := h.withOp(ctx, func(ctx context.Context) error {
		deadline := time.Now().Add(h.Opts.ReadyTimeout)
		for !h.loginFormReady(ctx) {
			if time.Now().After(deadline) {
				return nil
			}
			if err := sleep(ctx, h.Opts.PollEvery); err != nil {
				return err
			}
		}
		switch h.autoLogin(ctx, c) {
		case loginCaptcha:
			msg = msgLoginCaptcha
		case loginOTP:
			msg = msgLoginOTP
		case loginRejected:
			h.rejectCredentials()
			msg = msgLoginRejected
		case loginOK, loginNoForm:
			msg = "Kayıtlı bilgilerle Luca giriş formu gönderildi."
		}
		return nil
	})
	return msg, err
}
