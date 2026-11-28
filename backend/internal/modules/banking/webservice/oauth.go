package webservice

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// TokenSource fetches and caches an OAuth 2.0 client_credentials token
// (Garanti BBVA API Store, Kuveyt Türk API Market). The client secret is
// sent only in the token request body; it is never logged nor kept here —
// the cache key is a hash of the client id and secret.
type TokenSource struct {
	URL   string
	Scope string
	HTTP  *http.Client
	// Now is the clock (tests); nil: time.Now.
	Now func() time.Time

	mu    sync.Mutex
	key   [32]byte
	token string
	until time.Time
}

// tokenSkew renews a token this long before the bank's expiry.
const tokenSkew = 30 * time.Second

// maxTokenBody bounds the token answer.
const maxTokenBody = 1 << 20

func (s *TokenSource) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Invalidate drops the cached token (the bank answered 401 to it).
func (s *TokenSource) Invalidate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token, s.until = "", time.Time{}
}

// Token returns a valid access token for the client, from the cache when it
// has not expired.
func (s *TokenSource) Token(ctx context.Context, clientID, clientSecret string) (string, error) {
	if s.URL == "" {
		return "", &Error{Reason: ReasonNotConfigured, Message: "token adresi tanımlı değil"}
	}
	key := sha256.Sum256([]byte(clientID + "\x00" + clientSecret))
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token != "" && s.key == key && s.now().Before(s.until) {
		return s.token, nil
	}
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {clientID}, "client_secret": {clientSecret}}
	if s.Scope != "" {
		form.Set("scope", s.Scope)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.URL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	hc := s.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	res, err := hc.Do(req)
	if err != nil {
		return "", &Error{Reason: ReasonBankError, Message: "token isteği ulaşmadı: " + err.Error()}
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxTokenBody))
	if err != nil {
		return "", &Error{Reason: ReasonBankError, Message: "token yanıtı okunamadı: " + err.Error()}
	}
	var body struct {
		AccessToken string      `json:"access_token"`
		ExpiresIn   json.Number `json:"expires_in"`
		Error       string      `json:"error"`
		Description string      `json:"error_description"`
	}
	jerr := json.Unmarshal(raw, &body)
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden || body.Error == "invalid_client" || body.Error == "unauthorized_client":
		return "", &Error{Reason: ReasonBadCredentials, Code: fmt.Sprintf("HTTP %d %s", res.StatusCode, body.Error), Message: "banka uygulama kimliğini (client id / secret) kabul etmedi"}
	case res.StatusCode == http.StatusTooManyRequests:
		return "", &Error{Reason: ReasonRateLimited, Code: "HTTP 429"}
	case res.StatusCode >= 500:
		return "", &Error{Reason: ReasonBankError, Code: fmt.Sprintf("HTTP %d", res.StatusCode)}
	case res.StatusCode >= 400:
		return "", &Error{Reason: ReasonInvalidRequest, Code: fmt.Sprintf("HTTP %d %s", res.StatusCode, body.Error), Message: body.Description}
	case jerr != nil || body.AccessToken == "":
		return "", &Error{Reason: ReasonUnreadable, Code: fmt.Sprintf("HTTP %d", res.StatusCode), Message: "token yanıtında access_token yok"}
	}
	ttl := time.Hour
	if n, err := body.ExpiresIn.Int64(); err == nil && n > 0 {
		ttl = time.Duration(n) * time.Second
	}
	if ttl > tokenSkew*2 {
		ttl -= tokenSkew
	}
	s.key, s.token, s.until = key, body.AccessToken, s.now().Add(ttl)
	return s.token, nil
}
