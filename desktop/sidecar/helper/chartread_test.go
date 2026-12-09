package helper

import (
	"testing"
)

// Luca'dan kurulum: hesap planı okuma görevi firmayı seçer, listeyi okur ve
// sonuçla gönderir; Luca'ya hiçbir dosya yüklenmez. Uydurma veri.
func TestRunnerChartReadSendsPlan(t *testing.T) {
	fl := newFakeLuca(t)
	fl.current = "1234567890"
	fl.chart = sampleChart()
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	h.CurrentMap().Plan = testPlanMap("1", "3", "6", "7")
	ctx := testCtx(t)
	api := &fakeAPI{tasks: []Task{{
		UUID: "task-chart", Kind: KindChartRead, Status: StatusQueued, Approved: true,
		Taxpayer: Taxpayer{Title: "Zeytin Gıda Ltd. Şti.", TaxID: "1234567890"},
	}}}
	r, _ := newTestRunner(t, h, api, events)
	autoUser(ctx, t, h, events, nil)
	r.RunOnce(ctx)

	var res TaskResult
	lastBody(t, api, "/task-chart/result", &res)
	if res.Outcome != OutcomeDone || res.Plan == nil || len(res.Plan.Accounts) != 11 || res.Plan.Incomplete() != "" {
		t.Fatalf("sonuç = %+v", res)
	}
	if !res.Plan.leaf("320.01.E10") || res.Plan.leaf("320.01") {
		t.Fatalf("türler = %+v", res.Plan.Accounts)
	}
	api.mu.Lock()
	claims := api.claims
	api.mu.Unlock()
	if len(claims) == 0 || claims[0]["plan_step"] == true {
		t.Fatalf("okuma görevi plan_step bildirmez: %+v", claims)
	}
	fl.mu.Lock()
	defer fl.mu.Unlock()
	if fl.planCSV != "" || len(fl.uploads) != 0 {
		t.Fatal("okuma Luca'ya bir şey yazmamalı")
	}
}

// Haritada hesap planı listesi yoksa Luca'ya gidilmez, görev biter.
func TestRunnerChartReadMapUnsupported(t *testing.T) {
	fl := newFakeLuca(t)
	fl.current = "1234567890"
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	h.CurrentMap().Plan = nil
	ctx := testCtx(t)
	api := &fakeAPI{tasks: []Task{{
		UUID: "task-chart-x", Kind: KindChartRead, Status: StatusQueued, Approved: true,
		Taxpayer: Taxpayer{Title: "Zeytin Gıda Ltd. Şti.", TaxID: "1234567890"},
	}}}
	r, _ := newTestRunner(t, h, api, events)
	r.RunOnce(ctx)
	var res TaskResult
	lastBody(t, api, "/task-chart-x/result", &res)
	if res.Outcome != OutcomeFailed || res.ErrorCode != CodeMapUnsupported || res.Plan != nil {
		t.Fatalf("sonuç = %+v", res)
	}
}

func TestChartResultEmpty(t *testing.T) {
	res := chartResult(PlanRead{Classes: []PlanClass{{Class: "1"}}})
	if res.Outcome != OutcomeFailed || res.ErrorCode != CodeChartEmpty || res.Plan != nil {
		t.Fatalf("boş okuma = %+v", res)
	}
	if TaskTitle(KindChartRead) != "Luca'dan hesap planı okuma" {
		t.Fatal(TaskTitle(KindChartRead))
	}
}

// Seçenek yazısında tek bir 10/11 haneli sayı varsa ad ile birlikte alınır;
// sayısız ya da iki sayılı seçenek alınmaz.
func TestCompanyEntries(t *testing.T) {
	got := companyEntries([]string{
		"ÖRNEK TİCARET LTD. ŞTİ. (9000000017)",
		"Deneme Gıda A.Ş.",
		"İki Sayılı 9000000025 / 9000000033",
		"Örnek Danışmanlık - 10000000146",
		"123456789012 Uzun Numara",
	})
	if len(got) != 2 {
		t.Fatalf("girdiler = %+v", got)
	}
	if got[0].Name != "ÖRNEK TİCARET LTD. ŞTİ." {
		t.Fatalf("ad = %q", got[0].Name)
	}
	if got[0].TaxID != "9000000017" || got[1].TaxID != "10000000146" || got[1].Name != "Örnek Danışmanlık" {
		t.Fatalf("girdiler = %+v", got)
	}
}
