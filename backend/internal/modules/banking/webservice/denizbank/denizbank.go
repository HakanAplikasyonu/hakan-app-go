// Package denizbank is the Denizbank API Market method
// GetCorporateAccountTransactionList (apiportal.denizbank.com): JSON POST
// with the "SubscriptionKey" header, the body lists the queried accounts
// (CustomerNo, IBANNumber) and the date range (QueryDate, EndDate).
//
// ⚠️ Not verified against the bank's test system (Verified() == false): the
// request and answer fields follow the public method page, but the page
// gives two different paths (".../api//GetCorporateAccountTransactionList"
// and ".../api//Accounts/GetCorporateAccountTransactionList"), does not show
// the "Header" object, does not name the field that carries the error codes
// (201001–201005) and gives no production address. Those guesses are
// constants here so the first real answer corrects them in one place.
package denizbank

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/webservice"
)

const (
	// TestEndpoint is the API gateway test system (method page, code sample
	// path ⚠️). There is no ProductionEndpoint: the bank gives it with the
	// production subscription; it is configured (BANK_DENIZBANK_PRODUCTION_URL).
	TestEndpoint = "https://apigwtest.denizbank.com/api/Accounts/GetCorporateAccountTransactionList"

	// SourceSystem of movements read from this service.
	SourceSystem = "bank_denizbank"
	maxBody      = 64 << 20
	dateLayout   = "2006-01-02"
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
	// Endpoint is the full method URL; empty: not configured (production
	// before the bank gives the address).
	Endpoint string
	// HTTP leaves from the fixed egress IPs in production (20 §4).
	HTTP *http.Client
}

// New returns a client for endpoint. An empty endpoint is kept empty: Fetch
// then answers endpoint_missing instead of calling a guessed address.
func New(endpoint string, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 2 * time.Minute}
	}
	return &Client{Endpoint: endpoint, HTTP: hc}
}

var (
	_ webservice.Adapter  = (*Client)(nil)
	_ webservice.Verifier = (*Client)(nil)
)

func (c *Client) BankID() string       { return "denizbank" }
func (c *Client) BankName() string     { return "DenizBank" }
func (c *Client) SourceSystem() string { return SourceSystem }

// Verified: not checked against the bank's test system yet (see package doc).
func (c *Client) Verified() bool { return false }

// Limits: error 201004 says the range has a limit, the page does not give
// it; 7-day windows like Vakıfbank ⚠️.
func (c *Client) Limits() webservice.Limits {
	return webservice.Limits{MaxRangeDays: 7}
}

func (c *Client) CredentialFields() []webservice.CredentialField {
	return []webservice.CredentialField{
		{Key: "customer_no", Label: "Müşteri No", Pattern: `^\d{1,12}$`, Help: "DenizBank kurumsal müşteri numaranız"},
		{Key: "subscription_key", Label: "Abonelik Anahtarı (SubscriptionKey)", Secret: true, Help: "DenizBank API Market profilinizdeki abonelik anahtarı"},
	}
}

// request is the method body (method page "Request").
type request struct {
	Header     map[string]any `json:"Header"`
	Parameters []parameter    `json:"Parameters"`
}

type parameter struct {
	CustomerNo json.Number `json:"CustomerNo"`
	IBANNumber string      `json:"IBANNumber,omitempty"`
	QueryDate  string      `json:"QueryDate"`
	EndDate    string      `json:"EndDate"`
}

// Fetch runs GetCorporateAccountTransactionList for one window, one call per
// IBAN of the connection: the answer's accounts carry no IBAN, so each call's
// accounts get the IBAN it asked for.
func (c *Client) Fetch(ctx context.Context, creds webservice.Credentials, w webservice.Window) (webservice.Result, error) {
	if c.Endpoint == "" {
		return webservice.Result{}, &webservice.Error{Reason: webservice.ReasonNotConfigured, Message: "DenizBank servis adresi tanımlı değil"}
	}
	cust, key := strings.TrimSpace(creds["customer_no"]), strings.TrimSpace(creds["subscription_key"])
	if cust == "" || key == "" {
		return webservice.Result{}, &webservice.Error{Reason: webservice.ReasonBadCredentials, Message: "müşteri no veya abonelik anahtarı eksik"}
	}
	if !customerRe.MatchString(cust) {
		return webservice.Result{}, &webservice.Error{Reason: webservice.ReasonBadCredentials, Message: "müşteri no yalnızca rakam olmalı"}
	}
	var ibans []string
	for _, v := range w.IBANs {
		if n := banking.NormalizeIBAN(v); n != "" {
			ibans = append(ibans, n)
		}
	}
	if len(ibans) == 0 {
		return webservice.Result{}, &webservice.Error{Reason: webservice.ReasonIBANsMissing, Message: "DenizBank hareketleri IBAN ile sorgulanır"}
	}
	out := webservice.Result{}
	for _, iban := range ibans {
		accs, err := c.fetchIBAN(ctx, cust, key, iban, w)
		if err != nil {
			return webservice.Result{}, err
		}
		out.Accounts = append(out.Accounts, accs...)
	}
	return out, nil
}

