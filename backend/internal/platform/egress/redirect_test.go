package egress

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func redirectReq(t *testing.T, from, to string, hops int) (*http.Request, []*http.Request) {
	t.Helper()
	first, err := http.NewRequest(http.MethodGet, from, nil)
	if err != nil {
		t.Fatal(err)
	}
	next, err := http.NewRequest(http.MethodGet, to, nil)
	if err != nil {
		t.Fatal(err)
	}
	via := []*http.Request{first}
	for len(via) < hops {
		via = append(via, first)
	}
	return next, via
}

func TestCheckRedirectPolicy(t *testing.T) {
	t.Parallel()
	direct := Config{}
	proxied := Config{ProxyURL: "http://proxy.invalid:3128", ProxyHosts: []string{".isnet.invalid"}}
	cases := []struct {
		name     string
		cfg      Config
		from, to string
		hops     int
		ok       bool
	}{
		{"same host", direct, "https://api.example.invalid/a", "https://api.example.invalid/b", 1, true},
		{"same host, allowlisted", proxied, "https://ws.isnet.invalid/a", "https://ws.isnet.invalid/b", 1, true},
		{"public host, not allowlisted", direct, "https://api.example.invalid/a", "https://192.0.2.10/b", 1, true},
		{"allowlisted host to another host", proxied, "https://ws.isnet.invalid/a", "https://192.0.2.10/b", 1, false},
		{"allowlisted host to a sibling", proxied, "https://ws.isnet.invalid/a", "https://other.isnet.invalid/b", 1, false},
		{"loopback", direct, "https://api.example.invalid/a", "http://127.0.0.1:8080/", 1, false},
		{"localhost name", direct, "https://api.example.invalid/a", "http://localhost/", 1, false},
		{"private", direct, "https://api.example.invalid/a", "http://10.1.2.3/", 1, false},
		{"link-local metadata", direct, "https://api.example.invalid/a", "http://169.254.169.254/latest", 1, false},
		{"ipv6 loopback", direct, "https://api.example.invalid/a", "http://[::1]/", 1, false},
		{"unspecified", direct, "https://api.example.invalid/a", "http://0.0.0.0/", 1, false},
		{"scheme", direct, "https://api.example.invalid/a", "ftp://api.example.invalid/b", 1, false},
		{"too many", direct, "https://api.example.invalid/a", "https://api.example.invalid/b", maxRedirects, false},
	}
	for _, tc := range cases {
		req, via := redirectReq(t, tc.from, tc.to, tc.hops)
		err := tc.cfg.checkRedirect(req, via)
		if tc.ok && err != nil {
			t.Errorf("%s: refused: %v", tc.name, err)
		}
		if !tc.ok && !errors.Is(err, ErrRedirectRefused) {
			t.Errorf("%s: followed (err=%v)", tc.name, err)
		}
	}
}

type failingDoer struct{ err error }

func (f failingDoer) Do(*http.Request) (*http.Response, error) { return nil, f.err }

// The stored status (shown on the platform page) carries a fixed text; the
// cause stays in the returned error for the log and the alarm.
func TestCheckStatusHidesCause(t *testing.T) {
	t.Parallel()
	cause := errors.New("proxyconnect tcp: dial tcp 10.0.0.9:3128: connect: connection refused")
	st, err := Check(t.Context(), failingDoer{cause}, Config{CheckURL: "http://ip-check.invalid/"}, time.Now())
	if !errors.Is(err, ErrCheck) || !strings.Contains(err.Error(), "10.0.0.9") {
		t.Fatalf("returned error must keep the cause: %v", err)
	}
	if st.Error != ErrCheck.Error() || strings.Contains(st.Error, "10.0.0.9") {
		t.Fatalf("status error %q", st.Error)
	}
}

// End to end through the client: a same-host redirect is followed; a
// redirect to another (loopback) host name is refused before any request
// reaches it.
func TestHTTPClientRefusesInternalRedirect(t *testing.T) {
	t.Parallel()
	var internalHits int
	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		internalHits++
		_, _ = fmt.Fprint(w, "internal")
	}))
	defer internal.Close()
	iu, _ := url.Parse(internal.URL)
	internalByName := "http://localhost:" + iu.Port() + "/"

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/same":
			http.Redirect(w, r, "/final", http.StatusFound)
		case "/final":
			_, _ = fmt.Fprint(w, "final")
		case "/away":
			http.Redirect(w, r, internalByName, http.StatusFound)
		}
	}))
	defer upstream.Close()

	hc, err := Config{}.HTTPClient(5 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := hc.Get(upstream.URL + "/same")
	if err != nil {
		t.Fatalf("same-host redirect: %v", err)
	}
	_ = resp.Body.Close()
	if resp.Request.URL.Path != "/final" {
		t.Fatalf("same-host redirect not followed: %s", resp.Request.URL)
	}

	_, err = hc.Get(upstream.URL + "/away")
	if err == nil || !errors.Is(err, ErrRedirectRefused) || !strings.Contains(err.Error(), "internal address") {
		t.Fatalf("redirect to an internal host: %v", err)
	}
	if internalHits != 0 {
		t.Fatal("the internal host was called")
	}
}
