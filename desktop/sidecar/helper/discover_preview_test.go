package helper

// "Bu ekranı kaydet" önizlemesi ve aynı ekran uyarısı (tarayıcısız birim
// testleri): önizleme değer içermez, parmak izi aynı ekranı tanır, farklı
// ekranı karıştırmaz; tanıtma hataları sade Türkçedir.

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func previewScreen(url, title string) Screen {
	raw := rawCapture{
		URL: url, Title: title,
		Frames: []rawFrame{{Path: "0", URL: url, Accessible: true}, {Path: "0.0", Parent: "0", Name: "icerik", URL: "https://web.luca.com.tr/Luca/icerik.do?id=987654321", Accessible: true}},
		Elements: []rawElement{
			{ScreenElement: ScreenElement{Frame: "0.0", Tag: "input", Type: "text", ID: "vkn", Name: "vkn", Placeholder: "VKN 1234567890"}},
			{ScreenElement: ScreenElement{Frame: "0.0", Tag: "button", ID: "listele", Text: "Listele"}, Prio: 1},
		},
		Labels: []ScreenLabel{{Frame: "0.0", Tag: "h2", Text: "Mizan 2026 · Zeytin Gıda 1234567890"}},
	}
	sc := sanitizeCapture("mizan", raw, time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC))
	sc.fp = screenFingerprint(sc)
	return sc
}

func TestDiscoveryPreviewHasNoValues(t *testing.T) {
	sc := previewScreen("https://web.luca.com.tr/Luca/mizan.do;jsessionid=ABC123?firma=1234567890&donem=2026-11#ust", "Mizan · 1234567890")
	p := discoveryPreview(SiteLuca, "mizan", sc, map[string]Screen{})
	if p.Step != "mizan" || p.StepTitle != "Mizan raporu" {
		t.Fatalf("madde = %+v", p)
	}
	if p.URLPath != "web.luca.com.tr/Luca/mizan.do" {
		t.Fatalf("adres yolu yalnız alan adı + yol olmalı: %q", p.URLPath)
	}
	if p.Recapture || p.DuplicateOf != "" || p.Warning != "" {
		t.Fatalf("ilk kayıt uyarısız olmalı: %+v", p)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"1234567890", "firma=", "donem", "jsessionid", "ABC123", "2026-11", "#ust", "?"} {
		if strings.Contains(string(raw), bad) {
			t.Fatalf("önizlemede %q var: %s", bad, raw)
		}
	}
	if !strings.Contains(p.ScreenTitle, "Mizan") || !strings.Contains(p.Heading, "Mizan") {
		t.Fatalf("başlık ve başlık yazısı görünmeli: %+v", p)
	}
}

func TestDiscoveryFingerprintMatch(t *testing.T) {
	trialBalance := previewScreen("https://web.luca.com.tr/Luca/ana.do", "LUCA")
	// Aynı ekran: kayıt zamanı ve maskelenen sayılar izi değiştirmez.
	again := previewScreen("https://web.luca.com.tr/Luca/ana.do?firma=555", "LUCA")
	again.CapturedAt = trialBalance.CapturedAt.Add(time.Hour)
	again.fp = screenFingerprint(again)
	if again.fp != trialBalance.fp {
		t.Fatal("aynı ekranın iki okuması aynı parmak izini vermeli")
	}
	// Aynı adres ve başlık, başka çerçeve yolu: başka ekran.
	other := trialBalance
	other.Frames = append([]ScreenFrame{}, trialBalance.Frames...)
	other.Frames[1].Path, other.Frames[1].URLPath = "0.1", "web.luca.com.tr/Luca/bordro.do"
	other.fp = screenFingerprint(other)
	if other.fp == trialBalance.fp {
		t.Fatal("farklı çerçeve yolu farklı parmak izi vermeli")
	}
	// Aynı adres, başka form alanı kümesi: başka ekran.
	skel := trialBalance
	skel.Elements = append([]ScreenElement{}, trialBalance.Elements...)
	skel.Elements[0].Name = "unvan"
	skel.fp = screenFingerprint(skel)
	if skel.fp == trialBalance.fp {
		t.Fatal("farklı form alanları farklı parmak izi vermeli")
	}
	// Başka menü yolu: başka ekran.
	menu := trialBalance
	menu.MenuPath = []string{"Muhasebe", "Hesap Planı"}
	if screenFingerprint(menu) == trialBalance.fp {
		t.Fatal("farklı menü yolu farklı parmak izi vermeli")
	}
	// Grid satırları, düğmeler ve öğe sırası izi değiştirmez (aynı grid'i
	// gösteren yanlış kayıt tekrar uyarısına düşer).
	grid := trialBalance
	grid.Elements = append([]ScreenElement{}, trialBalance.Elements...)
	grid.Elements[1].ID = "excel"
	grid.Elements = append(grid.Elements, ScreenElement{Frame: "0.0", Tag: "input", Type: "checkbox", Name: "sec", inGrid: true})
	grid.Grids = []ScreenGrid{{Frame: "0.0", Rows: 500, SampleRows: 3}}
	if screenFingerprint(grid) != trialBalance.fp {
		t.Fatal("grid satırı ve düğme farkı izi değiştirmemeli")
	}

	screens := map[string]Screen{"company": trialBalance}
	// Aynı ekran başka maddeye: uyarı + hangi madde.
	p := discoveryPreview(SiteLuca, "mizan", again, screens)
	if p.DuplicateOf != "company" || p.DuplicateTitle != "Firma ve dönem seçimi" {
		t.Fatalf("eşleşme = %+v", p)
	}
	want := "Bu ekran \"Firma ve dönem seçimi\" olarak zaten kaydedildi; Luca'da doğru ekrana geçtiğinizden emin olun."
	if p.Warning != want {
		t.Fatalf("uyarı = %q", p.Warning)
	}
	// Aynı maddeye yeniden kayıt: uyarı yok, "Yeniden kaydet".
	p = discoveryPreview(SiteLuca, "company", again, screens)
	if !p.Recapture || p.DuplicateOf != "" || p.Warning != "" {
		t.Fatalf("yeniden kayıt = %+v", p)
	}
	// Farklı ekran: eşleşme yok.
	p = discoveryPreview(SiteLuca, "mizan", other, screens)
	if p.DuplicateOf != "" || p.Warning != "" {
		t.Fatalf("farklı ekran eşleşmemeli: %+v", p)
	}
	// SGK'da site adı SGK.
	if w := duplicateWarning(SiteSGK, "Giriş sayfası"); !strings.Contains(w, "SGK'da doğru ekrana") {
		t.Fatalf("SGK uyarısı = %q", w)
	}
}

