// Package ornek uygulamanın içindeki örnek Luca'dır (#1036). "Neler
// yapabiliyorum?" sayfasının Gösterim biçimi ve aynı senaryoların testleri bu
// sunucuda çalışır. Firma, fiş ve tutarların hepsi uydurmadır; sunucu yalnız
// bu bilgisayarı dinler (127.0.0.1) ve gösteri bitince kapanır.
//
// Ekranların sırası Luca'nın herkese açık kılavuzundaki sıradır: satırlar
// Yükle'den SONRA ve gecikmeyle gelir, alttaki Fiş Kes yalnız pencere açar,
// fişi penceredeki ikinci Fiş Kes keser, fiş Fiş Listesi'nde görünür. Öğe
// adları gerçek Luca'dan alınmadı: gerçek ekran kaydı gelince güncellenir.
package ornek

import (
	"embed"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed sayfa
var sayfalar embed.FS

//go:embed harita.json
var harita string

// Firma uydurma mükellef.
type Firma struct{ No, VKN, Ad string }

// Firmalar örnek Luca'daki firmalar.
var Firmalar = []Firma{
	{"101", "2222222222", "Deneme Kırtasiye A.Ş."},
	{"102", "1111111111", "Örnek Zeytin Gıda Ltd. Şti."},
	{"103", "3333333333", "Uydurma Nakliyat Ltd. Şti."},
}

// Mukellef gösterinin mükellefi.
var Mukellef = Firmalar[1]

// Örnek giriş bilgisi (yalnız bu sunucuda geçer).
const (
	MusteriNo = "000000"
	Kullanici = "ornek"
	Parola    = "ornek-luca"
)

// Yil gösterinin dönemi.
const Yil = "2026"

// Ayar sunucunun davranışı. Sıfır değer sağlam Luca'dır; testler bozar.
type Ayar struct {
	// GirisAcik giriş yapılmış başlar. FirmaYanlis seçilen firma ne olursa
	// olsun başlıkta başka firma açılır.
	GirisAcik, FirmaYanlis bool
	// FirmaHazir gösterinin mükellefi ve dönemi seçili başlar.
	FirmaHazir bool
	// SatirGecikme Yükle'den sonra satırların gelmesi (varsayılan 1,2 sn).
	SatirGecikme time.Duration
	// PencereYok alttaki Fiş Kes pencereyi açmaz; FisYok fiş kesilir gibi
	// görünür ama Fiş Listesi'ne düşmez; Dengesiz satırlar dengesiz gelir.
	PencereYok, FisYok, Dengesiz bool
}

// Olan sunucuda olanlar: gösterinin ve testlerin kanıtı.
type Olan struct {
	Girisler    int
	HataliGiris int
	// Yukleme Yükle ile gelen dosya; PencereAcma alttaki Fiş Kes; FisKes
	// penceredeki Fiş Kes; ErkenBasis satır gelmeden basılan Fiş Kes.
	Yukleme, PencereAcma, FisKes, ErkenBasis int
	FisTipi, BelgeTuru                       string
	Listeleme, Excel                         int
	Hesaplar                                 int
	// Yazma kayıt değiştiren istek sayısı (yükleme, fiş kesme, hesap açma).
	Yazma int
}

// Belge örnek HAKAN'a gelen dosya.
type Belge struct{ Ad, Mukellef, Saat string }

// Is örnek HAKAN'da başlatılan iş.
type Is struct {
	Durum  string // "", sirada, calisiyor, bitti, hata
	Mesaj  string
	Basili bool
}

type satir struct {
	No    string `json:"no"`
	Tarih string `json:"tarih"`
	Durum string `json:"durum"`
	Borc  string `json:"borc"`
	Alac  string `json:"alacak"`
}

// Luca çalışan örnek sunucu.
type Luca struct {
	Ayar Ayar

	srv *http.Server
	url string
	t   *template.Template

	mu       sync.Mutex
	acik     bool
	firma    Firma
	yil      string
	olan     Olan
	bekleyen []satir
	hazir    time.Time
	fisler   []satir
	belgeler []Belge
	is       Is
	// GorevBasla örnek HAKAN'da "Luca'ya gönder"e basılınca çağrılır.
	GorevBasla func()
}

// Baslat sunucuyu boş bir kapıda açar.
func Baslat(a Ayar) (*Luca, error) {
	if a.SatirGecikme == 0 {
		a.SatirGecikme = 1200 * time.Millisecond
	}
	l := &Luca{Ayar: a, acik: a.GirisAcik, firma: Firmalar[0], yil: "2025"}
	if a.FirmaHazir {
		l.firma, l.yil = Mukellef, Yil
	}
	l.fisler = []satir{{"000001", "01.01.2026", "Açılış", "48.500,00", "48.500,00"}}
	t, err := template.ParseFS(sayfalar, "sayfa/*.html")
	if err != nil {
		return nil, err
	}
	l.t = t
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("örnek Luca açılamadı: %w", err)
	}
	l.url = "http://" + ln.Addr().String()
	l.srv = &http.Server{Handler: l.yollar(), ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = l.srv.Serve(ln) }()
	return l, nil
}

