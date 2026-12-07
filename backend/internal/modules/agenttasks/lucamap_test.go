package agenttasks

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The fixture is a made-up report (ORNEK FIRMA, 1111111111): the suggester
// proposes name / visible-text / stable-id selectors with the frame prefix,
// never a jqx id, a masked value or a company name.
func TestSuggestLucaSelectorsFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/luca-screens-ornek.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := SuggestLucaSelectors(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(LucaDiscoveryStepKeys) {
		t.Fatalf("%d steps, want %d", len(got), len(LucaDiscoveryStepKeys))
	}
	steps := map[string]StepSuggestion{}
	for _, s := range got {
		steps[s.Step] = s
	}
	best := func(step, field string) SelectorCandidate {
		t.Helper()
		for _, c := range steps[step].Candidates {
			if c.Field == field {
				return c
			}
		}
		t.Errorf("%s: no candidate for %s (missing %v)", step, field, steps[step].Missing)
		return SelectorCandidate{}
	}
	for _, tc := range []struct{ step, field, sel, conf string }{
		{"home", "company.header", "#frm3 >> body", ConfidenceMedium},
		{"company", "company.select", "#frm4 >> select[name='SirketCombo']", ConfidenceHigh},
		{"company", "company.period_select", "#frm4 >> select[name='DonemCombo']", ConfidenceHigh},
		{"import", "import.open_button", "#frm3 >> button:text('Fiş Aktarım')", ConfidenceHigh},
		{"import", "import.file_input", "#frm3 >> input[name='fisAktarim']", ConfidenceHigh},
		{"import", "import.upload_button", "#frm3 >> button:text('Yükle')", ConfidenceHigh},
		{"import", "import.after_upload.open_button", "#frm3 >> button:text('Fiş Kes')", ConfidenceHigh},
		{"import", "import.result", "#frm3 >> body", ConfidenceMedium},
		{"plan_import", "plan_import.file_input", "#frm3 >> input[name='formFile']", ConfidenceHigh},
		{"plan_import", "plan_import.upload_button", "#frm3 >> button:text('Yükle')", ConfidenceHigh},
		{"plan_import", "plan_import.separator", "#frm3 >> select[name='AYRAC']", ConfidenceHigh},
		{"fis_export", "fis_export.backup_button", "#frm3 >> [name='fisListesi'] >> button:text('Fiş Yedekle-Excel')", ConfidenceHigh},
		{"fis_export", "fis_export.print_button", "#frm3 >> [name='fisListesi'] >> button:text('Fiş Dökümü')", ConfidenceHigh},
		{"logout", "logout.button", "#frm5 >> #guvenli_cikis_table", ConfidenceHigh},
	} {
		c := best(tc.step, tc.field)
		if c.Selector != tc.sel || c.Confidence != tc.conf {
			t.Errorf("%s %s: got %q (%s), want %q (%s)", tc.step, tc.field, c.Selector, c.Confidence, tc.sel, tc.conf)
		}
	}

	// The stable id is a second, lower candidate after the name.
	var fileSels []string
	for _, c := range steps["import"].Candidates {
		if c.Field == "import.file_input" {
			fileSels = append(fileSels, c.Selector)
		}
	}
	if !slices.Equal(fileSels, []string{"#frm3 >> input[name='fisAktarim']", "#frm3 >> #fisAktarim"}) {
		t.Errorf("file input candidates: %v", fileSels)
	}

	// Steps without a screen are reported, with every field missing.
	fa := steps["fatura_aktarim"]
	if fa.Captured || len(fa.Candidates) != 0 || !slices.Contains(fa.Missing, "fatura_aktarim.file_input") {
		t.Errorf("fatura_aktarim: %+v", fa)
	}
	if !steps["import"].Captured || len(steps["import"].Missing) != 0 {
		t.Errorf("import missing: %v", steps["import"].Missing)
	}

	out, _ := json.Marshal(got)
	for _, bad := range []string{"jqx", "ORNEK", "1111111111", "<vkn>", "2026"} {
		if strings.Contains(strings.ToLower(string(out)), strings.ToLower(bad)) {
			t.Errorf("suggestions contain %q", bad)
		}
	}
	// Repeated "Seç" buttons are not unique: low confidence, not a field.
	for _, c := range steps["import"].Candidates {
		if strings.Contains(c.Selector, "Seç") && (c.Field != "" || c.Confidence != ConfidenceLow) {
			t.Errorf("repeated button: %+v", c)
		}
	}
}

