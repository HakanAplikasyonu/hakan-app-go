package legislation

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Sentetik fihrist (testdata): gerçek sayfanın yapısı, uydurma başlıklar.
// Ağa çıkılmaz.
func fixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/fihrist-20261211.html")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

var day11 = time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)

func TestParseFixture(t *testing.T) {
	items := Parse(fixture(t), day11, false, DefaultBaseURL)
	type row struct {
		kind, title, url string
		tags             []string
	}
	want := []row{
		{"CUMHURBAŞKANI KARARLARI", "Örnek İli, Örnek İlçesinde Bulunan Bazı Yerlerde Arazi Toplulaştırması Yapılması Hakkında Karar (Karar Sayısı: 1)",
			"https://www.resmigazete.gov.tr/eskiler/2026/12/20261211-1.pdf", nil},
		{"CUMHURBAŞKANI KARARLARI", "Yatırımlarda Devlet Yardımları Hakkında Kararda Değişiklik Yapılmasına İlişkin Karar ile Teşvik Uygulamaları",
			"https://www.resmigazete.gov.tr/eskiler/2026/12/20261211-2.pdf", []string{"Teşvik"}},
		{"YÖNETMELİKLER", "Örnek Üniversitesi Lisansüstü Eğitim ve Öğretim Yönetmeliği",
			"https://www.resmigazete.gov.tr/eskiler/2026/12/20261211-3.htm", nil},
		{"YÖNETMELİKLER", "Sosyal Sigorta İşlemleri Yönetmeliğinde Değişiklik Yapılmasına Dair Yönetmelik",
			"https://www.resmigazete.gov.tr/eskiler/2026/12/20261211-4.htm", []string{"SGK"}},
		{"YÖNETMELİKLER", "Gümrük Yönetmeliğinde Değişiklik Yapılmasına Dair Yönetmelik",
			"https://www.resmigazete.gov.tr/eskiler/2026/12/20261211-5.htm", []string{"Gümrük"}},
		{"TEBLİĞLER", "Katma Değer Vergisi Genel Uygulama Tebliğinde Değişiklik Yapılmasına Dair Tebliğ (Seri No: 99)",
			"https://www.resmigazete.gov.tr/eskiler/2026/12/20261211-6.htm", []string{"KDV"}},
		{"TEBLİĞLER", "Vergi Usul Kanunu Genel Tebliği (Sıra No: 999) & Elektronik Defter Uygulamaları",
			"https://www.resmigazete.gov.tr/eskiler/2026/12/20261211-7.htm", []string{"Vergi", "e-Defter"}},
		{"TEBLİĞLER", "Maliyet Muhasebesi Sistemi Uygulama Genel Tebliği",
			"https://www.resmigazete.gov.tr/eskiler/2026/12/20261211-8.pdf", []string{"Muhasebe"}},
		{"ANAYASA MAHKEMESİ KARARLARI", "Anayasa Mahkemesinin E: 2026/1, K: 2026/2 Sayılı Kararı",
			"https://www.resmigazete.gov.tr/eskiler/2026/12/20261211-9.htm", nil},
	}
	if len(items) != len(want) {
		for _, it := range items {
			t.Logf("%s | %s | %s | %v", it.Kind, it.Title, it.URL, it.Tags)
		}
		t.Fatalf("items = %d, want %d (notices, duplicates and foreign links are left out)", len(items), len(want))
	}
	for i, w := range want {
		it := items[i]
		if it.Kind != w.kind || it.Title != w.title || it.URL != w.url || !reflect.DeepEqual(it.Tags, w.tags) {
			t.Errorf("item %d = %q %q %q %v, want %q %q %q %v", i, it.Kind, it.Title, it.URL, it.Tags, w.kind, w.title, w.url, w.tags)
		}
		if it.Position != i+1 || !it.Date.Equal(day11) || it.Repeated {
			t.Errorf("item %d: position %d date %v repeated %v", i, it.Position, it.Date, it.Repeated)
		}
		if it.Relevant() != (w.tags != nil) {
			t.Errorf("item %d relevant = %v", i, it.Relevant())
		}
	}
	if items[0].Section != "YÜRÜTME VE İDARE BÖLÜMÜ" || items[8].Section != "YARGI BÖLÜMÜ" {
		t.Errorf("sections: %q, %q", items[0].Section, items[8].Section)
	}
}

func TestParseEmptyAndStale(t *testing.T) {
	if got := Parse([]byte("<html><body>Bakım çalışması</body></html>"), day11, false, DefaultBaseURL); len(got) != 0 {
		t.Fatalf("empty page: %v", got)
	}
	if !ForDay(fixture(t), day11) {
		t.Fatal("the fixture is the 11 December issue")
	}
	if ForDay(fixture(t), day11.AddDate(0, 0, 1)) {
		t.Fatal("the 11 December page is not the 12 December issue")
	}
}

