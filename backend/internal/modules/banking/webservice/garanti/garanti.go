// Package garanti is the Garanti BBVA API Store "Elektronik Hesap Özeti /
// Hesap Hareketleri" service: an OAuth 2.0 client_credentials token, then a
// JSON query per account and date range, page by page.
//
// ⚠️ Not verified (Verified() == false). The research marks the API as
// "olası": the portal says only that the service exists, that the sandbox
// serves mock data and that production needs a separate request. The token
// and method addresses are therefore not written here — they are configured
// (BANK_GARANTI_TEST_URL, BANK_GARANTI_TEST_TOKEN_URL and the _PRODUCTION_
// pair) once the API Store application shows them. The request and answer
// field names below are a best guess, kept in one place so the first
// sandbox answer corrects them.
package garanti

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/webservice"
)

const (
	// SourceSystem of movements read from this service.
	SourceSystem = "bank_garanti"
	// Scope asked for with the token ⚠️.
	Scope    = "oob"
	maxBody  = 64 << 20
	pageSize = 100
	// maxPages stops a bank that keeps answering "more" (100 000 movements
	// for one account and window is far beyond a real taxpayer).
	maxPages   = 1000
	timeLayout = "2006-01-02T15:04:05"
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
	// TransactionsURL is the full "hesap hareketleri" method URL; empty: not
	// configured.
	TransactionsURL string
	HTTP            *http.Client
	tokens          *webservice.TokenSource
}

// New returns a client; empty URLs stay empty and Fetch answers
// endpoint_missing (no guessed address is called).
func New(transactionsURL, tokenURL string, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 2 * time.Minute}
	}
	return &Client{
		TransactionsURL: transactionsURL, HTTP: hc,
		tokens: &webservice.TokenSource{URL: tokenURL, Scope: Scope, HTTP: hc},
	}
}

// SetClock replaces the token clock (tests: token expiry).
func (c *Client) SetClock(now func() time.Time) { c.tokens.Now = now }

var (
	_ webservice.Adapter  = (*Client)(nil)
	_ webservice.Verifier = (*Client)(nil)
)

func (c *Client) BankID() string       { return "garanti" }
func (c *Client) BankName() string     { return "Garanti BBVA" }
func (c *Client) SourceSystem() string { return SourceSystem }

// Verified: not checked against the API Store sandbox yet.
func (c *Client) Verified() bool { return false }

// Limits: none documented publicly ⚠️; 7-day windows like the others.
func (c *Client) Limits() webservice.Limits {
	return webservice.Limits{MaxRangeDays: 7}
}

func (c *Client) CredentialFields() []webservice.CredentialField {
	return []webservice.CredentialField{
		{Key: "customer_no", Label: "Müşteri No", Pattern: `^\d{1,12}$`, Help: "Garanti BBVA kurumsal müşteri numaranız"},
		{Key: "client_id", Label: "Uygulama Kimliği (Client ID)", Help: "API Store uygulamanızın client id değeri"},
		{Key: "client_secret", Label: "Uygulama Şifresi (Client Secret)", Secret: true, Help: "API Store uygulamanızın client secret değeri"},
	}
}

// request is the guessed method body ⚠️.
type request struct {
	CustomerNumber string `json:"customerNumber"`
	IBAN           string `json:"iban"`
	StartDate      string `json:"startDate"`
	EndDate        string `json:"endDate"`
	PageIndex      int    `json:"pageIndex"`
	PageSize       int    `json:"pageSize"`
}

