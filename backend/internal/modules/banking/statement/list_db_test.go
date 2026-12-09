package statement

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

// #35, #52-53 denetim: the movement list searches counterparty, description
// and amount, filters by direction and date, sorts; totals are per currency
// (USD never added into TL); the account cards show the year's months and
// the balance check.
func TestListFiltersAndCardsAgainstPostgres(t *testing.T) {
	f := setupImport(t)
	ctx := context.Background()
	if _, err := f.im.Import(ctx, Request{TaxpayerID: f.tp, OrganizationID: f.org, EngagementID: f.eng, FileName: "s.sta", Data: []byte(goodMT940)}); err != nil {
		t.Fatal(err)
	}
	list := func(p db.ListBankTransactionsPageParams) []db.ListBankTransactionsPageRow {
		t.Helper()
		p.TaxpayerID, p.Lim = f.tp, 50
		if p.Sort == "" {
			p.Sort = "date_desc"
		}
		rows, err := f.q.ListBankTransactionsPage(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	text := func(s string) pgtype.Text { return pgtype.Text{String: s, Valid: true} }
	if rows := list(db.ListBankTransactionsPageParams{Search: text("yildiz")}); len(rows) != 1 || rows[0].DebitCredit != "A" {
		t.Fatalf("search by counterparty: %+v", rows)
	}
	amount, _ := SearchAmount("12,50")
	var n pgtype.Numeric
	_ = n.Scan(amount.String())
	if rows := list(db.ListBankTransactionsPageParams{Search: text("12,50"), SearchAmount: n}); len(rows) != 1 || rows[0].DebitCredit != "B" {
		t.Fatalf("search by amount: %+v", rows)
	}
	if rows := list(db.ListBankTransactionsPageParams{Direction: text("A")}); len(rows) != 2 {
		t.Fatalf("direction in: %+v", rows)
	}
	if rows := list(db.ListBankTransactionsPageParams{Sort: "amount_desc"}); len(rows) != 3 || decimalString(rows[0].Amount) != "500.00" {
		t.Fatalf("amount sort: %+v", rows)
	}
	day := func(s string) pgtype.Date { return pgtype.Date{Time: mustDay(s), Valid: true} }
	if rows := list(db.ListBankTransactionsPageParams{DateFrom: day("2026-10-02")}); len(rows) != 0 {
		t.Fatalf("date range: %+v", rows)
	}

	cur, err := f.q.SummarizeBankTransactionsByCurrency(ctx, db.SummarizeBankTransactionsByCurrencyParams{TaxpayerID: f.tp})
	if err != nil {
		t.Fatal(err)
	}
	if len(cur) != 2 || cur[0].Currency != "TRY" || decimalString(cur[0].InTotal) != "500.00" || decimalString(cur[0].OutTotal) != "12.50" ||
		cur[1].Currency != "USD" || decimalString(cur[1].InTotal) != "5.00" {
		t.Fatalf("by currency: %+v", cur)
	}

	cards, err := f.q.BankAccountCards(ctx, db.BankAccountCardsParams{TaxpayerID: f.tp, Year: "2026"})
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) != 2 {
		t.Fatalf("cards: %+v", cards)
	}
	for _, r := range cards {
		c := accountCard(r)
		if len(c.Months) != 1 || c.Months[0] != "2026-10" || c.LastMovementDate != "2026-10-01" || !c.Balanced {
			t.Fatalf("card %s: %+v", c.Currency, c)
		}
	}
	none, err := f.q.BankAccountCards(ctx, db.BankAccountCardsParams{TaxpayerID: f.tp, Year: "2025"})
	if err != nil || len(none) != 2 || len(accountCard(none[0]).Months) != 0 || none[0].Movements != 0 {
		t.Fatalf("other year: %+v %v", none, err)
	}
}