// Developer aid: LUCA_SCREEN_REPORT=<report.json> go test -run
// TestSuggestLucaSelectorsFromFile -v prints the suggestions for a real
// report. The report stays on the developer's machine; only selectors are
// printed (the report is cleaned and masked first).
func TestSuggestLucaSelectorsFromFile(t *testing.T) {
	path := os.Getenv("LUCA_SCREEN_REPORT")
	if path == "" {
		t.Skip("LUCA_SCREEN_REPORT is not set")
	}
	raw, err := os.ReadFile(path) //nolint:gosec // developer-supplied local file
	if err != nil {
		t.Fatal(err)
	}
	// A stored report (GET …/luca-screen-reports/{id}) wraps it in "report".
	var wrap struct {
		Report json.RawMessage `json:"report"`
	}
	if json.Unmarshal(raw, &wrap) == nil && len(wrap.Report) > 0 && wrap.Report[0] == '{' {
		raw = wrap.Report
	}
	got, err := SuggestLucaSelectors(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range got {
		t.Logf("== %s (kayıtta: %v) eksik: %v", s.Step, s.Captured, s.Missing)
		for _, c := range s.Candidates {
			t.Logf("   %-40s %-7s %3d  %s  [%s]", c.Field, c.Confidence, c.Score, c.Selector, c.Reason)
		}
	}
}

// A live map must carry every required field; a placeholder map is never
// checked.
func TestLucaLiveMapProblems(t *testing.T) {
	complete := `{"name":"luca","placeholder":false,"verified":true,"checked_at":"2026-12-01",
"session":{"logged_in":"#frm3"},
"company":{"header":"#frm1 >> body","current_vkn":"#frm4 >> select[name='SirketCombo']","select":"#frm4 >> select[name='SirketCombo']"},
"import":{"open":[{"frame":"#frm3","url":"https://x.luca.com.tr/Luca/a.do"}],"ready":"#frm3 >> #fis-kes-btn","file_input":"#frm3 >> input[name='fisAktarim']",
 "upload_button":"#frm3 >> button:text('Yükle')","result":"#frm3 >> #sonuc","success_pattern":"(\\d+) fiş","failure_pattern":"hata",
 "after_upload":{"row":"#frm3 >> #liste tr.yeni","open_button":"#frm3 >> #alt-fis-kes","ready":"#frm3 >> #pencere","button":"#frm3 >> #pencere button",
  "selects":[{"selector":"#frm3 >> #tip","param":"fis_tipi"},{"selector":"#frm3 >> #tur","param":"belge_turu"}],"verify":"#frm3 >> #fis-listesi tr"}},
"fis_export":{"url":"https://x.luca.com.tr/Luca/b.do","ready":"#frm3 >> #liste","print_button":"#frm3 >> button:text('Fiş Dökümü')"}}`
	if p, err := LucaLiveMapProblems([]byte(complete)); err != nil || len(p) != 0 {
		t.Fatalf("complete map: %v %v", p, err)
	}

	// The result screen was never recorded: the page text with both
	// patterns is enough (a result text they do not understand ends as
	// needs_check on the server).
	noResult := strings.Replace(complete, `"result":"#frm3 >> #sonuc",`, ``, 1)
	if p, err := LucaLiveMapProblems([]byte(noResult)); err != nil || len(p) != 0 {
		t.Fatalf("map without a result area: %v %v", p, err)
	}
	noFailure := strings.Replace(noResult, `"failure_pattern":"hata",`, ``, 1)
	if p, _ := LucaLiveMapProblems([]byte(noFailure)); !slices.Contains(p, "import.failure_pattern") {
		t.Fatalf("no result area and no failure pattern: %v", p)
	}

	var m map[string]any
	if err := json.Unmarshal([]byte(complete), &m); err != nil {
		t.Fatal(err)
	}
	m["company"].(map[string]any)["header"] = "[data-hakan-todo='ana-sayfa-basligi']"
	delete(m["company"].(map[string]any), "select")
	imp := m["import"].(map[string]any)
	delete(imp, "result")
	delete(imp, "success_pattern")
	delete(imp, "open")
	imp["after_upload"].(map[string]any)["button"] = ""
	delete(m, "fis_export")
	m["verified"] = false
	b, _ := json.Marshal(m)
	p, err := LucaLiveMapProblems(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"verified", "company.header", "company.switch_url", "company.row_vkn",
		"import.open | import.url", "import.after_upload.button",
		// No result area: the page text is read, both patterns are needed.
		"import.success_pattern",
		"fis_export.open | fis_export.url", "fis_export.ready", "fis_export.backup_button | fis_export.print_button",
	} {
		if !slices.Contains(p, want) {
			t.Errorf("missing %q not reported: %v", want, p)
		}
	}

	m["placeholder"] = true
	b, _ = json.Marshal(m)
	if p, err := LucaLiveMapProblems(b); err != nil || p != nil {
		t.Errorf("placeholder map: %v %v", p, err)
	}
}

// The Fiş Kes step (#1031): one element never proves two steps, a half-known
// step never goes live, a wholly unknown one leaves Fiş Kes to the
// accountant and keeps auto export locked.
func TestLucaFisKesStep(t *testing.T) {
	const todo = "[data-hakan-todo='x']"
	step := func() map[string]any {
		return map[string]any{
			"row": "#f >> #liste tr.yeni", "open_button": "#f >> #alt-fis-kes", "ready": "#f >> #pencere", "button": "#f >> #pencere button",
			"verify": "#f >> #fis-listesi tr",
			"selects": []any{
				map[string]any{"selector": "#f >> #tip", "param": "fis_tipi"},
				map[string]any{"selector": "#f >> #tur", "param": "belge_turu"},
			},
		}
	}
	unknown := func() map[string]any {
		return map[string]any{
			"row": todo, "open_button": todo, "ready": todo, "button": todo, "verify": todo,
			"selects": []any{map[string]any{"selector": todo, "param": "fis_tipi"}},
		}
	}
	for name, c := range map[string]struct {
		step  any
		want  string
		ready bool
	}{
		"complete": {step: step(), ready: true},
		"unknown":  {step: unknown()},
		"revision 8: one button for every step": {step: map[string]any{
			"ready": "#f >> #fis-kes-btn", "button": "#f >> #fis-kes-btn",
		}, want: "import.ready = import.after_upload.ready"},
		"shared alternative": {step: func() any {
			s := step()
			s["button"] = "#f >> #pencere button || #f >> #alt-fis-kes"
			return s
		}(), want: "import.after_upload.open_button = import.after_upload.button"},
		"half known": {step: func() any {
			s := unknown()
			s["open_button"] = "#f >> #alt-fis-kes"
			return s
		}(), want: "import.after_upload.row"},
		"choice that can be skipped": {step: func() any {
			s := step()
			s["selects"].([]any)[1].(map[string]any)["optional"] = true
			return s
		}(), want: "import.after_upload.selects.belge_turu"},
		"no step": {want: "import.after_upload"},
	} {
		t.Run(name, func(t *testing.T) {
			imp := map[string]any{
				"url": "https://x.luca.com.tr/a.do", "ready": "#f >> #fis-kes-btn", "file_input": "#f >> input", "upload_button": "#f >> #yukle",
				"result": "#f >> #sonuc", "success_pattern": "(\\d+) fiş", "failure_pattern": "hata",
			}
			if c.step != nil {
				imp["after_upload"] = c.step
			}
			b, _ := json.Marshal(map[string]any{
				"name": "luca", "verified": true, "checked_at": "2026-12-03",
				"session":    map[string]any{"logged_in": "#f"},
				"company":    map[string]any{"header": "#h", "current_vkn": "#v", "select": "#s"},
				"import":     imp,
				"fis_export": map[string]any{"url": "https://x.luca.com.tr/b.do", "ready": "#l", "print_button": "#p"},
			})
			p, err := LucaLiveMapProblems(b)
			if err != nil {
				t.Fatal(err)
			}
			if c.want == "" && len(p) > 0 || c.want != "" && !slices.Contains(p, c.want) {
				t.Errorf("problems %v, want %q", p, c.want)
			}
			if got := LucaFisKesReady(b); got != c.ready {
				t.Errorf("ready %v, want %v", got, c.ready)
			}
		})
	}
	// The served map leaves Fiş Kes to the accountant until a real
	// recording gives the step's elements.
	m, err := LoadHelperMap(ScreenSiteLuca)
	if err != nil {
		t.Fatal(err)
	}
	if LucaFisKesReady([]byte(m.Content)) {
		t.Error("the served map claims to know the Fiş Kes step")
	}
}

// The served map: while it is a placeholder the check is skipped; the day
// it goes live (placeholder=false) every required field must be there.
func TestServedLucaMapLiveFields(t *testing.T) {
	m, err := LoadHelperMap(ScreenSiteLuca)
	if err != nil {
		t.Fatal(err)
	}
	if m.Placeholder {
		// What the recording must still give (kept visible in the log).
		live := strings.Replace(m.Content, `"placeholder": true`, `"placeholder": false`, 1)
		p, err := LucaLiveMapProblems([]byte(live))
		if err != nil {
			t.Fatal(err)
		}
		t.Skipf("luca.json is a placeholder; before going live it needs: %s", strings.Join(p, ", "))
	}
	p, err := LucaLiveMapProblems([]byte(m.Content))
	if err != nil {
		t.Fatal(err)
	}
	if len(p) > 0 {
		t.Fatalf("luca.json is live (placeholder=false) but lacks: %s", strings.Join(p, ", "))
	}
}

// No selector or screen address of the served map may reach the "Luca v2.1
// beta" link (jqMain.do) on the home page: the helper must never open it.
// The notes (todo, discovery_steps) may name it.
func TestLucaMapAvoidsBeta(t *testing.T) {
	m, err := LoadHelperMap(ScreenSiteLuca)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(m.Content), &v); err != nil {
		t.Fatal(err)
	}
	delete(v, "todo")
	delete(v, "discovery_steps")
	b, _ := json.Marshal(v)
	low := strings.ToLower(string(b))
	for _, bad := range []string{"v2.1", "jqmain", "beta"} {
		if strings.Contains(low, bad) {
			t.Errorf("a selector or address of luca.json reaches %q", bad)
		}
	}
}

