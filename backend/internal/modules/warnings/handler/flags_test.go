package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

type fakeFlags struct {
	sub engine.Subject
	in  usecase.FlagInput
	err error
}

func (f *fakeFlags) Set(_ context.Context, s engine.Subject, in usecase.FlagInput) (usecase.FlagResult, error) {
	f.sub, f.in = s, in
	return usecase.FlagResult{Flagged: in.Flagged}, f.err
}

func TestFlagRecord(t *testing.T) {
	ff := &fakeFlags{}
	h := (&Handler{}).WithFlags(ff)
	rec := uuid.New()
	call := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(body))
		r = r.WithContext(engagementctx.WithScope(r.Context(), engagementctx.Scope{ID: 5, OrganizationID: 4, TaxpayerID: 6}))
		w := httptest.NewRecorder()
		h.FlagRecord(w, r)
		return w
	}
	w := call(`{"entity_type":"expense","entity_uuid":"` + rec.String() + `","period":"2026-10","flagged":true,"note":"bak"}`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"flagged":true`) {
		t.Fatalf("flag = %d %s", w.Code, w.Body)
	}
	if ff.sub != (engine.Subject{OrganizationID: 4, EngagementID: 5, TaxpayerID: 6}) || ff.in.EntityUUID != rec || ff.in.Note != "bak" {
		t.Fatalf("got %+v %+v", ff.sub, ff.in)
	}
	if w := call(`{"entity_type":"expense","extra":1}`); w.Code != http.StatusBadRequest {
		t.Fatalf("unknown field = %d", w.Code)
	}
	ff.err = usecase.ErrFlagRecord
	if w := call(`{"entity_type":"expense","entity_uuid":"` + rec.String() + `","period":"2026-10"}`); w.Code != http.StatusNotFound {
		t.Fatalf("unknown record = %d", w.Code)
	}
	ff.err = usecase.ErrInvalid
	if w := call(`{"entity_type":"x"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid = %d", w.Code)
	}
	if w := httptest.NewRecorder(); func() int { (&Handler{}).FlagRecord(w, httptest.NewRequest(http.MethodPost, "/x", nil)); return w.Code }() != http.StatusInternalServerError {
		t.Fatalf("unconfigured = %d", w.Code)
	}
}
