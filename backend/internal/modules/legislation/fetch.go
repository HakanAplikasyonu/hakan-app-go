package legislation

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// UserAgent names the fetcher politely (no contact data).
const UserAgent = "Mozilla/5.0 (compatible; MevzuatAkisi/1.0; gunluk fihrist okuyucu)"

// maxPage caps a page read (the index is about 200 KB).
const maxPage = 4 << 20

// ErrNoIssue: no (mükerrer) issue for that day.
var ErrNoIssue = errors.New("legislation: no issue for that day")

// Client reads the Resmî Gazete index pages.
type Client struct {
	// HTTP is the egress client (EGRESS_PROXY_URL / EGRESS_PROXY_HOSTS);
	// nil uses a client with a 30 s timeout.
	HTTP    *http.Client
	BaseURL string
}

func (c Client) base() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return DefaultBaseURL
}

// IndexURL is the address of a day's index: the home page for today,
// /DD.MM.YYYY for a past day, /fihrist?tarih=YYYY-MM-DD&mukerrer=1 for
// the mükerrer issue.
func (c Client) IndexURL(day time.Time, today, repeated bool) string {
	switch {
	case repeated:
		return c.base() + "/fihrist?tarih=" + day.Format("2006-01-02") + "&mukerrer=1"
	case today:
		return c.base() + "/"
	default:
		return c.base() + "/" + day.Format("02.01.2006")
	}
}

// Index reads a day's index page. A day without a mükerrer issue answers
// with a redirect to the home page: ErrNoIssue (redirects are not
// followed).
func (c Client) Index(ctx context.Context, day time.Time, today, repeated bool) ([]byte, error) {
	hc := http.Client{Timeout: 30 * time.Second}
	if c.HTTP != nil {
		hc = *c.HTTP
		if hc.Timeout == 0 || hc.Timeout > 30*time.Second {
			hc.Timeout = 30 * time.Second
		}
	}
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.IndexURL(day, today, repeated), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "text/html")
	req.Header.Set("Accept-Language", "tr")
	resp, err := hc.Do(req)
	if err != nil {
		return nil, fmt.Errorf("legislation: fetch %s: %w", day.Format("2006-01-02"), err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 300 && resp.StatusCode < 400):
		return nil, ErrNoIssue
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("legislation: fetch %s: status %d", day.Format("2006-01-02"), resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxPage))
}