func TestLucaAccountsReadable(t *testing.T) {
	for raw, want := range map[string]bool{
		`{"accounts":{"row":"#frm3 >> tr.hesap","code":"td:nth-child(1)","vkn":"td.vergi-no"}}`:                true,
		`{"accounts":{"row":"[data-hakan-todo='hesap-satiri']","code":"td:nth-child(1)","vkn":"td.vergi-no"}}`: false,
		`{"accounts":{"row":"#frm3 >> tr.hesap","code":"","vkn":"td.vergi-no"}}`:                               false,
		// Rows without the tax id: every counterparty would look new.
		`{"accounts":{"row":"#frm3 >> tr.hesap","code":"td:nth-child(1)"}}`:                                 false,
		`{"accounts":{"row":"#frm3 >> tr.hesap","code":"td:nth-child(1)","vkn":"[data-hakan-todo='vkn']"}}`: false,
		`{"accounts":{}}`: false,
		`not json`:        false,
	} {
		if got := LucaAccountsReadable([]byte(raw)); got != want {
			t.Errorf("%s: %v, want %v", raw, got, want)
		}
	}
}

// Revision 10 (#1079): the selectors the pilot run could not find. The report
// screens use Luca's visible form, the voucher list no longer waits for a
// button some accounts do not have, the account rows are known, and the cari
// task stays closed because the list has no tax id.
func TestLucaMapRevision10(t *testing.T) {
	m, err := LoadHelperMap(ScreenSiteLuca)
	if err != nil {
		t.Fatal(err)
	}
	if m.Revision < 10 {
		t.Fatalf("revision %d, want >= 10", m.Revision)
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(m.Content), &v); err != nil {
		t.Fatal(err)
	}
	text := func(path string) string {
		x, _ := lookupPath(v, path)
		b, _ := json.Marshal(x)
		return string(b)
	}
	for _, screen := range []string{"exports.trial_balance", "exports.payroll"} {
		for _, part := range []string{"ready", "fields", "selects"} {
			got := text(screen + "." + part)
			if !strings.Contains(got, ".yeni-rapor-paremetreleri") {
				t.Errorf("%s.%s does not use the visible report form: %s", screen, part, got)
			}
			for _, old := range []string{"TARIH_ILK", "TARIH_SON", "P_AY", "P_YIL", "REPORT_TYPE"} {
				if strings.Contains(got, old) {
					t.Errorf("%s.%s still uses the hidden form field %s", screen, part, old)
				}
			}
		}
		if got := text(screen + ".selects"); !strings.Contains(got, "report_type") || !strings.Contains(got, `"LIST"`) {
			t.Errorf("%s.selects: %s", screen, got)
		}
	}
	for _, want := range []string{"tarih_ilk", "tarih_son", "02/01/2006"} {
		if got := text("exports.trial_balance.fields"); !strings.Contains(got, want) {
			t.Errorf("trial balance fields miss %s: %s", want, got)
		}
	}
	for _, want := range []string{"name='ay'", "name='yil'"} {
		if got := text("exports.payroll.fields"); !strings.Contains(got, want) {
			t.Errorf("payroll fields miss %s: %s", want, got)
		}
	}
	if got := text("fis_export.ready"); strings.Contains(got, "Yedekle") || !strings.Contains(got, "listFisParametreForm") {
		t.Errorf("fis_export.ready: %s", got)
	}
	for _, p := range []string{"accounts.row", "accounts.code", "accounts.name"} {
		if got := text(p); strings.Contains(got, lucaTodoMark) || got == "null" {
			t.Errorf("%s is not known: %s", p, got)
		}
	}
	for _, p := range []string{"company.row", "company.row_vkn", "company.row_open", "company.switch_url"} {
		if _, ok := lookupPath(v, p); ok {
			t.Errorf("%s: the unused company list path is still in the map", p)
		}
	}
	if _, ok := lookupPath(v, "company.select"); !ok {
		t.Error("company.select is gone")
	}
}