// Fetch reads one window for every IBAN of the connection, all pages.
func (c *Client) Fetch(ctx context.Context, creds webservice.Credentials, w webservice.Window) (webservice.Result, error) {
	if c.TransactionsURL == "" || c.tokens.URL == "" {
		return webservice.Result{}, &webservice.Error{Reason: webservice.ReasonNotConfigured, Message: "Garanti BBVA servis adresi tanımlı değil"}
	}
	cust, id, sec := strings.TrimSpace(creds["customer_no"]), strings.TrimSpace(creds["client_id"]), strings.TrimSpace(creds["client_secret"])
	if cust == "" || id == "" || sec == "" {
		return webservice.Result{}, &webservice.Error{Reason: webservice.ReasonBadCredentials, Message: "müşteri no, client id veya client secret eksik"}
	}
	var ibans []string
	for _, v := range w.IBANs {
		if n := banking.NormalizeIBAN(v); n != "" {
			ibans = append(ibans, n)
		}
	}
	if len(ibans) == 0 {
		return webservice.Result{}, &webservice.Error{Reason: webservice.ReasonIBANsMissing, Message: "Garanti BBVA hareketleri IBAN ile sorgulanır"}
	}
	out := webservice.Result{}
	for _, iban := range ibans {
		acc, err := c.fetchAccount(ctx, id, sec, request{
			CustomerNumber: cust, IBAN: iban, PageSize: pageSize,
			StartDate: w.Start.In(istanbul).Format(timeLayout), EndDate: w.End.In(istanbul).Format(timeLayout),
		})
		if err != nil {
			return webservice.Result{}, err
		}
		out.Accounts = append(out.Accounts, acc)
	}
	return out, nil
}

func (c *Client) fetchAccount(ctx context.Context, id, sec string, req request) (webservice.Account, error) {
	acc := webservice.Account{IBAN: req.IBAN, Active: true}
	for page := 1; ; page++ {
		if page > maxPages {
			return acc, &webservice.Error{Reason: webservice.ReasonUnreadable, Message: "Garanti BBVA sayfalama bitmedi"}
		}
		req.PageIndex = page
		a, err := c.page(ctx, id, sec, req)
		if err != nil {
			return acc, err
		}
		if page == 1 {
			fillAccount(&acc, a.Account)
		}
		for _, m := range *a.Transactions {
			t, err := mapMovement(m, acc.Currency)
			if err != nil {
				return acc, err
			}
			acc.Movements = append(acc.Movements, t)
		}
		if !a.more(page, len(*a.Transactions)) {
			return acc, nil
		}
	}
}

// page posts one page; a 401 on a cached token renews it once.
func (c *Client) page(ctx context.Context, id, sec string, req request) (answer, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return answer{}, err
	}
	for attempt := 0; ; attempt++ {
		tok, err := c.tokens.Token(ctx, id, sec)
		if err != nil {
			return answer{}, err
		}
		hr, err := http.NewRequestWithContext(ctx, http.MethodPost, c.TransactionsURL, bytes.NewReader(body))
		if err != nil {
			return answer{}, err
		}
		hr.Header.Set("Content-Type", "application/json")
		hr.Header.Set("Accept", "application/json")
		hr.Header.Set("Authorization", "Bearer "+tok)
		res, err := c.HTTP.Do(hr)
		if err != nil {
			return answer{}, &webservice.Error{Reason: webservice.ReasonBankError, Message: "Garanti BBVA'ya ulaşılamadı: " + err.Error()}
		}
		raw, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
		_ = res.Body.Close()
		if err != nil {
			return answer{}, &webservice.Error{Reason: webservice.ReasonBankError, Message: "Garanti BBVA yanıtı okunamadı: " + err.Error()}
		}
		if res.StatusCode == http.StatusUnauthorized && attempt == 0 {
			// The token expired early or was revoked: renew once.
			c.tokens.Invalidate()
			continue
		}
		return parse(res.StatusCode, raw)
	}
}

// ---------------------------------------------------------------------------
// Answer ⚠️ (guessed shape).

type answer struct {
	Result *struct {
		ReturnCode  string `json:"returnCode"`
		ReasonCode  string `json:"reasonCode"`
		MessageText string `json:"messageText"`
	} `json:"result"`
	Account      accountJSON        `json:"account"`
	Transactions *[]transactionJSON `json:"transactions"`
	Paging       *struct {
		PageIndex  int `json:"pageIndex"`
		TotalPages int `json:"totalPages"`
	} `json:"paging"`
	HasMore *bool `json:"hasMore"`
}

// more: the paging block decides; without one a full page means "ask again".
func (a answer) more(page, n int) bool {
	switch {
	case a.HasMore != nil:
		return *a.HasMore && n > 0
	case a.Paging != nil && a.Paging.TotalPages > 0:
		return page < a.Paging.TotalPages
	}
	return n >= pageSize
}

