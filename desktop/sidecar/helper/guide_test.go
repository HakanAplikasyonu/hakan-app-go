package helper

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Kontrol biçiminde basılabilen öğeler sayılıdır; haritadaki bütün diğer
// düğmeler ve bilinmeyen öğeler yalnız gösterilir.
func TestCheckPressRule(t *testing.T) {
	s := &Show{Mode: ShowCheck}
	for _, f := range []string{"import.open.menu", "luca.open.menu", "import.open_button", "exports.payroll.list_button", "session.login.submit"} {
		if err := s.allowed(ActPress, f); err != nil {
			t.Errorf("%s basılabilmeli", f)
		}
	}
	for _, f := range []string{"import.upload_button", "plan_import.upload_button", "import.after_upload.open_button",
		"import.after_upload.button", "import.after_upload.row_detail", "import.after_upload.select_all_button", "import.after_upload.cut_button", "exports.trial_balance.excel_button", "logout.button",
		"popups", "", "#sil", "#bilinmeyen"} {
		if err := s.allowed(ActPress, f); !errors.Is(err, ErrShowOnly) {
			t.Errorf("%q gerçek Luca'da basılmamalı", f)
		}
	}
	for _, k := range []string{ActFill, ActChoose, ActFile} {
		if s.allowed(k, "import.open_button") == nil {
			t.Errorf("%s gerçek Luca'da yapılmamalı", k)
		}
	}
	m, err := DefaultLucaMap()
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range TourKeys(m) {
		kind, f, _ := strings.Cut(k, ":")
		if kind == ActPress && s.allowed(kind, f) == nil && !safePress(f) {
			t.Errorf("izinli olmayan basış: %s", f)
		}
	}
}

func TestGuideTakesNoTask(t *testing.T) {
	r := &Runner{current: &CurrentTask{}}
	if err := r.HoldForGuide(true); !errors.Is(err, ErrBusy) {
		t.Errorf("görev çalışırken denetim açıldı: %v", err)
	}
	r.current = nil
	if err := r.HoldForGuide(true); err != nil || !r.guideHeld() {
		t.Errorf("%v", err)
	}
}