var customerRe = regexp.MustCompile(`^\d{1,12}$`)

// number drops leading zeros: CustomerNo is a JSON number.
func number(digits string) string {
	if v := strings.TrimLeft(digits, "0"); v != "" {
		return v
	}
	return "0"
}

func (c *Client) fetchIBAN(ctx context.Context, cust, key, iban string, w webservice.Window) ([]webservice.Account, error) {
	body, err := json.Marshal(request{
		Header: map[string]any{},
		Parameters: []parameter{{
			CustomerNo: json.Number(number(cust)), IBANNumber: iban,
			QueryDate: w.Start.In(istanbul).Format(dateLayout), EndDate: w.End.In(istanbul).Format(dateLayout),
		}},
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("SubscriptionKey", key)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, &webservice.Error{Reason: webservice.ReasonBankError, Message: "DenizBank'a ulaşılamadı: " + err.Error()}
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return nil, &webservice.Error{Reason: webservice.ReasonBankError, Message: "DenizBank yanıtı okunamadı: " + err.Error()}
	}
	return parse(res.StatusCode, raw, iban)
}

// ---------------------------------------------------------------------------
// Answer (method page "Response").

type answer struct {
	Data *struct {
		Accounts *[]accountJSON `json:"Accounts"`
	} `json:"Data"`
}

type accountJSON struct {
	AccountNumber       json.Number `json:"AccountNumber"`
	AccountSuffix       json.Number `json:"AccountSuffix"`
	AccountBranchCode   json.Number `json:"AccountBranchCode"`
	AccountBranchName   string      `json:"AccountBranchName"`
	AccountCurrencyCode string      `json:"AccountCurrencyCode"`
	AccountName         string      `json:"AccountName"`
	AccountType         string      `json:"AccountType"`
	CustomerNo          json.Number `json:"CustomerNo"`
	// IBAN is not in the documented answer; read when present ⚠️.
	IBAN                string            `json:"IBAN"`
	IBANNumber          string            `json:"IBANNumber"`
	QueryInitialBalance json.Number       `json:"QueryInitialBalance"`
	QueryFinishBalance  json.Number       `json:"QueryFinishBalance"`
	AmountOfBalance     json.Number       `json:"AmountOfBalance"`
	AvailableBalance    json.Number       `json:"AvailableBalance"`
	Transactions        []transactionJSON `json:"Transactions"`
}

type transactionJSON struct {
	Date                     string      `json:"Date"`
	Time                     string      `json:"Time"`
	Valor                    string      `json:"Valor"`
	Amount                   json.Number `json:"Amount"`
	BalanceBeforeTransaction json.Number `json:"BalanceBeforeTransaction"`
	BalanceAfterTransaction  json.Number `json:"BalanceAfterTransaction"`
	// The page spells it "ReferecenceNumber"; the correct spelling is read too.
	ReferecenceNumber                json.Number `json:"ReferecenceNumber"`
	ReferenceNumber                  json.Number `json:"ReferenceNumber"`
	ReceiptNumber                    string      `json:"ReceiptNumber"`
	OrderNumber                      json.Number `json:"OrderNumber"`
	TransactionName                  string      `json:"TransactionName"`
	TransactionCode                  string      `json:"TransactionCode"`
	SubTransactionCode               string      `json:"SubTransactionCode"`
	Description                      string      `json:"Description"`
	BankDescription                  string      `json:"BankDescription"`
	AdditionalInfo                   string      `json:"AdditionalInfo"`
	Channel                          string      `json:"Channel"`
	DestinationAccount               string      `json:"DestinationAccount"`
	DestinationAccountIdendityNumber string      `json:"DestinationAccountIdendityNumber"`
	DestinationAccountTitle          string      `json:"DestinationAccountTitle"`
	IslemDurumu                      string      `json:"IslemDurumu"`
}

// errorCodes are the method page's codes. The field that carries them is
// not documented ⚠️, so they are looked for anywhere in an answer without
// Data.
var errorCodes = map[string]webservice.Reason{
	"201001": webservice.ReasonAccountNotDefined,
	"201002": webservice.ReasonInvalidRequest,
	"201003": webservice.ReasonBankError,
	"201004": webservice.ReasonInvalidRequest,
	"201005": webservice.ReasonInvalidRequest,
}

var errorCodeRe = regexp.MustCompile(`\b20100[1-5]\b`)

func parse(status int, raw []byte, iban string) ([]webservice.Account, error) {
	httpCode := fmt.Sprintf("HTTP %d", status)
	var a answer
	decoded := false
	if len(bytes.TrimSpace(raw)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		decoded = dec.Decode(&a) == nil
	}
	if status >= 200 && status < 300 && decoded && a.Data != nil && a.Data.Accounts != nil {
		out := make([]webservice.Account, 0, len(*a.Data.Accounts))
		for _, h := range *a.Data.Accounts {
			acc, err := mapAccount(h, iban, len(*a.Data.Accounts) == 1)
			if err != nil {
				return nil, err
			}
			out = append(out, acc)
		}
		return out, nil
	}
	// No accounts: an error answer. Its code field is not documented ⚠️.
	if code := errorCodeRe.Find(raw); code != nil {
		return nil, &webservice.Error{Reason: errorCodes[string(code)], Code: string(code), Message: "DenizBank hata kodu"}
	}
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		// API gateway: missing / wrong SubscriptionKey.
		return nil, &webservice.Error{Reason: webservice.ReasonBadCredentials, Code: httpCode, Message: "abonelik anahtarı kabul edilmedi"}
	case status == http.StatusTooManyRequests:
		return nil, &webservice.Error{Reason: webservice.ReasonRateLimited, Code: httpCode}
	case status >= 500:
		return nil, &webservice.Error{Reason: webservice.ReasonBankError, Code: httpCode}
	case status >= 400:
		return nil, &webservice.Error{Reason: webservice.ReasonInvalidRequest, Code: httpCode}
	case len(bytes.TrimSpace(raw)) == 0:
		return nil, &webservice.Error{Reason: webservice.ReasonUnreadable, Code: httpCode, Message: "DenizBank boş yanıt döndü"}
	case !decoded:
		return nil, &webservice.Error{Reason: webservice.ReasonUnreadable, Code: httpCode, Message: "DenizBank yanıtı JSON değil"}
	}
	return nil, &webservice.Error{Reason: webservice.ReasonUnreadable, Code: httpCode, Message: "DenizBank yanıtında Data.Accounts yok"}
}

