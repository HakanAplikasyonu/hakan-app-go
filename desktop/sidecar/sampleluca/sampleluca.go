// Package sampleluca uygulamanın içindeki örnek Luca'dır (#1036). "Neler
// yapabiliyorum?" sayfasının Gösterim biçimi ve aynı senaryoların testleri bu
// sunucuda çalışır. Firma, fiş ve tutarların hepsi uydurmadır; sunucu yalnız
// bu bilgisayarı dinler (127.0.0.1) ve gösteri bitince kapanır.
//
// Ekranların sırası Luca'nın herkese açık kılavuzundaki sıradır: satırlar
// Yükle'den SONRA ve gecikmeyle gelir, alttaki Fiş Kes yalnız pencere açar,
// fişi penceredeki ikinci Fiş Kes keser, fiş Fiş Listesi'nde görünür. Öğe
// adları gerçek Luca'dan alınmadı: gerçek ekran kaydı gelince güncellenir.
package sampleluca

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

//go:embed pages
var pages embed.FS

//go:embed map.json
var mapJSON string

// Company uydurma mükellef.
type Company struct{ No, VKN, Name string }

// Companies örnek Luca'daki firmalar.
var Companies = []Company{
	{"101", "2222222222", "Deneme Kırtasiye A.Ş."},
	{"102", "1111111111", "Örnek Zeytin Gıda Ltd. Şti."},
	{"103", "3333333333", "Uydurma Nakliyat Ltd. Şti."},
}

// Taxpayer gösterinin mükellefi.
var Taxpayer = Companies[1]

// Örnek giriş bilgisi (yalnız bu sunucuda geçer).
const (
	CustomerNo = "000000"
	User       = "ornek"
	Password   = "ornek-luca"
)

// Year gösterinin dönemi.
const Year = "2026"

// Options sunucunun davranışı. Sıfır değer sağlam Luca'dır; testler bozar.
type Options struct {
	// SignedIn giriş yapılmış başlar. WrongCompany seçilen firma ne olursa
	// olsun başlıkta başka firma açılır.
	SignedIn, WrongCompany bool
	// CompanyReady gösterinin mükellefi ve dönemi seçili başlar.
	CompanyReady bool
	// RowDelay Yükle'den sonra satırların gelmesi (varsayılan 1,2 sn).
	RowDelay time.Duration
	// NoWindow alttaki Fiş Kes pencereyi açmaz; NoVoucher fiş kesilir gibi
	// görünür ama Fiş Listesi'ne düşmez; Dengesiz satırlar dengesiz gelir.
	NoWindow, NoVoucher, Unbalanced bool
	// SlowPage ana sayfanın betiği bu kadar geç gelir: öğeler görünür ama
	// henüz çalışmaz.
	SlowPage time.Duration
}

// Seen sunucuda olanlar: gösterinin ve testlerin kanıtı.
type Seen struct {
	SignIns       int
	FailedSignIns int
	// Uploads Yükle ile gelen dosya; WindowOpens alttaki Fiş Kes; Posts
	// penceredeki Fiş Kes; EarlyPresses satır gelmeden basılan Fiş Kes.
	Uploads, WindowOpens, Posts, EarlyPresses int
	VoucherType, DocumentType                 string
	Listings, Excel                           int
	Accounts                                  int
	// Writes kayıt değiştiren istek sayısı (yükleme, fiş kesme, hesap açma).
	Writes int
}

// Document örnek HAKAN'a gelen dosya.
type Document struct{ Name, Taxpayer, Time string }

// Job örnek HAKAN'da başlatılan iş.
type Job struct {
	Status  string // "", queued, running, done, failed
	Message string
	Pressed bool
}

type row struct {
	No     string `json:"no"`
	Date   string `json:"date"`
	Status string `json:"status"`
	Debit  string `json:"debit"`
	Credit string `json:"credit"`
}

// Luca çalışan örnek sunucu.
type Luca struct {
	Options Options

	srv *http.Server
	url string
	t   *template.Template

	mu        sync.Mutex
	signedIn  bool
	company   Company
	year      string
	seen      Seen
	pending   []row
	readyAt   time.Time
	vouchers  []row
	documents []Document
	job       Job
	// OnSend örnek HAKAN'da "Luca'ya gönder"e basılınca çağrılır.
	OnSend func()
}