// Önizlenen ekran "Kaydet"le aynen saklanır; eski ya da yanlış önizleme
// kaydedilmez; tanıtma kapalıyken önizleme yok.
func TestDiscoveryCaptureWithPreviewToken(t *testing.T) {
	r := quietRunner(t, &fakeAPI{})
	if _, err := r.PreviewDiscovery(t.Context(), "home"); !errors.Is(err, ErrDiscoveryOff) {
		t.Fatalf("tanıtma kapalıyken: %v", err)
	}
	sc := previewScreen("https://web.luca.com.tr/Luca/ana.do", "LUCA")
	r.mu.Lock()
	r.disc = &discovery{active: true, site: SiteLuca, screens: map[string]Screen{}}
	r.disc.pending = &pendingCapture{token: "t1", step: "home", sc: sc, at: time.Now()}
	r.mu.Unlock()

	if _, err := r.CaptureDiscovery(t.Context(), "home", "yanlis"); !errors.Is(err, ErrPreviewStale) {
		t.Fatalf("yanlış önizleme: %v", err)
	}
	row, err := r.CaptureDiscovery(t.Context(), "home", "t1")
	if err != nil || !row.Captured || row.URLPath != "web.luca.com.tr/Luca/ana.do" {
		t.Fatalf("kayıt = %+v, %v", row, err)
	}
	if _, err := r.CaptureDiscovery(t.Context(), "home", "t1"); !errors.Is(err, ErrPreviewStale) {
		t.Fatalf("önizleme bir kez kaydedilir: %v", err)
	}
	// Süresi geçmiş önizleme.
	r.mu.Lock()
	r.disc.pending = &pendingCapture{token: "t2", step: "company", sc: sc, at: time.Now().Add(-previewTTL - time.Second)}
	r.mu.Unlock()
	if _, err := r.CaptureDiscovery(t.Context(), "company", "t2"); !errors.Is(err, ErrPreviewStale) {
		t.Fatalf("eski önizleme: %v", err)
	}
	if _, err := r.PreviewDiscovery(t.Context(), "olmayan"); !errors.Is(err, ErrUnknownStep) {
		t.Fatalf("bilinmeyen madde: %v", err)
	}
}

// Tanıtma hataları sade Türkçe: teknik neden kullanıcı metnine girmez,
// yalnızca günlük ayrıntısında görünür.
func TestDiscoveryErrorTexts(t *testing.T) {
	cause := errors.New("cdp: -32000 Cannot find context with specified id")
	err := withCause(ErrScreenUnreadable, cause)
	if !errors.Is(err, ErrScreenUnreadable) || !errors.Is(err, cause) {
		t.Fatal("hata türü tanınmalı")
	}
	if strings.Contains(err.Error(), "cdp") || strings.Contains(err.Error(), "32000") {
		t.Fatalf("kullanıcı metninde teknik neden: %q", err.Error())
	}
	if d := ErrorDetail(err); !strings.Contains(d, "-32000") || !strings.HasPrefix(d, ErrScreenUnreadable.Error()) {
		t.Fatalf("günlük ayrıntısı = %q", d)
	}
	if withCause(ErrScreenUnreadable, nil) != ErrScreenUnreadable {
		t.Fatal("neden yoksa sade hata")
	}
	for _, e := range []error{ErrScreenUnreadable, ErrUnknownStep, ErrPreviewStale, ErrNoTask, ErrNotLuca, ErrNotSGK} {
		if codeLike.MatchString(e.Error()) || strings.ContainsAny(e.Error(), "{}[]_") {
			t.Fatalf("teknik metin: %q", e.Error())
		}
	}
	if m := discoveryOpenMessage(errors.New("exec: \"chrome\": executable file not found in $PATH")); strings.Contains(m, "exec") || strings.Contains(m, "PATH") || !strings.Contains(m, "Bitir") {
		t.Fatalf("tarayıcı açılamadı metni = %q", m)
	}
	if discoveryOpenMessage(ErrNoBrowser) != msgNoBrowser {
		t.Fatal("tarayıcı yoksa mevcut metin")
	}
}
