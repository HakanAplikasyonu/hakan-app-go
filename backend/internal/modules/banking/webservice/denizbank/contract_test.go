package denizbank

// Contract test, the vakifbank pattern: a hung bank, a 5xx gateway page,
// and the live switch. CONTRACT_LIVE=1 with CONTRACT_DENIZBANK_CUSTOMER_NO,
// _SUBSCRIPTION_KEY and _IBAN (optional _ENDPOINT, default TestEndpoint)
// runs one read-only GetCorporateAccountTransactionList for yesterday. The
// first green live run is what lets Verified() become true.
// See docs/entegrator-sozlesme-testleri.md.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/webservice"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testutil/contract"
)

func TestDenizbankContract(t *testing.T) {
	ctx := context.Background()
	if env, ok := contract.Live("DENIZBANK", "CUSTOMER_NO", "SUBSCRIPTION_KEY", "IBAN"); ok {
		t.Run("live", func(t *testing.T) {
			ep := contract.Optional("DENIZBANK", "ENDPOINT")
			if ep == "" {
				ep = TestEndpoint
			}
			day := time.Now().In(istanbul).AddDate(0, 0, -1)
			w := webservice.Window{
				Start: time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, istanbul),
				End:   time.Date(day.Year(), day.Month(), day.Day(), 23, 59, 0, 0, istanbul),
				IBANs: []string{env["IBAN"]},
			}
			res, err := New(ep, nil).Fetch(ctx, webservice.Credentials{"customer_no": env["CUSTOMER_NO"], "subscription_key": env["SUBSCRIPTION_KEY"]}, w)
			if err != nil {
				t.Fatalf("live: %v", err)
			}
			t.Logf("denizbank live: %d accounts", len(res.Accounts))
		})
	}
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"Data":{"Accounts":[]}}`)) })

	t.Run("server_error_is_bank_error", func(t *testing.T) {
		srv := httptest.NewServer(&contract.Fault{Next: ok, Status: http.StatusBadGateway, Times: -1})
		defer srv.Close()
		_, err := New(srv.URL, srv.Client()).Fetch(ctx, creds, window())
		if be := webservice.AsError(err); be.Reason != webservice.ReasonBankError || be.Code != "HTTP 502" {
			t.Fatalf("got %+v", be)
		}
	})
	t.Run("rate_limited", func(t *testing.T) {
		srv := httptest.NewServer(&contract.Fault{Next: ok, Status: http.StatusTooManyRequests, Times: -1})
		defer srv.Close()
		_, err := New(srv.URL, srv.Client()).Fetch(ctx, creds, window())
		if be := webservice.AsError(err); be.Reason != webservice.ReasonRateLimited {
			t.Fatalf("got %+v", be)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		srv := httptest.NewServer(&contract.Fault{Next: ok, Delay: time.Second, Times: -1})
		defer srv.Close()
		cctx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
		defer cancel()
		start := time.Now()
		_, err := New(srv.URL, srv.Client()).Fetch(cctx, creds, window())
		if be := webservice.AsError(err); err == nil || be.Reason != webservice.ReasonBankError {
			t.Fatalf("got %v", err)
		}
		if d := time.Since(start); d > time.Second {
			t.Fatalf("returned after %s", d)
		}
	})
}
