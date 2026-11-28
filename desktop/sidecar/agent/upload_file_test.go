package agent

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Yardımcının rapor dosyası (sözleşme 1.6) çok parçalı gider: agent_uuid
// alanı ve "file" parçası; yalnızca ofis uçlarına.
func TestUploadFileMultipart(t *testing.T) {
	var gotAgent, gotName, gotBody string
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/tenant/agent-tasks/t-1/report-file", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			fail(w, 401, "UNAUTHENTICATED")
			return
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			fail(w, 400, "BAD_FORM")
			return
		}
		gotAgent = r.FormValue("agent_uuid")
		f, h, err := r.FormFile("file")
		if err != nil {
			fail(w, 400, "FILE_REQUIRED")
			return
		}
		defer func() { _ = f.Close() }()
		b, _ := io.ReadAll(f)
		gotName, gotBody = h.Filename, string(b)
		ok(w, 200, map[string]any{"uuid": "t-1", "status": "done"})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := NewClient(nil)
	c.SetBase(srv.URL)
	c.SetOrganization("ofis")
	c.setTokens(Tokens{AccessToken: "tok", RefreshToken: "r", ExpiresIn: 900})

	var out struct {
		UUID   string `json:"uuid"`
		Status string `json:"status"`
	}
	err := c.UploadFile(context.Background(), "/v1/tenant/agent-tasks/t-1/report-file",
		map[string]string{"agent_uuid": "a-1"}, "Mizan.xlsx", []byte("PKmizan"), &out)
	if err != nil || out.Status != "done" {
		t.Fatalf("upload %+v %v", out, err)
	}
	if gotAgent != "a-1" || gotName != "Mizan.xlsx" || gotBody != "PKmizan" {
		t.Fatalf("form = %q %q %q", gotAgent, gotName, gotBody)
	}
	if err := c.UploadFile(context.Background(), "/v1/auth/login", nil, "x", []byte("x"), nil); err == nil {
		t.Fatal("ofis dışı uca yükleme reddedilmeli")
	}
}
