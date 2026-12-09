package helper

// Firma ve dönem doğrulaması (harita şeması 3, beta.12).
//
// Luca ana sayfasının başlığı çalışılan firmayı ve dönemi yazar:
//
//	Şu an X şirketinin 01/01/2026-31/12/2026 döneminde çalışıyorsunuz!
//	TC Kimlik No: … Vergi No: …
//
// Yardımcı Luca'ya YAZMADAN önce (Yükle, Fiş Kes, cari açma) bu başlığı
// okur: mükellefin VKN'si ya da TCKN'si başlıktaki Vergi No ya da TC Kimlik
// No ile aynı olmalı, görevin dönemi ve dosyalardaki fiş tarihleri başlıktaki
// dönemin içinde kalmalı. Başlık okunamazsa ya da tutmazsa hiçbir şeye
// tıklamadan durur; panelde nedeni sade Türkçe görünür.
//
// Birincil anahtar VKN/TCKN'dir; firma adı yalnızca Luca'nın firma
// listesinde adayı bulmak içindir (görevde taxpayer.luca_label: ofisin
// onayladığı ad). Ad onaylanmamışsa ya da listede yoksa yardımcı tahminle
// firma seçmez: FIRM_CHOICE_NEEDED ile durur, okuduğu adları HAKAN'a
// gönderir, panel "Luca'daki hangi firma?" diye sorar.
//
// Başlık haritada company.header seçicisiyle verilebilir; seçici yoksa ya da
// harita doğrulanmamışsa (verified=false) sayfa metninde (aynı kökenli
// çerçeveler dahil) desenle aranır.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/chromedp/chromedp"
)

// Ajan hata kodları (şema 3).
const (
	// CodeFirmChoice ofis mükellefin Luca'daki firmasını henüz söylemedi
	// (ünvanla birden çok aday var ya da kayıtlı ad listede yok).
	CodeFirmChoice = "FIRM_CHOICE_NEEDED"
	// CodeFirmNotInLuca mükellefin ünvanına uyan firma Luca'nın firma
	// listesinde yok; hiçbir şey yazılmadı.
	CodeFirmNotInLuca = "FIRM_NOT_IN_LUCA"
	// CodeFirmUnverified Luca başlığı okunamadı; hiçbir şey yazılmadı.
	CodeFirmUnverified = "FIRM_UNVERIFIED"
	// CodePeriodMismatch Luca'daki çalışma dönemi görevi kapsamıyor.
	CodePeriodMismatch = "PERIOD_MISMATCH"
)

var (
	// ErrHeaderUnread Luca ana sayfa başlığı (firma, dönem, VKN) okunamadı.
	ErrHeaderUnread = errors.New("luca ana sayfa başlığı okunamadı; firma ve dönem doğrulanamadı")
	// ErrPeriodMismatch Luca'daki dönem görevi ya da fiş tarihlerini kapsamıyor.
	ErrPeriodMismatch = errors.New("luca'daki çalışma dönemi görevin dönemini kapsamıyor")
	// ErrCompanyChoice mükellefin Luca'daki firması seçilemedi (ad yok ya da
	// listede bulunamadı); ofis panelden seçer.
	ErrCompanyChoice = errors.New("mükellefin luca'daki firması seçilemedi")
	// ErrFirmNotInLuca mükellefin ünvanına uyan firma Luca listesinde yok.
	ErrFirmNotInLuca = errors.New("mükellef luca'nın firma listesinde görünmüyor")
)

// LucaHeader Luca ana sayfa başlığından okunan firma ve dönem.
type LucaHeader struct {
	Company string
	Start   time.Time
	End     time.Time
	TCKN    string
	VKN     string
}

var (
	headerRe = regexp.MustCompile(`(?is)Şu\s*an\s+(.+?)\s+şirketinin\s+(\d{1,2}[./]\d{1,2}[./]\d{4})\s*-\s*(\d{1,2}[./]\d{1,2}[./]\d{4})\s+döneminde\s+çalışıyorsunuz`)
	tcknRe   = regexp.MustCompile(`(?i)T\.?\s*C\.?\s*Kimlik\s*No\s*:?[ \t]*(\d{11})?(?:\D|$)`)
	taxRe    = regexp.MustCompile(`(?i)Vergi\s*No\s*:?[ \t]*(\d{10,11})?(?:\D|$)`)
)

