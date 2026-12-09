package statement

import (
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// Hesap kartları (#53 denetim): banka ekranının üstünde her hesabın para
// birimi, son hareket tarihi, seçili yılda ekstresi gelen aylar, kapanış
// bakiyesi ve yıllık bakiye kontrolü (açılış + giriş − çıkış = kapanış).

var yearRe = regexp.MustCompile(`^(19|20)[0-9]{2}$`)

// istanbul is the office calendar for "this year".
var istanbul = func() *time.Location {
	if loc, err := time.LoadLocation("Europe/Istanbul"); err == nil {
		return loc
	}
	return time.FixedZone("TRT", 3*60*60)
}()

// AccountCard is one bank account of the card strip.
type AccountCard struct {
	BalanceCheck
	BankID *string `json:"bank_id"`
	Active bool    `json:"active"`
	// Months: the year's months (YYYY-MM) with movements, oldest first.
	Months []string `json:"months"`
	// LastMovementDate: the account's latest movement, any year (YYYY-MM-DD);
	// empty when it has none.
	LastMovementDate string `json:"last_movement_date"`
}

// accountCard turns a card row into the card; the balance check is the
// period check's arithmetic over the year.
func accountCard(r db.BankAccountCardsRow) AccountCard {
	c := AccountCard{
		BalanceCheck: balanceCheck(db.BankBalanceCheckRow{
			CashBoxUuid: r.CashBoxUuid, CashBoxName: r.CashBoxName, Iban: r.Iban, Currency: r.Currency,
			Movements: r.Movements, WithoutBalance: r.WithoutBalance, InTotal: r.InTotal, OutTotal: r.OutTotal,
			Opening: r.Opening, Closing: r.Closing,
		}),
		BankID: textPtr(r.BankID), Active: r.Active, Months: r.Months,
	}
	if c.Months == nil {
		c.Months = []string{}
	}
	if r.LastDate.Valid {
		c.LastMovementDate = r.LastDate.Time.Format(time.DateOnly)
	}
	return c
}

// accountCards: GET .../bank-account-cards?year=YYYY (default: this year in
// Türkiye time).
func (h *Handler) accountCards(w http.ResponseWriter, r *http.Request) {
	scope := engagementctx.Must(r.Context())
	year := r.URL.Query().Get("year")
	if year == "" {
		year = strconv.Itoa(time.Now().In(istanbul).Year())
	}
	if !yearRe.MatchString(year) {
		response.BadRequest(w, r, response.CodeValidationError, "year must be YYYY")
		return
	}
	rows, err := h.q.BankAccountCards(r.Context(), db.BankAccountCardsParams{TaxpayerID: scope.TaxpayerID, Year: year})
	if err != nil {
		response.InternalErr(w, r, err, "could not load bank accounts")
		return
	}
	items := make([]AccountCard, len(rows))
	for i, row := range rows {
		items[i] = accountCard(row)
	}
	response.JSON(w, r, http.StatusOK, map[string]any{"year": year, "items": items})
}