// Kapat sunucuyu durdurur.
func (l *Luca) Kapat() { _ = l.srv.Close() }

// Adres sunucunun adresi.
func (l *Luca) Adres() string { return l.url }

// Harita örnek Luca'nın ekran haritası (helper.ParseMap okur).
func (l *Luca) Harita() []byte { return []byte(strings.ReplaceAll(harita, "{{adres}}", l.url)) }

// Olan olanların kopyası.
func (l *Luca) Olan() Olan {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.olan
}

// BelgeGeldi örnek HAKAN'a bir belge yazar.
func (l *Luca) BelgeGeldi(b Belge) {
	l.mu.Lock()
	l.belgeler = append(l.belgeler, b)
	l.mu.Unlock()
}

// Belgeler örnek HAKAN'daki belgeler.
func (l *Luca) Belgeler() []Belge {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Belge(nil), l.belgeler...)
}

// IsDurumu örnek HAKAN'daki işin durumunu yazar.
func (l *Luca) IsDurumu(durum, mesaj string) {
	l.mu.Lock()
	l.is.Durum, l.is.Mesaj = durum, mesaj
	l.mu.Unlock()
}

// FisDosyasi gösteride yüklenen dosya: iki dengeli mahsup fişi.
func FisDosyasi() (ad string, veri []byte, fis int) {
	return "ornek-fis.csv", []byte("Fiş No;Tarih;Hesap Kodu;Açıklama;Borç;Alacak\r\n" +
		"1;05.10.2026;153.01.001;Uydurma alış;1.000,00;0,00\r\n" +
		"1;05.10.2026;191.20;KDV;200,00;0,00\r\n" +
		"1;05.10.2026;320.01.001;Uydurma satıcı;0,00;1.200,00\r\n" +
		"2;12.10.2026;770.05.001;Uydurma kırtasiye;500,00;0,00\r\n" +
		"2;12.10.2026;191.20;KDV;100,00;0,00\r\n" +
		"2;12.10.2026;320.01.002;Uydurma satıcı;0,00;600,00\r\n"), 2
}

