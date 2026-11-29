package garanti

// All data below is invented: the IBANs are well-formed (mod 97) but belong
// to no one.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/webservice"
)

const (
	ibanA = "TR440006200000111122223333"
	ibanB = "TR880006200000444455556666"
)

var creds = webservice.Credentials{"customer_no": "7654321", "client_id": "app-1", "client_secret": "deneme-2"}

func window() webservice.Window {
	return webservice.Window{
		Start: time.Date(2026, 11, 3, 0, 0, 0, 0, istanbul),
		End:   time.Date(2026, 11, 3, 23, 59, 0, 0, istanbul),
		IBANs: []string{ibanA},
	}
}

// bank is a fake API Store: a token endpoint and the movements method.
type bank struct {
	mu        sync.Mutex
	tokens    int    // tokens issued
	accept    string // the only token the method accepts; "" = the last issued
	expiresIn int
	badClient bool
	reqs      []request
	auths     []string
	respond   func(req request) (int, string)
}

func (b *bank) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		b.mu.Lock()
		defer b.mu.Unlock()
		if r.PostForm.Get("grant_type") != "client_credentials" || r.PostForm.Get("client_id") != "app-1" ||
			r.PostForm.Get("client_secret") != "deneme-2" || b.badClient {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
			return
		}
		b.tokens++
		exp := b.expiresIn
		if exp == 0 {
			exp = 3600
		}
		_, _ = fmt.Fprintf(w, `{"access_token":"tok-%d","token_type":"Bearer","expires_in":%d}`, b.tokens, exp)
	})
	mux.HandleFunc("POST /hareketler", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var req request
		_ = json.Unmarshal(raw, &req)
		b.mu.Lock()
		auth := r.Header.Get("Authorization")
		b.auths = append(b.auths, auth)
		want := b.accept
		if want == "" {
			want = fmt.Sprintf("tok-%d", b.tokens)
		}
		if auth != "Bearer "+want {
			b.mu.Unlock()
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid_token"}`))
			return
		}
		b.reqs = append(b.reqs, req)
		respond := b.respond
		b.mu.Unlock()
		status, body := respond(req)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
	return mux
}

func newBank(t *testing.T, respond func(request) (int, string)) (*Client, *bank) {
	t.Helper()
	b := &bank{respond: respond}
	srv := httptest.NewServer(b.handler())
	t.Cleanup(srv.Close)
	return New(srv.URL+"/hareketler", srv.URL+"/token", srv.Client()), b
}

func onePage(req request) (int, string) {
	return 200, `{"result":{"returnCode":"0"},
	  "account":{"iban":"` + req.IBAN + `","accountNum":6297001,"unitNum":403,"unitName":"ORNEK SUBE","currencyCode":"TRY",
	    "openingBalance":100,"balance":1100.5,"taxNumber":"1234567890","customerName":"DENEME TICARET AS"},
	  "transactions":[
	    {"transactionId":"G-1","transactionDate":"2026-11-03T09:30:00","valueDate":"2026-11-03","amount":1250.5,"debitCredit":"C",
	     "balanceAfterTransaction":1350.5,"explanation":"GELEN HAVALE","transactionCode":"HVL","counterpartyName":"ORNEK ALICI LTD",
	     "counterpartyIban":"TR880006200000444455556666","counterpartyTaxNumber":"9876543210"},
	    {"transactionId":"G-2","transactionDate":"2026-11-03","amount":-250,"explanation":"POS KOMISYONU"}
	  ],
	  "paging":{"pageIndex":1,"totalPages":1}}`
}

func TestFetchMapsMovements(t *testing.T) {
	c, b := newBank(t, onePage)
	res, err := c.Fetch(context.Background(), creds, window())
	if err != nil {
		t.Fatal(err)
	}
	if b.tokens != 1 || len(b.reqs) != 1 {
		t.Fatalf("tokens %d requests %d", b.tokens, len(b.reqs))
	}
	r := b.reqs[0]
	if r.CustomerNumber != "7654321" || r.IBAN != ibanA || r.StartDate != "2026-11-03T00:00:00" || r.EndDate != "2026-11-03T23:59:00" || r.PageIndex != 1 || r.PageSize != pageSize {
		t.Fatalf("request %+v", r)
	}
	if len(res.Accounts) != 1 {
		t.Fatalf("accounts %+v", res.Accounts)
	}
	a := res.Accounts[0]
	if a.IBAN != ibanA || a.Currency != "TRY" || a.Number != "6297001" || a.BranchCode != "403" || a.OwnerTaxID != "1234567890" || *a.Balance != "1100.50" {
		t.Fatalf("account %+v", a)
	}
	if len(a.Movements) != 2 {
		t.Fatalf("movements %d", len(a.Movements))
	}
	in, out := a.Movements[0], a.Movements[1]
	if in.Direction != banking.DirIn || in.Amount != "1250.50" || in.SourceID != "G-1" || !in.HasTime || in.BookedAt.Hour() != 9 ||
		in.CounterpartyIBAN != ibanB || in.CounterpartyTaxID != "9876543210" || in.ValueDate == nil || in.SourceSystem != SourceSystem {
		t.Fatalf("credit %+v", in)
	}
	if out.Direction != banking.DirOut || out.Amount != "250.00" || out.HasTime {
		t.Fatalf("debit %+v", out)
	}
}