func mapAccount(h accountJSON, asked string, only bool) (webservice.Account, error) {
	iban := banking.NormalizeIBAN(first(h.IBAN, h.IBANNumber))
	if iban == "" && only {
		iban = asked // one account answered for the one IBAN asked
	}
	if iban == "" {
		return webservice.Account{}, &webservice.Error{Reason: webservice.ReasonUnreadable, Message: "DenizBank yanıtındaki hesap hangi IBAN'a ait belli değil"}
	}
	acc := webservice.Account{
		Number:     strings.TrimSpace(h.AccountNumber.String()),
		IBAN:       iban,
		Currency:   currency(h.AccountCurrencyCode),
		BranchCode: strings.TrimSpace(h.AccountBranchCode.String()),
		BranchName: strings.TrimSpace(h.AccountBranchName),
		Nickname:   strings.TrimSpace(h.AccountName),
		Active:     true,
		Opening:    amount(h.QueryInitialBalance),
		Balance:    amount(first(h.QueryFinishBalance.String(), h.AmountOfBalance.String())),
		Available:  amount(h.AvailableBalance.String()),
	}
	if s := strings.TrimSpace(h.AccountSuffix.String()); s != "" && acc.Number != "" {
		acc.Number += "-" + s
	}
	switch strings.ToUpper(strings.TrimSpace(h.AccountType)) {
	case "VADESIZ", "VADESİZ", "DEMAND", "CURRENT":
		acc.Kind = "demand"
	case "VADELI", "VADELİ", "TERM", "DEPOSIT":
		acc.Kind = "term"
	}
	for _, m := range h.Transactions {
		t, err := mapMovement(m, acc.Currency)
		if err != nil {
			return acc, err
		}
		acc.Movements = append(acc.Movements, t)
	}
	return acc, nil
}

// currency: ISO letters or the ISO numeric code ⚠️; "TL" means TRY.
func currency(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	switch s {
	case "", "TL", "YTL", "949":
		return "TRY"
	case "840":
		return "USD"
	case "978":
		return "EUR"
	case "826":
		return "GBP"
	}
	return s
}

func amount[T ~string](v T) *string {
	s := strings.TrimSpace(string(v))
	if s == "" {
		return nil
	}
	if strings.Contains(s, ",") && !strings.Contains(s, ".") {
		s = strings.ReplaceAll(s, ",", ".")
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return nil
	}
	out := d.StringFixed(2)
	return &out
}

