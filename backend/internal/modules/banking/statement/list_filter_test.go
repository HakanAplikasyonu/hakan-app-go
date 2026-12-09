package statement

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

func TestSearchAmount(t *testing.T) {
	for in, want := range map[string]string{
		"1.250,00": "1250", "1250,5": "1250.5", "1250.50": "1250.5", "1.250": "1250",
		"12.345.678,9": "12345678.9", " 75 ": "75", "-40,00": "40",
	} {
		got, ok := SearchAmount(in)
		if !ok || !got.Equal(decimal.RequireFromString(want)) {
			t.Errorf("SearchAmount(%q) = %s %v, want %s", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "kira", "TRENDYOL 12", "1,2,3", "12.5.2026"} {
		if _, ok := SearchAmount(in); ok {
			t.Errorf("SearchAmount(%q) read an amount", in)
		}
	}
}

func TestLikeEscape(t *testing.T) {
	if got := likeEscape(`%50_a\b`); got != `\%50\_a\\b` {
		t.Fatalf("likeEscape: %q", got)
	}
}

func TestParseTxFilter(t *testing.T) {
	ok := func(query string) txFilter {
		t.Helper()
		w := httptest.NewRecorder()
		f, good := parseTxFilter(w, httptest.NewRequest(http.MethodGet, "/x?"+query, nil))
		if !good {
			t.Fatalf("%s: %d %s", query, w.Code, w.Body.String())
		}
		return f
	}
	f := ok("direction=in&date_from=2026-10-01&date_to=2026-10-31&q=1.250,00&sort=amount_desc")
	if f.direction.String != "A" || !f.from.Valid || !f.to.Valid || f.search.String != "1.250,00" || !f.amount.Valid || f.sort != "amount_desc" {
		t.Fatalf("filter: %+v", f)
	}
	if f := ok("q=%25kira"); f.search.String != `\%kira` || f.amount.Valid || f.sort != "date_desc" {
		t.Fatalf("text search: %+v", f)
	}
	if f := ok("direction=out"); f.direction.String != "B" {
		t.Fatalf("out: %+v", f)
	}
	for _, bad := range []string{"direction=up", "date_from=2026-13-01", "date_from=2026-10-31&date_to=2026-10-01", "sort=name"} {
		w := httptest.NewRecorder()
		if _, good := parseTxFilter(w, httptest.NewRequest(http.MethodGet, "/x?"+bad, nil)); good || w.Code != http.StatusBadRequest {
			t.Errorf("%s accepted (%d)", bad, w.Code)
		}
	}
}

func TestGapNotice(t *testing.T) {
	g := Gap{AfterSequence: 4, Expected: decimal.RequireFromString("10.5"), Actual: decimal.RequireFromString("11"), Code: GapRunning}
	n := g.Notice()
	if n.Code != GapRunning || n.Params["row"] != "5" || n.Params["expected"] != "10.50" || n.Params["actual"] != "11.00" {
		t.Fatalf("notice: %+v", n)
	}
	o := Gap{Expected: decimal.NewFromInt(1), Actual: decimal.NewFromInt(2), Code: GapOpening, Date: "2026-09-30"}.Notice()
	if o.Params["date"] != "2026-09-30" || o.Params["row"] != "" {
		t.Fatalf("opening notice: %+v", o)
	}
}

func mustDay(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func TestAccountCard(t *testing.T) {
	row := db.BankAccountCardsRow{
		CashBoxUuid: uuid.New(), CashBoxName: "Akbank TL", Currency: "TRY", Active: true, Movements: 3,
		InTotal: num("500"), OutTotal: num("200"), Opening: num("1000"), Closing: num("1300"),
		Months: []string{"2026-09", "2026-10"}, LastDate: pgtype.Date{Valid: true, Time: mustDay("2026-10-28")},
	}
	c := accountCard(row)
	if !c.Balanced || *c.ExpectedClosing != "1300.00" || *c.Difference != "0.00" || c.LastMovementDate != "2026-10-28" || len(c.Months) != 2 {
		t.Fatalf("balanced card: %+v", c)
	}
	row.Closing = num("1250")
	if c := accountCard(row); c.Balanced || *c.Difference != "-50.00" {
		t.Fatalf("broken card: %+v", c)
	}
	empty := accountCard(db.BankAccountCardsRow{CashBoxUuid: uuid.New(), Currency: "USD"})
	if empty.Months == nil || empty.Balanced || empty.Opening != nil || empty.LastMovementDate != "" {
		t.Fatalf("empty card: %+v", empty)
	}
}