// Start sunucuyu boş bir kapıda açar.
func Start(a Options) (*Luca, error) {
	if a.RowDelay == 0 {
		a.RowDelay = 1200 * time.Millisecond
	}
	l := &Luca{Options: a, signedIn: a.SignedIn, company: Companies[0], year: "2025"}
	if a.CompanyReady {
		l.company, l.year = Taxpayer, Year
	}
	l.vouchers = []row{{"000001", "01.01.2026", "Açılış", "48.500,00", "48.500,00"}}
	t, err := template.ParseFS(pages, "pages/*.html")
	if err != nil {
		return nil, err
	}
	l.t = t
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("örnek Luca açılamadı: %w", err)
	}
	l.url = "http://" + ln.Addr().String()
	l.srv = &http.Server{Handler: l.routes(), ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = l.srv.Serve(ln) }()
	return l, nil
}

// Close sunucuyu durdurur.
func (l *Luca) Close() { _ = l.srv.Close() }

// URL sunucunun adresi.
func (l *Luca) URL() string { return l.url }

// Map örnek Luca'nın ekran haritası (helper.ParseMap okur).
func (l *Luca) Map() []byte { return []byte(strings.ReplaceAll(mapJSON, "{{url}}", l.url)) }

// Seen olanların kopyası.
func (l *Luca) Seen() Seen {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.seen
}

// AddDocument örnek HAKAN'a bir belge yazar.
func (l *Luca) AddDocument(b Document) {
	l.mu.Lock()
	l.documents = append(l.documents, b)
	l.mu.Unlock()
}

// Documents örnek HAKAN'daki belgeler.
func (l *Luca) Documents() []Document {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Document(nil), l.documents...)
}

// SetJob örnek HAKAN'daki işin durumunu yazar.
func (l *Luca) SetJob(status, message string) {
	l.mu.Lock()
	l.job.Status, l.job.Message = status, message
	l.mu.Unlock()
}

// VoucherFile gösteride yüklenen dosya: iki dengeli mahsup fişi.
func VoucherFile() (name string, data []byte, voucher int) {
	return "ornek-fis.csv", []byte("Fiş No;Tarih;Hesap Kodu;Açıklama;Borç;Alacak\r\n" +
		"1;05.10.2026;153.01.001;Uydurma alış;1.000,00;0,00\r\n" +
		"1;05.10.2026;191.20;KDV;200,00;0,00\r\n" +
		"1;05.10.2026;320.01.001;Uydurma satıcı;0,00;1.200,00\r\n" +
		"2;12.10.2026;770.05.001;Uydurma kırtasiye;500,00;0,00\r\n" +
		"2;12.10.2026;191.20;KDV;100,00;0,00\r\n" +
		"2;12.10.2026;320.01.002;Uydurma satıcı;0,00;600,00\r\n"), 2
}

