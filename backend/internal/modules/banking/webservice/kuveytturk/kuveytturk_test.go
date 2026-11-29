package kuveytturk

// All data below is invented: the IBANs are well-formed (mod 97) but belong
// to no one.

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/webservice"
)

const (
	ibanTRY = "TR370020500000222233334444"
	ibanUSD = "TR810020500000555566667777"
)

var creds = webservice.Credentials{"client_id": "app-3", "client_secret": "deneme-3", "consent_id": "RZ-1"}

func window() webservice.Window {
	return webservice.Window{
		Start: time.Date(2026, 11, 3, 0, 0, 0, 0, istanbul),
		End:   time.Date(2026, 11, 3, 23, 59, 0, 0, istanbul),
	}
}

const accountsBody = `{"success":true,"value":[
  {"accountNumber":8800123,"suffix":1,"iban":"TR370020500000222233334444","fxCode":"TL","branchId":12,"branchName":"ORNEK SUBE","balance":5000.4,"isActive":true},
  {"accountNumber":8800123,"suffix":101,"iban":"TR810020500000555566667777","fxCode":"USD","balance":10}
],"results":[]}`

type bank struct {
	mu       sync.Mutex
	tokens   int
	revoked  bool // the API rejects tok-1
	consent  string
	queries  []url.Values
	paths    []string
	activity func(suffix string, q url.Values) (int, string)
	accounts func() (int, string)
}

