// Package kuveytturk is the Kuveyt Türk API Market (developer.kuveytturk.com.tr)
// account information: an OAuth 2.0 token, the account list, then each
// account's movements page by page. Access rests on the customer's consent
// (rıza), which lasts at most 180 days (research A.2, kesin); an ended
// consent is reported as consent_expired so the taxpayer renews it.
//
// ⚠️ Not verified (Verified() == false). The research marks the API shape as
// "olası" (OAuth2 and a sandbox, third-party source). No address is written
// here: base and token URLs are configured (BANK_KUVEYTTURK_TEST_URL,
// BANK_KUVEYTTURK_TEST_TOKEN_URL and the _PRODUCTION_ pair). Paths, the
// consent header and field names are a best guess kept in one place.
package kuveytturk

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/webservice"
)

const (
	// SourceSystem of movements read from this service.
	SourceSystem = "bank_kuveyt_turk"
	// Scope asked for with the token ⚠️.
	Scope = "accounts"
	// ConsentHeader carries the consent id ⚠️.
	ConsentHeader = "X-Consent-Id"

	accountsPath     = "/v1/accounts"                 // ⚠️
	transactionsPath = "/v1/accounts/%s/transactions" // ⚠️ %s: account suffix

	maxBody    = 64 << 20
	pageSize   = 100
	maxPages   = 1000
	dateLayout = "2006-01-02"
)

var istanbul = mustLoad("Europe/Istanbul")

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.FixedZone("TRT", 3*3600)
	}
	return loc
}

// Client implements webservice.Adapter.
type Client struct {
	// BaseURL is the API root; empty: not configured.
	BaseURL string
	HTTP    *http.Client
	tokens  *webservice.TokenSource
}

// New returns a client; empty URLs stay empty and Fetch answers
// endpoint_missing.
func New(baseURL, tokenURL string, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 2 * time.Minute}
	}
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"), HTTP: hc,
		tokens: &webservice.TokenSource{URL: tokenURL, Scope: Scope, HTTP: hc},
	}
}

// SetClock replaces the token clock (tests).
func (c *Client) SetClock(now func() time.Time) { c.tokens.Now = now }

var (
	_ webservice.Adapter  = (*Client)(nil)
	_ webservice.Verifier = (*Client)(nil)
)

func (c *Client) BankID() string       { return "kuveyt_turk" }
func (c *Client) BankName() string     { return "Kuveyt Türk" }
func (c *Client) SourceSystem() string { return SourceSystem }

// Verified: not checked against the API Market sandbox yet.
func (c *Client) Verified() bool { return false }

// Limits: none documented publicly ⚠️.
func (c *Client) Limits() webservice.Limits {
	return webservice.Limits{MaxRangeDays: 7}
}

func (c *Client) CredentialFields() []webservice.CredentialField {
	return []webservice.CredentialField{
		{Key: "client_id", Label: "Uygulama Kimliği (Client ID)", Help: "API Market uygulamanızın client id değeri"},
		{Key: "client_secret", Label: "Uygulama Şifresi (Client Secret)", Secret: true, Help: "API Market uygulamanızın client secret değeri"},
		{Key: "consent_id", Label: "Rıza Numarası", Help: "Mükellefin mobil onayla verdiği hesap erişim izninin numarası (en çok 180 gün geçerli)"},
	}
}

// envelope is the API Market answer ⚠️: success, value, results (errors).
type envelope struct {
	Success *bool           `json:"success"`
	Value   json.RawMessage `json:"value"`
	Results []struct {
		ErrorCode    string `json:"errorCode"`
		ErrorMessage string `json:"errorMessage"`
	} `json:"results"`
}

type accountJSON struct {
	AccountNumber    json.Number `json:"accountNumber"`
	Suffix           json.Number `json:"suffix"`
	IBAN             string      `json:"iban"`
	FxCode           string      `json:"fxCode"`
	BranchID         json.Number `json:"branchId"`
	BranchName       string      `json:"branchName"`
	Balance          json.Number `json:"balance"`
	AvailableBalance json.Number `json:"availableBalance"`
	IsActive         *bool       `json:"isActive"`
	AccountName      string      `json:"accountName"`
}

