package webservice

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

type countLimiter struct{ n map[string]int }

func (c *countLimiter) Allow(_ context.Context, action, subject string, limit int, _ time.Duration) (bool, time.Duration) {
	c.n[action+"|"+subject]++
	return c.n[action+"|"+subject] <= limit, time.Minute
}

// Credential saves (each one a live try at the bank) are capped per
// connection: past the cap the answer is 429.
func TestCredentialTriesAreCapped(t *testing.T) {
	h := NewHandler(nil).WithLimiter(&countLimiter{n: map[string]int{}})
	id := uuid.New()
	req := func() *http.Request { return httptest.NewRequest(http.MethodPut, "/", nil) }
	for i := 0; i < credentialTryLimit; i++ {
		if !h.allowTry(httptest.NewRecorder(), req(), 3, id) {
			t.Fatalf("try %d refused", i+1)
		}
	}
	w := httptest.NewRecorder()
	if h.allowTry(w, req(), 3, id) || w.Code != http.StatusTooManyRequests {
		t.Fatalf("over the cap: status %d", w.Code)
	}
	if !h.allowTry(httptest.NewRecorder(), req(), 3, uuid.New()) {
		t.Fatal("other connection refused")
	}
}
