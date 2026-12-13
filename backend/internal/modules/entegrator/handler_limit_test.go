package entegrator

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

type countLimiter struct {
	n        map[string]int
	subjects []string
}

func (c *countLimiter) Allow(_ context.Context, action, subject string, limit int, _ time.Duration) (bool, time.Duration) {
	c.n[action+"|"+subject]++
	c.subjects = append(c.subjects, subject)
	return c.n[action+"|"+subject] <= limit, time.Minute
}

// Credential tries (test, save) are capped per connection: past the cap the
// answer is 429 and the integrator is not called.
func TestCredentialTriesAreCapped(t *testing.T) {
	lim := &countLimiter{n: map[string]int{}}
	h := NewHandler(nil).WithLimiter(lim)
	id := uuid.New()
	for i := 0; i < credentialTryLimit; i++ {
		w := httptest.NewRecorder()
		if !h.allowTry(w, httptest.NewRequest(http.MethodPost, "/", nil), 7, id) {
			t.Fatalf("try %d refused", i+1)
		}
	}
	w := httptest.NewRecorder()
	if h.allowTry(w, httptest.NewRequest(http.MethodPost, "/", nil), 7, id) {
		t.Fatal("try over the cap allowed")
	}
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("status %d", w.Code)
	}
	// Another connection has its own budget.
	if !h.allowTry(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), 7, uuid.New()) {
		t.Fatal("other connection refused")
	}
	// No limiter configured: always allowed.
	if !NewHandler(nil).allowTry(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), 7, id) {
		t.Fatal("nil limiter refused")
	}
}