type accountJSON struct {
	IBAN         string      `json:"iban"`
	AccountNum   json.Number `json:"accountNum"`
	UnitNum      json.Number `json:"unitNum"`
	UnitName     string      `json:"unitName"`
	CurrencyCode string      `json:"currencyCode"`
	AccountName  string      `json:"accountName"`
	Balance      json.Number `json:"balance"`
	Available    json.Number `json:"availableBalance"`
	Opening      json.Number `json:"openingBalance"`
	OwnerTaxID   string      `json:"taxNumber"`
	OwnerName    string      `json:"customerName"`
}

type transactionJSON struct {
	TransactionID         string      `json:"transactionId"`
	TransactionDate       string      `json:"transactionDate"`
	ValueDate             string      `json:"valueDate"`
	Amount                json.Number `json:"amount"`
	DebitCredit           string      `json:"debitCredit"`
	CurrencyCode          string      `json:"currencyCode"`
	BalanceAfter          json.Number `json:"balanceAfterTransaction"`
	Explanation           string      `json:"explanation"`
	TransactionName       string      `json:"transactionName"`
	TransactionCode       string      `json:"transactionCode"`
	ReferenceNumber       string      `json:"referenceNumber"`
	Channel               string      `json:"channel"`
	CounterpartyName      string      `json:"counterpartyName"`
	CounterpartyIBAN      string      `json:"counterpartyIban"`
	CounterpartyTaxNumber string      `json:"counterpartyTaxNumber"`
}

func parse(status int, raw []byte) (answer, error) {
	httpCode := fmt.Sprintf("HTTP %d", status)
	var a answer
	decoded := false
	if len(bytes.TrimSpace(raw)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		decoded = dec.Decode(&a) == nil
	}
	if decoded && a.Result != nil {
		if code := strings.TrimSpace(a.Result.ReturnCode); code != "" && code != "0" && code != "200" && code != "00" {
			return answer{}, &webservice.Error{Reason: reasonFor(status, a.Result.ReasonCode), Code: code + " " + a.Result.ReasonCode, Message: a.Result.MessageText}
		}
	}
	switch {
	case status == http.StatusUnauthorized:
		return answer{}, &webservice.Error{Reason: webservice.ReasonUnauthorized, Code: httpCode, Message: "yenilenen token da kabul edilmedi"}
	case status == http.StatusForbidden:
		return answer{}, &webservice.Error{Reason: webservice.ReasonUnauthorized, Code: httpCode}
	case status == http.StatusTooManyRequests:
		return answer{}, &webservice.Error{Reason: webservice.ReasonRateLimited, Code: httpCode}
	case status >= 500:
		return answer{}, &webservice.Error{Reason: webservice.ReasonBankError, Code: httpCode}
	case status >= 400:
		return answer{}, &webservice.Error{Reason: webservice.ReasonInvalidRequest, Code: httpCode}
	case len(bytes.TrimSpace(raw)) == 0:
		return answer{}, &webservice.Error{Reason: webservice.ReasonUnreadable, Code: httpCode, Message: "Garanti BBVA boş yanıt döndü"}
	case !decoded:
		return answer{}, &webservice.Error{Reason: webservice.ReasonUnreadable, Code: httpCode, Message: "Garanti BBVA yanıtı JSON değil"}
	case a.Transactions == nil:
		return answer{}, &webservice.Error{Reason: webservice.ReasonUnreadable, Code: httpCode, Message: "Garanti BBVA yanıtında transactions yok"}
	}
	return a, nil
}

// reasonFor maps an error answer ⚠️ (codes unknown until the sandbox).
func reasonFor(status int, reasonCode string) webservice.Reason {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return webservice.ReasonUnauthorized
	case status == http.StatusTooManyRequests:
		return webservice.ReasonRateLimited
	case status >= 500:
		return webservice.ReasonBankError
	case strings.Contains(strings.ToLower(reasonCode), "account"):
		return webservice.ReasonAccountNotDefined
	}
	return webservice.ReasonInvalidRequest
}

