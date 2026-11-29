package denizbank

// All data below is invented: the IBANs are well-formed (mod 97) but belong
// to no one, the names and numbers are made up.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/webservice"
)

const (
	ibanTRY = "TR110013400000123456789012"
	ibanUSD = "TR320013400000987654321098"
)

var creds = webservice.Credentials{"customer_no": "00012345", "subscription_key": "deneme-1"}

func window() webservice.Window {
	return webservice.Window{
		Start: time.Date(2026, 11, 3, 0, 0, 0, 0, istanbul),
		End:   time.Date(2026, 11, 3, 23, 59, 0, 0, istanbul),
		IBANs: []string{ibanTRY},
	}
}

const answerTRY = `{"Data":{"BankCode":"0134","BankName":"DENIZBANK A.S.","Accounts":[{
  "AccountNumber": 1234567, "AccountSuffix": 351, "AccountBranchCode": 2900, "AccountBranchName": "ORNEK SUBE",
  "AccountCurrencyCode": "TL", "AccountName": "ORNEK TICARET LTD", "AccountType": "VADESIZ", "CustomerNo": 12345,
  "QueryInitialBalance": 1000.5, "QueryFinishBalance": 2250.75, "AvailableBalance": 2250.75,
  "Transactions": [
    {"Date": "2026-11-03T00:00:00", "Time": "2026-11-03T10:15:30", "Valor": "2026-11-04T00:00:00",
     "Amount": 1500.25, "BalanceBeforeTransaction": 1000.5, "BalanceAfterTransaction": 2500.75,
     "ReferecenceNumber": 9001, "OrderNumber": 1, "ReceiptNumber": "DK-1", "TransactionName": "GELEN EFT",
     "TransactionCode": "EFT", "SubTransactionCode": "G", "Description": "FATURA 2026-11 ODEMESI",
     "Channel": "INTERNET", "DestinationAccount": "TR320013400000987654321098", "DestinationAccountTitle": "DENEME ALICI AS",
     "DestinationAccountIdendityNumber": "1234567890", "IslemDurumu": "T"},
    {"Date": "2026-11-03T00:00:00", "Time": "14:05:00",
     "Amount": -250, "BalanceAfterTransaction": 2250.75, "ReferecenceNumber": 9002,
     "Description": "HESAP ISLETIM UCRETI", "TransactionCode": "UCR"}
  ]}]}}`

type recorder struct {
	mu   sync.Mutex
	reqs []recorded
}

type recorded struct {
	header http.Header
	body   request
}

func (r *recorder) all() []recorded {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]recorded(nil), r.reqs...)
}

func serve(t *testing.T, status int, body func(req request) string) (*Client, *recorder) {
	t.Helper()
	rec := &recorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var req request
		_ = json.Unmarshal(raw, &req)
		rec.mu.Lock()
		rec.reqs = append(rec.reqs, recorded{header: r.Header.Clone(), body: req})
		rec.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body(req)))
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL, srv.Client()), rec
}

func fixed(s string) func(request) string { return func(request) string { return s } }

func TestFetchMapsAccountsAndMovements(t *testing.T) {
	c, rec := serve(t, 200, fixed(answerTRY))
	res, err := c.Fetch(context.Background(), creds, window())
	if err != nil {
		t.Fatal(err)
	}
	reqs := rec.all()
	if len(reqs) != 1 {
		t.Fatalf("%d requests", len(reqs))
	}
	h, b := reqs[0].header, reqs[0].body
	if h.Get("SubscriptionKey") != "deneme-1" || !strings.HasPrefix(h.Get("Content-Type"), "application/json") {
		t.Fatalf("headers %v", h)
	}
	if len(b.Parameters) != 1 {
		t.Fatalf("parameters %+v", b.Parameters)
	}
	p := b.Parameters[0]
	if p.CustomerNo.String() != "12345" || p.IBANNumber != ibanTRY || p.QueryDate != "2026-11-03" || p.EndDate != "2026-11-03" {
		t.Fatalf("parameter %+v", p)
	}

	if len(res.Accounts) != 1 {
		t.Fatalf("accounts %+v", res.Accounts)
	}
	a := res.Accounts[0]
	if a.IBAN != ibanTRY || a.Currency != "TRY" || a.Number != "1234567-351" || a.BranchCode != "2900" || a.Kind != "demand" {
		t.Fatalf("account %+v", a)
	}
	if *a.Opening != "1000.50" || *a.Balance != "2250.75" {
		t.Fatalf("balances %v %v", *a.Opening, *a.Balance)
	}
	if len(a.Movements) != 2 {
		t.Fatalf("movements %d", len(a.Movements))
	}
	in, out := a.Movements[0], a.Movements[1]
	if in.Direction != banking.DirIn || in.Amount != "1500.25" || in.SourceID != "9001-1" || in.SourceSystem != SourceSystem ||
		in.CaptureMethod != banking.CaptureAPI || !in.HasTime || in.BookedAt.Hour() != 10 || in.BookedAt.Minute() != 15 {
		t.Fatalf("credit %+v", in)
	}
	if in.CounterpartyIBAN != ibanUSD || in.CounterpartyName != "DENEME ALICI AS" || in.CounterpartyTaxID != "1234567890" || in.ReceiptNumber != "DK-1" {
		t.Fatalf("credit counterparty %+v", in)
	}
	if in.ValueDate == nil || in.ValueDate.Day() != 4 || *in.BalanceAfter != "2500.75" || in.BankTxnCode != "EFT/G" {
		t.Fatalf("credit details %+v", in)
	}
	if out.Direction != banking.DirOut || out.Amount != "250.00" || out.SourceID != "9002" || !out.HasTime || out.BookedAt.Hour() != 14 {
		t.Fatalf("debit %+v", out)
	}
	if got := out.TransactionDate; got != time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC) {
		t.Fatalf("transaction date %v", got)
	}
}