func (l *Luca) routes() http.Handler {
	mux := http.NewServeMux()
	css, _ := pages.ReadFile("pages/style.css")
	mux.HandleFunc("GET /style.css", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = w.Write(css)
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if l.isSignedIn() {
			http.Redirect(w, r, "/luca", http.StatusFound)
			return
		}
		l.render(w, "signin.html", map[string]any{"Failed": r.URL.Query().Has("failed")})
	})
	mux.HandleFunc("POST /signin", func(w http.ResponseWriter, r *http.Request) {
		ok := r.FormValue("customer") == CustomerNo && r.FormValue("user") == User && r.FormValue("password") == Password
		l.mu.Lock()
		if ok {
			l.signedIn = true
			l.seen.SignIns++
		} else {
			l.seen.FailedSignIns++
		}
		l.mu.Unlock()
		if !ok {
			http.Redirect(w, r, "/?failed", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/luca", http.StatusSeeOther)
	})
	mux.HandleFunc("GET /signout", func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		l.signedIn = false
		l.mu.Unlock()
		http.Redirect(w, r, "/", http.StatusFound)
	})
	mux.HandleFunc("GET /luca", l.requireSignIn(func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		if no := r.URL.Query().Get("company"); no != "" {
			for _, f := range Companies {
				if f.No == no {
					l.company = f
				}
			}
		}
		if y := r.URL.Query().Get("year"); y == "2025" || y == Year {
			l.year = y
		}
		header := l.company
		if l.Options.WrongCompany {
			header = Companies[2]
		}
		d := map[string]any{"Companies": Companies, "Selected": l.company.No, "Header": header, "Year": l.year, "Years": []string{"2025", Year}}
		l.mu.Unlock()
		l.render(w, "luca.html", d)
	}))
	for _, name := range []string{"empty", "accounts", "excel-import", "plan-import", "vouchers", "trial-balance", "payroll"} {
		mux.HandleFunc("GET /screen/"+name, l.requireSignIn(func(w http.ResponseWriter, _ *http.Request) {
			l.mu.Lock()
			d := map[string]any{"Vouchers": append([]row(nil), l.vouchers...), "Company": l.company, "Year": l.year}
			l.mu.Unlock()
			l.render(w, name+".html", d)
		}))
	}
	l.importRoutes(mux)
	l.reportRoutes(mux)
	l.officeRoutes(mux)
	return mux
}

func (l *Luca) importRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/vouchers/upload", l.requireSignIn(func(w http.ResponseWriter, r *http.Request) {
		rows, err := l.readVouchers(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		l.mu.Lock()
		l.seen.Uploads++
		l.seen.Writes++
		l.pending, l.readyAt = rows, time.Now().Add(l.Options.RowDelay)
		l.mu.Unlock()
		writeJSON(w, true)
	}))
	mux.HandleFunc("GET /api/vouchers/rows", l.requireSignIn(func(w http.ResponseWriter, _ *http.Request) {
		l.mu.Lock()
		defer l.mu.Unlock()
		writeJSON(w, l.rows())
	}))
	mux.HandleFunc("POST /api/vouchers/window", l.requireSignIn(func(w http.ResponseWriter, _ *http.Request) {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.seen.WindowOpens++
		n := len(l.rows())
		if n == 0 {
			l.seen.EarlyPresses++
		}
		writeJSON(w, n > 0 && !l.Options.NoWindow)
	}))
	mux.HandleFunc("POST /api/vouchers/post", l.requireSignIn(func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.seen.Posts++
		l.seen.Writes++
		l.seen.VoucherType, l.seen.DocumentType = r.FormValue("type"), r.FormValue("document")
		if !l.Options.NoVoucher {
			for _, s := range l.rows() {
				s.No, s.Status = fmt.Sprintf("%06d", len(l.vouchers)+1), "Mahsup"
				l.vouchers = append(l.vouchers, s)
			}
		}
		l.pending = nil
		writeJSON(w, true)
	}))
	mux.HandleFunc("POST /screen/plan-import", l.requireSignIn(func(w http.ResponseWriter, r *http.Request) {
		rows, err := readTable(r)
		n := max(len(rows)-1, 0)
		if err != nil || n == 0 {
			http.Error(w, "dosya okunamadı", http.StatusBadRequest)
			return
		}
		l.mu.Lock()
		l.seen.Accounts += n
		l.seen.Writes++
		l.mu.Unlock()
		l.render(w, "plan-import.html", map[string]any{"Result": n})
	}))
}

// rows (l.mu tutulurken) listeye gelmiş satırlar.
func (l *Luca) rows() []row {
	if l.pending == nil || time.Now().Before(l.readyAt) {
		return []row{}
	}
	return l.pending
}

