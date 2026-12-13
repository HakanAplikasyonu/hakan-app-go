package easytrade

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

type countLimiter struct{ n map[string]int }

func (c *countLimiter) Allow(_ context.Context, action, subject string, limit int, _ time.Duration) (bool, time.Duration) {
	c.n[action+"|"+subject]++
	return c.n[action+"|"+subject] <= limit, time.Minute
}

func tryReq(taxpayer int64) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	return r.WithContext(engagementctx.WithScope(r.Context(), engagementctx.Scope{TaxpayerID: taxpayer}))
}

// Credential tries (connect, test) are capped per taxpayer: past the cap the
// answer is 429 and the provider is not called.
func TestCredentialTriesAreCapped(t *testing.T) {
	h := NewHandler(nil).WithLimiter(&countLimiter{n: map[string]int{}})
	for i := 0; i < credentialTryLimit; i++ {
		if !h.allowTry(httptest.NewRecorder(), tryReq(7)) {
			t.Fatalf("try %d refused", i+1)
		}
	}
	w := httptest.NewRecorder()
	if h.allowTry(w, tryReq(7)) {
		t.Fatal("try over the cap allowed")
	}
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("status %d", w.Code)
	}
	// The cap is refused before the body is read or the provider is called.
	w = httptest.NewRecorder()
	req := tryReq(7)
	req.Body = io.NopCloser(strings.NewReader(`{}`))
	h.connect(w, req) // svc is nil: reaching the provider would panic
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("connect over the cap: %d", w.Code)
	}
	// Another taxpayer has its own budget.
	if !h.allowTry(httptest.NewRecorder(), tryReq(8)) {
		t.Fatal("other taxpayer refused")
	}
	// No limiter configured: always allowed.
	if !NewHandler(nil).allowTry(httptest.NewRecorder(), tryReq(7)) {
		t.Fatal("nil limiter refused")
	}
}
