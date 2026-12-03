package helper

// Şema 3 firma ve dönem doğrulaması (header.go). Değerler uydurmadır:
// ORNEK FIRMA, 1111111111, 22222222222.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseLucaHeader(t *testing.T) {
	h, ok := ParseLucaHeader("Menü  Şu an ORNEK FIRMA LTD. ŞTİ. şirketinin 01/01/2026-31/12/2026 döneminde çalışıyorsunuz! TC Kimlik No:  Vergi No: 1111111111  Çıkış")
	if !ok {
		t.Fatal("başlık okunamadı")
	}
	if h.Company != "ORNEK FIRMA LTD. ŞTİ." || h.VKN != "1111111111" || h.TCKN != "" {
		t.Fatalf("başlık = %+v", h)
	}
	if h.Start.Format("2006-01-02") != "2026-01-01" || h.End.Format("2006-01-02") != "2026-12-31" {
		t.Fatalf("dönem = %s", h.PeriodText())
	}
	if !h.Has("1111111111") || h.Has("1111111112") || h.Has("") {
		t.Fatal("VKN karşılaştırması")
	}

	// Şahıs firması: TC Kimlik No dolu, Vergi No boş; büyük/küçük harf ve
	// satır sonları farklı.
	h, ok = ParseLucaHeader("ŞU AN ORNEK FIRMA şirketinin\n01.07.2026 - 31.12.2026 döneminde çalışıyorsunuz!\nT.C. Kimlik No: 22222222222 Vergi No:")
	if !ok || h.TCKN != "22222222222" || h.VKN != "" || !h.Has("22222222222") {
		t.Fatalf("şahıs başlığı = %+v %v", h, ok)
	}
	if h.IDs() != "TC Kimlik No 22222222222" {
		t.Fatalf("kimlikler = %q", h.IDs())
	}

	// Luca ana sayfası (frm3 musteriBilgileri.do): başlık tablosunun yazısı;
	// ünvan, dönem ve numara ayrı kırmızı span olduğundan innerText'te satır
	// sonu ve çift boşluk olabilir.
	for _, text := range []string{
		"Şu an ORNEK FIRMA şirketinin 01/01/2026-31/12/2026 döneminde çalışıyorsunuz! Vergi No: 1111111111",
		"SEÇİLİ MÜŞTERİ ve DÖNEM BİLGİLERİ\nŞu an \nORNEK FIRMA\n şirketinin \n01/01/2026-31/12/2026\n döneminde çalışıyorsunuz!  Vergi No: \n1111111111\n",
	} {
		h, ok = ParseLucaHeader(text)
		if !ok || h.Company != "ORNEK FIRMA" || h.VKN != "1111111111" || h.TCKN != "" ||
			h.Start.Format("2006-01-02") != "2026-01-01" || h.End.Format("2006-01-02") != "2026-12-31" {
			t.Fatalf("ana sayfa başlığı %q = %+v %v", text, h, ok)
		}
	}

	for _, bad := range []string{
		"", "Hoş geldiniz", "Şu an ORNEK şirketinin 31/12/2026-01/01/2026 döneminde çalışıyorsunuz!",
		"Şu an ORNEK şirketinin 2026 döneminde çalışıyorsunuz!",
	} {
		if _, ok := ParseLucaHeader(bad); ok {
			t.Errorf("%q başlık sayılmamalı", bad)
		}
	}
}