func (l *Luca) yollar() http.Handler {
	mux := http.NewServeMux()
	stil, _ := sayfalar.ReadFile("sayfa/stil.css")
	mux.HandleFunc("GET /stil.css", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = w.Write(stil)
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if l.girildi() {
			http.Redirect(w, r, "/luca", http.StatusFound)
			return
		}
		l.yaz(w, "giris.html", map[string]any{"Hata": r.URL.Query().Has("hata")})
	})
	mux.HandleFunc("POST /giris", func(w http.ResponseWriter, r *http.Request) {
		ok := r.FormValue("musteri") == MusteriNo && r.FormValue("kullanici") == Kullanici && r.FormValue("parola") == Parola
		l.mu.Lock()
		if ok {
			l.acik = true
			l.olan.Girisler++
		} else {
			l.olan.HataliGiris++
		}
		l.mu.Unlock()
		if !ok {
			http.Redirect(w, r, "/?hata", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/luca", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /cikis", func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		l.acik = false
		l.mu.Unlock()
		http.Redirect(w, r, "/", http.StatusFound)
	})
	mux.HandleFunc("GET /luca", l.oturumlu(func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		if no := r.URL.Query().Get("firma"); no != "" {
			for _, f := range Firmalar {
				if f.No == no {
					l.firma = f
				}
			}
		}
		if y := r.URL.Query().Get("yil"); y == "2025" || y == Yil {
			l.yil = y
		}
		baslik := l.firma
		if l.Ayar.FirmaYanlis {
			baslik = Firmalar[2]
		}
		d := map[string]any{"Firmalar": Firmalar, "Secili": l.firma.No, "Baslik": baslik, "Yil": l.yil, "Yillar": []string{"2025", Yil}}
		l.mu.Unlock()
		l.yaz(w, "luca.html", d)
	}))
	for _, ad := range []string{"bos", "hesap-plani", "excel-aktarim", "plan-aktarim", "fis-listesi", "mizan", "bordro"} {
		mux.HandleFunc("GET /ekran/"+ad, l.oturumlu(func(w http.ResponseWriter, _ *http.Request) {
			l.mu.Lock()
			d := map[string]any{"Fisler": append([]satir(nil), l.fisler...), "Firma": l.firma, "Yil": l.yil}
			l.mu.Unlock()
			l.yaz(w, ad+".html", d)
		}))
	}
	l.aktarimYollari(mux)
	l.raporYollari(mux)
	l.hakanYollari(mux)
	return mux
}

func (l *Luca) aktarimYollari(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/fis/yukle", l.oturumlu(func(w http.ResponseWriter, r *http.Request) {
		rows, err := l.fisOku(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		l.mu.Lock()
		l.olan.Yukleme++
		l.olan.Yazma++
		l.bekleyen, l.hazir = rows, time.Now().Add(l.Ayar.SatirGecikme)
		l.mu.Unlock()
		jsonYaz(w, true)
	}))
	mux.HandleFunc("GET /api/fis/satirlar", l.oturumlu(func(w http.ResponseWriter, _ *http.Request) {
		l.mu.Lock()
		defer l.mu.Unlock()
		jsonYaz(w, l.satirlar())
	}))
	mux.HandleFunc("POST /api/fis/pencere", l.oturumlu(func(w http.ResponseWriter, _ *http.Request) {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.olan.PencereAcma++
		n := len(l.satirlar())
		if n == 0 {
			l.olan.ErkenBasis++
		}
		jsonYaz(w, n > 0 && !l.Ayar.PencereYok)
	}))
	mux.HandleFunc("POST /api/fis/kes", l.oturumlu(func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.olan.FisKes++
		l.olan.Yazma++
		l.olan.FisTipi, l.olan.BelgeTuru = r.FormValue("tip"), r.FormValue("tur")
		if !l.Ayar.FisYok {
			for _, s := range l.satirlar() {
				s.No, s.Durum = fmt.Sprintf("%06d", len(l.fisler)+1), "Mahsup"
				l.fisler = append(l.fisler, s)
			}
		}
		l.bekleyen = nil
		jsonYaz(w, true)
	}))
	mux.HandleFunc("POST /ekran/plan-aktarim", l.oturumlu(func(w http.ResponseWriter, r *http.Request) {
		rows, err := tablo(r)
		n := max(len(rows)-1, 0)
		if err != nil || n == 0 {
			http.Error(w, "dosya okunamadı", http.StatusBadRequest)
			return
		}
		l.mu.Lock()
		l.olan.Hesaplar += n
		l.olan.Yazma++
		l.mu.Unlock()
		l.yaz(w, "plan-aktarim.html", map[string]any{"Sonuc": n})
	}))
}

// satirlar (l.mu tutulurken) listeye gelmiş satırlar.
func (l *Luca) satirlar() []satir {
	if l.bekleyen == nil || time.Now().Before(l.hazir) {
		return []satir{}
	}
	return l.bekleyen
}