// One call per IBAN: the answer's accounts carry no IBAN, each call's
// account gets the IBAN asked for.
func TestFetchOneCallPerIBAN(t *testing.T) {
	c, rec := serve(t, 200, func(req request) string {
		cur := "TL"
		if req.Parameters[0].IBANNumber == ibanUSD {
			cur = "USD"
		}
		return `{"Data":{"Accounts":[{"AccountNumber":1,"AccountCurrencyCode":"` + cur + `","Transactions":[]}]}}`
	})
	w := window()
	w.IBANs = []string{ibanTRY, " tr32 0013 4000 0098 7654 3210 98 ", "not-an-iban"}
	res, err := c.Fetch(context.Background(), creds, w)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(rec.all()); n != 2 {
		t.Fatalf("%d calls", n)
	}
	if len(res.Accounts) != 2 || res.Accounts[0].IBAN != ibanTRY || res.Accounts[1].IBAN != ibanUSD || res.Accounts[1].Currency != "USD" {
		t.Fatalf("accounts %+v", res.Accounts)
	}
}

// Date range: a month is planned as 7-day windows (no paging in the
// method); each call asks its own dates, without overlap.
func TestDateRangeWindows(t *testing.T) {
	c, rec := serve(t, 200, fixed(`{"Data":{"Accounts":[]}}`))
	from := time.Date(2026, 10, 1, 0, 0, 0, 0, istanbul)
	to := time.Date(2026, 10, 31, 23, 59, 0, 0, istanbul)
	ws := webservice.Windows(from, to, c.Limits().MaxRangeDays)
	for _, w := range ws {
		w.IBANs = []string{ibanTRY}
		if _, err := c.Fetch(context.Background(), creds, w); err != nil {
			t.Fatal(err)
		}
	}
	reqs := rec.all()
	if len(reqs) != len(ws) || len(ws) != 5 {
		t.Fatalf("%d windows, %d calls", len(ws), len(reqs))
	}
	want := [][2]string{{"2026-10-01", "2026-10-07"}, {"2026-10-08", "2026-10-14"}, {"2026-10-15", "2026-10-21"}, {"2026-10-22", "2026-10-28"}, {"2026-10-29", "2026-10-31"}}
	for i, r := range reqs {
		p := r.body.Parameters[0]
		if p.QueryDate != want[i][0] || p.EndDate != want[i][1] {
			t.Errorf("window %d: %s – %s", i, p.QueryDate, p.EndDate)
		}
	}
}

func TestEmptyAccountListIsNotAnError(t *testing.T) {
	c, _ := serve(t, 200, fixed(`{"Data":{"Accounts":[{"AccountNumber":1,"AccountCurrencyCode":"TL","Transactions":[]}]}}`))
	res, err := c.Fetch(context.Background(), creds, window())
	if err != nil || len(res.Accounts) != 1 || len(res.Accounts[0].Movements) != 0 {
		t.Fatalf("%+v %v", res, err)
	}
}