func (b *bank) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		b.mu.Lock()
		defer b.mu.Unlock()
		if r.PostForm.Get("client_id") != "app-3" || r.PostForm.Get("client_secret") != "deneme-3" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
			return
		}
		b.tokens++
		_, _ = fmt.Fprintf(w, `{"access_token":"tok-%d","expires_in":3600}`, b.tokens)
	})
	auth := func(w http.ResponseWriter, r *http.Request) bool {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.consent = r.Header.Get(ConsentHeader)
		b.paths = append(b.paths, r.URL.Path)
		if a := r.Header.Get("Authorization"); !strings.HasPrefix(a, "Bearer tok-") || b.revoked && a == "Bearer tok-1" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"results":[{"errorCode":"401","errorMessage":"invalid token"}]}`))
			return false
		}
		return true
	}
	mux.HandleFunc("GET /v1/accounts", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		status, body := 200, accountsBody
		if b.accounts != nil {
			status, body = b.accounts()
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
	mux.HandleFunc("GET /v1/accounts/{suffix}/transactions", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		b.mu.Lock()
		b.queries = append(b.queries, r.URL.Query())
		b.mu.Unlock()
		status, body := b.activity(r.PathValue("suffix"), r.URL.Query())
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
	return mux
}

func newBank(t *testing.T, activity func(string, url.Values) (int, string)) (*Client, *bank) {
	t.Helper()
	b := &bank{activity: activity}
	srv := httptest.NewServer(b.handler())
	t.Cleanup(srv.Close)
	return New(srv.URL+"/", srv.URL+"/token", srv.Client()), b
}

func simple(suffix string, _ url.Values) (int, string) {
	if suffix == "101" {
		return 200, `{"success":true,"value":{"accountActivities":[]}}`
	}
	return 200, `{"success":true,"value":{"accountActivities":[
	  {"transactionReference":"KT-1","businessKey":"BK-1","date":"2026-11-03T11:20:00","valueDate":"2026-11-03","amount":750.25,
	   "balance":5750.65,"description":"GELEN FAST","senderName":"ORNEK GONDEREN AS","senderIban":"TR810020500000555566667777"},
	  {"transactionReference":"KT-2","date":"2026-11-03T16:00:00","amount":-1000,"description":"KIRA ODEMESI",
	   "receiverName":"DENEME EMLAK LTD","receiverIban":"TR370020500000222233334444"}
	],"totalPageCount":1}}`
}

func TestFetchMapsAccountsAndMovements(t *testing.T) {
	c, b := newBank(t, simple)
	res, err := c.Fetch(context.Background(), creds, window())
	if err != nil {
		t.Fatal(err)
	}
	if b.consent != "RZ-1" || b.tokens != 1 {
		t.Fatalf("consent %q tokens %d", b.consent, b.tokens)
	}
	if len(res.Accounts) != 2 {
		t.Fatalf("accounts %+v", res.Accounts)
	}
	a, u := res.Accounts[0], res.Accounts[1]
	if a.IBAN != ibanTRY || a.Currency != "TRY" || a.Number != "8800123-1" || a.BranchCode != "12" || !a.Active || *a.Balance != "5000.40" {
		t.Fatalf("account %+v", a)
	}
	if u.IBAN != ibanUSD || u.Currency != "USD" || len(u.Movements) != 0 {
		t.Fatalf("usd account %+v", u)
	}
	in, out := a.Movements[0], a.Movements[1]
	if in.Direction != banking.DirIn || in.Amount != "750.25" || in.SourceID != "KT-1" || in.BankReference != "BK-1" ||
		in.CounterpartyIBAN != ibanUSD || in.CounterpartyName != "ORNEK GONDEREN AS" || !in.HasTime || in.BookedAt.Hour() != 11 {
		t.Fatalf("credit %+v", in)
	}
	if out.Direction != banking.DirOut || out.Amount != "1000.00" || out.CounterpartyName != "DENEME EMLAK LTD" || out.SourceSystem != SourceSystem {
		t.Fatalf("debit %+v", out)
	}
}

func TestDateRangeAndIBANFilter(t *testing.T) {
	c, b := newBank(t, simple)
	w := webservice.Window{
		Start: time.Date(2026, 10, 1, 0, 0, 0, 0, istanbul),
		End:   time.Date(2026, 10, 7, 23, 59, 0, 0, istanbul),
		IBANs: []string{ibanUSD},
	}
	res, err := c.Fetch(context.Background(), creds, w)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Accounts) != 1 || res.Accounts[0].IBAN != ibanUSD {
		t.Fatalf("accounts %+v", res.Accounts)
	}
	if len(b.queries) != 1 || b.queries[0].Get("beginDate") != "2026-10-01" || b.queries[0].Get("endDate") != "2026-10-07" {
		t.Fatalf("queries %v", b.queries)
	}
	if b.paths[len(b.paths)-1] != "/v1/accounts/101/transactions" {
		t.Fatalf("paths %v", b.paths)
	}

	// The consent does not cover the connection's IBAN.
	w.IBANs = []string{"TR110013400000123456789012"}
	if _, err := c.Fetch(context.Background(), creds, w); webservice.AsError(err).Reason != webservice.ReasonAccountNotDefined {
		t.Fatalf("got %v", err)
	}
}

func TestPaging(t *testing.T) {
	c, b := newBank(t, func(suffix string, q url.Values) (int, string) {
		if suffix != "1" {
			return 200, `{"success":true,"value":{"accountActivities":[]}}`
		}
		page, _ := strconv.Atoi(q.Get("pageNumber"))
		n := pageSize
		if page == 2 {
			n = 3
		}
		var acts []string
		for i := 0; i < n; i++ {
			acts = append(acts, fmt.Sprintf(`{"transactionReference":"P%d-%d","date":"2026-11-03","amount":1}`, page, i))
		}
		return 200, `{"success":true,"value":{"accountActivities":[` + strings.Join(acts, ",") + `]}}`
	})
	res, err := c.Fetch(context.Background(), creds, window())
	if err != nil {
		t.Fatal(err)
	}
	if got := len(res.Accounts[0].Movements); got != pageSize+3 {
		t.Fatalf("movements %d", got)
	}
	if len(b.queries) != 3 || b.queries[1].Get("pageNumber") != "2" || b.queries[0].Get("pageSize") != strconv.Itoa(pageSize) {
		t.Fatalf("queries %v", b.queries)
	}
	t.Run("total_page_count", func(t *testing.T) {
		c, b := newBank(t, func(_ string, q url.Values) (int, string) {
			return 200, `{"success":true,"value":{"accountActivities":[{"transactionReference":"T` + q.Get("pageNumber") + `","date":"2026-11-03","amount":2}],"totalPageCount":3}}`
		})
		w := window()
		w.IBANs = []string{ibanTRY}
		res, err := c.Fetch(context.Background(), creds, w)
		if err != nil || len(res.Accounts[0].Movements) != 3 || len(b.queries) != 3 {
			t.Fatalf("%v queries %d", err, len(b.queries))
		}
	})
}

func TestConsentExpired(t *testing.T) {
	c, b := newBank(t, simple)
	b.accounts = func() (int, string) {
		return 403, `{"success":false,"results":[{"errorCode":"CONSENT_EXPIRED","errorMessage":"Consent is expired"}]}`
	}
	_, err := c.Fetch(context.Background(), creds, window())
	be := webservice.AsError(err)
	if be.Reason != webservice.ReasonConsentExpired || be.Code != "CONSENT_EXPIRED" {
		t.Fatalf("got %+v", be)
	}
	if !strings.Contains(be.Reason.Message(), "rıza") {
		t.Fatalf("message %q", be.Reason.Message())
	}
}

func TestTokenRenewedOn401(t *testing.T) {
	c, b := newBank(t, simple)
	if _, err := c.Fetch(context.Background(), creds, window()); err != nil {
		t.Fatal(err)
	}
	b.revoked = true
	if _, err := c.Fetch(context.Background(), creds, window()); err != nil {
		t.Fatal(err)
	}
	if b.tokens != 2 {
		t.Fatalf("tokens %d", b.tokens)
	}
}

func TestWrongCredentials(t *testing.T) {
	c, _ := newBank(t, simple)
	bad := webservice.Credentials{"client_id": "app-3", "client_secret": "yanlis", "consent_id": "RZ-1"}
	_, err := c.Fetch(context.Background(), bad, window())
	if be := webservice.AsError(err); be.Reason != webservice.ReasonBadCredentials {
		t.Fatalf("got %+v", be)
	}
	_, err = c.Fetch(context.Background(), webservice.Credentials{"client_id": "app-3", "client_secret": "deneme-3"}, window())
	if webservice.AsError(err).Reason != webservice.ReasonBadCredentials {
		t.Fatalf("missing consent: %v", err)
	}
}

func TestEmptyAndUnreadable(t *testing.T) {
	t.Run("no_accounts_is_fine", func(t *testing.T) {
		c, b := newBank(t, simple)
		b.accounts = func() (int, string) { return 200, `{"success":true,"value":[]}` }
		res, err := c.Fetch(context.Background(), creds, window())
		if err != nil || len(res.Accounts) != 0 {
			t.Fatalf("%+v %v", res, err)
		}
	})
	for name, body := range map[string]string{
		"empty":      "",
		"not_json":   "<html>bakım</html>",
		"no_value":   `{"success":true}`,
		"null_value": `{"success":true,"value":null}`,
		"wrong_type": `{"success":true,"value":{"accounts":1}}`,
	} {
		t.Run("accounts_"+name, func(t *testing.T) {
			c, b := newBank(t, simple)
			b.accounts = func() (int, string) { return 200, body }
			res, err := c.Fetch(context.Background(), creds, window())
			if err == nil || webservice.AsError(err).Reason != webservice.ReasonUnreadable || len(res.Accounts) != 0 {
				t.Fatalf("%+v %v", res, err)
			}
		})
	}
	t.Run("activities_missing", func(t *testing.T) {
		c, _ := newBank(t, func(string, url.Values) (int, string) { return 200, `{"success":true,"value":{}}` })
		if _, err := c.Fetch(context.Background(), creds, window()); webservice.AsError(err).Reason != webservice.ReasonUnreadable {
			t.Fatalf("got %v", err)
		}
	})
}

func TestNotConfigured(t *testing.T) {
	for _, c := range []*Client{New("", "https://token.invalid", nil), New("https://api.invalid", "", nil)} {
		if _, err := c.Fetch(context.Background(), creds, window()); webservice.AsError(err).Reason != webservice.ReasonNotConfigured {
			t.Fatalf("got %v", err)
		}
	}
	if webservice.IsVerified(New("", "", nil)) {
		t.Fatal("kuveyt türk must be marked unverified")
	}
}