func mapMovement(m transactionJSON, cur string) (banking.Transaction, error) {
	ref := first(m.ReferecenceNumber.String(), m.ReferenceNumber.String())
	at, hasTime, err := parseTime(m.Date, m.Time)
	if err != nil {
		return banking.Transaction{}, &webservice.Error{Reason: webservice.ReasonUnreadable, Message: "DenizBank hareketi " + ref + ": " + err.Error()}
	}
	amt := amount(m.Amount)
	if amt == nil {
		return banking.Transaction{}, &webservice.Error{Reason: webservice.ReasonUnreadable, Message: "DenizBank hareketi " + ref + ": tutar okunamadı"}
	}
	dir := banking.DirIn
	if strings.HasPrefix(*amt, "-") {
		dir = banking.DirOut // the answer has no debit/credit flag; the sign carries it ⚠️
	}
	src := ref
	if o := strings.TrimSpace(m.OrderNumber.String()); src != "" && o != "" && o != "0" {
		src += "-" + o
	}
	t := banking.Transaction{
		SourceSystem:      SourceSystem,
		SourceID:          src,
		CaptureMethod:     banking.CaptureAPI,
		BookedAt:          at,
		HasTime:           hasTime,
		TransactionDate:   time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC),
		Direction:         dir,
		Amount:            strings.TrimPrefix(*amt, "-"),
		Currency:          cur,
		BalanceBefore:     amount(m.BalanceBeforeTransaction),
		BalanceAfter:      amount(m.BalanceAfterTransaction),
		Description:       strings.TrimSpace(first(m.Description, m.BankDescription)),
		DescriptionExtra:  strings.TrimSpace(strings.Join(nonEmpty(m.TransactionName, m.AdditionalInfo), " / ")),
		BankReference:     ref,
		ReceiptNumber:     strings.TrimSpace(m.ReceiptNumber),
		BankTxnCode:       strings.TrimSpace(strings.Join(nonEmpty(m.TransactionCode, m.SubTransactionCode), "/")),
		Channel:           strings.TrimSpace(m.Channel),
		CounterpartyName:  strings.TrimSpace(m.DestinationAccountTitle),
		CounterpartyTaxID: strings.TrimSpace(m.DestinationAccountIdendityNumber),
		Raw: map[string]any{"denizbank": map[string]any{
			"ReferecenceNumber": ref, "OrderNumber": m.OrderNumber.String(), "Date": m.Date, "Time": m.Time,
			"Amount": m.Amount.String(), "TransactionCode": m.TransactionCode, "SubTransactionCode": m.SubTransactionCode,
			"IslemDurumu": m.IslemDurumu,
		}},
	}
	if v := banking.NormalizeIBAN(m.DestinationAccount); v != "" {
		t.CounterpartyIBAN = v
	}
	if v, ok, err := parseDate(m.Valor); err == nil && ok {
		t.ValueDate = &v
	}
	return t, nil
}

var dateTimeLayouts = []string{"2006-01-02T15:04:05.999999999", "2006-01-02 15:04:05", "2006-01-02T15:04:05", "02.01.2006 15:04:05"}

// parseTime reads Date and Time (Türkiye wall clock). Time may be a full
// timestamp or "HH:mm:ss" ⚠️; without it the movement has no time.
func parseTime(date, clock string) (time.Time, bool, error) {
	clock = strings.TrimSpace(clock)
	for _, layout := range dateTimeLayouts {
		if t, err := time.ParseInLocation(layout, clock, istanbul); err == nil && t.Year() > 1900 {
			return t, true, nil
		}
	}
	d, ok, err := parseDate(date)
	if err != nil || !ok {
		return time.Time{}, false, fmt.Errorf("tarih okunamadı %q", date)
	}
	for _, layout := range []string{"15:04:05", "15:04"} {
		if c, err := time.Parse(layout, clock); err == nil {
			return time.Date(d.Year(), d.Month(), d.Day(), c.Hour(), c.Minute(), c.Second(), 0, istanbul), true, nil
		}
	}
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, istanbul), false, nil
}

// parseDate reads a date-only value; ok is false when it is empty.
func parseDate(s string) (time.Time, bool, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false, nil
	}
	if len(s) >= 10 {
		if t, err := time.Parse(dateLayout, s[:10]); err == nil {
			return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), true, nil
		}
	}
	if t, err := time.Parse("02.01.2006", s); err == nil {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), true, nil
	}
	return time.Time{}, false, fmt.Errorf("tarih okunamadı %q", s)
}

func first(vs ...string) string {
	for _, v := range vs {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

func nonEmpty(vs ...string) []string {
	var out []string
	for _, v := range vs {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}