// An answer that cannot be read is a clear error, never an empty list.
func TestUnreadableAnswers(t *testing.T) {
	for name, body := range map[string]string{
		"empty":       "",
		"spaces":      "  \n",
		"not_json":    "<html>bakım</html>",
		"no_data":     `{"Result":"OK"}`,
		"null_data":   `{"Data":null}`,
		"no_accounts": `{"Data":{"BankCode":"0134"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := serve(t, 200, fixed(body))
			res, err := c.Fetch(context.Background(), creds, window())
			be := webservice.AsError(err)
			if err == nil || be.Reason != webservice.ReasonUnreadable || len(res.Accounts) != 0 {
				t.Fatalf("got %+v %v", res, err)
			}
			if !strings.Contains(be.Reason.Message(), "okunamadı") {
				t.Fatalf("message %q", be.Reason.Message())
			}
		})
	}
	t.Run("account_without_iban_among_many", func(t *testing.T) {
		c, _ := serve(t, 200, fixed(`{"Data":{"Accounts":[{"AccountNumber":1},{"AccountNumber":2}]}}`))
		if _, err := c.Fetch(context.Background(), creds, window()); webservice.AsError(err).Reason != webservice.ReasonUnreadable {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("bad_amount", func(t *testing.T) {
		c, _ := serve(t, 200, fixed(`{"Data":{"Accounts":[{"AccountNumber":1,"Transactions":[{"Date":"2026-11-03","Amount":"x"}]}]}}`))
		if _, err := c.Fetch(context.Background(), creds, window()); webservice.AsError(err).Reason != webservice.ReasonUnreadable {
			t.Fatalf("got %v", err)
		}
	})
}

func TestWrongCredentials(t *testing.T) {
	t.Run("gateway_401", func(t *testing.T) {
		c, _ := serve(t, 401, fixed(`{"statusCode":401,"message":"Access denied due to invalid subscription key."}`))
		_, err := c.Fetch(context.Background(), creds, window())
		if be := webservice.AsError(err); be.Reason != webservice.ReasonBadCredentials || be.Code != "HTTP 401" {
			t.Fatalf("got %+v", be)
		}
	})
	t.Run("missing", func(t *testing.T) {
		c, rec := serve(t, 200, fixed(answerTRY))
		_, err := c.Fetch(context.Background(), webservice.Credentials{"customer_no": "1"}, window())
		if webservice.AsError(err).Reason != webservice.ReasonBadCredentials || len(rec.all()) != 0 {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("customer_no_not_digits", func(t *testing.T) {
		c, _ := serve(t, 200, fixed(answerTRY))
		_, err := c.Fetch(context.Background(), webservice.Credentials{"customer_no": "12a", "subscription_key": "deneme-1"}, window())
		if webservice.AsError(err).Reason != webservice.ReasonBadCredentials {
			t.Fatalf("got %v", err)
		}
	})
}

func TestBankErrorCodes(t *testing.T) {
	for code, want := range map[string]webservice.Reason{
		"201001": webservice.ReasonAccountNotDefined,
		"201002": webservice.ReasonInvalidRequest,
		"201003": webservice.ReasonBankError,
		"201004": webservice.ReasonInvalidRequest,
	} {
		c, _ := serve(t, 400, fixed(`{"Errors":[{"Code":"`+code+`","Message":"hata"}]}`))
		_, err := c.Fetch(context.Background(), creds, window())
		if be := webservice.AsError(err); be.Reason != want || be.Code != code {
			t.Errorf("%s: got %+v", code, be)
		}
	}
	// A code-like number inside a good answer is not an error.
	c, _ := serve(t, 200, fixed(`{"Data":{"Accounts":[{"AccountNumber":201001,"Transactions":[]}]}}`))
	if _, err := c.Fetch(context.Background(), creds, window()); err != nil {
		t.Fatal(err)
	}
}

func TestNotConfiguredAndNoIBANs(t *testing.T) {
	_, err := New("", nil).Fetch(context.Background(), creds, window())
	if webservice.AsError(err).Reason != webservice.ReasonNotConfigured {
		t.Fatalf("got %v", err)
	}
	c, rec := serve(t, 200, fixed(answerTRY))
	w := window()
	w.IBANs = nil
	_, err = c.Fetch(context.Background(), creds, w)
	if webservice.AsError(err).Reason != webservice.ReasonIBANsMissing || len(rec.all()) != 0 {
		t.Fatalf("got %v", err)
	}
}

func TestUnverifiedAndFields(t *testing.T) {
	c := New(TestEndpoint, nil)
	if webservice.IsVerified(c) {
		t.Fatal("denizbank must be marked unverified")
	}
	var secret int
	for _, f := range c.CredentialFields() {
		if f.Secret {
			secret++
			if f.Key != "subscription_key" {
				t.Errorf("%s secret", f.Key)
			}
		}
	}
	if secret != 1 {
		t.Fatalf("%d secret fields", secret)
	}
}
