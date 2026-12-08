package agenttasks

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

func TestLoadHelperMapEmbedded(t *testing.T) {
	for _, site := range []string{ScreenSiteLuca, ScreenSiteSGK} {
		m, err := LoadHelperMap(site)
		if err != nil {
			t.Fatalf("%s: %v", site, err)
		}
		if m.Site != site || m.Revision <= 0 || m.Version == "" {
			t.Errorf("%s: header %+v", site, m)
		}
		sum := sha256.Sum256([]byte(m.Content))
		if m.SHA256 != hex.EncodeToString(sum[:]) {
			t.Errorf("%s: sha256 does not match the content", site)
		}
		var v map[string]any
		if err := json.Unmarshal([]byte(m.Content), &v); err != nil {
			t.Errorf("%s: content is not JSON: %v", site, err)
		}
		if hosts, _ := v["allowed_hosts"].([]any); len(hosts) == 0 {
			t.Errorf("%s: allowed_hosts is empty", site)
		}
	}
}

func TestLoadHelperMapRefusals(t *testing.T) {
	fsys := fstest.MapFS{
		"helpermaps/luca.json": {Data: []byte(`{"name":"sgk","version":"x","revision":2}`)},
		"helpermaps/sgk.json":  {Data: []byte(`{"name":"sgk","version":"x","revision":0}`)},
	}
	if _, err := loadHelperMap(fsys, "luca"); err == nil || errors.Is(err, ErrHelperMapNotFound) {
		t.Errorf("wrong name: err = %v", err)
	}
	if _, err := loadHelperMap(fsys, "sgk"); err == nil {
		t.Error("revision 0 accepted")
	}
	if _, err := loadHelperMap(fstest.MapFS{}, "luca"); !errors.Is(err, ErrHelperMapNotFound) {
		t.Errorf("missing file: err = %v", err)
	}
	if _, err := loadHelperMap(fsys, "../luca"); !errors.Is(err, ErrHelperMapNotFound) {
		t.Errorf("unknown site: err = %v", err)
	}
}