// Revision 11: the cari list (Hesap Planı Cari Tanımlama) carries the tax
// id, so the cari task opens. The list shows one account class at a time,
// which only a schema 4 helper reads class by class; an older helper would
// read a part of it and open existing counterparties again, so it must not
// get this map.
func TestLucaMapRevision11(t *testing.T) {
	m, err := LoadHelperMap(ScreenSiteLuca)
	if err != nil {
		t.Fatal(err)
	}
	if m.Revision < 11 {
		t.Fatalf("revision %d, want >= 11", m.Revision)
	}
	if !LucaAccountsReadable([]byte(m.Content)) {
		t.Fatal("accounts.row / code / vkn must be real selectors")
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(m.Content), &v); err != nil {
		t.Fatal(err)
	}
	sel, _ := lookupPath(v, "accounts.class_select")
	classes, _ := lookupPath(v, "accounts.classes")
	list, _ := classes.([]any)
	if s, _ := sel.(string); strings.TrimSpace(s) == "" || len(list) == 0 {
		t.Fatalf("accounts.class_select / classes missing: %v %v", sel, classes)
	}
	if m.RequiredSchema() < 4 {
		t.Fatalf("required schema %d: a helper that cannot choose the class must not get this map", m.RequiredSchema())
	}
	if _, err := helperMapFor(helperMapFiles, ScreenSiteLuca, 3); err == nil {
		t.Fatal("a schema 3 helper got the class-filtered cari map")
	}
	if _, err := helperMapFor(helperMapFiles, ScreenSiteLuca, 4); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"accounts.vkn", "accounts.tckn"} {
		x, _ := lookupPath(v, p)
		if s, _ := x.(string); s == "" || strings.Contains(s, lucaTodoMark) {
			t.Errorf("%s is not known: %v", p, x)
		}
	}
}