// headerJS sayfa metninde (aynı kökenli çerçeveler dahil) başlık desenini
// arar; yalnızca eşleşen parçayı döner (sayfanın geri kalanı okunmaz).
const headerJS = `(function(sel){` +
	`var re=/Şu\s*an[\s\S]{0,300}?döneminde\s+çalışıyorsunuz[\s\S]{0,200}/i;` +
	`function txt(e){return e?(e.innerText||e.textContent||""):""}` +
	`if(sel){try{var e=` + `HQ` + `(sel,false);var m0=txt(e).match(re);if(m0)return m0[0]}catch(x){}}` +
	`function scan(doc,depth){var t="";try{t=txt(doc.body)}catch(x){}var m=t.match(re);if(m)return m[0];` +
	`if(depth>3)return null;var fs=[];try{fs=doc.querySelectorAll("frame,iframe")}catch(x){}` +
	`for(var i=0;i<fs.length;i++){var c=null;try{c=fs[i].contentDocument}catch(x){}if(c){var r=scan(c,depth+1);if(r)return r}}return null}` +
	`return scan(document,0)})`

// ParseLucaHeader başlık metnini çözer. Desen yoksa ok=false.
func ParseLucaHeader(text string) (LucaHeader, bool) {
	text = spaceRe.ReplaceAllString(strings.NewReplacer("\u00a0", " ", "\u202f", " ").Replace(text), " ")
	m := headerRe.FindStringSubmatchIndex(text)
	if m == nil {
		return LucaHeader{}, false
	}
	start, err1 := parseHeaderDate(text[m[4]:m[5]])
	end, err2 := parseHeaderDate(text[m[6]:m[7]])
	if err1 != nil || err2 != nil || end.Before(start) {
		return LucaHeader{}, false
	}
	h := LucaHeader{Company: strings.TrimSpace(text[m[2]:m[3]]), Start: start, End: end}
	rest := text[m[1]:]
	if r := []rune(rest); len(r) > 200 {
		rest = string(r[:200])
	}
	if t := tcknRe.FindStringSubmatch(rest); t != nil {
		h.TCKN = t[1]
	}
	if v := taxRe.FindStringSubmatch(rest); v != nil {
		h.VKN = v[1]
	}
	return h, true
}

func parseHeaderDate(s string) (time.Time, error) {
	s = strings.ReplaceAll(s, ".", "/")
	return time.Parse("2/1/2006", s)
}

// Has mükellefin VKN/TCKN'si başlıktaki Vergi No ya da TC Kimlik No mu.
func (h LucaHeader) Has(taxID string) bool {
	id := digits(taxID)
	if len(id) != 10 && len(id) != 11 {
		return false
	}
	return id == h.VKN || id == h.TCKN
}

// IDs başlıktaki kimlikler ("Vergi No …, TC Kimlik No …"); yoksa "boş".
func (h LucaHeader) IDs() string {
	var parts []string
	if h.VKN != "" {
		parts = append(parts, "Vergi No "+h.VKN)
	}
	if h.TCKN != "" {
		parts = append(parts, "TC Kimlik No "+h.TCKN)
	}
	if len(parts) == 0 {
		return "Vergi No boş"
	}
	return strings.Join(parts, ", ")
}

// PeriodText başlıktaki dönem (gg.aa.yyyy–gg.aa.yyyy).
func (h LucaHeader) PeriodText() string {
	return h.Start.Format("02.01.2006") + "–" + h.End.Format("02.01.2006")
}

// covers gün başlıktaki dönemin içinde mi.
func (h LucaHeader) covers(d time.Time) bool {
	return !d.Before(h.Start) && !d.After(h.End)
}

// FirmMismatchError başlıktaki firma mükellef değil.
type FirmMismatchError struct {
	Luca  string // başlıktaki kimlikler
	Hakan string // mükellefin VKN/TCKN'si
}

func (e *FirmMismatchError) Error() string {
	return fmt.Sprintf("firma doğrulanamadı: Luca'da %s, HAKAN'da %s", e.Luca, e.Hakan)
}

