package statement

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// Banka hareketleri listesi (arayüz 6/9, #329): ofis panelindeki "Banka"
// sekmesi. Yalnız okuma; eşleştirme ve içe aktarma kendi uçlarında.

const (
	txDefaultLimit = 50
	txMaxLimit     = 200
)

var periodRe = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

var matchStatuses = map[string]bool{"unmatched": true, "suggested": true, "matched": true, "ignored": true}

// TransactionView is one bank transaction of the list.
type TransactionView struct {
	UUID              uuid.UUID `json:"uuid"`
	Date              string    `json:"transaction_date"`
	Direction         string    `json:"direction"`
	Amount            string    `json:"amount"`
	Currency          string    `json:"currency"`
	Description       string    `json:"description"`
	CounterpartyName  *string   `json:"counterparty_name"`
	Kind              string    `json:"kind"`
	KindDetail        string    `json:"kind_detail"`
	MatchStatus       string    `json:"match_status"`
	Period            string    `json:"period"`
	PossibleDuplicate bool      `json:"possible_duplicate"`
	CashBoxUUID       uuid.UUID `json:"cash_box_uuid"`
	CashBoxName       string    `json:"cash_box_name"`
	// LucaExports: how many Luca bank statement files held the movement
	// (#465); more than one means it was exported again.
	LucaExports      int32      `json:"luca_exports"`
	LucaLastExportAt *time.Time `json:"luca_last_exported_at,omitempty"`
	// BookedAccountCode: the trial-balance account the movement is booked
	// to (an approved posting, #565); empty when it has none yet.
	BookedAccountCode string `json:"booked_account_code,omitempty"`
	BookedAccountName string `json:"booked_account_name,omitempty"`
}

// TransactionSummary counts the filtered set (match status not applied).
type TransactionSummary struct {
	Total     int64  `json:"total"`
	InTotal   string `json:"in_total"`
	OutTotal  string `json:"out_total"`
	Unmatched int64  `json:"unmatched"`
	Suggested int64  `json:"suggested"`
	Matched   int64  `json:"matched"`
	// Ignored: movements the office set aside (no invoice expected).
	Ignored int64 `json:"ignored"`
	// ByCurrency: in / out totals per currency (#35 denetim); InTotal and
	// OutTotal above add every currency and are kept for old clients only.
	ByCurrency []CurrencyTotal `json:"by_currency"`
	// UnmatchedBooked: unmatched movements whose counter account is
	// approved (tax, SGK, salary, fees …): done, not waiting (#710).
	UnmatchedBooked int64 `json:"unmatched_booked"`
}

func decimalString(n pgtype.Numeric) string {
	if !n.Valid || n.Int == nil || n.NaN {
		return "0.00"
	}
	return decimal.NewFromBigInt(n.Int, n.Exp).StringFixed(2)
}

func decimalOf(n pgtype.Numeric) decimal.Decimal {
	if !n.Valid || n.Int == nil || n.NaN {
		return decimal.Zero
	}
	return decimal.NewFromBigInt(n.Int, n.Exp)
}

// direction: A (alacak) para girişi, B (borç) para çıkışı.
func direction(dc string) string {
	if dc == "A" {
		return "in"
	}
	return "out"
}

// CurrencyTotal is the in / out total of one currency.
type CurrencyTotal struct {
	Currency string `json:"currency"`
	Total    int64  `json:"total"`
	InTotal  string `json:"in_total"`
	OutTotal string `json:"out_total"`
}

// txFilter is the list / export filter.
type txFilter struct {
	period, status pgtype.Text
	box            pgtype.UUID
	// direction: A (in) or B (out); from / to: transaction date range.
	direction pgtype.Text
	from, to  pgtype.Date
	// search: counterparty or description (LIKE-escaped); amount: the same
	// text read as an amount ("1.250,00", "1250.5").
	search pgtype.Text
	amount pgtype.Numeric
	sort   string
}

// txSorts are the list orders; the first is the default.
var txSorts = []string{"date_desc", "date_asc", "amount_desc", "amount_asc"}

var (
	reThousands = regexp.MustCompile(`^\d{1,3}(\.\d{3})+$`)
	reAmount    = regexp.MustCompile(`^\d+(\.\d{1,4})?$`)
)

