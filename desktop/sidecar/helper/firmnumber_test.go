package helper

// Firma numarasıyla seçim (#1031, 7). Sahte Luca, uydurma değerler.

import (
	"context"
	"path/filepath"
	"testing"
)

func firmBoxHelper(t *testing.T, fl *fakeLuca, st *LocalState) *Helper {
	t.Helper()
	fl.mu.Lock()
	fl.firmBox = true
	fl.firms = map[string]string{"9999999999": "BASKA FIRMA A.Ş.", "1111111111": "ORNEK FIRMA"}
	fl.current = "9999999999"
	fl.mu.Unlock()
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	h.Map.Company.Select = "#firma-kutu"
	h.Firms = st
	ctx := testCtx(t)
	autoUser(ctx, t, h, events, nil)
	startSession(ctx, t, h)
	return h
}

// Numara doğrulanan ilk seçimden öğrenilir; firmanın adı Luca'da değişse de
// mükellef numarayla bulunur.
func TestFirmByLearnedNumber(t *testing.T) {
	st, err := LoadLocalState(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fl := newFakeLuca(t)
	h := firmBoxHelper(t, fl, st)
	ctx := testCtx(t)
	target := FirmTarget{TaxID: "1111111111", Title: "Örnek Firma Ltd. Şti."}
	if _, err := h.VerifyFirm(ctx, target); err != nil {
		t.Fatal(err)
	}
	if got := st.FirmNumber("1111111111"); got != "1111111111" {
		t.Fatalf("öğrenilen numara = %q", got)
	}
	// Ad tanınmaz hale geldi; başka firma seçili.
	fl.mu.Lock()
	fl.firms["1111111111"] = "YENI UNVAN HOLDING"
	fl.current = "9999999999"
	fl.mu.Unlock()
	if err := h.withOp(ctx, func(ctx context.Context) error { return h.openScreen(ctx, "/", nil, "#firma-kutu") }); err != nil {
		t.Fatal(err)
	}
	info, err := h.VerifyFirm(ctx, target)
	if err != nil || !info.Switched || info.VKN != "1111111111" {
		t.Fatalf("numarayla seçilmeli: %+v %v", info, err)
	}
	// Kayıt uygulama yeniden açılınca da durur.
	again, err := LoadLocalState(filepath.Dir(st.path))
	if err != nil || again.FirmNumber("1111111111") == "" {
		t.Fatalf("numara saklanmalı: %v", err)
	}
}

// Numara başka firmayı açıyorsa hiçbir şey kabul edilmez, numara unutulur.
func TestFirmNumberNeverTrustedAlone(t *testing.T) {
	st, err := LoadLocalState(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetFirmNumber("2222222222", "1111111111"); err != nil {
		t.Fatal(err)
	}
	fl := newFakeLuca(t)
	h := firmBoxHelper(t, fl, st)
	if _, err := h.VerifyFirm(testCtx(t), FirmTarget{TaxID: "2222222222", Title: "Üçüncü Firma"}); err == nil {
		t.Fatal("başlıktaki kimlik tutmadan firma kabul edilmemeli")
	}
	if got := st.FirmNumber("2222222222"); got != "" {
		t.Fatalf("yanlış numara unutulmalı: %q", got)
	}
}