// Revision 12 (#1080): Fiş Kes without a window. The vouchers come to the
// same screen after the upload; "Tümünü Seç" marks them, #fis-kes-btn posts
// the marked ones and the result is written to the İşlem Takip notice. The
// new fields are additive and the old window fields stay placeholders, so a
// schema 4 helper of the window flow still leaves Fiş Kes to the accountant:
// the schema is not raised, and the background auto export stays locked.
func TestLucaMapRevision12(t *testing.T) {
	m, err := LoadHelperMap(ScreenSiteLuca)
	if err != nil {
		t.Fatal(err)
	}
	if m.Revision < 12 {
		t.Fatalf("revision %d, want >= 12", m.Revision)
	}
	if m.RequiredSchema() != 4 {
		t.Fatalf("required schema %d, want 4: the new fields must not need a new helper", m.RequiredSchema())
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(m.Content), &v); err != nil {
		t.Fatal(err)
	}
	text := func(p string) string {
		x, _ := lookupPath(v, p)
		s, _ := x.(string)
		return s
	}
	for _, p := range []string{"list", "voucher_mark", "select_all_button", "next_page", "cut_button"} {
		if s := text("import.after_upload." + p); strings.TrimSpace(s) == "" || strings.Contains(s, lucaTodoMark) {
			t.Errorf("import.after_upload.%s is not known: %q", p, s)
		}
	}
	if text("import.after_upload.select_all_button") == text("import.after_upload.cut_button") {
		t.Error("Tümünü Seç and Fiş Kes are the same element")
	}
	for p, sample := range map[string]string{"done_pattern": "2 adet fiş kesildi.", "error_pattern": "1 adet fiş kesilirken hata alındı."} {
		re, err := regexp.Compile(text("import.after_upload." + p))
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if g := re.FindStringSubmatch(sample); len(g) != 2 {
			t.Errorf("%s does not read the count from %q: %v", p, sample, g)
		}
	}
	// The old window fields are still placeholders: an older helper keeps
	// Fiş Kes manual and the live check sees a wholly unknown window step.
	for _, p := range lucaFisKesFields {
		if s := text(p); !strings.Contains(s, lucaTodoMark) {
			t.Errorf("%s must stay a placeholder: %q", p, s)
		}
	}
	if LucaFisKesReady([]byte(m.Content)) {
		t.Error("the background auto export must stay locked until the new flow is verified live")
	}
}