// Is ErrCompanyMismatch ile aynı sınıf.
func (e *FirmMismatchError) Is(target error) bool { return target == ErrCompanyMismatch }

// PeriodMismatchError Luca'daki dönem görevi ya da bir fiş tarihini
// kapsamıyor.
type PeriodMismatchError struct {
	Luca  string // başlıktaki dönem
	Task  string // görevin dönemi (YYYY-MM)
	Date  string // kapsanmayan fiş tarihi (gg.aa.yyyy), varsa
	DocNo string // o fişin belge numarası, varsa
}

func (e *PeriodMismatchError) Error() string {
	if e.Date != "" {
		return fmt.Sprintf("dönem uyuşmuyor: fiş tarihi %s Luca'daki %s döneminin dışında", e.Date, e.Luca)
	}
	return fmt.Sprintf("dönem uyuşmuyor: görev %s, Luca'da %s", e.Task, e.Luca)
}

// Is ErrPeriodMismatch ile aynı sınıf.
func (e *PeriodMismatchError) Is(target error) bool { return target == ErrPeriodMismatch }

// CompanyChoiceError mükellefin Luca'daki firması seçilemedi. Names Luca
// firma listesinde okunan adlar (HAKAN'a gönderilir; panel önerir).
type CompanyChoiceError struct {
	Label string
	Names []string
}

func (e *CompanyChoiceError) Error() string {
	if e.Label != "" {
		return fmt.Sprintf("kayıtlı Luca firması %q firma listesinde yok", e.Label)
	}
	return "mükellefin Luca'daki firması henüz seçilmedi"
}

// Is ErrCompanyChoice ile aynı sınıf.
func (e *CompanyChoiceError) Is(target error) bool { return target == ErrCompanyChoice }

// FirmNotInLucaError mükellefin ünvanına uyan firma Luca'nın firma
// listesinde yok. Names okunan adlar (HAKAN'a gider; elle seçim için).
type FirmNotInLucaError struct {
	Title string
	Names []string
}

func (e *FirmNotInLucaError) Error() string {
	return fmt.Sprintf("%q luca'nın firma listesinde görünmüyor", e.Title)
}

// Is ErrFirmNotInLuca ile aynı sınıf.
func (e *FirmNotInLucaError) Is(target error) bool { return target == ErrFirmNotInLuca }

// CheckHeader başlığı görevle karşılaştırır: VKN/TCKN aynı olmalı; dönem
// (YYYY-MM) verilmişse ayın tamamı, fiş tarihleri (YYYY-MM-DD) verilmişse
// her biri başlıktaki dönemin içinde kalmalı.
func CheckHeader(h LucaHeader, taxID string, period string, docs []TaskDocument) error {
	if !h.Has(taxID) {
		return &FirmMismatchError{Luca: h.IDs(), Hakan: digits(taxID)}
	}
	if period != "" {
		first, err := time.Parse("2006-01", period)
		if err != nil {
			return &PeriodMismatchError{Luca: h.PeriodText(), Task: period}
		}
		last := first.AddDate(0, 1, -1)
		if !h.covers(first) || !h.covers(last) {
			return &PeriodMismatchError{Luca: h.PeriodText(), Task: period}
		}
	}
	for _, d := range docs {
		if d.DocumentDate == "" {
			continue
		}
		day, err := time.Parse("2006-01-02", d.DocumentDate)
		if err != nil || !h.covers(day) {
			out := d.DocumentDate
			if err == nil {
				out = day.Format("02.01.2006")
			}
			return &PeriodMismatchError{Luca: h.PeriodText(), Task: period, Date: out, DocNo: d.DocumentNo}
		}
	}
	return nil
}

// headerSelector başlık seçicisi: yalnızca doğrulanmış haritada kullanılır;
// doğrulanmamış haritada sayfa metninde desenle aranır.
func (h *Helper) headerSelector() string {
	m := h.CurrentMap()
	if !m.Verified {
		return ""
	}
	return strings.TrimSpace(m.Company.Header)
}