func TestGetHelperMapHandler(t *testing.T) {
	mux := http.NewServeMux()
	h := &Handler{}
	mux.HandleFunc("GET /v1/tenant/desktop-helper-maps/{site}", h.getHelperMap)

	// A helper before beta.11 (no ?schema) does not get the schema-2 Luca
	// map: it keeps its embedded map.
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/tenant/desktop-helper-maps/luca", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("luca without schema: %d", rec.Code)
	}
	// SGK has no schema: served to every helper.
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/tenant/desktop-helper-maps/sgk", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("sgk without schema: %d", rec.Code)
	}

	// The live Luca map goes only to helpers that read the cari list class
	// by class (schema 4).
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/tenant/desktop-helper-maps/luca?schema=4", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("luca: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Success bool      `json:"success"`
		Data    HelperMap `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !out.Success {
		t.Fatalf("body: %v %s", err, rec.Body.String())
	}
	sum := sha256.Sum256([]byte(out.Data.Content))
	if out.Data.Site != "luca" || out.Data.SHA256 != hex.EncodeToString(sum[:]) {
		t.Errorf("answer %+v", out.Data)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/tenant/desktop-helper-maps/gib", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown site: %d", rec.Code)
	}
}

// The draft Luca map (helpermaps/taslak/luca-mizan.json) is kept next to the
// served map but is NOT served: the embed glob takes only helpermaps/*.json,
// so the draft never reaches the helper. Publishing it means moving its
// "harita" part into helpermaps/luca.json and raising the revision there
// (the desktop test maps_taslak_test.go checks the helper would accept it).
func TestDraftLucaMapIsNotServed(t *testing.T) {
	if _, err := fs.ReadFile(helperMapFiles, "helpermaps/taslak/luca-mizan.json"); err == nil {
		t.Fatal("the draft map is embedded in the server binary")
	}
	if _, err := LoadHelperMap("taslak/luca-mizan"); !errors.Is(err, ErrHelperMapNotFound) {
		t.Errorf("draft reachable as a site: err = %v", err)
	}
	data, err := os.ReadFile(filepath.Join("helpermaps", "taslak", "luca-mizan.json"))
	if err != nil {
		t.Fatal(err)
	}
	var draft struct {
		Name          string          `json:"name"`
		Taslak        bool            `json:"taslak"`
		TemelRevision int             `json:"temel_revision"`
		Harita        json.RawMessage `json:"harita"`
	}
	if err := json.Unmarshal(data, &draft); err != nil {
		t.Fatalf("draft is not JSON: %v", err)
	}
	if draft.Name != ScreenSiteLuca || !draft.Taslak || len(draft.Harita) == 0 {
		t.Errorf("draft header: name=%q taslak=%v", draft.Name, draft.Taslak)
	}
	served, err := LoadHelperMap(ScreenSiteLuca)
	if err != nil {
		t.Fatal(err)
	}
	if draft.TemelRevision > served.Revision {
		t.Errorf("draft base revision %d is ahead of the served %d", draft.TemelRevision, served.Revision)
	}
	// The draft is not the served map: the served one is the live
	// one (classic luca.do), not the v2.1 draft.
	if strings.Contains(served.Content, `"taslak"`) {
		t.Error("the served luca map is the draft")
	}
}

// Revision 5 of the Luca map (classic luca.do screens): screen addresses are
// absolute on the Luca app host, the host list is not widened, no selector
// rests on the random jqx ids and the map carries no tax ids (the screen
// recording it came from had real company data).
func TestLucaMapRevision5(t *testing.T) {
	m, err := LoadHelperMap(ScreenSiteLuca)
	if err != nil {
		t.Fatal(err)
	}
	if m.Revision < 5 {
		t.Fatalf("revision %d, want >= 5", m.Revision)
	}
	if m.Schema < 2 {
		t.Errorf("schema %d, want >= 2 (extended selectors need helper beta.11)", m.Schema)
	}
	var v struct {
		Placeholder  bool     `json:"placeholder"`
		AllowedHosts []string `json:"allowed_hosts"`
		Accounts     struct {
			URL string `json:"url"`
		} `json:"accounts"`
		Import struct {
			URL string `json:"url"`
		} `json:"import"`
		PlanImport struct {
			URL string `json:"url"`
		} `json:"plan_import"`
		Exports struct {
			TrialBalance struct {
				URL string `json:"url"`
			} `json:"trial_balance"`
		} `json:"exports"`
	}
	if err := json.Unmarshal([]byte(m.Content), &v); err != nil {
		t.Fatal(err)
	}
	// The served map is live: it must pass the live check (TestServedLucaMapLiveFields).
	_ = v.Placeholder
	if strings.Join(v.AllowedHosts, ",") != "luca.com.tr,*.luca.com.tr" {
		t.Errorf("allowed_hosts changed: %v", v.AllowedHosts)
	}
	for name, raw := range map[string]string{
		"accounts": v.Accounts.URL, "import": v.Import.URL, "plan_import": v.PlanImport.URL,
		"exports.trial_balance": v.Exports.TrialBalance.URL,
	} {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || u.Hostname() != "auygs.luca.com.tr" || !strings.HasPrefix(u.Path, "/Luca/") {
			t.Errorf("%s url %q is not a classic Luca screen address", name, raw)
		}
	}
	if regexp.MustCompile(`(?i)jqxwidget`).MatchString(m.Content) {
		t.Error("a selector rests on a random jqx id")
	}
	if regexp.MustCompile(`\b\d{10,11}\b`).MatchString(m.Content) {
		t.Error("the map contains a 10/11 digit number (tax id?)")
	}
}

// Schema gate (beta.12): a live (placeholder=false) Luca map goes only to a
// helper of schema 3, which checks the firm's tax id and the period in
// Luca's page header before writing; schema 2 and older helpers get 404
// and keep their embedded map. A placeholder map keeps its own schema.
func TestHelperMapSchemaGate(t *testing.T) {
	fsys := fstest.MapFS{
		"helpermaps/luca.json": {Data: []byte(`{"name":"luca","version":"canli-6","revision":6,"schema":2,"placeholder":false}`)},
		"helpermaps/sgk.json":  {Data: []byte(`{"name":"sgk","version":"x","revision":2,"placeholder":false}`)},
	}
	for _, tc := range []struct {
		site   string
		schema int
		ok     bool
	}{
		{"luca", 1, false}, {"luca", 2, false}, {"luca", 3, true}, {"luca", 4, true},
		// SGK is not gated by the Luca firm check.
		{"sgk", 1, true},
	} {
		m, err := helperMapFor(fsys, tc.site, tc.schema)
		if tc.ok && (err != nil || m.Site != tc.site) {
			t.Errorf("%s schema %d: want the map, got %v", tc.site, tc.schema, err)
		}
		if !tc.ok && !errors.Is(err, ErrHelperMapNotFound) {
			t.Errorf("%s schema %d: want 404, got %+v %v", tc.site, tc.schema, m, err)
		}
	}

	// No placeholder field = live map: gated as well.
	live := fstest.MapFS{"helpermaps/luca.json": {Data: []byte(`{"name":"luca","version":"v","revision":7}`)}}
	if _, err := helperMapFor(live, "luca", 2); !errors.Is(err, ErrHelperMapNotFound) {
		t.Errorf("live map without schema to a schema 2 helper: %v", err)
	}
	if m, err := helperMapFor(live, "luca", 3); err != nil || m.RequiredSchema() != LucaFirmCheckSchema {
		t.Errorf("live map to a schema 3 helper: %+v %v", m, err)
	}

	// A placeholder map keeps its own schema (today's rev 5: schema 2).
	ph := fstest.MapFS{"helpermaps/luca.json": {Data: []byte(`{"name":"luca","version":"p","revision":5,"schema":2,"placeholder":true}`)}}
	if _, err := helperMapFor(ph, "luca", 1); !errors.Is(err, ErrHelperMapNotFound) {
		t.Errorf("schema 2 placeholder to a schema 1 helper: %v", err)
	}
	for _, schema := range []int{2, 3} {
		if m, err := helperMapFor(ph, "luca", schema); err != nil || m.RequiredSchema() != 2 {
			t.Errorf("schema 2 placeholder to a schema %d helper: %+v %v", schema, m, err)
		}
	}
}

// The served Luca map is live and reads the cari list class by class
// (revision 11): it reaches only schema 4 helpers; older helpers get 404
// and keep their embedded map.
func TestServedLucaMapReachesSchema4Only(t *testing.T) {
	mux := http.NewServeMux()
	h := &Handler{}
	mux.HandleFunc("GET /v1/tenant/desktop-helper-maps/{site}", h.getHelperMap)
	for q, want := range map[string]int{"?schema=2": http.StatusNotFound, "?schema=3": http.StatusNotFound, "?schema=4": http.StatusOK} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/tenant/desktop-helper-maps/luca"+q, nil))
		if rec.Code != want {
			t.Errorf("luca%s: %d, want %d", q, rec.Code, want)
		}
	}
	m, err := LoadHelperMap(ScreenSiteLuca)
	if err != nil {
		t.Fatal(err)
	}
	if m.Placeholder {
		t.Error("luca.json is live")
	}
}
