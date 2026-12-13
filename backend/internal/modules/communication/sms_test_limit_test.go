package communication

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
)

type smsCountLimiter struct{ n map[string]int }

func (c *smsCountLimiter) Allow(_ context.Context, action, subject string, limit int, _ time.Duration) (bool, time.Duration) {
	c.n[action+"|"+subject]++
	return c.n[action+"|"+subject] <= limit, time.Minute
}

func smsReq(org int64, body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r.Body = io.NopCloser(strings.NewReader(body))
	return r.WithContext(orgctx.WithScope(r.Context(), orgctx.Scope{ID: org}))
}

// Test SMS sends and connection tests are capped per office: past the cap
// the answer is 429 and NetGSM is not called.
func TestSMSTestsAreCapped(t *testing.T) {
	h := NewHandler(nil)
	h.SetRateLimiter(&smsCountLimiter{n: map[string]int{}})
	for i := 0; i < testSMSLimit; i++ {
		if !h.allowTestSMS(httptest.NewRecorder(), smsReq(3, "")) {
			t.Fatalf("test %d refused", i+1)
		}
	}
	// svc is nil: reaching the service would panic.
	w := httptest.NewRecorder()
	h.TestMessage(w, smsReq(3, `{"phone":"05000000000"}`))
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("test message over the cap: %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.TestConnection(w, smsReq(3, ""))
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("test connection over the cap: %d", w.Code)
	}
	if !h.allowTestSMS(httptest.NewRecorder(), smsReq(4, "")) {
		t.Fatal("other office refused")
	}
	if !NewHandler(nil).allowTestSMS(httptest.NewRecorder(), smsReq(3, "")) {
		t.Fatal("nil limiter refused")
	}
}