// readHeader o anki sayfada başlığı bir kez arar (ops kilidi tutulurken).
//
// Luca uygulamasında ekrandaki yazıya değil sunucuya bakılır: ekranda eski
// firma kalabilir. Sunucu yanıt vermezse başlık okunmamış sayılır.
func (h *Helper) readHeader(ctx context.Context) (LucaHeader, bool, error) {
	if h.onLuca(ctx) {
		hdr, ok := h.serverHeader(ctx)
		return hdr, ok, nil
	}
	src := strings.Replace(headerJS, "HQ", hqSource, 1)
	sel := h.headerSelector()
	t, err := chromedp.Run(ctx, chromedp.Evaluate[*string](src+`(`+js(sel)+`)`))
	if err != nil {
		return LucaHeader{}, false, err
	}
	if t == nil {
		return LucaHeader{}, false, nil
	}
	hdr, ok := ParseLucaHeader(*t)
	return hdr, ok, nil
}

// ReadHeader Luca ana sayfa başlığını okur. wait doğruysa başlık görünene
// kadar (en çok ReadyTimeout) bekler; gelmezse ve haritada uygulama sayfası
// (app_url) varsa oraya bir kez gidip yeniden bakar. Okunamazsa
// ErrHeaderUnread. Yardımcı burada hiçbir şeye tıklamaz.
func (h *Helper) ReadHeader(ctx context.Context, wait bool) (LucaHeader, error) {
	var out LucaHeader
	err := h.withOp(ctx, func(ctx context.Context) error {
		poll := func() (bool, error) {
			deadline := time.Now().Add(h.Opts.ReadyTimeout)
			for {
				if err := h.guardErr(); err != nil {
					return false, err
				}
				hdr, ok, err := h.readHeader(ctx)
				if err == nil && ok {
					out = hdr
					return true, nil
				}
				if ctx.Err() != nil {
					return false, ctx.Err()
				}
				if !wait || time.Now().After(deadline) {
					return false, nil
				}
				if err := sleep(ctx, h.Opts.PollEvery); err != nil {
					return false, err
				}
			}
		}
		ok, err := poll()
		if err != nil || ok {
			return err
		}
		if app := h.CurrentMap().AppURL; wait && app != "" {
			if err := h.visit(ctx, app, ""); err != nil {
				return err
			}
			if ok, err = poll(); err != nil || ok {
				return err
			}
		}
		return ErrHeaderUnread
	})
	return out, err
}

// lucaCompanyKey Luca firma adı karşılaştırması: büyük/küçük harf (Türkçe),
// Türkçe harfler ve boşluk farkı yok sayılır.
func lucaCompanyKey(s string) string {
	s = strings.ToLowerSpecial(unicode.TurkishCase, cleanCompanyName(s))
	return strings.NewReplacer("ç", "c", "ğ", "g", "ı", "i", "ö", "o", "ş", "s", "ü", "u").Replace(s)
}

var taxIDRun = regexp.MustCompile(`(^|[^0-9])[0-9]{10,11}([^0-9]|$)`)

// emptyBrackets VKN çıkarılınca boş kalan parantezler.
var emptyBrackets = regexp.MustCompile(`[(\[]\s*[)\]]`)

// cleanCompanyName bir adı sadeleştirir: 10/11 haneli sayı (VKN/TCKN)
// çıkarılır, tek satır, en çok 200 harf; yalnız rakamsa boş.
func cleanCompanyName(n string) string {
	n = taxIDRun.ReplaceAllString(n, "$1 $2")
	// Sayı çıkınca kalan boş parantez ("ÖRNEK LTD. (1234567890)") atılır.
	n = emptyBrackets.ReplaceAllString(n, " ")
	n = strings.Trim(spaceRe.ReplaceAllString(strings.TrimSpace(n), " "), " -–·|:")
	if strings.Trim(n, "0123456789 .-/") == "" {
		return ""
	}
	return clip(n, 200)
}

// companyEntries firma seçim kutusu seçeneklerinden yazısında 10/11 haneli
// bir sayı (VKN/TCKN) görünenleri adıyla çıkarır (Luca'dan kurulum). Aynı
// seçenekte iki farklı sayı varsa hangisinin firmanın olduğu bilinmez,
// alınmaz. Sağlama hanesini sunucu denetler; firma her görevde yine Luca
// başlığından doğrulanır.
func companyEntries(opts []string) []LucaCompany {
	var out []LucaCompany
	for _, o := range opts {
		name := cleanCompanyName(o)
		if name == "" {
			continue
		}
		ids := map[string]bool{}
		for _, m := range taxIDDigits.FindAllString(o, -1) {
			ids[m] = true
		}
		if len(ids) != 1 {
			continue
		}
		for id := range ids {
			out = append(out, LucaCompany{Name: name, TaxID: id})
		}
		if len(out) == 2000 {
			break
		}
	}
	return out
}