func TestTags(t *testing.T) {
	cases := map[string][]string{
		"Damga Vergisi Kanunu Genel Tebliği":                                  {"Damga vergisi"},
		"Gelir Vergisi Kanunu ile Kurumlar Vergisi Kanununda Değişiklik":      {"Gelir vergisi", "Kurumlar vergisi"},
		"Özel Tüketim Vergisi (II) Sayılı Liste":                              {"ÖTV"},
		"Asgari Ücret Tespit Komisyonu Kararı":                                {"Asgari ücret"},
		"Elektronik Fatura Uygulamasına İlişkin Tebliğ":                       {"e-Fatura"},
		"İHRACAT REJİMİ KARARI":                                               {"İhracat"},
		"Harçlar Kanunu Genel Tebliği":                                        {"Harçlar"},
		"Hazine ve Maliye Bakanlığı Tebliği":                                  {"Hazine ve Maliye"},
		"Maliyet Hesaplama Esasları Hakkında Yönetmelik":                      nil,
		"Kamu Kurumları Arasında Taşınır Devri":                               nil,
		"Türk Ticaret Kanunu Kapsamında Anonim Şirketlerin Genel Kurulları":   {"Ticaret"},
		"Spor Kulüpleri Hakkında Yönetmelik (eprim ile ilgisi olmayan metin)": nil,
	}
	for title, want := range cases {
		if got := Tags(title); !reflect.DeepEqual(got, want) {
			t.Errorf("Tags(%q) = %v, want %v", title, got, want)
		}
	}
}

func TestClientIndex(t *testing.T) {
	page := fixture(t)
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.RequestURI())
		if !strings.HasPrefix(r.UserAgent(), "Mozilla/5.0 (compatible; MevzuatAkisi") {
			t.Errorf("user agent %q", r.UserAgent())
		}
		switch r.URL.Path {
		case "/fihrist":
			http.Redirect(w, r, "/", http.StatusFound) // mükerrer yok
		case "/", "/11.12.2026":
			_, _ = w.Write(page)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := Client{HTTP: srv.Client(), BaseURL: srv.URL}
	ctx := context.Background()
	if b, err := c.Index(ctx, day11, false, false); err != nil || !ForDay(b, day11) {
		t.Fatalf("past day: %v", err)
	}
	if _, err := c.Index(ctx, day11, true, false); err != nil {
		t.Fatalf("today: %v", err)
	}
	if _, err := c.Index(ctx, day11, false, true); !errors.Is(err, ErrNoIssue) {
		t.Fatalf("no mükerrer issue: %v", err)
	}
	if _, err := c.Index(ctx, day11.AddDate(0, 0, -1), false, false); !errors.Is(err, ErrNoIssue) {
		t.Fatalf("missing day: %v", err)
	}
	want := []string{"/11.12.2026", "/", "/fihrist?tarih=2026-12-11&mukerrer=1", "/10.12.2026"}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("paths %v, want %v", paths, want)
	}
}

func TestTidySummary(t *testing.T) {
	if got := tidySummary("  **Not:** <b>KDV</b>\n\n oranları   hakkında.  "); got != "Not: KDV oranları hakkında." {
		t.Fatalf("tidy: %q", got)
	}
	// The three labeled lines are kept (any order in, fixed order out;
	// bullets, bold and extra lines dropped).
	reply := "Tabii, işte not:\n\n- **Ne değişti:** KDV iade  belgeleri sadeleşti.\n" +
		"* Kimi ilgilendirir: KDV iadesi alan mükellefler.\n" +
		"NE YAPMALI: Sonraki başvuruda yeni listeye bakın.\nNe değişti: tekrar"
	want := "Kimi ilgilendirir: KDV iadesi alan mükellefler.\nNe değişti: KDV iade belgeleri sadeleşti.\n" +
		"Ne yapmalı: Sonraki başvuruda yeni listeye bakın."
	if got := tidySummary(reply); got != want {
		t.Fatalf("structured: %q", got)
	}
	// One label alone is not a structure: one paragraph.
	if got := tidySummary("Ne değişti: KDV.\nBaşka bir cümle."); got != "Ne değişti: KDV. Başka bir cümle." {
		t.Fatalf("single label: %q", got)
	}
	// Each line is clipped.
	if got := tidySummary("Kimi ilgilendirir: " + strings.Repeat("a", 400) + "\nNe değişti: b"); len([]rune(got)) > 300 {
		t.Fatalf("clip: %d", len([]rune(got)))
	}
}

func TestFilterFromQuery(t *testing.T) {
	f, msg := filterFromQuery(url.Values{"q": {"  kdv iade "}, "category": {"sgk"}, "status": {"pending"},
		"from": {"2026-12-01"}, "to": {"2026-12-11"}, "filter": {"all"}})
	if msg != "" || f.RelevantOnly || f.Search != "kdv iade" || f.Category != "sgk" || f.Status != "pending" ||
		f.From.Format("2006-01-02") != "2026-12-01" || f.To.Day() != 11 {
		t.Fatalf("filter: %+v %q", f, msg)
	}
	if f, msg := filterFromQuery(url.Values{}); msg != "" || !f.RelevantOnly || f.Status != "" || !f.From.IsZero() {
		t.Fatalf("default: %+v %q", f, msg)
	}
	for _, bad := range []url.Values{
		{"filter": {"x"}}, {"category": {"yok"}}, {"status": {"read"}}, {"from": {"11.12.2026"}},
		{"from": {"2026-12-11"}, "to": {"2026-12-01"}},
	} {
		if _, msg := filterFromQuery(bad); msg == "" {
			t.Errorf("accepted %v", bad)
		}
	}
	if got := likePattern(" 100%_a\\b "); got != `100\%\_a\\b` {
		t.Fatalf("likePattern: %q", got)
	}
}
