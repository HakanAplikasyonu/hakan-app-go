package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
)

// An impersonating admin cannot add or remove the user's sign-in methods:
// a linked Apple/Google identity would outlive the impersonation.
func TestIdentityChangesRefusedWhileImpersonating(t *testing.T) {
	h := &Handler{}
	admin := uuid.New()
	p := authctx.Principal{UserID: uuid.New(), ImpersonatorUserID: &admin}
	for _, c := range []struct {
		method, path string
		fn           http.HandlerFunc
	}{
		{http.MethodPost, "/v1/auth/identities/apple/native", h.LinkNativeIdentity},
		{http.MethodDelete, "/v1/auth/identities/google", h.UnlinkIdentity},
	} {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader(`{"id_token":"x"}`))
		req = req.WithContext(authctx.WithPrincipal(req.Context(), p))
		w := httptest.NewRecorder()
		c.fn(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("%s %s: status %d", c.method, c.path, w.Code)
		}
	}
}
