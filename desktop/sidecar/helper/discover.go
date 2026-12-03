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
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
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
	// beta.9: öğe etiketi, seçici adayı, grid ve menü yolu sınırları.
	maxDiscLabel      = 60
	maxDiscCandidates = 5
	maxDiscGrids      = 20
	maxDiscRows       = 3
	maxDiscColumns    = 40
	maxDiscMenu       = 8
)

// DiscoveryStep kontrol listesindeki bir ekran.
type DiscoveryStep struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Hint  string `json:"hint"`
}

// DiscoverySteps kullanıcının gezeceği Luca ekranları (sırasıyla). Gömülü
// listedir; sunucudan gelen Luca haritasında discovery_steps varsa o
// kullanılır (lucaSteps). İpucu her ekranda neyin açık olması gerektiğini
// söyler.
var DiscoverySteps = []DiscoveryStep{
	{"home", "Giriş sonrası ana sayfa", "Luca'ya girdikten sonra açılan ana sayfa görünürken kaydedin."},
	{"company", "Firma ve dönem seçimi", "Sağ üstteki firma açılır listesi AÇIKKEN kaydedin; firma seçmeyin."},
	{"accounts", "Hesap planı listesi", "Hesap Planı listesi DOLU görünürken (120 ve 320 altı hesaplar) kaydedin."},
	{"import", "Muhasebe > Fiş İşlemleri > Excel Veri Aktarımı", "Excel Veri Aktarımı ekranı açıkken, dosya seçmeden kaydedin. Yükle'ye yalnız deneme firmasında basın; Fiş Kes'e basmayın."},
	{"plan_import", "Hesap Planı XML Aktar", "Hesap Planı CSV/XML aktarım ekranı açıkken kaydedin; dosya seçmeyin."},
	{"fatura_aktarim", "Muhasebe > Fiş İşlemleri > Fatura Aktarımı", "Fatura Aktarımı ekranı açıkken kaydedin; dosya seçmeyin, aktarmayın."},
	{"edefter_uyumsuz", "Fiş Listesi > e-Defter kapsamında uyumsuz", "Fiş Listesi'nde ay seçili ve 'e-Defter kapsamında uyumsuz' süzgeci uygulanmış liste görünürken kaydedin; hiçbir şeyi düzeltmeyin."},
	{"edefter_toplu", "Toplu Belge Türü ve Ödeme Yöntemi Düzenleme", "Toplu Belge Türü ve Ödeme Yöntemi Düzenleme listesi görünürken kaydedin; kaydet ya da düzelt düğmesine basmayın."},
	{"mizan", "Mizan raporu", "Rapor Türü Excel seçili, Rapor'a bastıktan sonra kaydedin."},
	{"bordro", "Bordro dökümü", "Bordro Dökümü ekranında Rapor Türü EXCEL seçili, Rapor'a bastıktan sonra kaydedin."},
	{"fis_export", "Fiş Listesi > Fiş Yedekle-Excel / Fiş Dökümü", "Fiş Listesi'nde ay seçiliyken, altta 'Fiş Yedekle-Excel' ve 'Fiş Dökümü' düğmeleri görünürken kaydedin."},
	{"fis_export_dialog", "Fiş Yedekle-Excel / Fiş Dökümü seçenek penceresi", "Mümkünse 'Fiş Yedekle-Excel' ya da 'Fiş Dökümü'ne basıp açılan seçenek penceresi açıkken kaydedin; indirmeyi onaylamayın."},
	{"logout", "Çıkış düğmesinin göründüğü yer", "Çıkış düğmesi görünürken kaydedin; çıkışa basmayın."},
}

// maxDiscSteps kontrol listesindeki en çok ekran (sunucu raporda en çok 20
// ekran kabul eder).
const maxDiscSteps = 20

// serverLucaSteps sunucudaki Luca haritasının kontrol listesi (varsa).
var serverLucaSteps atomic.Pointer[[]DiscoveryStep]