func TestPaging(t *testing.T) {
	c, b := newBank(t, func(req request) (int, string) {
		var tx []string
		n := pageSize
		if req.PageIndex == 3 {
			n = 7
		}
		for i := 0; i < n; i++ {
			tx = append(tx, fmt.Sprintf(`{"transactionId":"P%d-%d","transactionDate":"2026-11-03T10:00:00","amount":1}`, req.PageIndex, i))
		}
		return 200, `{"account":{"currencyCode":"TRY"},"transactions":[` + strings.Join(tx, ",") + `]}`
	})
	res, err := c.Fetch(context.Background(), creds, window())
	if err != nil {
		t.Fatal(err)
	}
	if len(b.reqs) != 3 || b.reqs[2].PageIndex != 3 {
		t.Fatalf("requests %+v", b.reqs)
	}
	if got := len(res.Accounts[0].Movements); got != 2*pageSize+7 {
		t.Fatalf("movements %d", got)
	}
	if b.tokens != 1 {
		t.Fatalf("token fetched %d times, want once (cached)", b.tokens)
	}

	t.Run("total_pages", func(t *testing.T) {
		c, b := newBank(t, func(req request) (int, string) {
			return 200, fmt.Sprintf(`{"transactions":[{"transactionId":"T%d","transactionDate":"2026-11-03","amount":5}],"paging":{"pageIndex":%d,"totalPages":2}}`, req.PageIndex, req.PageIndex)
		})
		res, err := c.Fetch(context.Background(), creds, window())
		if err != nil || len(b.reqs) != 2 || len(res.Accounts[0].Movements) != 2 {
			t.Fatalf("%v requests %d", err, len(b.reqs))
		}
	})
	t.Run("has_more_never_ends", func(t *testing.T) {
		c, _ := newBank(t, func(req request) (int, string) {
			return 200, fmt.Sprintf(`{"transactions":[{"transactionId":"T%d","transactionDate":"2026-11-03","amount":5}],"hasMore":true}`, req.PageIndex)
		})
		_, err := c.Fetch(context.Background(), creds, window())
		if webservice.AsError(err).Reason != webservice.ReasonUnreadable {
			t.Fatalf("got %v", err)
		}
	})
}

func TestDateRangeAndIBANs(t *testing.T) {
	c, b := newBank(t, onePage)
	w := webservice.Window{
		Start: time.Date(2026, 10, 1, 0, 0, 0, 0, istanbul),
		End:   time.Date(2026, 10, 7, 23, 59, 0, 0, istanbul),
		IBANs: []string{ibanA, ibanB, ibanA + "X"},
	}
	res, err := c.Fetch(context.Background(), creds, w)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.reqs) != 2 || b.reqs[0].IBAN != ibanA || b.reqs[1].IBAN != ibanB {
		t.Fatalf("requests %+v", b.reqs)
	}
	if b.reqs[0].StartDate != "2026-10-01T00:00:00" || b.reqs[0].EndDate != "2026-10-07T23:59:00" {
		t.Fatalf("range %+v", b.reqs[0])
	}
	if len(res.Accounts) != 2 || res.Accounts[1].IBAN != ibanB {
		t.Fatalf("accounts %+v", res.Accounts)
	}
}

func TestTokenExpiry(t *testing.T) {
	t.Run("clock", func(t *testing.T) {
		c, b := newBank(t, onePage)
		b.expiresIn = 120
		now := time.Date(2026, 11, 4, 9, 0, 0, 0, istanbul)
		c.SetClock(func() time.Time { return now })
		if _, err := c.Fetch(context.Background(), creds, window()); err != nil {
			t.Fatal(err)
		}
		now = now.Add(60 * time.Second)
		if _, err := c.Fetch(context.Background(), creds, window()); err != nil {
			t.Fatal(err)
		}
		if b.tokens != 1 {
			t.Fatalf("token renewed too early: %d", b.tokens)
		}
		now = now.Add(60 * time.Second) // 120 s: past expiry minus skew
		if _, err := c.Fetch(context.Background(), creds, window()); err != nil {
			t.Fatal(err)
		}
		if b.tokens != 2 || b.auths[len(b.auths)-1] != "Bearer tok-2" {
			t.Fatalf("tokens %d auths %v", b.tokens, b.auths)
		}
	})
	t.Run("revoked_401_renews_once", func(t *testing.T) {
		c, b := newBank(t, onePage)
		if _, err := c.Fetch(context.Background(), creds, window()); err != nil {
			t.Fatal(err)
		}
		b.accept = "tok-2" // the bank dropped tok-1 before its expiry
		if _, err := c.Fetch(context.Background(), creds, window()); err != nil {
			t.Fatal(err)
		}
		if b.tokens != 2 || len(b.auths) != 3 || b.auths[1] != "Bearer tok-1" || b.auths[2] != "Bearer tok-2" {
			t.Fatalf("tokens %d auths %v", b.tokens, b.auths)
		}
	})
	t.Run("still_401_is_unauthorized", func(t *testing.T) {
		c, b := newBank(t, onePage)
		b.accept = "never"
		_, err := c.Fetch(context.Background(), creds, window())
		if be := webservice.AsError(err); be.Reason != webservice.ReasonUnauthorized || b.tokens != 2 {
			t.Fatalf("got %+v tokens %d", be, b.tokens)
		}
	})
}

