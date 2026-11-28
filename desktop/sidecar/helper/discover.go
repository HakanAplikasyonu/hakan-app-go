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
// site=sgk): kontrol listesi SGKDiscoverySteps, izinli alan adı
// uyg.sgk.gov.tr. SGK'da img öğeleri de kaydedilir ama yalnızca seçicisi
// (id, name, class, seçici önerisi): resmin adresi (src), içeriği ve alt
// metni okunmaz; güvenlik kodu resmi böylece yalnızca yeriyle tanınır.
// SGK etiketlerinde 23 haneli işyeri sicil numarası da maskelenir.

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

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

// SGK İşveren Sistemi'nin adresi. SGK ekran haritası (maps/sgk.json) henüz
// ana dalda olmadığından keşif bu değerleri kendisi tanımlar; Options'taki
// SGKHosts / SGKStartURL yalnızca testlerde değiştirilir.
const sgkDiscoveryStart = "https://uyg.sgk.gov.tr/IsverenSistemi"

var sgkDiscoveryHosts = []string{"uyg.sgk.gov.tr"}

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

// siteHosts keşifte okunmasına izin verilen alan adları.
func (h *Helper) siteHosts(site string) []string {
	if site == SiteSGK {
		if len(h.Opts.SGKHosts) > 0 {
			return h.Opts.SGKHosts
		}
		return sgkDiscoveryHosts
	}
	return h.Map.AllowedHosts
}

