package httpserver

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// SGK hizmet listesi uçları: liste ve düzeltme yanıtında TCKN maskeli,
// dosyada tam. Yetki (dosya için tenant.payroll.sgk_export, salt okur
// alamaz) yetki matrisinde (authz_table_test). Yalnızca sahte TCKN.
func TestSGKServiceListEndpoints(t *testing.T) {
	e := newSweepEnv(t)
	eng := e.param(t, "engagementUuid", "")
	base := "/v1/tenant/engagements/" + eng + "/payroll"
	const tckn1, tckn2 = "11111111110", "12345678950"

	csv := "Adı Soyadı;TC Kimlik No;Gün;Brüt Ücret;SGK İşçi Payı;İşsizlik İşçi Payı;Net Ücret\n" +
		"Hizmet Bir;" + tckn1 + ";30;30.000,00;4.200,00;300,00;25.500,00\n" +
		"Hizmet İki;" + tckn2 + ";25;25.000,00;3.500,00;250,00;21.250,00\n"
	rec := e.do(t, http.MethodPost, base+"/imports", sweepCase{file: "file", fileName: "bordro.csv", fileBody: csv,
		fields: map[string]string{"period": "2026-05"}}, false)
	if rec.Code != http.StatusCreated {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}

	var env struct {
		Data struct {
			Ready bool `json:"ready"`
			Lines []struct {
				EmployeeUUID     string `json:"employee_uuid"`
				NationalIDMasked string `json:"national_id_masked"`
				MissingDays      int    `json:"missing_days"`
				Issues           []struct {
					Code string `json:"code"`
				} `json:"issues"`
			} `json:"lines"`
			Catalog struct {
				DocumentTypes []struct {
					Code string `json:"code"`
				} `json:"document_types"`
			} `json:"catalog"`
		} `json:"data"`
	}
	rec = e.do(t, http.MethodGet, base+"/sgk-service/2026-05", sweepCase{}, false)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), tckn1) || strings.Contains(rec.Body.String(), tckn2) {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Data.Ready || len(env.Data.Lines) != 2 || env.Data.Lines[0].NationalIDMasked != "111******10" ||
		env.Data.Lines[1].MissingDays != 6 || len(env.Data.Catalog.DocumentTypes) == 0 {
		t.Fatalf("list %+v", env.Data)
	}

	// Eksik gün nedeni yok: dosya 422, yanıtta TCKN yok.
	rec = e.do(t, http.MethodGet, base+"/sgk-service/2026-05/export?format=csv", sweepCase{}, false)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "SGK_MISSING_DAY_REASON") ||
		strings.Contains(rec.Body.String(), tckn2) {
		t.Fatalf("incomplete export: %d %s", rec.Code, rec.Body)
	}

	// Katalog dışı neden reddedilir; katalogdaki kaydedilir.
	path := base + "/sgk-service/2026-05/employees/" + env.Data.Lines[1].EmployeeUUID
	if rec = e.do(t, http.MethodPatch, path, sweepCase{body: `{"missing_day_reason":"02"}`}, false); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad reason: %d %s", rec.Code, rec.Body)
	}
	rec = e.do(t, http.MethodPatch, path, sweepCase{body: `{"missing_day_reason":"21","occupation_code":"2411.01"}`}, false)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), tckn2) || !strings.Contains(rec.Body.String(), `"missing_day_reason":"21"`) {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body)
	}

	rec = e.do(t, http.MethodGet, base+"/sgk-service/2026-05/export?format=csv", sweepCase{}, false)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") ||
		rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rec.Body.String(), ";"+tckn2+";Hizmet;İki;01;00000;25;") {
		t.Fatalf("export: %d %q %s", rec.Code, rec.Header(), rec.Body)
	}
	if rec = e.do(t, http.MethodGet, base+"/sgk-service/2026-5", sweepCase{}, false); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad period: %d", rec.Code)
	}
}