// taxIDDigits seçenek yazısındaki 10/11 haneli sayılar (daha uzun bir
// sayının parçası değil).
var taxIDDigits = regexp.MustCompile(`\b[0-9]{10,11}\b`)

// cleanCompanyNames adları sadeleştirir: tekrar yok, boş yok, en çok 2000.
func cleanCompanyNames(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, n := range in {
		n = cleanCompanyName(n)
		if n == "" {
			continue
		}
		k := lucaCompanyKey(n)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, n)
		if len(out) == 2000 {
			break
		}
	}
	return out
}

// firmLegalWords firmanın kim olduğunu söylemeyen şirket türü ekleri
// ("A.Ş.", "Ltd. Şti.", "Tic.", "San." …; sunucudaki legalWords ile aynı).
var firmLegalWords = map[string]bool{
	"ltd": true, "limited": true, "sti": true, "sirketi": true, "sirket": true, "as": true, "anonim": true,
	"a": true, "s": true, "ve": true, "tic": true, "ticaret": true, "san": true, "sanayi": true,
	"ith": true, "ihr": true, "ithalat": true, "ihracat": true, "paz": true, "pazarlama": true,
	"ltdsti": true, "koop": true, "kooperatifi": true,
}

// firmTitleWords ünvanı karşılaştırma için sözcüklere ayırır: Türkçe küçük
// harf ve harf katlama, noktalama ve yalnız rakam sözcükler (kod, VKN)
// atılır, şirket türü ekleri atılır (başka bir şey kalıyorsa).
func firmTitleWords(s string) []string {
	s = strings.NewReplacer("ç", "c", "ğ", "g", "ı", "i", "ö", "o", "ş", "s", "ü", "u", "â", "a", "î", "i", "û", "u").
		Replace(strings.ToLowerSpecial(unicode.TurkishCase, s))
	words := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	var named, kept []string
	for _, w := range words {
		if strings.Trim(w, "0123456789") == "" {
			continue
		}
		named = append(named, w)
		if !firmLegalWords[w] {
			kept = append(kept, w)
		}
	}
	if len(kept) == 0 {
		return named
	}
	return kept
}

// firmTitleMatches Luca seçeneği mükellefin ünvanı mı: ekler atıldıktan
// sonra aynı ad ya da Luca'daki kısa ad ünvanın baş kısmı ("ORNEK FIRMA"
// ~ "Örnek Firma Tekstil Tic. Ltd. Şti.").
func firmTitleMatches(option, title string) bool {
	o, t := firmTitleWords(option), firmTitleWords(title)
	if len(o) == 0 || len(o) > len(t) {
		return false
	}
	for i := range o {
		if o[i] != t[i] {
			return false
		}
	}
	return true
}

// titleCandidates ünvana uyan seçeneklerin sırası.
func titleCandidates(opts []string, title string) []int {
	var out []int
	if strings.TrimSpace(title) == "" {
		return out
	}
	for i, o := range opts {
		if cleanCompanyName(o) != "" && firmTitleMatches(o, title) {
			out = append(out, i)
		}
	}
	return out
}

// pickCompanyOption firma seçim kutusunda seçilecek seçenek: önce yazısında
// mükellefin VKN/TCKN'si geçen, yoksa ofisin onayladığı adla (label) aynı
// olan. Bulunamazsa -1 (tahminle seçilmez).
func pickCompanyOption(opts []string, taxID, label string) int {
	id := digits(taxID)
	if len(id) == 10 || len(id) == 11 {
		re := regexp.MustCompile(`(^|[^0-9])` + id + `([^0-9]|$)`)
		for i, o := range opts {
			if re.MatchString(o) {
				return i
			}
		}
	}
	if want := lucaCompanyKey(label); want != "" {
		for i, o := range opts {
			if lucaCompanyKey(o) == want {
				return i
			}
		}
	}
	return -1
}
