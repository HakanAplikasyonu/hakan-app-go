package helper

// Firma otomatik seçimi: onaylı Luca adı yokken mükellefin ünvanına uyan
// TEK aday seçilir, başlıktaki VKN/TCKN yine doğrulanır; tutarsa Luca adı
// sonuçla sunucuya gider (luca_label). Birden çok aday → FIRM_CHOICE_NEEDED,
// hiç aday yok → FIRM_NOT_IN_LUCA. Sahte Luca, uydurma değerler.

import (
	"errors"
	"strings"
	"testing"
)

// firmTask ORNEK FIRMA (1111111111) için tek dosyalı aktarım görevi.
func firmTask(api *fakeAPI, uuid, title, taxID, label string) Task {
	p := "2026-10"
	tk := bulkTask(api, uuid, &p, label)
	tk.Taxpayer = Taxpayer{Title: title, TaxID: taxID, LucaLabel: label}
	return tk
}

// runFirm görevi çalıştırır ve sonucunu döner.
func runFirm(t *testing.T, fl *fakeLuca, firms map[string]string, task func(api *fakeAPI) Task) (TaskResult, *fakeAPI) {
	t.Helper()
	fl.mu.Lock()
	fl.firmBox = true
	fl.firms = firms
	fl.current = "9999999999"
	fl.mu.Unlock()
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	h.Map.Company.Select = "#firma-kutu"
	ctx := testCtx(t)
	api := &fakeAPI{}
	tk := task(api)
	api.tasks = []Task{tk}
	r, _ := newTestRunner(t, h, api, events)
	autoUser(ctx, t, h, events, nil)
	r.RunOnce(ctx)
	var res TaskResult
	lastBody(t, api, "/"+tk.UUID+"/result", &res)
	return res, api
}

// Tek aday: seçilir, VKN doğrulanır, dosya yüklenir; Luca adı öğrenilir.
func TestRunnerPicksSingleFirmByTitle(t *testing.T) {
	fl := newFakeLuca(t)
	res, api := runFirm(t, fl, map[string]string{"9999999999": "BASKA FIRMA A.Ş.", "1111111111": "ORNEK FIRMA"},
		func(api *fakeAPI) Task {
			return firmTask(api, "task-tek", "Örnek Firma Tekstil Tic. Ltd. Şti.", "1111111111", "")
		})
	if res.Outcome != OutcomeDone || res.LucaLabel != "ORNEK FIRMA" {
		t.Fatalf("sonuç = %+v", res)
	}
	fl.mu.Lock()
	current := fl.current
	fl.mu.Unlock()
	if current != "1111111111" || uploadsOf(fl) != 1 {
		t.Fatalf("firma = %s, %d yükleme", current, uploadsOf(fl))
	}
	var sent LucaCompanies
	lastBody(t, api, LucaCompaniesPath, &sent)
	if strings.Join(sent.Names, "|") != "ORNEK FIRMA|BASKA FIRMA A.Ş." {
		t.Fatalf("gönderilen adlar = %+v", sent.Names)
	}
}

// Ad tutuyor ama Luca'daki firmanın VKN'si başka: FIRM_MISMATCH, hiçbir şey
// yazılmaz, ad öğrenilmez.
func TestRunnerTitleMatchWrongTaxIDWritesNothing(t *testing.T) {
	fl := newFakeLuca(t)
	res, _ := runFirm(t, fl, map[string]string{"9999999999": "BASKA FIRMA A.Ş.", "2222222222": "ORNEK FIRMA"},
		func(api *fakeAPI) Task {
			return firmTask(api, "task-vkn-baska", "ORNEK FIRMA A.Ş.", "1111111111", "")
		})
	if res.Outcome != OutcomeFailed || res.ErrorCode != CodeFirmMismatch || res.LucaLabel != "" {
		t.Fatalf("sonuç = %+v", res)
	}
	if n := uploadsOf(fl); n != 0 {
		t.Fatalf("VKN tutmayan firmaya %d dosya yüklendi", n)
	}
}