type activitiesJSON struct {
	Activities     *[]activityJSON `json:"accountActivities"`
	TotalPageCount int             `json:"totalPageCount"`
}

type activityJSON struct {
	TransactionReference string      `json:"transactionReference"`
	BusinessKey          string      `json:"businessKey"`
	Date                 string      `json:"date"`
	ValueDate            string      `json:"valueDate"`
	Amount               json.Number `json:"amount"`
	DebitCredit          string      `json:"debitCredit"`
	Balance              json.Number `json:"balance"`
	Description          string      `json:"description"`
	TransactionCode      string      `json:"transactionCode"`
	Channel              string      `json:"channel"`
	SenderName           string      `json:"senderName"`
	SenderIBAN           string      `json:"senderIban"`
	ReceiverName         string      `json:"receiverName"`
	ReceiverIBAN         string      `json:"receiverIban"`
}

// Fetch lists the consent's accounts (narrowed to the connection's IBANs
// when it has any) and reads each one's movements for the window.
func (c *Client) Fetch(ctx context.Context, creds webservice.Credentials, w webservice.Window) (webservice.Result, error) {
	if c.BaseURL == "" || c.tokens.URL == "" {
		return webservice.Result{}, &webservice.Error{Reason: webservice.ReasonNotConfigured, Message: "Kuveyt Türk servis adresi tanımlı değil"}
	}
	id, sec, consent := strings.TrimSpace(creds["client_id"]), strings.TrimSpace(creds["client_secret"]), strings.TrimSpace(creds["consent_id"])
	if id == "" || sec == "" || consent == "" {
		return webservice.Result{}, &webservice.Error{Reason: webservice.ReasonBadCredentials, Message: "client id, client secret veya rıza numarası eksik"}
	}
	want := map[string]bool{}
	for _, v := range w.IBANs {
		if n := banking.NormalizeIBAN(v); n != "" {
			want[n] = true
		}
	}
	var accs []accountJSON
	if err := c.get(ctx, id, sec, consent, c.BaseURL+accountsPath, &accs); err != nil {
		return webservice.Result{}, err
	}
	out := webservice.Result{}
	for _, a := range accs {
		acc := mapAccount(a)
		if acc.IBAN == "" || len(want) > 0 && !want[acc.IBAN] {
			continue
		}
		suffix := strings.TrimSpace(a.Suffix.String())
		if suffix == "" {
			return webservice.Result{}, &webservice.Error{Reason: webservice.ReasonUnreadable, Message: "Kuveyt Türk hesabında ek numarası (suffix) yok"}
		}
		for page := 1; ; page++ {
			if page > maxPages {
				return webservice.Result{}, &webservice.Error{Reason: webservice.ReasonUnreadable, Message: "Kuveyt Türk sayfalama bitmedi"}
			}
			q := url.Values{
				"beginDate": {w.Start.In(istanbul).Format(dateLayout)}, "endDate": {w.End.In(istanbul).Format(dateLayout)},
				"pageNumber": {strconv.Itoa(page)}, "pageSize": {strconv.Itoa(pageSize)},
			}
			var act activitiesJSON
			u := c.BaseURL + fmt.Sprintf(transactionsPath, url.PathEscape(suffix)) + "?" + q.Encode()
			if err := c.get(ctx, id, sec, consent, u, &act); err != nil {
				return webservice.Result{}, err
			}
			if act.Activities == nil {
				return webservice.Result{}, &webservice.Error{Reason: webservice.ReasonUnreadable, Message: "Kuveyt Türk yanıtında accountActivities yok"}
			}
			for _, m := range *act.Activities {
				t, err := mapMovement(m, acc.Currency)
				if err != nil {
					return webservice.Result{}, err
				}
				acc.Movements = append(acc.Movements, t)
			}
			n := len(*act.Activities)
			if act.TotalPageCount > 0 && page >= act.TotalPageCount || act.TotalPageCount == 0 && n < pageSize {
				break
			}
		}
		out.Accounts = append(out.Accounts, acc)
	}
	if len(want) > 0 && len(out.Accounts) == 0 {
		return webservice.Result{}, &webservice.Error{Reason: webservice.ReasonAccountNotDefined, Message: "rıza bağlantıdaki IBAN'ları kapsamıyor"}
	}
	return out, nil
}

