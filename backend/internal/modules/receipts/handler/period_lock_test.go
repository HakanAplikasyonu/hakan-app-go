package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/usecase"
)

// #1130: a manual write into a locked period answers 409 PERIOD_LOCKED like
// the invoice manual paths, with the period in the details.
func TestWriteErrorPeriodLocked(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPatch, "/x", nil)
	WriteError(w, r, fmt.Errorf("x: %w", &usecase.PeriodLockedError{Period: "2026-10"}))
	if w.Code != http.StatusConflict {
		t.Fatalf("status %d", w.Code)
	}
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Details []struct {
				Field   string `json:"field"`
				Message string `json:"message"`
				Code    string `json:"code"`
			} `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != "PERIOD_LOCKED" || len(body.Error.Details) != 1 ||
		body.Error.Details[0].Field != "period" || body.Error.Details[0].Message != "2026-10" {
		t.Fatalf("%s", w.Body.String())
	}
}