// SearchAmount reads a search text as an amount: "1.250,00", "1250,5",
// "1250.50" and "1.250" (thousands) are 1250.00 / 1250.5 / 1250.50 / 1250.
// ok is false for text that is not a plain amount.
func SearchAmount(s string) (decimal.Decimal, bool) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "-"))
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return decimal.Zero, false
	}
	switch {
	case strings.Contains(s, ","):
		// Turkish: dots group thousands, the comma is the decimal mark.
		s = strings.ReplaceAll(s, ".", "")
		s = strings.Replace(s, ",", ".", 1)
	case reThousands.MatchString(s):
		s = strings.ReplaceAll(s, ".", "")
	}
	if !reAmount.MatchString(s) {
		return decimal.Zero, false
	}
	d, err := decimal.NewFromString(s)
	return d, err == nil
}

// likeEscape escapes LIKE wildcards so the search text matches literally.
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func queryDate(v string) (pgtype.Date, bool) {
	t, err := time.Parse(time.DateOnly, v)
	if err != nil {
		return pgtype.Date{}, false
	}
	return pgtype.Date{Time: t, Valid: true}, true
}

func parseTxFilter(w http.ResponseWriter, r *http.Request) (txFilter, bool) {
	q := r.URL.Query()
	var f txFilter
	if v := q.Get("period"); v != "" {
		if !periodRe.MatchString(v) {
			response.BadRequest(w, r, response.CodeValidationError, "period must be YYYY-MM")
			return f, false
		}
		f.period = pgtype.Text{String: v, Valid: true}
	}
	if v := q.Get("match_status"); v != "" && v != "all" {
		if !matchStatuses[v] {
			response.BadRequest(w, r, response.CodeValidationError, "match_status must be unmatched, suggested, matched, ignored or all")
			return f, false
		}
		f.status = pgtype.Text{String: v, Valid: true}
	}
	if v := q.Get("cash_box_uuid"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			response.BadRequest(w, r, response.CodeValidationError, "cash_box_uuid is not a uuid")
			return f, false
		}
		f.box = pgtype.UUID{Bytes: id, Valid: true}
	}
	switch v := q.Get("direction"); v {
	case "", "all":
	case "in":
		f.direction = pgtype.Text{String: "A", Valid: true}
	case "out":
		f.direction = pgtype.Text{String: "B", Valid: true}
	default:
		response.BadRequest(w, r, response.CodeValidationError, "direction must be in, out or all")
		return f, false
	}
	for _, d := range []struct {
		key string
		dst *pgtype.Date
	}{{"date_from", &f.from}, {"date_to", &f.to}} {
		if v := q.Get(d.key); v != "" {
			got, ok := queryDate(v)
			if !ok {
				response.BadRequest(w, r, response.CodeValidationError, d.key+" must be YYYY-MM-DD")
				return f, false
			}
			*d.dst = got
		}
	}
	if f.from.Valid && f.to.Valid && f.to.Time.Before(f.from.Time) {
		response.BadRequest(w, r, response.CodeValidationError, "date_to must not be before date_from")
		return f, false
	}
	if v := strings.TrimSpace(q.Get("q")); v != "" {
		if utf8.RuneCountInString(v) > 100 {
			response.BadRequest(w, r, response.CodeValidationError, "q must be at most 100 characters")
			return f, false
		}
		f.search = pgtype.Text{String: likeEscape(v), Valid: true}
		if a, ok := SearchAmount(v); ok {
			_ = f.amount.Scan(a.String())
		}
	}
	f.sort = txSorts[0]
	if v := q.Get("sort"); v != "" {
		ok := false
		for _, s := range txSorts {
			ok = ok || s == v
		}
		if !ok {
			response.BadRequest(w, r, response.CodeValidationError, "sort must be date_desc, date_asc, amount_desc or amount_asc")
			return f, false
		}
		f.sort = v
	}
	return f, true
}

