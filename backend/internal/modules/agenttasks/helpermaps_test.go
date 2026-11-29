package agenttasks

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/tenant/desktop-helper-maps/luca", nil))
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
