package httpserver

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTaxpayerSendsStatement (#780): the mükellef sends the bank statement
// from the mobile app ("Ekstre gönder"). The bank account list shows the
// office's accounts; a readable CSV lands on the picked account (201
// imported), the same file again adds nothing; a file whose columns are
// unknown is not lost but lands in the office's task list with the file
// (202 in_review), where the office imports it.
func TestTaxpayerSendsStatement(t *testing.T) {
	e := newSweepEnv(t)
	eng := e.param(t, "engagementUuid", "")
	base := "/v1/tenant/engagements/" + eng

	rec := e.do(t, http.MethodPost, base+"/cash-boxes",
		sweepCase{body: `{"bank_account_number":"77009876","name":"Mobil ekstre TL"}`}, false)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("cash box: %d %s", rec.Code, rec.Body)
	}
	var box struct {
		Data struct {
			UUID string `json:"uuid"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &box)

	// The taxpayer sees the account, with only the end of its number.
	rec = e.do(t, http.MethodGet, "/v1/taxpayer/bank-accounts", sweepCase{}, true)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"uuid":"`+box.Data.UUID+`"`) ||
		!strings.Contains(rec.Body.String(), `"iban_last4":"9876"`) || strings.Contains(rec.Body.String(), "77009876") {
		t.Fatalf("bank accounts: %d %s", rec.Code, rec.Body)
	}

	csv, err := os.ReadFile(filepath.Join(e.backend, "..", "e2e", "fixtures", "whatsapp-ekstre.csv"))
	if err != nil {
		t.Fatal(err)
	}
	send := func(name, body string) (int, statementSent) {
		t.Helper()
		rec := e.do(t, http.MethodPost, "/v1/taxpayer/bank-statements",
			sweepCase{file: "file", fileName: name, fileBody: body, fields: map[string]string{"cash_box_uuid": box.Data.UUID}}, true)
		var out struct {
			Data statementSent `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out.Data
	}

	code, got := send("ekstre-kasim.csv", string(csv))
	if code != http.StatusCreated || got.Status != "imported" || got.Inserted != 3 || got.Lines != 3 || got.ImportID == "" {
		t.Fatalf("first send: %d %+v", code, got)
	}
	rec = e.do(t, http.MethodGet, base+"/bank-transactions?limit=50&cash_box_uuid="+box.Data.UUID, sweepCase{}, false)
	if rec.Code != http.StatusOK || strings.Count(rec.Body.String(), `"cash_box_name":"Mobil ekstre TL"`) != 3 {
		t.Fatalf("transactions: %d %s", rec.Code, rec.Body)
	}
	if code, again := send("ekstre-kasim.csv", string(csv)); code != http.StatusCreated || again.Inserted != 0 {
		t.Fatalf("second send: %d %+v", code, again)
	}

	// Unknown columns: the office gets the file as a task.
	code, rev := send("baska.csv", "Gün;Metin;Para\n01.11.2026;X;5,00\n")
	if code != http.StatusAccepted || rev.Status != "in_review" || rev.Reason != "STATEMENT_LAYOUT_UNKNOWN" || rev.TaskUUID == "" {
		t.Fatalf("unknown layout: %d %+v", code, rev)
	}
	rec = e.do(t, http.MethodGet, base+"/document-tasks/"+rev.TaskUUID, sweepCase{}, false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Mobil ekstre TL – mükelleften gelen banka ekstresi") ||
		!strings.Contains(rec.Body.String(), `"status":"submitted"`) || !strings.Contains(rec.Body.String(), `"file_name":"baska.csv"`) {
		t.Fatalf("office task: %d %s", rec.Code, rec.Body)
	}
	// A second unreadable file joins the same open task.
	if code, rev2 := send("baska2.csv", "Gün;Metin;Para\n02.11.2026;Y;7,00\n"); code != http.StatusAccepted || rev2.TaskUUID != rev.TaskUUID {
		t.Fatalf("second unreadable file: %d %+v", code, rev2)
	}
	// Not a statement at all.
	if rec := e.do(t, http.MethodPost, "/v1/taxpayer/bank-statements",
		sweepCase{file: "file", fileName: "not.txt", fileBody: "\x00\x01\x02binary"}, true); rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("binary: %d %s", rec.Code, rec.Body)
	}
}

type statementSent struct {
	Status   string `json:"status"`
	Lines    int    `json:"lines"`
	Inserted int    `json:"inserted"`
	Skipped  int    `json:"skipped"`
	ImportID string `json:"import_id"`
	TaskUUID string `json:"task_uuid"`
	Reason   string `json:"reason"`
}
