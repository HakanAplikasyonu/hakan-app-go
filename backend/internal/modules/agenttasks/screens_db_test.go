package agenttasks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/middleware"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

// sampleScreenReport is what the desktop sends; a VKN, an IBAN, an e-mail
// and an amount slipped into label texts are masked again on the server.
func sampleScreenReport(step string) map[string]any {
	return map[string]any{
		"format": ScreenReportFormat, "map_version": "placeholder-3", "created_at": "2026-11-29T10:00:00Z",
		"screens": []any{map[string]any{
			"step": step, "captured_at": "2026-11-29T10:00:00Z",
			"url_path": "agiris.luca.com.tr/LUCA/fis.erp;jsessionid=ABC!123?firma=1288331521",
			"title":    "Fiş Aktarımı",
			"frames":   []any{map[string]any{"path": "0", "accessible": true, "url_path": "agiris.luca.com.tr/LUCA/fis.erp"}},
			"elements": []any{map[string]any{
				"frame": "0", "tag": "button", "id": "yukle", "text": "Yükle 1288331521",
				"aria_label": "ofis@ornek.com.tr", "selector": "#yukle", "unique": true,
				"options": []any{"TR33 0006 1005 1978 6457 8413 26", "1.250,00 TL"},
			}},
			"labels":    []any{map[string]any{"frame": "0", "tag": "th", "text": "Borç 12.345,67"}},
			"truncated": false,
		}},
	}
}

func screenInput(t *testing.T, rep any, agent uuid.UUID) ScreenReportInput {
	t.Helper()
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	return ScreenReportInput{AgentUUID: agent, Report: raw}
}