// publishedMap sunucunun gönderdiği gerçek Luca tanımı.
func publishedMap(t *testing.T) *Map {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "backend", "internal", "modules", "agenttasks", "helpermaps", "luca.json"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := ParseMap(data)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// Gerçek Luca tanımıyla Kontrol biçimi: ekranları açar, Yükle, Fiş Kes, Rapor,
// Fiş Yedekle ve Güvenli Çıkış'a hiçbir koşulda basmaz.
func TestCheckUsesPublishedMap(t *testing.T) {
	m := publishedMap(t)
	h := &Helper{Map: m}
	s := &Show{Mode: ShowCheck}
	// Revision 12: penceresiz Fiş Kes adımı tanımlı; işaret kutusu ve İşlem
	// Takip öğesi bilinmiyor (yer tutucu), adım onlarsız da çalışır.
	au := m.Import.AfterUpload
	if !au.Known() || realSel(au.Checkbox) || realSel(au.Outcome) {
		t.Errorf("after_upload = %+v", au)
	}
	var opens []string
	for _, sc := range m.tourScreens() {
		if sc.name != "accounts" && !sc.known() {
			t.Errorf("%s ekranı tanımlı olmalı", sc.name)
		}
		for _, f := range selectorsOf(sc.part) {
			field := h.fieldOf(f[1])
			if s.allowed(ActPress, field) == nil {
				opens = append(opens, field)
			}
			for _, forbidden := range []string{"fis-kes", "Fiş Kes", "Yükle", "Rapor", "Yedekle", "Dökümü", "kaydetBtn", "guvenli_cikis", "Sil"} {
				if strings.Contains(f[1], forbidden) && s.allowed(ActPress, field) == nil {
					t.Errorf("%s (%s) basılabilir görünüyor", field, f[1])
				}
			}
		}
	}
	if len(opens) != 1 || opens[0] != "import.open_button" {
		t.Errorf("basılabilenler %v, beklenen yalnız import.open_button", opens)
	}
}

// Tümünü Seç ile Fiş Kes aynı düğme diye yazılmışsa adım elle kalır.
func TestSinglePostDefinitionStaysManual(t *testing.T) {
	m := publishedMap(t)
	au := *m.Import.AfterUpload
	au.SelectAllButton = au.CutButton
	if au.Known() {
		t.Error("tek düğme otomatik basılacak sayıldı")
	}
}

// Aynı düğme hem "aç" hem "yükle" diye yazılmışsa basılmaz.
func TestAmbiguousSelectorNotPressed(t *testing.T) {
	m := publishedMap(t)
	m.Import.OpenButton = "#frm3 >> button:text('Yükle')"
	if f := (&Helper{Map: m}).fieldOf(m.Import.OpenButton); (&Show{Mode: ShowCheck}).allowed(ActPress, f) == nil {
		t.Errorf("çakışan seçici basılabilir: %s", f)
	}
}

// #1079: aynı öğeyi iki alan kullanınca adım, yapılan işin adını alır. Ekranın
// hazır işareti dönem alanıyla, firma adı firma seçimiyle aynı öğedir.
func TestStepNameFollowsTheAction(t *testing.T) {
	m := publishedMap(t)
	h := &Helper{Map: m}
	tb := m.Exports.TrialBalance
	if tb.Ready != tb.Fields[0].Selector || m.Company.Select != m.Company.CurrentTitle {
		t.Fatal("tanım değişti: bu test ortak öğeleri sınar")
	}
	for _, c := range []struct{ kind, sel, want string }{
		{ActSee, tb.Ready, "exports.trial_balance.ready"},
		{ActFill, tb.Fields[0].Selector, "exports.trial_balance.fields"},
		{ActChoose, tb.Selects[0].Selector, "exports.trial_balance.selects"},
		{ActSee, m.Company.CurrentTitle, "company.current_title"},
		{ActChoose, m.Company.Select, "company.select"},
		{ActPress, m.Import.UploadButton, "import.upload_button"},
		{ActSee, "#haritada-yok", "#haritada-yok"},
	} {
		if got := h.nameOf(c.kind, c.sel); got != c.want {
			t.Errorf("%s %s: %s, beklenen %s", c.kind, c.sel, got, c.want)
		}
	}
	// Basış izni ada değil, öğenin kayıt değiştiren alanına bakar.
	m.Import.OpenButton = m.Import.UploadButton
	h = &Helper{Map: m}
	if (&Show{Mode: ShowCheck}).allowed(ActPress, h.fieldOf(m.Import.OpenButton)) == nil {
		t.Error("ortak öğe basılabilir sayıldı")
	}
}

// #1079: başlık ve vergi numarası aynı öğedir; turda tek satır olur. Ekranın
// hazır işareti yeniden gösterilmez.
func TestTourShowsAnElementOnce(t *testing.T) {
	m := publishedMap(t)
	if m.Company.Header != m.Company.CurrentVKN {
		t.Fatal("tanım değişti: bu test ortak öğeyi sınar")
	}
	for _, sc := range m.tourScreens() {
		seen := map[string]string{}
		for _, it := range sc.items() {
			id := actKind(it.field) + "|" + it.sel
			if first, ok := seen[id]; ok {
				t.Errorf("%s ve %s aynı adımı iki kez gösteriyor", first, it.field)
			}
			seen[id] = it.field
			if it.sel == sc.ready {
				t.Errorf("%s: hazır işareti ikinci kez gösteriliyor", it.field)
			}
			// Pilot denemesinde "henüz tanıtılmadı" çıkan ekranlar. Fiş aktarımı
			// ve hesap planı aktarımının sonuç alanları bilerek yer tutucudur.
			if sc.name != "import" && sc.name != "plan_import" && !realSel(it.sel) {
				t.Errorf("%s henüz tanıtılmamış görünüyor (%s)", it.field, it.sel)
			}
		}
	}
	var company tourScreen
	for _, sc := range m.tourScreens() {
		if sc.name == "company" {
			company = sc
		}
	}
	n := 0
	for _, it := range company.items() {
		if it.sel == m.Company.Header {
			n++
		}
	}
	if n != 1 {
		t.Errorf("vergi numarası %d satır, beklenen 1", n)
	}
}

// #1079: olmayan her adım günlüğe yazılır; vergi numarası ve tutar maskelidir.
func TestStoppedStepIsLogged(t *testing.T) {
	var buf bytes.Buffer
	old := stepLogger
	stepLogger = func() *slog.Logger { return slog.New(slog.NewTextHandler(&buf, nil)) }
	defer func() { stepLogger = old }()
	h := &Helper{}
	h.emitStep(StepEvent{Key: "see:fis_export.ready", Title: "Fiş listesi ekranı geldi", State: StepDone, Target: "#frm3 >> form"})
	h.emitStep(StepEvent{Key: "see:fis_export.ready", Title: "Fiş listesi ekranı geldi", State: StepSkipped, Target: "#frm3 >> form"})
	if buf.Len() != 0 {
		t.Errorf("olan adım günlüğe yazıldı: %s", buf.String())
	}
	h.emitStep(StepEvent{Key: "see:fis_export.ready", Title: "Fiş listesi ekranı geldi", State: StepStopped, Target: "#frm3 >> form[name='x']",
		Expect: "Vergi No: 1234567890", Saw: "ÖRNEK LTD 10000000146 borç 1.250,75 TL ornek@ornek.com.tr"})
	line := buf.String()
	for _, want := range []string{"level=WARN", "adım olmadı", "see:fis_export.ready", "Fiş listesi ekranı geldi", "#frm3 >> form[name='x']"} {
		if !strings.Contains(line, want) {
			t.Errorf("günlükte %q yok: %s", want, line)
		}
	}
	for _, leak := range []string{"1234567890", "10000000146", "1.250,75", "ornek@ornek.com.tr"} {
		if strings.Contains(line, leak) {
			t.Errorf("günlüğe gerçek veri sızdı (%s): %s", leak, line)
		}
	}
	if n := strings.Count(line, "\n"); n != 1 {
		t.Errorf("%d satır yazıldı, beklenen 1", n)
	}
}
