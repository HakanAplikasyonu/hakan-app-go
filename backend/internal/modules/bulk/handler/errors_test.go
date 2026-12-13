package handler

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	bulkusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/bulk/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/bulkengine"
)

// A database error while resolving the targets is a generic 500 (with the
// request id in meta); only a bad target is a 400 with its reason.
func TestWriteErrHidesInternalErrors(t *testing.T) {
	t.Parallel()
	const raw = `ERROR: relation "users" does not exist (SQLSTATE 42P01)`
	rec := httptest.NewRecorder()
	writeErr(rec, httptest.NewRequest(http.MethodPost, "/", nil), fmt.Errorf("bulk: resolve targets: %w", errors.New(raw)))
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "SQLSTATE") || strings.Contains(rec.Body.String(), "relation") {
		t.Fatalf("internal error: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	bad := fmt.Errorf("%w: %v", bulkusecase.ErrInvalidRequest, fmt.Errorf("%w: no target ids", bulkengine.ErrInvalidTarget))
	writeErr(rec, httptest.NewRequest(http.MethodPost, "/", nil), bad)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "no target ids") {
		t.Fatalf("bad target: %d %s", rec.Code, rec.Body.String())
	}
}