func TestCheckHeader(t *testing.T) {
	h, _ := ParseLucaHeader("Şu an ORNEK FIRMA şirketinin 01/01/2026-31/12/2026 döneminde çalışıyorsunuz! TC Kimlik No: Vergi No: 1111111111")

	if err := CheckHeader(h, "1111111111", "2026-10", []TaskDocument{{DocumentDate: "2026-10-03"}, {DocumentDate: ""}}); err != nil {
		t.Fatalf("tutan başlık: %v", err)
	}

	// VKN eşleşmez → FIRM_MISMATCH; iletide iki kimlik.
	err := CheckHeader(h, "3333333333", "2026-10", nil)
	var fe *FirmMismatchError
	if !errors.Is(err, ErrCompanyMismatch) || !errors.As(err, &fe) || fe.Luca != "Vergi No 1111111111" || fe.Hakan != "3333333333" {
		t.Fatalf("VKN tutmazsa = %v", err)
	}
	if code, msg := errCode(err, &Helper{}); code != CodeFirmMismatch || !strings.Contains(msg, "Luca'da Vergi No 1111111111, HAKAN'da 3333333333") {
		t.Fatalf("ileti = %s %q", code, msg)
	}

	// Görevin dönemi Luca'daki dönemin dışında → PERIOD_MISMATCH.
	err = CheckHeader(h, "1111111111", "2025-12", nil)
	if !errors.Is(err, ErrPeriodMismatch) {
		t.Fatalf("dönem dışı görev = %v", err)
	}
	if code, msg := errCode(err, &Helper{}); code != CodePeriodMismatch || !strings.Contains(msg, "12.2025") || !strings.Contains(msg, "01.01.2026–31.12.2026") {
		t.Fatalf("dönem iletisi = %s %q", code, msg)
	}

	// Bir fişin tarihi dönem dışında → dur; iletide fiş tarihi ve numarası.
	err = CheckHeader(h, "1111111111", "2026-12", []TaskDocument{{DocumentNo: "ABC1", DocumentDate: "2026-12-30"}, {DocumentNo: "ABC2", DocumentDate: "2027-01-02"}})
	var pe *PeriodMismatchError
	if !errors.As(err, &pe) || pe.Date != "02.01.2027" || pe.DocNo != "ABC2" {
		t.Fatalf("dönem dışı fiş = %v", err)
	}
	if _, msg := errCode(err, &Helper{}); !strings.Contains(msg, "02.01.2027 tarihli fiş (ABC2)") {
		t.Fatalf("fiş iletisi = %q", msg)
	}
	if err := CheckHeader(h, "1111111111", "", []TaskDocument{{DocumentDate: "bozuk"}}); !errors.Is(err, ErrPeriodMismatch) {
		t.Fatalf("okunamayan fiş tarihi = %v", err)
	}
}

func TestErrCodeFirmChoiceAndUnverified(t *testing.T) {
	code, msg := errCode(&CompanyChoiceError{}, &Helper{})
	if code != CodeFirmChoice || !strings.Contains(msg, "Luca'daki hangi firma?") {
		t.Fatalf("seçim gerekli = %s %q", code, msg)
	}
	code, msg = errCode(&CompanyChoiceError{Label: "ORNEK FIRMA"}, &Helper{})
	if code != CodeFirmChoice || !strings.Contains(msg, `"ORNEK FIRMA"`) {
		t.Fatalf("kayıtlı ad yok = %s %q", code, msg)
	}
	code, msg = errCode(ErrHeaderUnread, &Helper{})
	if code != CodeFirmUnverified || !strings.Contains(msg, "hiçbir şey yazılmadı") {
		t.Fatalf("başlık yok = %s %q", code, msg)
	}
}

func TestPickCompanyOption(t *testing.T) {
	opts := []string{"BASKA FIRMA A.Ş.", "ORNEK FIRMA LTD. ŞTİ.", "ORNEK FIRMA SUBE", "UCUNCU 1111111111"}
	if i := pickCompanyOption(opts, "1111111111", "ORNEK FIRMA LTD. ŞTİ."); i != 3 {
		t.Errorf("VKN'si geçen seçenek önce: %d", i)
	}
	if i := pickCompanyOption(opts, "2222222222", "ornek  firma ltd. şti."); i != 1 {
		t.Errorf("onaylı ad (büyük/küçük harf, boşluk farkı): %d", i)
	}
	// Ad yoksa ya da tutmuyorsa tahmin yok.
	if i := pickCompanyOption(opts, "2222222222", ""); i != -1 {
		t.Errorf("ad yokken seçim yapılmamalı: %d", i)
	}
	if i := pickCompanyOption(opts, "2222222222", "ORNEK"); i != -1 {
		t.Errorf("benzer ada göre seçim yapılmamalı: %d", i)
	}
	names := cleanCompanyNames(append(opts, "ornek firma ltd. şti.", "  ", "33333333333"))
	if strings.Join(names, "|") != "BASKA FIRMA A.Ş.|ORNEK FIRMA LTD. ŞTİ.|ORNEK FIRMA SUBE|UCUNCU" {
		t.Errorf("adlar = %q", names)
	}
}

