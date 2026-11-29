package garanti

// Contract test, the vakifbank pattern: a hung bank, a 5xx gateway page,
// and the live switch. CONTRACT_LIVE=1 with CONTRACT_GARANTI_URL,
// _TOKEN_URL, _CUSTOMER_NO, _CLIENT_ID, _CLIENT_SECRET and _IBAN runs one
// read-only query for yesterday against the API Store sandbox. The first
// green live run (and the field names it corrects) is what lets
// Verified() become true. See docs/entegrator-sozlesme-testleri.md.

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/webservice"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testutil/contract"
)

func TestGarantiContract(t *testing.T) {
	ctx := context.Background()
	if env, ok := contract.Live("GARANTI", "URL", "TOKEN_URL", "CUSTOMER_NO", "CLIENT_ID", "CLIENT_SECRET", "IBAN"); ok {
		t.Run("live", func(t *testing.T) {
			day := time.Now().In(istanbul).AddDate(0, 0, -1)
			w := webservice.Window{
				Start: time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, istanbul),
				End:   time.Date(day.Year(), day.Month(), day.Day(), 23, 59, 0, 0, istanbul),
				IBANs: []string{env["IBAN"]},
			}
			res, err := New(env["URL"], env["TOKEN_URL"], nil).Fetch(ctx, webservice.Credentials{
				"customer_no": env["CUSTOMER_NO"], "client_id": env["CLIENT_ID"], "client_secret": env["CLIENT_SECRET"],
			}, w)
			if err != nil {
				t.Fatalf("live: %v", err)
			}
			t.Logf("garanti live: %d accounts", len(res.Accounts))
		})
	}

	fault := func(t *testing.T, f *contract.Fault) *Client {
		t.Helper()
		b := &bank{respond: onePage}
		f.Next = b.handler()
		f.Match = contract.PathPrefix("/hareketler")
		srv := httptest.NewServer(f)
		t.Cleanup(srv.Close)
		return New(srv.URL+"/hareketler", srv.URL+"/token", srv.Client())
	}
	t.Run("server_error_is_bank_error", func(t *testing.T) {
		c := fault(t, &contract.Fault{Status: http.StatusBadGateway, Times: -1})
		_, err := c.Fetch(ctx, creds, window())
		if be := webservice.AsError(err); be.Reason != webservice.ReasonBankError || be.Code != "HTTP 502" {
			t.Fatalf("got %+v", be)
		}
	})
	t.Run("token_server_error", func(t *testing.T) {
		b := &bank{respond: onePage}
		srv := httptest.NewServer(&contract.Fault{Next: b.handler(), Status: http.StatusServiceUnavailable, Times: -1, Match: contract.PathPrefix("/token")})
		defer srv.Close()
		_, err := New(srv.URL+"/hareketler", srv.URL+"/token", srv.Client()).Fetch(ctx, creds, window())
		if be := webservice.AsError(err); be.Reason != webservice.ReasonBankError {
			t.Fatalf("got %+v", be)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		c := fault(t, &contract.Fault{Delay: time.Second, Times: -1})
		cctx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
		defer cancel()
		start := time.Now()
		_, err := c.Fetch(cctx, creds, window())
		if be := webservice.AsError(err); err == nil || be.Reason != webservice.ReasonBankError {
			t.Fatalf("got %v", err)
		}
		if d := time.Since(start); d > time.Second {
			t.Fatalf("returned after %s", d)
		}
	})
}