func (l *Luca) fisOku(r *http.Request) ([]satir, error) {
	rows, err := tablo(r)
	if err != nil || len(rows) < 2 {
		return nil, fmt.Errorf("dosya okunamadı")
	}
	var out []satir
	topla := map[string][2]int{}
	for _, c := range rows[1:] {
		if len(c) < 6 {
			return nil, fmt.Errorf("dosyada eksik sütun var")
		}
		if _, ok := topla[c[0]]; !ok {
			out = append(out, satir{No: c[0], Tarih: c[1]})
		}
		t := topla[c[0]]
		topla[c[0]] = [2]int{t[0] + kurus(c[4]), t[1] + kurus(c[5])}
	}
	for i := range out {
		t := topla[out[i].No]
		out[i].Borc, out[i].Alac, out[i].Durum = lira(t[0]), lira(t[1]), "Dengeli"
		if t[0] != t[1] || l.Ayar.Dengesiz {
			out[i].Durum = "Dengesiz"
		}
	}
	return out, nil
}

func tablo(r *http.Request) ([][]string, error) {
	f, _, err := r.FormFile("dosya")
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	cr := csv.NewReader(io.LimitReader(f, 1<<20))
	cr.Comma, cr.FieldsPerRecord, cr.LazyQuotes = ';', -1, true
	return cr.ReadAll()
}

func kurus(s string) int {
	n, _ := strconv.Atoi(strings.NewReplacer(".", "", ",", "").Replace(strings.TrimSpace(s)))
	return n
}

func lira(k int) string {
	s := strconv.Itoa(k / 100)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return fmt.Sprintf("%s,%02d", s, k%100)
}

func (l *Luca) raporYollari(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/listele", l.oturumlu(func(w http.ResponseWriter, _ *http.Request) {
		l.mu.Lock()
		l.olan.Listeleme++
		l.mu.Unlock()
		jsonYaz(w, true)
	}))
	mux.HandleFunc("GET /api/excel/{rapor}", l.oturumlu(func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		l.olan.Excel++
		l.mu.Unlock()
		ad := "ornek-mizan.csv"
		if r.PathValue("rapor") == "bordro" {
			ad = "ornek-bordro.csv"
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+ad+`"`)
		_, _ = io.WriteString(w, "Hesap;Ad;Borç;Alacak\r\n100;Kasa;1.000,00;0,00\r\n320;Satıcılar;0,00;1.000,00\r\n")
	}))
}

// hakanYollari örnek HAKAN sayfaları: gelen belgeler ve başlatılan iş.
func (l *Luca) hakanYollari(mux *http.ServeMux) {
	mux.HandleFunc("GET /hakan/belgeler", func(w http.ResponseWriter, _ *http.Request) { l.yaz(w, "hakan-belgeler.html", nil) })
	mux.HandleFunc("GET /hakan/is", func(w http.ResponseWriter, _ *http.Request) { l.yaz(w, "hakan-is.html", Mukellef) })
	mux.HandleFunc("GET /hakan/api/belgeler", func(w http.ResponseWriter, _ *http.Request) {
		b := l.Belgeler()
		if b == nil {
			b = []Belge{}
		}
		jsonYaz(w, b)
	})
	mux.HandleFunc("GET /hakan/api/is", func(w http.ResponseWriter, _ *http.Request) {
		l.mu.Lock()
		defer l.mu.Unlock()
		jsonYaz(w, l.is)
	})
	mux.HandleFunc("POST /hakan/api/is", func(w http.ResponseWriter, _ *http.Request) {
		l.mu.Lock()
		ilk := !l.is.Basili
		if ilk {
			l.is = Is{Durum: "sirada", Basili: true}
		}
		fn := l.GorevBasla
		l.mu.Unlock()
		if ilk && fn != nil {
			fn()
		}
		jsonYaz(w, true)
	})
}

func (l *Luca) girildi() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.acik
}

func (l *Luca) oturumlu(fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !l.girildi() {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		fn(w, r)
	}
}

func (l *Luca) yaz(w http.ResponseWriter, ad string, d any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = l.t.ExecuteTemplate(w, ad, d)
}

func jsonYaz(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}
