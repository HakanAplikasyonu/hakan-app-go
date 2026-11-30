package helper

// e-Defter uyumu kontrolü (salt okuma): harita alanları, toplam metni ve
// haritada ekran yokken görevin takılmadan bitmesi.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseTotal(t *testing.T) {
	cases := []struct {
		text, pattern string
		want          int
		ok            bool
	}{
		{"Toplam 12 kayıt", `Toplam\s+([0-9.]+)`, 12, true},
		{"Toplam 1.234 kayıt", `Toplam\s+([0-9.]+)`, 1234, true},
		{"7", "", 7, true},
		{"Kayıt yok", `Toplam\s+([0-9.]+)`, 0, false},
		{"", "", 0, false},
		{"99999999", "", 0, false},
	}
	for _, c := range cases {
		got, ok := parseTotal(c.text, c.pattern)
		if ok != c.ok || got != c.want {
			t.Errorf("%q / %q = %d %v", c.text, c.pattern, got, ok)
		}
	}
}

func lucaTestDoc(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "luca-test.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestEdefterMapValidate(t *testing.T) {
	doc := lucaTestDoc(t)
	delete(doc, "edefter_check")
	raw, _ := json.Marshal(doc)
	m, err := ParseMap(raw)
	if err != nil {
		t.Fatal(err)
	}
	if m.SupportsEdefter() {
		t.Fatal("edefter_check olmayan harita desteklememeli")
	}
	if _, err := m.edefterScreen(); !errors.Is(err, ErrMapUnsupported) {
		t.Fatalf("edefterScreen = %v", err)
	}

	doc["edefter_check"] = map[string]any{"uncompliant": map[string]any{
		"url": "/edefter", "ready": "#form", "list_button": "#listele",
		"fields":        []any{map[string]any{"selector": "#ay", "value": "ortasi", "layout": "01"}},
		"total_pattern": "grupsuz",
	}}
	raw, _ = json.Marshal(doc)
	_, err = ParseMap(raw)
	if err == nil || !strings.Contains(err.Error(), "edefter_check.uncompliant.row") ||
		!strings.Contains(err.Error(), "fields[0].value") || !strings.Contains(err.Error(), "total_pattern") {
		t.Fatalf("eksik e-Defter ekranı reddedilmeli: %v", err)
	}

	doc["edefter_check"] = map[string]any{
		"uncompliant": map[string]any{
			"url": "/edefter", "ready": "#form", "list_button": "#listele", "row": "table.sonuc tbody tr",
			"fields": []any{map[string]any{"selector": "#bas", "value": "start", "layout": "02.01.2006"}},
		},
		// Şema 2: url yerine açma yolu, çerçeve içi satır seçicisi.
		"duplicate": map[string]any{
			"open":  []any{map[string]any{"url": "/mukerrer"}},
			"ready": "#form2", "list_button": "#listele2", "row": "#frm3 >> tr.mukerrer",
		},
	}
	raw, _ = json.Marshal(doc)
	m, err = ParseMap(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !m.SupportsEdefter() || m.EdefterCheck.Duplicate == nil || len(m.EdefterCheck.Duplicate.Open) != 1 {
		t.Fatalf("e-Defter ekranı okunmalı: %+v", m.EdefterCheck)
	}
}

func TestEdefterTitleAndReason(t *testing.T) {
	if TaskTitle(KindEdefterCheck) != "e-Defter uyumu kontrolü" {
		t.Fatalf("başlık %q", TaskTitle(KindEdefterCheck))
	}
	ev := taskEvent(Task{UUID: "x", Kind: KindEdefterCheck}, OutcomeFailed, CodeMapUnsupported)
	if ev.Code != CodeMapUnsupported || !strings.Contains(ev.Reason, "desteklemiyor") {
		t.Fatalf("geçmiş satırı %+v", ev)
	}
	res := mapUnsupportedResult()
	if res.Outcome != OutcomeFailed || res.ErrorCode != CodeMapUnsupported || !strings.Contains(res.ErrorMessage, "harita desteklemiyor") {
		t.Fatalf("sonuç %+v", res)
	}
	// Sonuç gövdesi: edefter yalnızca doluysa gider.
	b, _ := json.Marshal(TaskResult{Outcome: OutcomeFailed})
	if strings.Contains(string(b), "edefter") {
		t.Fatalf("boş edefter gönderilmemeli: %s", b)
	}
	two := 2
	b, _ = json.Marshal(TaskResult{Outcome: OutcomeDone, Edefter: &EdefterResult{UncompliantCount: 3, DuplicateCount: &two, Details: []EdefterDetail{}}})
	if !strings.Contains(string(b), `"edefter":{"uncompliant_count":3,"duplicate_count":2,"details":[]}`) {
		t.Fatalf("sonuç gövdesi %s", b)
	}
}

// Haritada e-Defter ekranı yoksa görev Luca'ya gidilmeden MAP_UNSUPPORTED
// ile biter; yardımcı aynı görevde takılmaz.
func TestRunnerEdefterMapUnsupported(t *testing.T) {
	fl := newFakeLuca(t)
	fl.current = "1234567890"
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	if h.CurrentMap().SupportsEdefter() {
		t.Skip("test haritası e-Defter ekranını içeriyor")
	}
	ctx := testCtx(t)
	end := "2026-10"
	api := &fakeAPI{tasks: []Task{{
		UUID: "task-edefter", Kind: KindEdefterCheck, Status: StatusQueued, Approved: true,
		Taxpayer: Taxpayer{Title: "Zeytin Gıda Ltd. Şti.", TaxID: "1234567890"}, Period: &end,
	}}}
	r, _ := newTestRunner(t, h, api, events)
	autoUser(ctx, t, h, events, nil)
	r.RunOnce(ctx)

	var res TaskResult
	lastBody(t, api, "/task-edefter/result", &res)
	if res.Outcome != OutcomeFailed || res.ErrorCode != CodeMapUnsupported || res.Edefter != nil {
		t.Fatalf("sonuç = %+v", res)
	}
	if p := api.postsTo("/task-edefter/progress"); len(p) != 0 {
		t.Fatalf("Luca'ya gidilmemeli: %+v", p)
	}
	if ev := r.Status().Recent; len(ev) != 1 || ev[0].Outcome != OutcomeFailed || !strings.Contains(ev[0].Reason, "desteklemiyor") {
		t.Fatalf("geçmiş = %+v", ev)
	}
}