func fillAccount(acc *webservice.Account, a accountJSON) {
	if v := banking.NormalizeIBAN(a.IBAN); v != "" && v != acc.IBAN {
		// Asked for one IBAN, the bank named another: keep the asked one
		// (cash boxes are matched by it) and note the answer in the nickname.
		acc.Nickname = "IBAN " + v
	}
	acc.Number = strings.TrimSpace(a.AccountNum.String())
	acc.BranchCode = strings.TrimSpace(a.UnitNum.String())
	acc.BranchName = strings.TrimSpace(a.UnitName)
	acc.Currency = currency(a.CurrencyCode)
	if n := strings.TrimSpace(a.AccountName); n != "" && acc.Nickname == "" {
		acc.Nickname = n
	}
	acc.Opening, acc.Balance, acc.Available = amount(a.Opening), amount(a.Balance), amount(a.Available)
	acc.OwnerTaxID, acc.OwnerName = strings.TrimSpace(a.OwnerTaxID), strings.TrimSpace(a.OwnerName)
	acc.Kind = "demand"
}

func currency(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	switch s {
	case "", "TL", "YTL", "949":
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

func mapMovement(m transactionJSON, cur string) (banking.Transaction, error) {
	ref := strings.TrimSpace(m.TransactionID)
	at, hasTime, err := parseTime(m.TransactionDate)
	if err != nil {
		return banking.Transaction{}, &webservice.Error{Reason: webservice.ReasonUnreadable, Message: "Garanti BBVA hareketi " + ref + ": " + err.Error()}
	}
	amt := amount(m.Amount)
	if amt == nil {
		return banking.Transaction{}, &webservice.Error{Reason: webservice.ReasonUnreadable, Message: "Garanti BBVA hareketi " + ref + ": tutar okunamadı"}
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
	if c := currency(m.CurrencyCode); strings.TrimSpace(m.CurrencyCode) != "" {
		cur = c
	}
	t := banking.Transaction{
		SourceSystem:      SourceSystem,
		SourceID:          ref,
		CaptureMethod:     banking.CaptureAPI,
		BookedAt:          at,
		HasTime:           hasTime,
		TransactionDate:   time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC),
		Direction:         dir,
		Amount:            strings.TrimPrefix(*amt, "-"),
		Currency:          cur,
		BalanceAfter:      amount(m.BalanceAfter),
		Description:       strings.TrimSpace(m.Explanation),
		DescriptionExtra:  strings.TrimSpace(m.TransactionName),
		BankReference:     strings.TrimSpace(m.ReferenceNumber),
		BankTxnCode:       strings.TrimSpace(m.TransactionCode),
		Channel:           strings.TrimSpace(m.Channel),
		CounterpartyName:  strings.TrimSpace(m.CounterpartyName),
		CounterpartyIBAN:  banking.NormalizeIBAN(m.CounterpartyIBAN),
		CounterpartyTaxID: strings.TrimSpace(m.CounterpartyTaxNumber),
		Raw: map[string]any{"garanti": map[string]any{
			"transactionId": ref, "transactionDate": m.TransactionDate, "amount": m.Amount.String(),
			"debitCredit": m.DebitCredit, "transactionCode": m.TransactionCode,
		}},
	}
	if v, _, err := parseTime(m.ValueDate); err == nil && strings.TrimSpace(m.ValueDate) != "" {
		d := time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, time.UTC)
		t.ValueDate = &d
	}
	return t, nil
}

// parseTime reads the movement time (Türkiye wall clock); a date-only value
// has no time.
func parseTime(s string) (time.Time, bool, error) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"2006-01-02T15:04:05.999999999", "2006-01-02 15:04:05", time.RFC3339} {
		if t, err := time.ParseInLocation(layout, s, istanbul); err == nil {
			return t.In(istanbul), true, nil
		}
	}
	for _, layout := range []string{"2006-01-02", "02.01.2006"} {
		if t, err := time.ParseInLocation(layout, s, istanbul); err == nil {
			return t, false, nil
		}
	}
	return time.Time{}, false, fmt.Errorf("tarih okunamadı %q", s)
}