// sgkStartURL SGK İşveren Sistemi giriş sayfası.
func (h *Helper) sgkStartURL() string {
	if h.Opts.SGKStartURL != "" {
		return h.Opts.SGKStartURL
	}
	return sgkDiscoveryStart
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

// captureJS sayfanın yapısını okur. Hiçbir olay tetiklemez, odaklanmaz,
// değer okumaz (.value, document.cookie, localStorage yok). Aynı kökenli
// çerçevelere iner; başka kökenli çerçeve yalnızca adıyla kaydedilir. IMG
// doğruysa (SGK) img öğeleri yalnızca seçicileriyle eklenir: src, alt ve
// resim içeriği okunmaz. Çağrı captureScript ile kurulur.
const captureJS = `(function(IMG){
var MAXF=50,MAXE=600,MAXL=400,MAXO=30;
var out={url:"",title:"",frames:[],elements:[],labels:[],truncated:false};
function norm(s){s=(s==null?"":String(s)).replace(/\s+/g," ").trim();return s.length>200?s.slice(0,200):s}
function txt(e){return norm(e.innerText||e.textContent||"")}
function attr(e,n){var v=e.getAttribute(n);return v==null?"":norm(v)}
function safe(v){return !!v&&v.length<120&&!/\d{5,}|@/.test(v)}
function esc(doc,v){try{return doc.defaultView.CSS.escape(v)}catch(x){return v.replace(/([^A-Za-z0-9_-])/g,"\\$1")}}
function q(v){return '"'+v.replace(/\\/g,"\\\\").replace(/"/g,'\\"')+'"'}
function n(doc,s){try{return doc.querySelectorAll(s).length}catch(x){return 0}}
function sel(doc,e){
 var t=e.tagName.toLowerCase(),s;
 if(safe(e.id)){s="#"+esc(doc,e.id);if(n(doc,s)===1)return [s,true]}
 var nm=e.getAttribute("name");if(safe(nm)){s=t+"[name="+q(nm)+"]";if(n(doc,s)===1)return [s,true]}
 var al=e.getAttribute("aria-label");if(safe(al)){s=t+"[aria-label="+q(al)+"]";if(n(doc,s)===1)return [s,true]}
 var cl=(e.getAttribute("class")||"").split(/\s+/).filter(function(c){return c&&safe(c)&&!/^(active|selected|hover|focus|open|disabled)$/i.test(c)}).slice(0,3);
 if(cl.length){s=t+"."+cl.map(function(c){return esc(doc,c)}).join(".");if(n(doc,s)===1)return [s,true]}
 var parts=[],cur=e;
 while(cur&&cur.nodeType===1&&parts.length<10){
  var tg=cur.tagName.toLowerCase();
  if(tg==="body"||tg==="html"){parts.unshift(tg);break}
  if(cur!==e&&safe(cur.id)){parts.unshift("#"+esc(doc,cur.id));break}
  var i=1,sb=cur;while((sb=sb.previousElementSibling))if(sb.tagName===cur.tagName)i++;
  parts.unshift(tg+":nth-of-type("+i+")");cur=cur.parentElement}
 s=parts.join(" > ");return [s,n(doc,s)===1]}
function inTd(e){return !!(e.closest&&e.closest("td"))}
function inMenu(e){return !!(e.closest&&e.closest("nav,menu,ul,ol,[role=menu],[role=menubar],[role=tablist],[role=tree]"))}
var TEXTROLES={menuitem:1,menuitemradio:1,menuitemcheckbox:1,tab:1,treeitem:1,button:1,link:1,option:1};
function walk(doc,path,parent){
 if(out.frames.length>=MAXF){out.truncated=true;return}
 var win=doc.defaultView,fe=null;try{fe=win.frameElement}catch(x){}
 out.frames.push({path:path,parent:parent,name:fe?attr(fe,"name"):"",id:fe?attr(fe,"id"):"",url:String(doc.location&&doc.location.href||""),accessible:true});
 var els=doc.querySelectorAll("input,select,textarea,button,a,[role],[onclick]");
 for(var i=0;i<els.length;i++){
  var e=els[i],t=e.tagName.toLowerCase(),ty=(t==="input"?(e.getAttribute("type")||"text"):attr(e,"type")).toLowerCase();
  if(t==="input"&&ty==="hidden")continue;
  if(out.elements.length>=MAXE){out.truncated=true;break}
  var role=attr(e,"role").toLowerCase(),text="";
  if(t==="button"||(t==="a"&&(!inTd(e)||inMenu(e)))||(TEXTROLES[role]&&!inTd(e)))text=txt(e);
  var opts=[];
  if(t==="select"){for(var k=0;k<e.options.length&&k<MAXO;k++)opts.push(norm(e.options[k].text))}
  var sc=sel(doc,e);
  out.elements.push({frame:path,tag:t,type:ty,id:attr(e,"id"),name:attr(e,"name"),"class":attr(e,"class"),role:role,
   aria_label:attr(e,"aria-label"),title:attr(e,"title"),placeholder:attr(e,"placeholder"),text:text,options:opts,selector:sc[0],unique:sc[1]})}
 if(IMG){var ims=doc.querySelectorAll("img");
 for(var p=0;p<ims.length;p++){
  var im=ims[p];if(im.hasAttribute("role")||im.hasAttribute("onclick"))continue;
  if(out.elements.length>=MAXE){out.truncated=true;break}
  var si=sel(doc,im);
  out.elements.push({frame:path,tag:"img",type:"",id:attr(im,"id"),name:attr(im,"name"),"class":attr(im,"class"),role:"",
   aria_label:"",title:"",placeholder:"",text:"",options:[],selector:si[0],unique:si[1]})}}
 var lbs=doc.querySelectorAll("label,h1,h2,h3,h4,th");
 for(var j=0;j<lbs.length;j++){
  if(out.labels.length>=MAXL){out.truncated=true;break}
  var l=lbs[j],lt=txt(l);if(!lt)continue;
  out.labels.push({frame:path,tag:l.tagName.toLowerCase(),text:lt,"for":attr(l,"for")})}
 var fr=doc.querySelectorAll("iframe,frame");
 for(var m=0;m<fr.length;m++){
  var f=fr[m],cp=path+"."+m,cd=null;
  try{cd=f.contentDocument}catch(x){cd=null}
  if(cd&&cd.documentElement){walk(cd,cp,path)}
  else{if(out.frames.length>=MAXF){out.truncated=true;return}
   var src="";try{src=new URL(f.getAttribute("src")||"",doc.location.href).href}catch(x){}
   out.frames.push({path:cp,parent:path,name:attr(f,"name"),id:attr(f,"id"),url:src,accessible:false})}}
}
out.url=String(location.href);out.title=norm(document.title);
walk(document,"0","");
return out})`

// captureScript keşif betiği; images yalnızca SGK'da doğru.
func captureScript(images bool) string {
	return captureJS + "(" + strconv.FormatBool(images) + ")"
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

// CaptureScreen o anki sayfanın yapısını okur. Hiçbir tıklama, yazma ya da
// gezinme yapmaz. Sayfa seçilen sitenin (luca / sgk) alan adlarında değilse
// ErrNotLuca / ErrNotSGK. Yardımcı başka bir iş yapıyorsa beklemez (ErrBusy).
func (h *Helper) CaptureScreen(ctx context.Context, site, step string) (Screen, error) {
	site, err := NormalizeSite(site)
	if err != nil {
		return Screen{}, err
	}
	if _, ok := discoveryStep(site, step); !ok {
		return Screen{}, fmt.Errorf("bilinmeyen ekran adımı: %s", step)
	}
	hosts := h.siteHosts(site)
	// Kullanıcı ekranları kendisi geziyor: daha önce Luca dışına çıkıp
	// döndüyse (SGK keşfinde her zaman) eski kayıt bu okumayı engellemez;
	// adres aşağıda seçilen sitenin alan adlarıyla yeniden denetlenir.
	h.ResetGuard()
	var sc Screen
	err = h.tryOp(ctx, func(ctx context.Context) error {
		loc, err := chromedp.Run(ctx, chromedp.Location())
		if err != nil {
			return err
		}
		if !sitePage(hosts, loc) {
			return notSiteErr(site)
		}
		raw, err := chromedp.Run(ctx, chromedp.Evaluate[rawCapture](captureScript(site == SiteSGK)))
		if err != nil {
			return fmt.Errorf("ekran okunamadı: %w", err)
		}
		if !sitePage(hosts, raw.URL) {
			return notSiteErr(site)
		}
		sc = sanitizeCapture(step, raw, time.Now())
		return nil
	})
	return sc, err
}

// OpenSGKDiscovery yardımcı tarayıcıyı açar (kapalıysa Luca'ya gitmeden) ve
// sekmeyi SGK İşveren Sistemi giriş sayfasına götürür. Sayfada hiçbir şeye
// tıklamaz ve yazmaz; girişi kullanıcı kendisi yapar. Luca alan adı
// denetimi bu gezinmeyi alan dışı sayar; keşif okuması bu kaydı siler.
func (h *Helper) OpenSGKDiscovery() error {
	if err := h.open(false); err != nil {
		return err
	}
	h.ops.Lock()
	defer h.ops.Unlock()
	h.mu.Lock()
	tab := h.tab
	h.mu.Unlock()
	if tab == nil {
		return ErrNotOpen
	}
	ctx, cancel := context.WithTimeout(tab, h.Opts.ReadyTimeout)
	defer cancel()
	if err := chromedp.Do(ctx, chromedp.Navigate(h.sgkStartURL())); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("SGK giriş sayfası açılamadı: %w", err)
	}
	return nil
}

// DiscoveryLogin keşifte kayıtlı girişi bir kez dener: giriş formu
// görünüyorsa mevcut kayıtlı giriş akışı formu doldurur (güvenlik kodu ya da
// Authenticator kodu çıkarsa kodu kullanıcı yazar). Giriş formu yoksa ya da
// kayıtlı giriş yoksa hiçbir şey yapmaz. Ofis iznini çağıran denetler.
func (h *Helper) DiscoveryLogin(ctx context.Context) (string, error) {
	if !h.Map.Session.Login.auto() {
		return "", nil
	}
	c, ok := h.credentials()
	if !ok {
		return "", nil
	}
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
