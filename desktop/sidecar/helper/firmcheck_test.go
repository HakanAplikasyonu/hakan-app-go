package helper

// Şema 3 (beta.12) uçtan uca: Luca'ya yazmadan önce ana sayfa başlığından
// firma VKN/TCKN'si ve dönem doğrulanır; tutmazsa ya da başlık okunamazsa
// yardımcı hiçbir şey yüklemez. Firma adı onaylanmamışsa tahmin etmez,
// FIRM_CHOICE_NEEDED ile durur ve okuduğu adları HAKAN'a gönderir.
// Sahte Luca, uydurma değerler.

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// bulkTask tek dosyalı aktarım görevi (dosya fakeAPI'de).
func bulkTask(api *fakeAPI, uuid string, period *string, label string) Task {
	data := []byte("banka-dosyasi-" + uuid)
	sum := sha256.Sum256(data)
	if api.files == nil {
		api.files = map[string][]byte{}
	}
	api.files["/v1/tenant/agent-tasks/"+uuid+"/files/f1/content"] = data
	return Task{
		UUID: uuid, Kind: KindBulkExport, Status: StatusQueued, Approved: true, Period: period,
		Taxpayer: Taxpayer{Title: "Zeytin Gıda Ltd. Şti.", TaxID: "1234567890", LucaLabel: label},
		Files: []TaskFile{{UUID: "f1", Sequence: 1, Name: "banka_2026-10_1.xlsx", SHA256: hex.EncodeToString(sum[:]),
			Luca: map[string]string{"fis_tipi": "mahsup"}, Status: "pending",
			Documents: []TaskDocument{{DocumentKey: "bank:1", DocumentNo: "B1", DocumentDate: "2026-10-03"}}}},
	}
}

func uploadsOf(fl *fakeLuca) int {
	fl.mu.Lock()
	defer fl.mu.Unlock()
	return len(fl.uploads)
}

// runStopped görevi çalıştırır; hiçbir dosya yüklenmeden code ile bitmeli.
func runStopped(t *testing.T, fl *fakeLuca, h *Helper, task Task, events chan Event, code string) TaskResult {
	t.Helper()
	ctx := testCtx(t)
	api := &fakeAPI{}
	api.tasks = []Task{bulkTask(api, task.UUID, task.Period, task.Taxpayer.LucaLabel)}
	r, _ := newTestRunner(t, h, api, events)
	autoUser(ctx, t, h, events, nil)
	r.RunOnce(ctx)
	var res TaskResult
	lastBody(t, api, "/"+task.UUID+"/result", &res)
	if res.Outcome != OutcomeFailed || res.ErrorCode != code {
		t.Fatalf("sonuç = %+v, want %s", res, code)
	}
	if n := uploadsOf(fl); n != 0 {
		t.Fatalf("doğrulanamayan firmaya %d dosya yüklendi", n)
	}
	if p := api.postsTo("/files/f1/result"); len(p) != 0 {
		t.Fatalf("dosya sonucu gönderilmemeli: %+v", p)
	}
	return res
}

// Başlıktaki Vergi No mükellefinki değil → FIRM_MISMATCH, yükleme yok;
// iletide Luca'daki ve HAKAN'daki kimlik.
func TestRunnerStopsWhenHeaderTaxIDDiffers(t *testing.T) {
	fl := newFakeLuca(t)
	fl.current = "1234567890"
	fl.headerID = "1111111111"
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	p := "2026-10"
	res := runStopped(t, fl, h, Task{UUID: "task-vkn", Period: &p}, events, CodeFirmMismatch)
	if !strings.Contains(res.ErrorMessage, "Luca'da Vergi No 1111111111, HAKAN'da 1234567890") {
		t.Fatalf("ileti = %q", res.ErrorMessage)
	}
}

// Luca'da açık dönem görevin dönemini kapsamıyor → PERIOD_MISMATCH.
func TestRunnerStopsWhenPeriodDiffers(t *testing.T) {
	fl := newFakeLuca(t)
	fl.current = "1234567890"
	fl.headerPeriod = "01/01/2025-31/12/2025"
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	p := "2026-10"
	res := runStopped(t, fl, h, Task{UUID: "task-donem", Period: &p}, events, CodePeriodMismatch)
	if !strings.Contains(res.ErrorMessage, "01.01.2025–31.12.2025") || !strings.Contains(res.ErrorMessage, "10.2026") {
		t.Fatalf("ileti = %q", res.ErrorMessage)
	}
}

// Başlık yoksa firma doğrulanamaz: eski VKN öğesi tutsa da yazılmaz.
func TestRunnerStopsWithoutHeader(t *testing.T) {
	fl := newFakeLuca(t)
	fl.current = "1234567890"
	fl.noHeader = true
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	p := "2026-10"
	runStopped(t, fl, h, Task{UUID: "task-baslik", Period: &p}, events, CodeFirmUnverified)
}

// Seçim kutusunda yalnız adlar var: onaylı ad yokken tahmin edilmez,
// FIRM_CHOICE_NEEDED ve adlar HAKAN'a gider; ofis adı onaylayınca aynı kutudan
// o firma seçilir, başlıktan doğrulanır ve dosya yüklenir.
func TestRunnerFirmChoiceThenLabel(t *testing.T) {
	fl := newFakeLuca(t)
	fl.firmBox = true
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	h.Map.Company.Select = "#firma-kutu"
	ctx := testCtx(t)
	p := "2026-10"
	api := &fakeAPI{}
	first := bulkTask(api, "task-sec", &p, "")
	// Ünvan yok: ünvanla tek aday aranmaz (firmauto_test.go), seçim sorulur.
	first.Taxpayer.Title = ""
	api.tasks = []Task{first}
	r, _ := newTestRunner(t, h, api, events)
	autoUser(ctx, t, h, events, nil)
	r.RunOnce(ctx)

	var res TaskResult
	lastBody(t, api, "/task-sec/result", &res)
	if res.Outcome != OutcomeFailed || res.ErrorCode != CodeFirmChoice {
		t.Fatalf("sonuç = %+v", res)
	}
	var sent LucaCompanies
	lastBody(t, api, LucaCompaniesPath, &sent)
	if sent.AgentUUID != "ajan-1" || strings.Join(sent.Names, "|") != "Zeytin Gıda Ltd. Şti.|Başka Firma A.Ş." {
		t.Fatalf("gönderilen adlar = %+v", sent)
	}
	fl.mu.Lock()
	current := fl.current
	fl.mu.Unlock()
	if current != "9999999999" || uploadsOf(fl) != 0 {
		t.Fatalf("tahminle firma seçilmemeli: %s, %d yükleme", current, uploadsOf(fl))
	}

	// Ofis "Luca'daki hangi firma?" sorusunu yanıtladı.
	api.mu.Lock()
	api.tasks = []Task{bulkTask(api, "task-sec-2", &p, "Zeytin Gıda Ltd. Şti.")}
	api.mu.Unlock()
	r.RunOnce(ctx)
	lastBody(t, api, "/task-sec-2/result", &res)
	if res.Outcome != OutcomeDone {
		t.Fatalf("onaylı adla sonuç = %+v", res)
	}
	fl.mu.Lock()
	current = fl.current
	fl.mu.Unlock()
	if current != "1234567890" || uploadsOf(fl) != 1 {
		t.Fatalf("firma = %s, %d yükleme", current, uploadsOf(fl))
	}
	// Adlar değişmediyse yeniden gönderilmez.
	if n := len(api.postsTo(LucaCompaniesPath)); n != 1 {
		t.Fatalf("adlar %d kez gönderildi", n)
	}
}