// Luca uygulaması dışındaki sayfada (uygulamada sunucuya sorulur) başlık aynı
// kökenli çerçevenin içinden okunur; firma seçim kutusunun
// adları okunur ve sırayla seçilir.
func TestReadHeaderInFrameAndSelectOption(t *testing.T) {
	fl := newFakeLuca(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/kopru/ana.do", func(w http.ResponseWriter, r *http.Request) {
		htmlPage(w, `<iframe id="frm1" src="/kopru/ust.do"></iframe>`)
	})
	mux.HandleFunc("/kopru/ust.do", func(w http.ResponseWriter, r *http.Request) {
		htmlPage(w, `<script>window.degisti=0</script><div>Şu an ORNEK FIRMA şirketinin 01/01/2026-31/12/2026 döneminde çalışıyorsunuz! TC Kimlik No: Vergi No: 1111111111</div>`+
			`<select name="SirketCombo" onchange="window.degisti++"><option value="7">BASKA FIRMA 3333333333</option><option value="8" selected>ORNEK FIRMA</option></select>`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	h := newTestHelper(t, fl, make(chan Event, 64))
	if err := h.Open(); err != nil {
		t.Fatal(err)
	}
	userNavigate(t, h, srv.URL+"/kopru/ana.do")
	ctx := testCtx(t)
	hdr, err := h.ReadHeader(ctx, true)
	if err != nil || hdr.VKN != "1111111111" || hdr.Company != "ORNEK FIRMA" {
		t.Fatalf("çerçevedeki başlık = %+v, %v", hdr, err)
	}
	err = h.withOp(ctx, func(ctx context.Context) error {
		opts, found, err := readOptions(ctx, "#frm1 >> select[name='SirketCombo']")
		if err != nil || !found || len(opts) != 2 || opts[1] != "ORNEK FIRMA" {
			t.Fatalf("seçenekler = %q %v %v", opts, found, err)
		}
		if names := cleanCompanyNames(opts); strings.Join(names, "|") != "BASKA FIRMA|ORNEK FIRMA" {
			t.Errorf("adlarda VKN kalmamalı: %q", names)
		}
		if _, found, _ := readOptions(ctx, "#yok"); found {
			t.Error("olmayan kutu bulundu")
		}
		if res, err := selectOptionAt(ctx, "#frm1 >> select[name='SirketCombo']", 1); err != nil || res != "same" {
			t.Errorf("zaten seçili = %q %v", res, err)
		}
		if res, err := selectOptionAt(ctx, "#frm1 >> select[name='SirketCombo']", 0); err != nil || res != "ok" {
			t.Errorf("seçim = %q %v", res, err)
		}
		if res, _ := selectOptionAt(ctx, "#frm1 >> select[name='SirketCombo']", 5); res != "none" {
			t.Errorf("olmayan sıra = %q", res)
		}
		if txt, _ := textOf(ctx, "#frm1 >> select[name='SirketCombo']"); txt == nil || *txt != "BASKA FIRMA 3333333333" {
			t.Errorf("seçimden sonra = %v", txt)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Başlık olmayan sayfada beklemeden ErrHeaderUnread.
	userNavigate(t, h, fl.srv.URL+"/firmalar")
	start := time.Now()
	if _, err := h.ReadHeader(ctx, false); !errors.Is(err, ErrHeaderUnread) {
		t.Fatalf("başlıksız sayfa = %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("wait=false iken beklenmemeli")
	}
}