// get runs one GET and decodes "value" into v; a 401 renews the token once.
func (c *Client) get(ctx context.Context, id, sec, consent, u string, v any) error {
	for attempt := 0; ; attempt++ {
		tok, err := c.tokens.Token(ctx, id, sec)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set(ConsentHeader, consent)
		res, err := c.HTTP.Do(req)
		if err != nil {
			return &webservice.Error{Reason: webservice.ReasonBankError, Message: "Kuveyt Türk'e ulaşılamadı: " + err.Error()}
		}
		raw, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
		_ = res.Body.Close()
		if err != nil {
			return &webservice.Error{Reason: webservice.ReasonBankError, Message: "Kuveyt Türk yanıtı okunamadı: " + err.Error()}
		}
		if res.StatusCode == http.StatusUnauthorized && attempt == 0 && !mentionsConsent(raw) {
			c.tokens.Invalidate()
			continue
		}
		return decode(res.StatusCode, raw, v)
	}
}

func mentionsConsent(raw []byte) bool {
	s := strings.ToLower(string(raw))
	return strings.Contains(s, "consent") || strings.Contains(s, "rıza") || strings.Contains(s, "riza")
}

func decode(status int, raw []byte, v any) error {
	httpCode := fmt.Sprintf("HTTP %d", status)
	var env envelope
	decoded := false
	if len(bytes.TrimSpace(raw)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		decoded = dec.Decode(&env) == nil
	}
	failed := status >= 400 || decoded && (env.Success != nil && !*env.Success || len(env.Results) > 0 && len(env.Value) == 0)
	if failed {
		code, msg := httpCode, ""
		if decoded && len(env.Results) > 0 {
			code, msg = env.Results[0].ErrorCode, env.Results[0].ErrorMessage
		}
		switch {
		case mentionsConsent(raw):
			return &webservice.Error{Reason: webservice.ReasonConsentExpired, Code: code, Message: msg}
		case status == http.StatusUnauthorized || status == http.StatusForbidden:
			return &webservice.Error{Reason: webservice.ReasonUnauthorized, Code: code, Message: msg}
		case status == http.StatusTooManyRequests:
			return &webservice.Error{Reason: webservice.ReasonRateLimited, Code: code, Message: msg}
		case status >= 500:
			return &webservice.Error{Reason: webservice.ReasonBankError, Code: code, Message: msg}
		}
		return &webservice.Error{Reason: webservice.ReasonInvalidRequest, Code: code, Message: msg}
	}
	switch {
	case len(bytes.TrimSpace(raw)) == 0:
		return &webservice.Error{Reason: webservice.ReasonUnreadable, Code: httpCode, Message: "Kuveyt Türk boş yanıt döndü"}
	case !decoded:
		return &webservice.Error{Reason: webservice.ReasonUnreadable, Code: httpCode, Message: "Kuveyt Türk yanıtı JSON değil"}
	case len(env.Value) == 0 || string(env.Value) == "null":
		return &webservice.Error{Reason: webservice.ReasonUnreadable, Code: httpCode, Message: "Kuveyt Türk yanıtında value yok"}
	}
	dec := json.NewDecoder(bytes.NewReader(env.Value))
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		return &webservice.Error{Reason: webservice.ReasonUnreadable, Code: httpCode, Message: "Kuveyt Türk yanıtı beklenen biçimde değil: " + err.Error()}
	}
	return nil
}

func mapAccount(a accountJSON) webservice.Account {
	acc := webservice.Account{
		Number:     strings.TrimSpace(a.AccountNumber.String()),
		IBAN:       banking.NormalizeIBAN(a.IBAN),
		Currency:   currency(a.FxCode),
		BranchCode: strings.TrimSpace(a.BranchID.String()),
		BranchName: strings.TrimSpace(a.BranchName),
		Nickname:   strings.TrimSpace(a.AccountName),
		Active:     a.IsActive == nil || *a.IsActive,
		Balance:    amount(a.Balance),
		Available:  amount(a.AvailableBalance),
		Kind:       "demand",
	}
	if s := strings.TrimSpace(a.Suffix.String()); s != "" && acc.Number != "" {
		acc.Number += "-" + s
	}
	return acc
}

