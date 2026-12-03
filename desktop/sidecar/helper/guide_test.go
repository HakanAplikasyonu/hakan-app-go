package helper

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Kontrol biçiminde basılabilen öğeler sayılıdır; haritadaki bütün diğer
// düğmeler ve bilinmeyen öğeler yalnız gösterilir.
func TestKontrolBasisKurali(t *testing.T) {
	s := &Show{Mode: ShowCheck}
	for _, f := range []string{"import.open.menu", "luca.open.menu", "import.open_button", "exports.payroll.list_button"} {
		if err := s.allowed(ActPress, f); err != nil {
			t.Errorf("%s basılabilmeli", f)
		}
	}
	for _, f := range []string{"import.upload_button", "plan_import.upload_button", "import.after_upload.open_button",
		"import.after_upload.button", "import.after_upload.row_detail", "exports.trial_balance.excel_button", "logout.button",
		"session.login.submit", "popups", "", "#sil", "#bilinmeyen"} {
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

func TestKilavuzGorevAlmaz(t *testing.T) {
	r := &Runner{current: &CurrentTask{}}
	if err := r.HoldForGuide(true); !errors.Is(err, ErrBusy) {
		t.Errorf("görev çalışırken denetim açıldı: %v", err)
	}
	r.current = nil
	if err := r.HoldForGuide(true); err != nil || !r.guideHeld() {
		t.Errorf("%v", err)
	}
}

// yayindakiHarita sunucunun gönderdiği gerçek Luca tanımı.
func yayindakiHarita(t *testing.T) *Map {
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
func TestKontrolGercekTanimda(t *testing.T) {
	m := yayindakiHarita(t)
	h := &Helper{Map: m}
	s := &Show{Mode: ShowCheck}
	if m.Import.AfterUpload.Known() {
		t.Error("ikinci Fiş Kes penceresi tanınmadan adım otomatik olmamalı")
	}
	var acar []string
	for _, sc := range m.tourScreens() {
		if sc.name != "accounts" && !sc.known() {
			t.Errorf("%s ekranı tanımlı olmalı", sc.name)
		}
		for _, f := range selectorsOf(sc.part) {
			field := h.fieldOf(f[1])
			if s.allowed(ActPress, field) == nil {
				acar = append(acar, field)
			}
			for _, yasak := range []string{"fis-kes", "Fiş Kes", "Yükle", "Rapor", "Yedekle", "Dökümü", "kaydetBtn", "guvenli_cikis", "Sil"} {
				if strings.Contains(f[1], yasak) && s.allowed(ActPress, field) == nil {
					t.Errorf("%s (%s) basılabilir görünüyor", field, f[1])
				}
			}
		}
	}
	if len(acar) != 1 || acar[0] != "import.open_button" {
		t.Errorf("basılabilenler %v, beklenen yalnız import.open_button", acar)
	}
}

// Eski tanım iki Fiş Kes'i tek düğme sanıyordu (revizyon 8): adım elle kalır.
func TestTekFisKesTanimiElleKalir(t *testing.T) {
	m := yayindakiHarita(t)
	m.Import.AfterUpload = &AfterUploadMap{Ready: "#frm3 >> #fis-kes-btn", Button: "#frm3 >> #fis-kes-btn",
		Selects: []SelectStep{{Selector: "[data-hakan-todo='fis-tipi']", Param: "fis_tipi", Optional: true}}}
	if m.Import.AfterUpload.Known() {
		t.Error("tek Fiş Kes düğmesi otomatik basılacak sayıldı")
	}
}

// Aynı düğme hem "aç" hem "yükle" diye yazılmışsa basılmaz.
func TestCakisanSeciciBasilmaz(t *testing.T) {
	m := yayindakiHarita(t)
	m.Import.OpenButton = "#frm3 >> button:text('Yükle')"
	if f := (&Helper{Map: m}).fieldOf(m.Import.OpenButton); (&Show{Mode: ShowCheck}).allowed(ActPress, f) == nil {
		t.Errorf("çakışan seçici basılabilir: %s", f)
	}
}
