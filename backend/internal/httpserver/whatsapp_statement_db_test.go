package httpserver

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWhatsAppBankStatement (#780): "Banka ekstresi olarak kaydet" sends a
// CSV statement through the extension's capture endpoint into the panel's
// statement import (same parser, same account matching): the picked bank
// account gets the movements, the same file again imports nothing, a file
// whose columns are unknown answers STATEMENT_LAYOUT_UNKNOWN and a photo is
// refused.
func TestWhatsAppBankStatement(t *testing.T) {
	e := newSweepEnv(t)
	eng := e.param(t, "engagementUuid", "")
	base := "/v1/tenant/engagements/" + eng

	rec := e.do(t, http.MethodPost, base+"/cash-boxes",
		sweepCase{body: `{"bank_account_number":"77001234","name":"WhatsApp ekstre TL"}`}, false)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("cash box: %d %s", rec.Code, rec.Body)
	}
	var box struct {
		Data struct {
			UUID string `json:"uuid"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &box)
	if box.Data.UUID == "" {
		t.Fatalf("cash box: %s", rec.Body)
	}
	csv, err := os.ReadFile(filepath.Join(e.backend, "..", "e2e", "fixtures", "whatsapp-ekstre.csv"))
	if err != nil {
		t.Fatal(err)
	}
	save := func(fileName, body string, fields map[string]string) (int, waStatementCapture) {
		t.Helper()
		rec := e.do(t, http.MethodPost, base+"/whatsapp/captures",
			sweepCase{file: "file", fileName: fileName, fileBody: body, fields: fields}, false)
		var out struct {
			Data  waStatementCapture `json:"data"`
			Error struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		out.Data.code = out.Error.Code
		return rec.Code, out.Data
	}
	fields := map[string]string{"target": "bank_statement", "chat_key": "905551112233@c.us", "cash_box_uuid": box.Data.UUID}

	code, got := save("ekstre-kasim.csv", string(csv), fields)
	if code != http.StatusCreated || got.Target != "bank_statement" || got.BankStatement == nil ||
		got.BankStatement.Inserted != 3 || got.BankStatement.Lines != 3 || got.BankStatement.Format != "csv" || got.Replayed {
		t.Fatalf("first save: %d %+v %+v", code, got, got.BankStatement)
	}
	if got.Taxpayer.Title == "" || got.BankStatement.ImportID == "" {
		t.Fatalf("taxpayer / import id missing: %+v", got)
	}
	// The movements are on the picked account, like a panel import.
	rec = e.do(t, http.MethodGet, base+"/bank-transactions?limit=50&cash_box_uuid="+box.Data.UUID, sweepCase{}, false)
	if rec.Code != http.StatusOK || strings.Count(rec.Body.String(), `"cash_box_name":"WhatsApp ekstre TL"`) != 3 {
		t.Fatalf("transactions: %d %s", rec.Code, rec.Body)
	}
	// #780: the server matched them and proposed accounts (the panel upload
	// asks from the browser; WhatsApp has no browser step).
	rec = e.do(t, http.MethodGet, base+"/bank-postings?period=2026-11&limit=50", sweepCase{}, false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"account_code":"`) {
		t.Fatalf("account suggestions after a WhatsApp statement: %d %s", rec.Code, rec.Body)
	}

	// The same file again: nothing new (a replay answers 200, like every capture).
	code, again := save("ekstre-kasim.csv", string(csv), fields)
	if code != http.StatusOK || again.BankStatement == nil || again.BankStatement.Inserted != 0 || !again.Replayed {
		t.Fatalf("second save: %d %+v %+v", code, again, again.BankStatement)
	}

	// Unknown columns: imported from the panel instead.
	if code, bad := save("baska.csv", "Gün;Metin;Para\n01.11.2026;X;5,00\n", fields); code != http.StatusUnprocessableEntity || bad.code != "STATEMENT_LAYOUT_UNKNOWN" {
		t.Fatalf("unknown layout: %d %q", code, bad.code)
	}
	// A statement photo (#1167) that cannot be read (no reader here) is
	// never lost: nothing is imported, it waits for a check with the file
	// kept; the same photo again does not add a second one.
	photo := pngOf(0xe1)
	code, ph := save("ekstre.png", photo, fields)
	if code != http.StatusCreated || ph.BankStatement == nil || ph.BankStatement.Status != "pending" ||
		ph.BankStatement.Reason != "UNREADABLE" || ph.BankStatement.ReviewUUID == "" || ph.BankStatement.Inserted != 0 {
		t.Fatalf("photo: %d %+v %+v", code, ph, ph.BankStatement)
	}
	if code, again := save("ekstre.png", photo, fields); code != http.StatusOK || !again.Replayed || again.BankStatement == nil ||
		again.BankStatement.ReviewUUID != ph.BankStatement.ReviewUUID {
		t.Fatalf("photo again: %d %+v", code, again)
	}
	rec = e.do(t, http.MethodGet, base+"/bank-statements/reviews", sweepCase{}, false)
	if rec.Code != http.StatusOK || strings.Count(rec.Body.String(), `"reason":"UNREADABLE"`) != 1 || !strings.Contains(rec.Body.String(), `"has_file":true`) {
		t.Fatalf("reviews: %d %s", rec.Code, rec.Body)
	}
	rec = e.do(t, http.MethodGet, base+"/bank-statements/reviews/"+ph.BankStatement.ReviewUUID+"/file", sweepCase{}, false)
	if rec.Code != http.StatusOK || rec.Body.String() != photo || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("kept file: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	rec = e.do(t, http.MethodPost, base+"/bank-statements/reviews/"+ph.BankStatement.ReviewUUID+"/dismiss", sweepCase{}, false)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("dismiss: %d %s", rec.Code, rec.Body)
	}

	// The import can be undone from the panel like any other.
	rec = e.do(t, http.MethodDelete, base+"/bank-statements/"+got.BankStatement.ImportID, sweepCase{}, false)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"deleted":3`) {
		t.Fatalf("undo: %d %s", rec.Code, rec.Body)
	}
}

type waStatementCapture struct {
	Target   string `json:"target"`
	Replayed bool   `json:"replayed"`
	Taxpayer struct {
		Title string `json:"title"`
	} `json:"taxpayer"`
	BankStatement *struct {
		ImportID   string `json:"import_id"`
		Format     string `json:"format"`
		Lines      int    `json:"lines"`
		Inserted   int    `json:"inserted"`
		Status     string `json:"status"`
		Reason     string `json:"reason"`
		ReviewUUID string `json:"review_uuid"`
	} `json:"bank_statement"`
	code string
}