// currency: Kuveyt Türk writes "TL" for Turkish lira ⚠️.
func currency(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	switch s {
	case "", "TL", "TRL", "YTL", "949":
		return "TRY"
	case "840":
		return "USD"
	case "978":
		return "EUR"
	}
	return s
}

func amount(v json.Number) *string {
	s := strings.TrimSpace(v.String())
	if s == "" {
		return nil
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return nil
	}
	out := d.StringFixed(2)
	return &out
}

func mapMovement(m activityJSON, cur string) (banking.Transaction, error) {
	ref := strings.TrimSpace(m.TransactionReference)
	if ref == "" {
		ref = strings.TrimSpace(m.BusinessKey)
	}
	at, hasTime, err := parseTime(m.Date)
	if err != nil {
		return banking.Transaction{}, &webservice.Error{Reason: webservice.ReasonUnreadable, Message: "Kuveyt Türk hareketi " + ref + ": " + err.Error()}
	}
	amt := amount(m.Amount)
	if amt == nil {
		return banking.Transaction{}, &webservice.Error{Reason: webservice.ReasonUnreadable, Message: "Kuveyt Türk hareketi " + ref + ": tutar okunamadı"}
	}
	dir := banking.DirIn
	switch strings.ToUpper(strings.TrimSpace(m.DebitCredit)) {
	case "D", "B", "DEBIT":
		dir = banking.DirOut
	case "C", "A", "CREDIT":
	default:
		if strings.HasPrefix(*amt, "-") {
			dir = banking.DirOut
		}
	}
	t := banking.Transaction{
		SourceSystem:    SourceSystem,
		SourceID:        ref,
		CaptureMethod:   banking.CaptureAPI,
		BookedAt:        at,
		HasTime:         hasTime,
		TransactionDate: time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC),
		Direction:       dir,
		Amount:          strings.TrimPrefix(*amt, "-"),
		Currency:        cur,
		BalanceAfter:    amount(m.Balance),
		Description:     strings.TrimSpace(m.Description),
		BankReference:   strings.TrimSpace(m.BusinessKey),
		BankTxnCode:     strings.TrimSpace(m.TransactionCode),
		Channel:         strings.TrimSpace(m.Channel),
		Raw: map[string]any{"kuveyt_turk": map[string]any{
			"transactionReference": m.TransactionReference, "businessKey": m.BusinessKey, "date": m.Date,
			"amount": m.Amount.String(), "debitCredit": m.DebitCredit, "transactionCode": m.TransactionCode,
		}},
	}
	// Counterparty: the sender on credits, the receiver on debits.
	if dir == banking.DirIn {
		t.CounterpartyName, t.CounterpartyIBAN = strings.TrimSpace(m.SenderName), banking.NormalizeIBAN(m.SenderIBAN)
	} else {
		t.CounterpartyName, t.CounterpartyIBAN = strings.TrimSpace(m.ReceiverName), banking.NormalizeIBAN(m.ReceiverIBAN)
	}
	if v, _, err := parseTime(m.ValueDate); err == nil {
		d := time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, time.UTC)
		t.ValueDate = &d
	}
	return t, nil
}

func parseTime(s string) (time.Time, bool, error) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"2006-01-02T15:04:05.999999999", "2006-01-02 15:04:05", time.RFC3339} {
		if t, err := time.ParseInLocation(layout, s, istanbul); err == nil {
			return t.In(istanbul), true, nil
		}
	}
	for _, layout := range []string{dateLayout, "02.01.2006"} {
		if t, err := time.ParseInLocation(layout, s, istanbul); err == nil {
			return t, false, nil
		}
	}
	return time.Time{}, false, fmt.Errorf("tarih okunamadı %q", s)
}