// listTransactions: GET .../bank-transactions?period=&match_status=&cash_box_uuid=
// &direction=&date_from=&date_to=&q=&sort=&limit=&offset=.
func (h *Handler) listTransactions(w http.ResponseWriter, r *http.Request) {
	scope := engagementctx.Must(r.Context())
	q := r.URL.Query()
	f, ok := parseTxFilter(w, r)
	if !ok {
		return
	}
	period, status, box := f.period, f.status, f.box
	limit, offset := int32(txDefaultLimit), int32(0)
	if v := q.Get("limit"); v != "" {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil || n < 1 || n > txMaxLimit {
			response.BadRequest(w, r, response.CodeValidationError, "limit must be 1..200")
			return
		}
		limit = int32(n)
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.ParseInt(v, 10, 32)
		if err != nil || n < 0 || n > 1_000_000 {
			response.BadRequest(w, r, response.CodeValidationError, "offset must be 0..1000000")
			return
		}
		offset = int32(n)
	}

	rows, err := h.q.ListBankTransactionsPage(r.Context(), db.ListBankTransactionsPageParams{
		TaxpayerID: scope.TaxpayerID, Period: period, MatchStatus: status, CashBoxUuid: box,
		Direction: f.direction, DateFrom: f.from, DateTo: f.to, Search: f.search, SearchAmount: f.amount, Sort: f.sort,
		Lim: limit, Off: offset,
	})
	if err != nil {
		response.InternalErr(w, r, err, "could not list bank transactions")
		return
	}
	sum, err := h.q.SummarizeBankTransactions(r.Context(), db.SummarizeBankTransactionsParams{
		OrganizationID: scope.OrganizationID, EngagementID: scope.ID, TaxpayerID: scope.TaxpayerID, Period: period, CashBoxUuid: box,
		Direction: f.direction, DateFrom: f.from, DateTo: f.to, Search: f.search, SearchAmount: f.amount,
	})
	if err != nil {
		response.InternalErr(w, r, err, "could not summarize bank transactions")
		return
	}
	cur, err := h.q.SummarizeBankTransactionsByCurrency(r.Context(), db.SummarizeBankTransactionsByCurrencyParams{
		TaxpayerID: scope.TaxpayerID, Period: period, CashBoxUuid: box,
		Direction: f.direction, DateFrom: f.from, DateTo: f.to, Search: f.search, SearchAmount: f.amount,
	})
	if err != nil {
		response.InternalErr(w, r, err, "could not summarize bank transactions")
		return
	}
	byCurrency := make([]CurrencyTotal, len(cur))
	for i, c := range cur {
		byCurrency[i] = CurrencyTotal{Currency: c.Currency, Total: c.Total, InTotal: decimalString(c.InTotal), OutTotal: decimalString(c.OutTotal)}
	}
	items := make([]TransactionView, len(rows))
	ids := make([]uuid.UUID, len(rows))
	for i, t := range rows {
		ids[i] = t.Uuid
	}
	marks, err := h.q.BankTransactionExportMarks(r.Context(), db.BankTransactionExportMarksParams{
		OrganizationID: scope.OrganizationID, EngagementID: scope.ID, TaxpayerID: scope.TaxpayerID, Uuids: ids,
	})
	if err != nil {
		response.InternalErr(w, r, err, "could not load export marks")
		return
	}
	marked := make(map[uuid.UUID]db.BankTransactionExportMarksRow, len(marks))
	for _, m := range marks {
		marked[m.BankTransactionUuid] = m
	}
	booked, err := h.q.BankTransactionBookedAccounts(r.Context(), db.BankTransactionBookedAccountsParams{
		OrganizationID: scope.OrganizationID, EngagementID: scope.ID, TaxpayerID: scope.TaxpayerID, Uuids: ids,
	})
	if err != nil {
		response.InternalErr(w, r, err, "could not load booked accounts")
		return
	}
	accounts := make(map[uuid.UUID]db.BankTransactionBookedAccountsRow, len(booked))
	for _, b := range booked {
		accounts[b.BankTransactionUuid] = b
	}
	for i, t := range rows {
		items[i] = TransactionView{
			UUID: t.Uuid, Date: t.TransactionDate.Time.Format(time.DateOnly), Direction: direction(t.DebitCredit),
			Amount: decimalString(t.Amount), Currency: t.Currency, Description: t.Description,
			CounterpartyName: textPtr(t.CounterpartyName), Kind: t.Kind, KindDetail: t.KindDetail,
			MatchStatus: t.MatchStatus, Period: t.Period, PossibleDuplicate: t.PossibleDuplicate,
			CashBoxUUID: t.CashBoxUuid, CashBoxName: t.CashBoxName,
		}
		if b, ok := accounts[t.Uuid]; ok {
			items[i].BookedAccountCode, items[i].BookedAccountName = b.AccountCode, b.AccountName
		}
		if m, ok := marked[t.Uuid]; ok {
			items[i].LucaExports = m.Exports
			if m.LastExportedAt.Valid {
				at := m.LastExportedAt.Time
				items[i].LucaLastExportAt = &at
			}
		}
	}
	response.JSON(w, r, http.StatusOK, map[string]any{
		"items": items, "limit": limit, "offset": offset,
		"summary": TransactionSummary{
			Total: sum.Total, InTotal: decimalString(sum.InTotal), OutTotal: decimalString(sum.OutTotal),
			Unmatched: sum.Unmatched, Suggested: sum.Suggested, Matched: sum.Matched, UnmatchedBooked: sum.UnmatchedBooked,
			Ignored: sum.Ignored, ByCurrency: byCurrency,
		},
	})
}
