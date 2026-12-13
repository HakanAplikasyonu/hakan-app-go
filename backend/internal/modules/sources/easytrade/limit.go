package easytrade

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// RateLimiter is a fixed-window limiter (satisfied by *ratelimit.Limiter).
type RateLimiter interface {
	Allow(ctx context.Context, action, subject string, limit int, window time.Duration) (bool, time.Duration)
}

// WithLimiter caps the calls that try credentials at the provider (connect,
// test) per taxpayer: without a cap the panel could be used to guess
// passwords or keys, or to get the taxpayer's account locked.
func (h *Handler) WithLimiter(l RateLimiter) *Handler {
	h.limiter = l
	return h
}

// Credential tries per taxpayer and window.
const (
	credentialTryLimit  = 10
	credentialTryWindow = 10 * time.Minute
)

// allowTry reports whether another credential try is allowed; over the cap
// it answers 429.
func (h *Handler) allowTry(w http.ResponseWriter, r *http.Request) bool {
	if h.limiter == nil {
		return true
	}
	ok, retry := h.limiter.Allow(r.Context(), "easytrade_credential_try", strconv.FormatInt(tp(r), 10), credentialTryLimit, credentialTryWindow)
	if ok {
		return true
	}
	if retry > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())+1))
	}
	response.TooManyRequests(w, r, "")
	return false
}
