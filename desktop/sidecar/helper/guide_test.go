package helper

import (
	"errors"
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