// setServerLucaSteps kullanılan Luca haritası değişince çağrılır; boş liste
// gömülü listeye döner.
func setServerLucaSteps(steps []DiscoveryStep) {
	if len(steps) == 0 {
		serverLucaSteps.Store(nil)
		return
	}
	cp := append([]DiscoveryStep(nil), steps...)
	serverLucaSteps.Store(&cp)
}

// lucaSteps Luca kontrol listesi: sunucudaki haritada varsa o, yoksa gömülü.
func lucaSteps() []DiscoveryStep {
	if p := serverLucaSteps.Load(); p != nil {
		return *p
	}
	return DiscoverySteps
}

var discStepKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)

// validateDiscoverySteps haritadaki kontrol listesini denetler.
func validateDiscoverySteps(steps []DiscoveryStep) error {
	if len(steps) > maxDiscSteps {
		return errors.New("ekran haritası: discovery_steps çok uzun")
	}
	seen := map[string]bool{}
	for i, st := range steps {
		if !discStepKeyRe.MatchString(st.Key) || seen[st.Key] {
			return errors.New("ekran haritası: discovery_steps[" + strconv.Itoa(i) + "].key geçersiz ya da tekrar")
		}
		seen[st.Key] = true
		if strings.TrimSpace(st.Title) == "" || len(st.Title) > 200 || len(st.Hint) > 400 {
			return errors.New("ekran haritası: discovery_steps[" + strconv.Itoa(i) + "] başlık ya da ipucu geçersiz")
		}
	}
	return nil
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
	return lucaSteps()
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
	// Label öğenin görünür etiketi (label, aria-label, title, placeholder,
	// düğme / sekme metni ya da sütun başlığı; maskeli, 60 karakter).
	Label string `json:"label,omitempty"`
	// SelectorCandidates sırasıyla seçici adayları (CSS ya da "/" ile
	// başlayan XPath; chromedp.BySearch ikisini de kabul eder).
	SelectorCandidates []string `json:"selector_candidates,omitempty"`
	// StableID kimlik kararlı (rakam ya da jqxWidget içermiyor).
	StableID bool `json:"stable_id"`

	// inGrid öğe bir grid / tablo veri satırında (parmak izine girmez).
	inGrid bool
}