func TestWrongCredentials(t *testing.T) {
	c, b := newBank(t, onePage)
	b.badClient = true
	_, err := c.Fetch(context.Background(), creds, window())
	be := webservice.AsError(err)
	if be.Reason != webservice.ReasonBadCredentials || len(b.reqs) != 0 {
		t.Fatalf("got %+v", be)
	}
	// The secret never appears in the error text.
	if strings.Contains(err.Error(), "deneme-2") {
		t.Fatalf("secret in error: %v", err)
	}
	_, err = c.Fetch(context.Background(), webservice.Credentials{"customer_no": "1", "client_id": "app-1"}, window())
	if webservice.AsError(err).Reason != webservice.ReasonBadCredentials {
		t.Fatalf("missing secret: %v", err)
	}
}

func TestBankErrorAnswer(t *testing.T) {
	c, _ := newBank(t, func(request) (int, string) {
		return 400, `{"result":{"returnCode":"400","reasonCode":"INVALID_ACCOUNT","messageText":"Hesap bulunamadı"}}`
	})
	_, err := c.Fetch(context.Background(), creds, window())
	if be := webservice.AsError(err); be.Reason != webservice.ReasonAccountNotDefined || !strings.Contains(be.Code, "INVALID_ACCOUNT") {
		t.Fatalf("got %+v", be)
	}
}

func TestEmptyAndUnreadable(t *testing.T) {
	t.Run("no_movements_is_fine", func(t *testing.T) {
		c, _ := newBank(t, func(request) (int, string) { return 200, `{"account":{"currencyCode":"TRY"},"transactions":[]}` })
		res, err := c.Fetch(context.Background(), creds, window())
		if err != nil || len(res.Accounts) != 1 || len(res.Accounts[0].Movements) != 0 {
			t.Fatalf("%+v %v", res, err)
		}
	})
	for name, body := range map[string]string{
		"empty":           "",
		"not_json":        "<html>bakım</html>",
		"no_transactions": `{"result":{"returnCode":"0"}}`,
		"null":            `{"transactions":null}`,
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := newBank(t, func(request) (int, string) { return 200, body })
			res, err := c.Fetch(context.Background(), creds, window())
			if webservice.AsError(err).Reason != webservice.ReasonUnreadable || err == nil || len(res.Accounts) != 0 {
				t.Fatalf("%+v %v", res, err)
			}
		})
	}
}

func TestNotConfigured(t *testing.T) {
	for _, c := range []*Client{New("", "https://token.invalid", nil), New("https://method.invalid", "", nil)} {
		_, err := c.Fetch(context.Background(), creds, window())
		if webservice.AsError(err).Reason != webservice.ReasonNotConfigured {
			t.Fatalf("got %v", err)
		}
	}
	if webservice.IsVerified(New("", "", nil)) {
		t.Fatal("garanti must be marked unverified")
	}
}

func TestNoIBANs(t *testing.T) {
	c, b := newBank(t, onePage)
	w := window()
	w.IBANs = nil
	_, err := c.Fetch(context.Background(), creds, w)
	if webservice.AsError(err).Reason != webservice.ReasonIBANsMissing || b.tokens != 0 {
		t.Fatalf("got %v", err)
	}
}

// The token request carries the secret in the form body only.
func TestTokenRequestShape(t *testing.T) {
	var form url.Values
	var authz string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		form, authz = r.PostForm, r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"access_token":"tok-x","expires_in":"3600"}`))
	}))
	defer srv.Close()
	ts := &webservice.TokenSource{URL: srv.URL, Scope: Scope, HTTP: srv.Client()}
	got, err := ts.Token(context.Background(), "app-1", "deneme-2")
	if err != nil || got != "tok-x" {
		t.Fatalf("%q %v", got, err)
	}
	if form.Get("scope") != Scope || form.Get("client_secret") != "deneme-2" || authz != "" || strings.Contains(srv.URL, "deneme") {
		t.Fatalf("form %v authz %q", form, authz)
	}
}
