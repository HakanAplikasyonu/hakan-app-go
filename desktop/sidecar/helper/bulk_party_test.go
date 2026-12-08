package helper

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// bulkPartyTask yeni carisi olan toplu aktarım görevi: alınırken yalnız
// banka dosyası var, faturalar cari adımını bekliyor.
func bulkPartyTask(bank []byte) Task {
	sum := sha256.Sum256(bank)
	return Task{
		UUID: "task-bulk", Kind: KindBulkExport, Status: StatusQueued, Approved: true,
		Taxpayer: Taxpayer{Title: "Zeytin Gıda Ltd. Şti.", TaxID: "1234567890"},
		Files: []TaskFile{
			{UUID: "f1", Sequence: 1, Name: "banka_2026-10_1.xlsx", SHA256: hex.EncodeToString(sum[:]), Luca: map[string]string{"fis_tipi": "mahsup"}, Status: "pending"},
		},
		Counterparties: []TaskCounterparty{
			{TaxID: "1111111111", Title: "Var Olan Tedarikçi", MainCode: "320", Status: "pending"},
			{TaxID: "2222222222", Title: "Yeni Tedarikçi Çay Ltd. Şti.", MainCode: "320", Status: "pending"},
		},
	}
}

// Toplu aktarımın ilk adımı cari adımıdır: yeni cariler Luca hesap planında
// aranır, olmayan açılır, sonuç sunucuya bildirilir; sunucunun o an kurduğu
// fatura dosyası banka dosyasının ardından yüklenir.
func TestBulkExportRunsPartyStepFirst(t *testing.T) {
	fl := newFakeLuca(t)
	fl.current = "1234567890"
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	ctx := testCtx(t)
	bank, invoices := []byte("banka-dosyasi"), []byte("gelen-fatura-dosyasi")
	sum := sha256.Sum256(invoices)
	api := &fakeAPI{
		tasks: []Task{bulkPartyTask(bank)},
		partyFiles: []TaskFile{
			{UUID: "f2", Sequence: 2, Name: "gelen_fatura_2026-10_1.xlsx", SHA256: hex.EncodeToString(sum[:]), Luca: map[string]string{"fis_tipi": "mahsup"}, Status: "pending"},
		},
		files: map[string][]byte{
			"/v1/tenant/agent-tasks/task-bulk/files/f1/content": bank,
			"/v1/tenant/agent-tasks/task-bulk/files/f2/content": invoices,
		},
	}
	r, _ := newTestRunner(t, h, api, events)
	autoUser(ctx, t, h, events, nil)
	r.RunOnce(ctx)

	api.mu.Lock()
	claims, steps := api.claims, api.partySteps
	api.mu.Unlock()
	if len(claims) == 0 || claims[0]["cari_step"] != true {
		t.Fatalf("görev alınırken cari_step bildirilmeli: %+v", claims)
	}
	if len(steps) != 1 || steps[0].AgentUUID != "ajan-1" {
		t.Fatalf("cari adımı bir kez bildirilmeli: %+v", steps)
	}
	got := map[string]CounterpartyResult{}
	for _, c := range steps[0].Counterparties {
		got[c.TaxID] = c
	}
	if c := got["1111111111"]; c.Status != PartyFound || c.AccountCode != "320.01.E10" {
		t.Fatalf("var olan cari = %+v", c)
	}
	if c := got["2222222222"]; c.Status != PartyCreated || c.AccountCode != "320.01.E11" {
		t.Fatalf("yeni cari = %+v", c)
	}
	fl.mu.Lock()
	planCSV, up := fl.planCSV, fl.uploads
	fl.mu.Unlock()
	if !strings.Contains(planCSV, "320.01.E11;Yeni Tedarikçi Çay Ltd. Şti.;2222222222") || strings.Contains(planCSV, "1111111111") {
		t.Fatalf("hesap planı dosyası: %q", planCSV)
	}
	if len(up) != 2 || up[0].Name != "banka_2026-10_1.xlsx" || up[1].Name != "gelen_fatura_2026-10_1.xlsx" {
		t.Fatalf("yüklenen dosyalar = %+v", up)
	}
	var res TaskResult
	lastBody(t, api, "/task-bulk/result", &res)
	if res.Outcome != OutcomeDone || len(res.Counterparties) != 0 {
		t.Fatalf("görev sonucu = %+v", res)
	}
}

// Sunucuda cari adımı ucu yoksa (eski sunucu) aktarım durmaz: eldeki dosya
// yüklenir, açılan cariler görev sonucuyla gider.
func TestBulkExportPartyStepWithoutEndpoint(t *testing.T) {
	fl := newFakeLuca(t)
	fl.current = "1234567890"
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	ctx := testCtx(t)
	bank := []byte("banka-dosyasi")
	api := &fakeAPI{
		tasks:       []Task{bulkPartyTask(bank)},
		noPartyStep: true,
		files:       map[string][]byte{"/v1/tenant/agent-tasks/task-bulk/files/f1/content": bank},
	}
	r, _ := newTestRunner(t, h, api, events)
	autoUser(ctx, t, h, events, nil)
	r.RunOnce(ctx)

	fl.mu.Lock()
	up := fl.uploads
	fl.mu.Unlock()
	if len(up) != 1 || up[0].Name != "banka_2026-10_1.xlsx" {
		t.Fatalf("yüklenen dosyalar = %+v", up)
	}
	var res TaskResult
	lastBody(t, api, "/task-bulk/result", &res)
	if res.Outcome != OutcomeDone || len(res.Counterparties) != 2 {
		t.Fatalf("görev sonucu = %+v", res)
	}
}

// Cari adımından sonra gidecek belge kalmadıysa sunucu görevi bitirir;
// yardımcı dosya yüklemez, ikinci bir sonuç göndermez.
func TestBulkExportPartyStepEndsTask(t *testing.T) {
	fl := newFakeLuca(t)
	fl.current = "1234567890"
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	ctx := testCtx(t)
	task := bulkPartyTask(nil)
	task.Files = nil
	api := &fakeAPI{tasks: []Task{task}, partyDone: true}
	r, _ := newTestRunner(t, h, api, events)
	autoUser(ctx, t, h, events, nil)
	r.RunOnce(ctx)

	fl.mu.Lock()
	up := fl.uploads
	fl.mu.Unlock()
	if len(up) != 0 {
		t.Fatalf("dosya yüklenmemeli: %+v", up)
	}
	if p := api.postsTo("/task-bulk/result"); len(p) != 0 {
		t.Fatalf("sunucunun bitirdiği göreve sonuç gönderilmemeli: %+v", p)
	}
	api.mu.Lock()
	n := len(api.partySteps)
	api.mu.Unlock()
	if n != 1 {
		t.Fatalf("cari adımı %d kez bildirildi", n)
	}
}