// ScreenGrid bir grid ya da veri tablosunun özeti: satır sayısı ve sütun
// başlıkları; hücre içeriği yok.
type ScreenGrid struct {
	Frame    string `json:"frame"`
	Selector string `json:"selector,omitempty"`
	// Rows veri satırı sayısı; SampleRows öğeleri alınan örnek satır sayısı.
	Rows       int      `json:"rows"`
	SampleRows int      `json:"sample_rows"`
	Columns    []string `json:"columns,omitempty"`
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
	// MenuPath etkin menü yolu (sol menü / ağaç ve seçili sekme; etiket).
	MenuPath []string `json:"menu_path,omitempty"`
	// Grids grid / veri tablolarının satır sayısı ve sütun başlıkları.
	Grids []ScreenGrid `json:"grids,omitempty"`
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
//
// Bütçe (beta.9, jqx tabanlı Luca): tablo / grid satırlarından yalnızca ilk
// 3 satırın öğeleri alınır; satır sayısı ve sütun başlıkları "grids"e sayı
// ve etiket olarak yazılır (hücre metni yok). 600 öğe sınırında öncelik:
// form alanları, düğmeler, sekmeler, sütun başlıkları, menü / ağaç, kalanlar,
// grid satırları. Her öğenin görünür etiketi (label, aria-label, title,
// placeholder, düğme / sekme metni, sütun başlığı; 60 karakter) ve seçici
// adayları (kararlı kimlik → name → aria-label / title → görünür metin
// XPath'i → kararlı sınıf + konum) döner; rakam ya da jqxWidget içeren
// kimlik kararlı sayılmaz. Grid satırındaki öğelerin title / aria-label'ı
// ve select seçenekleri hücre değeri olabileceği için okunmaz. Etkin menü
// yolu (ağaç / menüde seçili öğe ve ataları) ve seçili sekme yalnızca etiket
// olarak döner.
const frameJS = `(function(IMG){
var MAXE=600,MAXL=400,MAXO=30,MAXF=50,MAXROWS=3,MAXG=20,MAXC=40,MAXCAND=5;
var out={url:String(location.href),title:"",elements:[],labels:[],frames:[],grids:[],menu:[],tab:"",truncated:false};
var FORM={input:1,select:1,textarea:1};
var GRIDSEL="table,[role=grid],[role=treegrid],.jqx-grid";
function norm(s){s=(s==null?"":String(s)).replace(/\s+/g," ").trim();return s.length>200?s.slice(0,200):s}
function txt(e){return norm(e.innerText||e.textContent||"")}
function attr(e,n){var v=e.getAttribute(n);return v==null?"":norm(v)}
function short(s){s=norm(s);return s.length>60?s.slice(0,60):s}
function safe(v){return !!v&&v.length<120&&!/\d{5,}|@/.test(v)}
function stable(v){return safe(v)&&!/\d|jqxwidget/i.test(v)}
function esc(v){try{return CSS.escape(v)}catch(x){return v.replace(/([^A-Za-z0-9_-])/g,"\\$1")}}
function q(v){return '"'+v.replace(/\\/g,"\\\\").replace(/"/g,'\\"')+'"'}
function xq(v){return v.indexOf('"')<0?'"'+v+'"':(v.indexOf("'")<0?"'"+v+"'":"")}
function n(s){try{return document.querySelectorAll(s).length}catch(x){return 0}}
function xn(s){try{return document.evaluate(s,document,null,XPathResult.ORDERED_NODE_SNAPSHOT_TYPE,null).snapshotLength}catch(x){return 0}}
function classes(e){return (e.getAttribute("class")||"").split(/\s+/).filter(function(c){return c&&stable(c)&&!/^(active|selected|hover|focus|open|disabled)$/i.test(c)&&!/fill-state|state-(hover|pressed|focus)/i.test(c)}).slice(0,3)}
function cssPath(e){
 var parts=[],cur=e;
 while(cur&&cur.nodeType===1&&parts.length<10){
  var tg=cur.tagName.toLowerCase();
  if(tg==="body"||tg==="html"){parts.unshift(tg);break}
  if(cur!==e&&stable(cur.id)){parts.unshift("#"+esc(cur.id));break}
  var i=1,sb=cur;while((sb=sb.previousElementSibling))if(sb.tagName===cur.tagName)i++;
  parts.unshift(tg+":nth-of-type("+i+")");cur=cur.parentElement}
 return parts.join(" > ")}
function cands(e,t,text,label,inRow){
 var c=[];
 function add(s,isX){if(!s||c.length>=MAXCAND||c.indexOf(s)>=0)return;if((isX?xn(s):n(s))===1)c.push(s)}
 if(stable(e.id))add("#"+esc(e.id));
 var nm=e.getAttribute("name");if(safe(nm))add(t+"[name="+q(nm)+"]");
 if(!inRow){
  var al=e.getAttribute("aria-label");if(safe(al))add(t+"[aria-label="+q(al)+"]");
  var ti=e.getAttribute("title");if(safe(ti))add(t+"[title="+q(ti)+"]");
 }
 if(text&&safe(text)&&xq(text))add("//"+t+"[normalize-space(.)="+xq(text)+"]",true);
 else if(FORM[t]&&label&&safe(label)&&xq(label))add("//label[normalize-space(.)="+xq(label)+"]/following::"+t+"[1]",true);
 var cl=classes(e);
 if(cl.length){
  var s=t+"."+cl.map(function(x){return esc(x)}).join(".");
  if(n(s)===1)add(s);
  else{var all=document.querySelectorAll(s);for(var i=0;i<all.length;i++)if(all[i]===e){
   add("(//"+t+"["+cl.map(function(x){return "contains(concat(' ',normalize-space(@class),' '),' "+x+" ')"}).join(" and ")+"])["+(i+1)+"]",true);break}}
 }
 if(!c.length)c.push(cssPath(e));
 return c}
function isGrid(g){
 if(!g)return false;
 if(g.tagName!=="TABLE")return true;
 return !!(g.querySelector("th,thead,[role=columnheader]")||/grid/i.test(g.getAttribute("class")||"")||g.getAttribute("role"))}
function gridOf(e){var g=e.closest&&e.closest(GRIDSEL);return isGrid(g)?g:null}
function isHeader(r){return !!(r.querySelector("th,[role=columnheader]")||(r.parentElement&&r.parentElement.tagName==="THEAD"))}
var grids=[];
function gridEntry(g){
 for(var i=0;i<grids.length;i++)if(grids[i].g===g)return grids[i];
 var rs=g.querySelectorAll("tr,[role=row]"),total=0;
 for(var k=0;k<rs.length;k++)if(rs[k].closest(GRIDSEL)===g&&!isHeader(rs[k]))total++;
 var cols=[],hs=g.querySelectorAll("th,[role=columnheader]");
 for(var h=0;h<hs.length&&cols.length<MAXC;h++)if(hs[h].closest(GRIDSEL)===g)cols.push(short(txt(hs[h])));
 var en={g:g,rows:[],total:total,cols:cols};grids.push(en);return en}
function rowInfo(e){
 var r=e.closest&&e.closest("tr,[role=row]");if(!r||isHeader(r))return null;
 var g=r.closest(GRIDSEL);if(!isGrid(g))return null;
 var en=gridEntry(g),idx=en.rows.indexOf(r);
 if(idx<0){en.rows.push(r);idx=en.rows.length-1}
 return {en:en,idx:idx,row:r}}
function colHeader(e,ri){
 var cell=e.closest("td,th,[role=gridcell]");if(!cell||cell.parentElement!==ri.row)return "";
 var i=0,sb=cell;while((sb=sb.previousElementSibling))i++;
 return ri.en.cols[i]||""}
function labelOf(e,t,text,inRow,colhdr){
 if(inRow)return short(text||colhdr);
 var v="";
 if(FORM[t]){
  if(e.id){try{var lf=document.querySelector("label[for="+q(e.id)+"]");if(lf)v=txt(lf)}catch(x){}}
  if(!v){var wl=e.closest("label");if(wl&&!wl.querySelector("select,textarea"))v=txt(wl)}
 }
 if(!v){var lb=attr(e,"aria-labelledby");if(lb){v=lb.split(" ").map(function(id){var x=document.getElementById(id);return x&&!FORM[x.tagName.toLowerCase()]&&!x.closest("td,[role=gridcell]")?txt(x):""}).filter(Boolean).join(" ")}}
 if(!v)v=attr(e,"aria-label")||attr(e,"title")||attr(e,"placeholder")||text;
 return short(v)}
function inTd(e){return !!(e.closest&&e.closest("td"))}
function inMenu(e){return !!(e.closest&&e.closest("nav,menu,ul,ol,[role=menu],[role=menubar],[role=tablist],[role=tree]"))}
var TEXTROLES={menuitem:1,menuitemradio:1,menuitemcheckbox:1,tab:1,treeitem:1,button:1,link:1,option:1,columnheader:1};
function prio(e,t,ty,role,inRow){
 if(inRow)return 7;
 if(FORM[t]&&!(t==="input"&&/^(button|submit|reset|image)$/.test(ty)))return 0;
 if(t==="button"||t==="input"||role==="button")return 1;
 if(role==="tab")return 2;
 if(role==="columnheader")return 4;
 if(/^(menuitem|menuitemradio|menuitemcheckbox|treeitem|tree|menu|menubar)$/.test(role)||inMenu(e))return 5;
 return 6}
try{out.title=norm(document.title)}catch(x){}
var pick=[],els=document.querySelectorAll("input,select,textarea,button,a,[role],[onclick]");
for(var i=0;i<els.length;i++){
 var e=els[i],t=e.tagName.toLowerCase(),ty=(t==="input"?(e.getAttribute("type")||"text"):attr(e,"type")).toLowerCase();
 if(t==="input"&&ty==="hidden")continue;
 var ri=rowInfo(e);
 if(ri&&ri.idx>=MAXROWS)continue;
 var role=attr(e,"role").toLowerCase();
 pick.push({e:e,t:t,ty:ty,role:role,ri:ri,p:prio(e,t,ty,role,!!ri),o:pick.length})}
pick.sort(function(a,b){return a.p-b.p||a.o-b.o});
if(pick.length>MAXE){out.truncated=true;pick=pick.slice(0,MAXE)}
pick.sort(function(a,b){return a.o-b.o});
for(var j=0;j<pick.length;j++){
 var it=pick[j],e=it.e,t=it.t,inRow=!!it.ri,text="";
 if(t==="button"||(t==="a"&&(!inTd(e)||inMenu(e)))||(TEXTROLES[it.role]&&!inTd(e)&&it.role!=="gridcell"))text=txt(e);
 if(inRow&&!(t==="button"||it.role==="button"))text="";
 var opts=[];
 if(t==="select"&&!inRow){for(var k=0;k<e.options.length&&k<MAXO;k++)opts.push(norm(e.options[k].text))}
 var colhdr=inRow?colHeader(e,it.ri):"",label=labelOf(e,t,text,inRow,colhdr);
 var cs=cands(e,t,text,label,inRow),first=cs[0],uniq=first.charAt(0)==="/"||first.charAt(0)==="("?xn(first)===1:n(first)===1;
 out.elements.push({tag:t,type:it.ty,id:attr(e,"id"),name:attr(e,"name"),"class":attr(e,"class"),role:it.role,
  aria_label:inRow?"":attr(e,"aria-label"),title:inRow?"":attr(e,"title"),placeholder:attr(e,"placeholder"),text:text,options:opts,
  selector:first,unique:uniq,label:label,selector_candidates:cs,stable_id:stable(e.id),prio:it.p,grid:inRow})}
if(IMG){var ims=document.querySelectorAll("img");
for(var p=0;p<ims.length;p++){
 var im=ims[p];if(im.hasAttribute("role")||im.hasAttribute("onclick"))continue;
 if(out.elements.length>=MAXE){out.truncated=true;break}
 var ci=cands(im,"img","","",false);
 out.elements.push({tag:"img",type:"",id:attr(im,"id"),name:attr(im,"name"),"class":attr(im,"class"),role:"",
  aria_label:"",title:"",placeholder:"",text:"",options:[],selector:ci[0],unique:n(ci[0])===1||xn(ci[0])===1,label:"",selector_candidates:ci,stable_id:stable(im.id),prio:6,grid:false})}}
var gs=document.querySelectorAll(GRIDSEL);
for(var gi=0;gi<gs.length;gi++){if(isGrid(gs[gi])&&gs[gi].querySelector("tr,[role=row]"))gridEntry(gs[gi])}
for(var g=0;g<grids.length&&g<MAXG;g++){
 var en=grids[g];if(!en.total&&!en.cols.length)continue;
 out.grids.push({selector:cands(en.g,en.g.tagName.toLowerCase(),"","",false)[0],rows:en.total,sample:Math.min(en.rows.length,MAXROWS),columns:en.cols})}
var lbs=document.querySelectorAll("label,h1,h2,h3,h4,th");
for(var m=0;m<lbs.length;m++){
 if(out.labels.length>=MAXL){out.truncated=true;break}
 var l=lbs[m],lt=txt(l);if(!lt)continue;
 out.labels.push({tag:l.tagName.toLowerCase(),text:lt,"for":attr(l,"for")})}
function ownLabel(nd){
 var c=null;try{c=nd.querySelector(":scope > a, :scope > span, :scope > div, :scope > label")}catch(x){}
 var s=c?txt(c):"";
 if(!s){var tt="";for(var i=0;i<nd.childNodes.length;i++){if(nd.childNodes[i].nodeType===3)tt+=nd.childNodes[i].nodeValue}s=norm(tt)}
 return short(s)}
try{
 var sel=document.querySelectorAll("[role=treeitem][aria-selected=true],[role=menuitem][aria-current],[aria-current=page],[aria-current=true],.jqx-tree-item-selected,.jqx-menu-item-selected,nav li.active,[role=tree] li.active,[role=menu] li.active,.menu li.active");
 for(var si=0;si<sel.length&&!out.menu.length;si++){
  var s0=sel[si];if(gridOf(s0))continue;
  var path=[];
  for(var a=s0;a&&a!==document.body;a=a.parentElement){
   var rl=a.getAttribute&&a.getAttribute("role")||"";
   if(a.tagName==="LI"||rl==="treeitem"||rl==="menuitem"){var lb2=ownLabel(a);if(lb2&&path[0]!==lb2)path.unshift(lb2)}}
  if(!path.length&&txt(s0))path=[short(txt(s0))];
  out.menu=path.slice(-8)}
 var tb=document.querySelector("[role=tab][aria-selected=true],.jqx-tabs-title-selected-top,.jqx-tabs-title-selected-bottom");
 if(tb)out.tab=short(txt(tb));
}catch(x){}
var fr=document.querySelectorAll("iframe,frame");
for(var f2=0;f2<fr.length&&f2<MAXF;f2++){
 var f=fr[f2],src="";try{src=new URL(f.getAttribute("src")||"",location.href).href}catch(x){}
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

// rawElement frameJS'in öğesi: rapor alanları + öncelik ve grid satırı
// işareti (rapora girmez).
type rawElement struct {
	ScreenElement
	Prio int  `json:"prio"`
	Grid bool `json:"grid"`
}

// rawGrid frameJS'in grid özeti.
type rawGrid struct {
	Frame    string   `json:"frame"`
	Selector string   `json:"selector"`
	Rows     int      `json:"rows"`
	Sample   int      `json:"sample"`
	Columns  []string `json:"columns"`
}

type rawCapture struct {
	URL       string        `json:"url"`
	Title     string        `json:"title"`
	Frames    []rawFrame    `json:"frames"`
	Elements  []rawElement  `json:"elements"`
	Labels    []ScreenLabel `json:"labels"`
	Grids     []rawGrid     `json:"grids"`
	Truncated bool          `json:"truncated"`
	// Menu ilk menü yolu bulunan belgenin yolu; Tab en içteki seçili sekme.
	Menu []string `json:"menu"`
	Tab  string   `json:"tab"`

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
	URL       string        `json:"url"`
	Title     string        `json:"title"`
	Elements  []rawElement  `json:"elements"`
	Labels    []ScreenLabel `json:"labels"`
	Grids     []rawGrid     `json:"grids"`
	Menu      []string      `json:"menu"`
	Tab       string        `json:"tab"`
	Frames    []frameRef    `json:"frames"`
	Truncated bool          `json:"truncated"`
}

var (
	jsessionRe   = regexp.MustCompile(`(?i);jsessionid=[^/?#]*`)
	discDigitsRe = regexp.MustCompile(`\d+`)
	discLongNum  = regexp.MustCompile(`\d{6,}`)
	// discRegistry SGK işyeri sicil numarası: 23 hane, arada tek boşluk, nokta,
	// tire ya da eğik çizgi olabilir.
	discRegistry = regexp.MustCompile(`\b\d(?:[ ./-]?\d){22}\b`)
)

// maskRegistry e-posta ve IBAN'dan sonra 23 haneli işyeri sicil numarasını
// maskeler (diğer sayı maskeleri sicilin parçalarını ayrı ayrı yemesin).
func maskRegistry(s string) string {
	s = spaceRe.ReplaceAllString(strings.TrimSpace(s), " ")
	s = maskEmail.ReplaceAllString(s, "<e-posta>")
	s = maskIBAN.ReplaceAllString(s, "<iban>")
	return discRegistry.ReplaceAllString(s, "<sicil>")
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
	s = mask(maskRegistry(s), 0)
	s = discDigitsRe.ReplaceAllString(s, "#")
	return clip(s, maxDiscText)
}

// discAttr öznitelik (id, name, class, seçici): e-posta, IBAN, işyeri sicil
// numarası, VKN ve uzun sayılar maskelenir.
func discAttr(s string, limit int) string {
	s = maskRegistry(s)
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
	// Sınırda öncelik: form alanları, düğmeler, sekmeler, sütun başlıkları,
	// menü / ağaç, kalanlar, grid satırları (aynı öncelikte belge sırası).
	elems := append([]rawElement(nil), raw.Elements...)
	sort.SliceStable(elems, func(i, j int) bool { return elems[i].Prio < elems[j].Prio })
	if len(elems) > maxDiscElements {
		sc.Truncated = true
		elems = elems[:maxDiscElements]
	}
	sort.SliceStable(elems, func(i, j int) bool {
		return frameOrder(raw.Frames, elems[i].Frame) < frameOrder(raw.Frames, elems[j].Frame)
	})
	for _, re := range elems {
		e := re.ScreenElement
		out := ScreenElement{
			Frame: discAttr(e.Frame, 64), Tag: strings.ToLower(discAttr(e.Tag, 32)), Type: strings.ToLower(discAttr(e.Type, 32)),
			ID: discAttr(e.ID, maxDiscAttr), Name: discAttr(e.Name, maxDiscAttr), Class: discAttr(e.Class, maxDiscAttr),
			Role: discAttr(e.Role, 64), AriaLabel: discLabel(e.AriaLabel), Title: discLabel(e.Title),
			Placeholder: discLabel(e.Placeholder), Text: discLabel(e.Text),
			Selector: discAttr(e.Selector, maxDiscSelector), Unique: e.Unique,
			Label: clip(discLabel(e.Label), maxDiscLabel), StableID: e.StableID, inGrid: re.Grid,
		}
		for j, c := range e.SelectorCandidates {
			if j >= maxDiscCandidates {
				break
			}
			if c = discAttr(c, maxDiscSelector); c != "" {
				out.SelectorCandidates = append(out.SelectorCandidates, c)
			}
		}
		if re.Grid {
			// Grid satırında title / aria-label / seçenek hücre değeri olabilir.
			out.Title, out.AriaLabel, out.Options = "", "", nil
		}
		for j, o := range e.Options {
			if j >= maxDiscOptions {
				break
			}
			out.Options = append(out.Options, discLabel(o))
		}
		sc.Elements = append(sc.Elements, out)
	}
	for i, g := range raw.Grids {
		if i >= maxDiscGrids {
			break
		}
		out := ScreenGrid{Frame: discAttr(g.Frame, 64), Selector: discAttr(g.Selector, maxDiscSelector),
			Rows: max(0, g.Rows), SampleRows: min(max(0, g.Sample), maxDiscRows)}
		for j, c := range g.Columns {
			if j >= maxDiscColumns {
				break
			}
			out.Columns = append(out.Columns, clip(discLabel(c), maxDiscLabel))
		}
		sc.Grids = append(sc.Grids, out)
	}
	sc.MenuPath = menuPath(raw.Menu, raw.Tab)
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

// frameOrder çerçeve yolunun rapordaki sırası (bilinmeyen sona).
func frameOrder(frames []rawFrame, path string) int {
	for i, f := range frames {
		if f.Path == path {
			return i
		}
	}
	return len(frames)
}

// menuPath etkin menü yolu: ağaç / menü yolu, sonunda seçili sekme (aynı
// değilse). Etiketler maskelenir, 60 karakter, en çok 8.
func menuPath(menu []string, tab string) []string {
	var out []string
	add := func(s string) {
		s = clip(discLabel(s), maxDiscLabel)
		if s != "" && (len(out) == 0 || out[len(out)-1] != s) {
			out = append(out, s)
		}
	}
	for _, m := range menu {
		add(m)
	}
	add(tab)
	if len(out) > maxDiscMenu {
		out = out[len(out)-maxDiscMenu:]
	}
	return out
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
	for _, g := range doc.Grids {
		g.Frame = path
		out.Grids = append(out.Grids, g)
	}
	if len(out.Menu) == 0 && len(doc.Menu) > 0 {
		out.Menu = doc.Menu
	}
	if doc.Tab != "" {
		out.Tab = doc.Tab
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
