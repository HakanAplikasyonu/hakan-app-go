package officialportals

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/taxpayerctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// The taxpayer sees what its own office picked; another office's choice does
// not matter, and without an office the defaults are shown.
func TestTaxpayerSeesTheOfficeChoice(t *testing.T) {
	d := testdb.Open(t)
	h := NewHandler(db.New(d.Pool))
	orgA, orgB := d.Organization(t), d.Organization(t)
	tp := d.Taxpayer(t, "legal", "1288331521")
	eng := d.Engagement(t, orgA, tp)
	set := func(org int64, settings string) {
		t.Helper()
		if _, err := d.Pool.Exec(context.Background(), `UPDATE organizations SET settings = $2::jsonb WHERE id = $1`, org, settings); err != nil {
			t.Fatal(err)
		}
	}
	taxpayer := func() []string {
		t.Helper()
		rec := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/v1/taxpayer/official-portals", nil)
		h.Taxpayer(rec, r.WithContext(taxpayerctx.WithScope(r.Context(), taxpayerctx.Scope{ID: tp, Role: "owner"})))
		var env struct {
			Data struct {
				Portals []map[string]any `json:"portals"`
			} `json:"data"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &env) != nil || env.Data.Portals == nil {
			t.Fatalf("taxpayer: %d %s", rec.Code, rec.Body.String())
		}
		keys := []string{}
		for _, p := range env.Data.Portals {
			keys = append(keys, p["key"].(string))
			if _, ok := p["shown"]; ok {
				t.Error("the office's choice leaks to the taxpayer answer")
			}
		}
		return keys
	}
	same := func(got []string, want ...string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("got %v, want %v", got, want)
			}
		}
	}

	same(taxpayer(), "dijital_vergi_dairesi", "earsiv_portal")
	set(orgB, `{"taxpayer_official_portals":[]}`)
	same(taxpayer(), "dijital_vergi_dairesi", "earsiv_portal")
	set(orgA, `{"taxpayer_official_portals":["edevlet"]}`)
	same(taxpayer(), "edevlet")
	set(orgA, `{"taxpayer_official_portals":[]}`)
	same(taxpayer())

	rec := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/v1/tenant/official-portals", nil)
	h.Office(rec, r.WithContext(orgctx.WithScope(r.Context(), orgctx.Scope{ID: orgA, UUID: uuid.New()})))
	var env struct {
		Data OfficeList `json:"data"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &env) != nil {
		t.Fatalf("office: %d %s", rec.Code, rec.Body.String())
	}
	if len(env.Data.Portals) != len(catalogue) {
		t.Fatalf("office sees %d of %d portals", len(env.Data.Portals), len(catalogue))
	}
	for _, p := range env.Data.Portals {
		if p.Shown {
			t.Errorf("%s is shown after the office turned all off", p.Key)
		}
	}

	d.EndEngagement(t, eng)
	same(taxpayer(), "dijital_vergi_dairesi", "earsiv_portal")
}