func TestScreenReportSaveMaskAndOfficeScope(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	agent := e.agent(t, "kesif-pc")
	info, err := e.svc.SaveScreenReport(ctx, e.sc, screenInput(t, sampleScreenReport("import"), agent))
	if err != nil {
		t.Fatal(err)
	}
	if info.ScreenCount != 1 || info.AgentName != "Ofis PC" || info.Report == nil || info.ExpiresAt.Before(info.CreatedAt.Add(ScreenReportRetention/2)) {
		t.Fatalf("info = %+v", info)
	}
	raw, _ := json.Marshal(info.Report)
	for _, leak := range []string{"1288331521", "TR33", "ofis@ornek", "1.250,00", "12.345,67", "jsessionid", "firma="} {
		if bytes.Contains(raw, []byte(leak)) {
			t.Errorf("report keeps %q: %s", leak, raw)
		}
	}
	sc := info.Report.Screens[0]
	if sc.URLPath != "agiris.luca.com.tr/LUCA/fis.erp" || sc.Elements[0].Selector != "#yukle" || sc.Elements[0].Text != "Yükle <vkn>" {
		t.Fatalf("screen = %+v", sc)
	}
	list, err := e.svc.ListScreenReports(ctx, e.sc)
	if err != nil || len(list) != 1 || list[0].Report != nil || list[0].UUID != info.UUID {
		t.Fatalf("list = %+v, %v", list, err)
	}

	// Another office sees nothing and cannot use this office's agent.
	other := Scope{OrganizationID: e.d.Organization(t), UserID: e.actor, ReadAll: true}
	if _, err := e.svc.GetScreenReport(ctx, other, info.UUID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other office get: %v", err)
	}
	if l, err := e.svc.ListScreenReports(ctx, other); err != nil || len(l) != 0 {
		t.Fatalf("other office list: %+v %v", l, err)
	}
	if _, err := e.svc.SaveScreenReport(ctx, other, screenInput(t, sampleScreenReport("home"), agent)); !errors.Is(err, ErrAgentUnknown) {
		t.Fatalf("other office with this agent: %v", err)
	}

	// Expired reports are not read.
	err = rls.System(ctx, e.d.Pool, "test: expire a screen report", func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE luca_screen_reports
			SET created_at = NOW() - interval '2 days', expires_at = NOW() - interval '1 day' WHERE uuid = $1`, info.UUID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.GetScreenReport(ctx, e.sc, info.UUID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired get: %v", err)
	}
}

func TestScreenReportRefusesValuesAndKeepsNewest(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	// An element with a value field is not a structure report.
	rep := sampleScreenReport("home")
	el := rep["screens"].([]any)[0].(map[string]any)["elements"].([]any)[0].(map[string]any)
	el["value"] = "gizli"
	if _, err := e.svc.SaveScreenReport(ctx, e.sc, screenInput(t, rep, uuid.Nil)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("value field: %v", err)
	}
	if _, err := e.svc.SaveScreenReport(ctx, e.sc, screenInput(t, sampleScreenReport("Ana Sayfa"), uuid.Nil)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad step: %v", err)
	}
	wrong := sampleScreenReport("home")
	wrong["format"] = "x"
	if _, err := e.svc.SaveScreenReport(ctx, e.sc, screenInput(t, wrong, uuid.Nil)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad format: %v", err)
	}
	for i := 0; i < ScreenReportKeep+2; i++ {
		if _, err := e.svc.SaveScreenReport(ctx, e.sc, screenInput(t, sampleScreenReport("home"), uuid.Nil)); err != nil {
			t.Fatal(err)
		}
	}
	list, err := e.svc.ListScreenReports(ctx, e.sc)
	if err != nil || len(list) != ScreenReportKeep {
		t.Fatalf("kept %d reports, %v", len(list), err)
	}
}

// An SGK report keeps its site in the stored JSON (no column): the list and
// the detail show it, an img element stays a bare selector and the 23-digit
// workplace registry number is masked. A report without a site is Luca's;
// an unknown site is refused.
func TestScreenReportSGKSite(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	rep := sampleScreenReport("login")
	rep["site"] = "sgk"
	rep["map_version"] = ""
	screen := rep["screens"].([]any)[0].(map[string]any)
	screen["url_path"] = "uyg.sgk.gov.tr/IsverenSistemi"
	screen["elements"] = []any{map[string]any{
		"frame": "0", "tag": "img", "id": "guvenlikKoduResmi", "selector": "#guvenlikKoduResmi", "unique": true,
	}, map[string]any{
		"frame": "0", "tag": "a", "id": "isyeri-12345678901234567890123", "text": "Sicil 46201 0101 1234567 034 1234", "unique": false,
	}}
	screen["labels"] = []any{map[string]any{"frame": "0", "tag": "h3", "text": "İşyeri Sicil No 12345678901234567890123"}}
	info, err := e.svc.SaveScreenReport(ctx, e.sc, screenInput(t, rep, uuid.Nil))
	if err != nil {
		t.Fatal(err)
	}
	if info.Site != ScreenSiteSGK || info.Report == nil || info.Report.Site != ScreenSiteSGK {
		t.Fatalf("info = %+v", info)
	}
	sc := info.Report.Screens[0]
	if img := sc.Elements[0]; img.Tag != "img" || img.Selector != "#guvenlikKoduResmi" {
		t.Fatalf("img = %+v", img)
	}
	if a := sc.Elements[1]; a.ID != "isyeri-<sicil>" || a.Text != "Sicil <sicil>" {
		t.Fatalf("sicil element = %+v", a)
	}
	if sc.Labels[0].Text != "İşyeri Sicil No <sicil>" {
		t.Fatalf("sicil label = %+v", sc.Labels[0])
	}
	raw, _ := json.Marshal(info.Report)
	for _, leak := range []string{"12345678901234567890123", "46201", "1234567"} {
		if bytes.Contains(raw, []byte(leak)) {
			t.Errorf("report keeps %q: %s", leak, raw)
		}
	}

	luca, err := e.svc.SaveScreenReport(ctx, e.sc, screenInput(t, sampleScreenReport("home"), uuid.Nil))
	if err != nil || luca.Site != ScreenSiteLuca || luca.Report.Site != ScreenSiteLuca {
		t.Fatalf("report without site = %+v, %v", luca, err)
	}
	list, err := e.svc.ListScreenReports(ctx, e.sc)
	if err != nil || len(list) != 2 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	sites := map[uuid.UUID]string{}
	for _, it := range list {
		sites[it.UUID] = it.Site
	}
	if sites[info.UUID] != ScreenSiteSGK || sites[luca.UUID] != ScreenSiteLuca {
		t.Fatalf("list sites = %v", sites)
	}

	bad := sampleScreenReport("home")
	bad["site"] = "gib"
	if _, err := e.svc.SaveScreenReport(ctx, e.sc, screenInput(t, bad, uuid.Nil)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown site: %v", err)
	}
}

// Only the office administrator: the owner and admin template roles carry
// the permission, the other office roles do not; without it the route
// answers 403 and stores nothing.
func TestScreenReportAdminOnly(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	rows, err := e.d.Pool.Query(ctx, `
		SELECT r.slug, EXISTS (SELECT 1 FROM role_permissions rp JOIN permissions p ON p.id = rp.permission_id
		                       WHERE rp.role_id = r.id AND p.slug = $1)
		FROM roles r WHERE r.scope = 'tenant' AND r.organization_id IS NULL`, ScreenReportPermission)
	if err != nil {
		t.Fatal(err)
	}
	roles := map[string]bool{}
	for rows.Next() {
		var slug string
		var has bool
		if err := rows.Scan(&slug, &has); err != nil {
			t.Fatal(err)
		}
		roles[slug] = has
	}
	rows.Close()
	if !roles["owner"] || !roles["admin"] {
		t.Fatalf("owner/admin lack %s: %v", ScreenReportPermission, roles)
	}
	for _, slug := range []string{"accountant", "member", "intern"} {
		if roles[slug] {
			t.Errorf("role %s has %s", slug, ScreenReportPermission)
		}
	}

	h := NewHandler(e.svc, nil)
	route := middleware.RequireTenantPermission(ScreenReportPermission)(http.HandlerFunc(h.saveScreenReport))
	body, _ := json.Marshal(map[string]any{"report": sampleScreenReport("home")})
	post := func(perms []string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/tenant/luca-screen-reports", bytes.NewReader(body))
		req = req.WithContext(orgctx.WithScope(req.Context(), orgctx.Scope{ID: e.sc.OrganizationID, Permissions: perms}))
		rec := httptest.NewRecorder()
		route.ServeHTTP(rec, req)
		return rec
	}
	if rec := post([]string{"tenant.journals.export", "tenant.agents.write", "tenant.journals.read"}); rec.Code != http.StatusForbidden {
		t.Fatalf("without admin permission: %d %s", rec.Code, rec.Body)
	}
	if l, _ := e.svc.ListScreenReports(ctx, e.sc); len(l) != 0 {
		t.Fatalf("stored without permission: %+v", l)
	}
	rec := post([]string{ScreenReportPermission})
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"screen_count":1`) {
		t.Fatalf("admin: %d %s", rec.Code, rec.Body)
	}
}
