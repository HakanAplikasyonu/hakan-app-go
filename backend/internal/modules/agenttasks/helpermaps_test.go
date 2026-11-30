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

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/tenant/desktop-helper-maps/luca?schema=2", nil))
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
	// The served map stays a placeholder: the helper takes no Luca task.
	var head struct {
		Placeholder bool `json:"placeholder"`
	}
	if err := json.Unmarshal([]byte(served.Content), &head); err != nil || !head.Placeholder {
		t.Errorf("served luca map is no longer a placeholder (err %v)", err)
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
	if m.Schema != 2 {
		t.Errorf("schema %d, want 2 (extended selectors need helper beta.11)", m.Schema)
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
	if !v.Placeholder {
		t.Error("company and session screens are still placeholders; the map must stay placeholder=true")
	}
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
