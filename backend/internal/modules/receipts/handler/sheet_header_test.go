package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/sheet"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
)

// A sheet whose headers are not the template's answers its own code, so the
// office's drop zone can hand the file to the common Excel import (column
// mapping); other invalid sheets stay VALIDATION_ERROR.
func TestWriteErrorSheetHeaderNotFound(t *testing.T) {
	cases := []struct {
		name string
		err  error
		code string
	}{
		{"no header", fmt.Errorf("%w: %w", usecase.ErrInvalid, sheet.ErrNoHeader), SheetHeaderNotFound},
		{"other invalid", fmt.Errorf("%w: file must be 1 byte to 10 MB", usecase.ErrInvalid), "VALIDATION_ERROR"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			WriteError(rec, httptest.NewRequest(http.MethodPost, "/", nil), c.err)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
			var body struct {
				Error struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("body: %v (%s)", err, rec.Body.String())
			}
			if body.Error.Code != c.code {
				t.Fatalf("code = %q, want %q", body.Error.Code, c.code)
			}
		})
	}
}