func (l *Luca) readVouchers(r *http.Request) ([]row, error) {
	rows, err := readTable(r)
	if err != nil || len(rows) < 2 {
		return nil, fmt.Errorf("dosya okunamadı")
	}
	var out []row
	sums := map[string][2]int{}
	for _, c := range rows[1:] {
		if len(c) < 6 {
			return nil, fmt.Errorf("dosyada eksik sütun var")
		}
		if _, ok := sums[c[0]]; !ok {
			out = append(out, row{No: c[0], Date: c[1]})
		}
		t := sums[c[0]]
		sums[c[0]] = [2]int{t[0] + parseMinor(c[4]), t[1] + parseMinor(c[5])}
	}
	for i := range out {
		t := sums[out[i].No]
		out[i].Debit, out[i].Credit, out[i].Status = formatMinor(t[0]), formatMinor(t[1]), "Dengeli"
		if t[0] != t[1] || l.Options.Unbalanced {
			out[i].Status = "Dengesiz"
		}
	}
	return out, nil
}

func readTable(r *http.Request) ([][]string, error) {
	f, _, err := r.FormFile("file")
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	cr := csv.NewReader(io.LimitReader(f, 1<<20))
	cr.Comma, cr.FieldsPerRecord, cr.LazyQuotes = ';', -1, true
	return cr.ReadAll()
}

func parseMinor(s string) int {
	n, _ := strconv.Atoi(strings.NewReplacer(".", "", ",", "").Replace(strings.TrimSpace(s)))
	return n
}

func formatMinor(k int) string {
	s := strconv.Itoa(k / 100)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return fmt.Sprintf("%s,%02d", s, k%100)
}

func (l *Luca) reportRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/list", l.requireSignIn(func(w http.ResponseWriter, _ *http.Request) {
		l.mu.Lock()
		l.seen.Listings++
		l.mu.Unlock()
		writeJSON(w, true)
	}))
	mux.HandleFunc("GET /api/excel/{report}", l.requireSignIn(func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		l.seen.Excel++
		l.mu.Unlock()
		name := "ornek-mizan.csv"
		if r.PathValue("report") == "payroll" {
			name = "ornek-bordro.csv"
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		_, _ = io.WriteString(w, "Hesap;Ad;Borç;Alacak\r\n100;Kasa;1.000,00;0,00\r\n320;Satıcılar;0,00;1.000,00\r\n")
	}))
}

// officeRoutes örnek HAKAN sayfaları: gelen belgeler ve başlatılan iş.
func (l *Luca) officeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /office/documents", func(w http.ResponseWriter, _ *http.Request) { l.render(w, "office-documents.html", nil) })
	mux.HandleFunc("GET /office/job", func(w http.ResponseWriter, _ *http.Request) { l.render(w, "office-job.html", Taxpayer) })
	mux.HandleFunc("GET /office/api/documents", func(w http.ResponseWriter, _ *http.Request) {
		b := l.Documents()
		if b == nil {
			b = []Document{}
		}
		writeJSON(w, b)
	})
	mux.HandleFunc("GET /office/api/job", func(w http.ResponseWriter, _ *http.Request) {
		l.mu.Lock()
		defer l.mu.Unlock()
		writeJSON(w, l.job)
	})
	mux.HandleFunc("POST /office/api/job", func(w http.ResponseWriter, _ *http.Request) {
		l.mu.Lock()
		first := !l.job.Pressed
		if first {
			l.job = Job{Status: "queued", Pressed: true}
		}
		fn := l.OnSend
		l.mu.Unlock()
		if first && fn != nil {
			fn()
		}
		writeJSON(w, true)
	})
}

func (l *Luca) isSignedIn() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.signedIn
}

func (l *Luca) requireSignIn(fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !l.isSignedIn() {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		fn(w, r)
	}
}

func (l *Luca) render(w http.ResponseWriter, name string, d any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if name == "luca.html" && l.Options.SlowPage > 0 {
		// Sayfanın gövdesi hemen, betiği gecikmeyle gelir: öğeler görünür
		// ama henüz çalışmaz (yavaş bağlantıdaki gerçek sayfa gibi).
		var buf strings.Builder
		_ = l.t.ExecuteTemplate(&buf, name, d)
		head, tail, _ := strings.Cut(buf.String(), "<script>")
		_, _ = io.WriteString(w, head)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		time.Sleep(l.Options.SlowPage)
		_, _ = io.WriteString(w, "<script>"+tail)
		return
	}
	_ = l.t.ExecuteTemplate(w, name, d)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}