// Birden çok aday: tahmin yok, FIRM_CHOICE_NEEDED.
func TestRunnerSeveralFirmCandidatesNeedChoice(t *testing.T) {
	fl := newFakeLuca(t)
	res, _ := runFirm(t, fl, map[string]string{"9999999999": "BASKA FIRMA A.Ş.", "1111111111": "ORNEK FIRMA", "2222222222": "ORNEK FIRMA TEKSTIL"},
		func(api *fakeAPI) Task {
			return firmTask(api, "task-cok", "Örnek Firma Tekstil A.Ş.", "1111111111", "")
		})
	if res.Outcome != OutcomeFailed || res.ErrorCode != CodeFirmChoice || res.LucaLabel != "" {
		t.Fatalf("sonuç = %+v", res)
	}
	fl.mu.Lock()
	current := fl.current
	fl.mu.Unlock()
	if current != "9999999999" || uploadsOf(fl) != 0 {
		t.Fatalf("tahminle firma seçilmemeli: %s, %d yükleme", current, uploadsOf(fl))
	}
}

// Hiç aday yok: FIRM_NOT_IN_LUCA, okunan adlar HAKAN'a gider.
func TestRunnerFirmNotInLuca(t *testing.T) {
	fl := newFakeLuca(t)
	res, api := runFirm(t, fl, map[string]string{"9999999999": "BASKA FIRMA A.Ş."},
		func(api *fakeAPI) Task {
			return firmTask(api, "task-yok", "ORNEK FIRMA A.Ş.", "1111111111", "")
		})
	if res.Outcome != OutcomeFailed || res.ErrorCode != CodeFirmNotInLuca || !strings.Contains(res.ErrorMessage, "Luca kayıtlarında görünmüyor") {
		t.Fatalf("sonuç = %+v", res)
	}
	var sent LucaCompanies
	lastBody(t, api, LucaCompaniesPath, &sent)
	if strings.Join(sent.Names, "|") != "BASKA FIRMA A.Ş." || uploadsOf(fl) != 0 {
		t.Fatalf("adlar = %+v, %d yükleme", sent.Names, uploadsOf(fl))
	}
}

// Öğrenilen ad sonraki görevde doğrudan kullanılır (ünvan aranmaz).
func TestRunnerUsesLearnedLabel(t *testing.T) {
	fl := newFakeLuca(t)
	res, _ := runFirm(t, fl, map[string]string{"9999999999": "BASKA FIRMA A.Ş.", "1111111111": "ORNEK FIRMA", "2222222222": "ORNEK FIRMA TEKSTIL"},
		func(api *fakeAPI) Task {
			return firmTask(api, "task-ogrenilen", "Örnek Firma Tekstil A.Ş.", "1111111111", "ORNEK FIRMA")
		})
	if res.Outcome != OutcomeDone || res.LucaLabel != "" || uploadsOf(fl) != 1 {
		t.Fatalf("sonuç = %+v, %d yükleme", res, uploadsOf(fl))
	}
}

func TestFirmTitleMatching(t *testing.T) {
	opts := []string{"BASKA FIRMA A.Ş.", "ORNEK FIRMA", "Örnek Firma Tekstil", "0042 - ORNEKCI LTD"}
	cases := []struct {
		title string
		want  []int
	}{
		{"ÖRNEK FİRMA TİC. VE SAN. LTD. ŞTİ.", []int{1}},
		{"örnek firma tekstil a.ş.", []int{1, 2}},
		{"Ornekci Ltd. Şti.", []int{3}},
		{"Yok Firma", nil},
		{"", nil},
	}
	for _, c := range cases {
		got := titleCandidates(opts, c.title)
		if len(got) != len(c.want) {
			t.Errorf("%q: %v, want %v", c.title, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%q: %v, want %v", c.title, got, c.want)
			}
		}
	}
	code, msg := errCode(&FirmNotInLucaError{Title: "ORNEK FIRMA"}, &Helper{})
	if code != CodeFirmNotInLuca || !strings.Contains(msg, "Luca'ya hiçbir şey yazılmadı") || !errors.Is(&FirmNotInLucaError{}, ErrFirmNotInLuca) {
		t.Fatalf("aday yok = %s %q", code, msg)
	}
}
