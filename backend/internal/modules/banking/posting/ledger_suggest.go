package posting

import (
	"context"
	"strings"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/engine"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
)

// Bank ledger suggestion (#780): a bank account without a saved
// trial-balance code is proposed the 102 leaf of the taxpayer's mizan that
// names it — its account number / IBAN digits, else its bank (and a
// matching currency). Only an unambiguous match is proposed; otherwise the
// bare 102 stays and the screen warns, since Luca refuses a group account.

// Ledger suggestion reasons (the screen translates them).
const (
	LedgerByNumber = "number" // the account name carries the account / IBAN digits
	LedgerByBank   = "bank"   // the account name names the bank
	LedgerOnly     = "only"   // the only bank account and the only 102 leaf
)

// LedgerBox is what the suggestion reads of a bank account.
type LedgerBox struct {
	Type, BankID, IBAN, AccountNumber, Currency, Name string
}

// LedgerSuggestion is the proposed 102 leaf.
type LedgerSuggestion struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// bankWords are the normalized names a mizan account uses for a bank id
// (whole words; the longest match wins, so "ZIRAAT KATILIM" beats "ZIRAAT").
var bankWords = map[string][]string{
	"ziraat":         {"ZIRAAT", "TC ZIRAAT", "ZIRAAT BANKASI"},
	"halkbank":       {"HALKBANK", "HALK BANKASI", "HALK BANK"},
	"vakifbank":      {"VAKIFBANK", "VAKIF BANK", "VAKIFLAR BANKASI", "VAKIF BANKASI"},
	"teb":            {"TEB", "TURK EKONOMI BANKASI"},
	"akbank":         {"AKBANK"},
	"sekerbank":      {"SEKERBANK", "SEKER BANK"},
	"garanti":        {"GARANTI", "GARANTI BBVA", "GARANTI BANKASI"},
	"isbank":         {"ISBANK", "IS BANKASI", "IS BANK", "TURKIYE IS BANKASI"},
	"yapikredi":      {"YAPI KREDI", "YAPIKREDI", "YKB", "YAPI VE KREDI"},
	"ing":            {"ING", "ING BANK"},
	"fibabanka":      {"FIBABANKA", "FIBA"},
	"qnb":            {"QNB", "FINANSBANK", "ENPARA", "QNB FINANSBANK"},
	"hsbc":           {"HSBC"},
	"denizbank":      {"DENIZBANK", "DENIZ BANK"},
	"anadolubank":    {"ANADOLUBANK"},
	"odeabank":       {"ODEABANK", "ODEA"},
	"albaraka":       {"ALBARAKA"},
	"kuveyt_turk":    {"KUVEYT TURK", "KUVEYTTURK"},
	"turkiye_finans": {"TURKIYE FINANS"},
	"ziraat_katilim": {"ZIRAAT KATILIM"},
	"vakif_katilim":  {"VAKIF KATILIM"},
	"emlak_katilim":  {"EMLAK KATILIM"},
}

// currencyWords: the currency an account name states.
var currencyWords = map[string]string{
	"TL": "TRY", "TRY": "TRY", "USD": "USD", "DOLAR": "USD", "DOLARI": "USD",
	"EUR": "EUR", "EURO": "EUR", "AVRO": "EUR", "GBP": "GBP", "STERLIN": "GBP",
}

// bankInText is the bank a text names ("" none): the longest whole-word
// match across all banks.
func bankInText(text string) string {
	n := " " + banking.NormalizeDescription(text) + " "
	best, size := "", 0
	for id, words := range bankWords {
		for _, w := range words {
			if len(w) > size && strings.Contains(n, " "+w+" ") {
				best, size = id, len(w)
			}
		}
	}
	return best
}

func currencyInText(text string) string {
	for _, w := range strings.Fields(banking.NormalizeDescription(text)) {
		if c, ok := currencyWords[w]; ok {
			return c
		}
	}
	return ""
}

func digitsOf(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// numberIn: the name carries a run of 5+ digits that ends the account
// number or the IBAN (or sits inside the IBAN when 7+ long).
func numberIn(name string, box LedgerBox) bool {
	iban, acct := digitsOf(box.IBAN), digitsOf(box.AccountNumber)
	for _, run := range strings.FieldsFunc(name, func(r rune) bool { return r < '0' || r > '9' }) {
		if len(run) < 5 {
			continue
		}
		if (acct != "" && strings.HasSuffix(acct, run)) || (iban != "" && strings.HasSuffix(iban, run)) ||
			(len(run) >= 7 && strings.Contains(iban, run)) {
			return true
		}
	}
	return false
}

// SuggestLedgerAccount proposes the 102 leaf of plan for box. bankBoxes is
// how many bank accounts the taxpayer has (the "only one" rule).
func SuggestLedgerAccount(box LedgerBox, plan []engine.PlanAccount, bankBoxes int) (LedgerSuggestion, bool) {
	if box.Type != "" && box.Type != "bank_account" {
		return LedgerSuggestion{}, false
	}
	bank := strings.TrimSpace(box.BankID)
	if bank == "" {
		bank = bankInText(box.Name)
	}
	cur := strings.ToUpper(strings.TrimSpace(box.Currency))
	type scored struct {
		a      engine.PlanAccount
		score  int
		reason string
	}
	var eligible []scored
	best := 0
	for _, a := range plan {
		if !a.IsLeaf || !strings.HasPrefix(a.Code, DefaultBankAccount+".") {
			continue
		}
		if c := currencyInText(a.Name); c != "" && cur != "" && c != cur {
			continue
		}
		s := scored{a: a}
		named := bankInText(a.Name)
		switch {
		case numberIn(a.Name, box):
			s.score, s.reason = 10, LedgerByNumber
		case named != "" && named == bank:
			s.score, s.reason = 5, LedgerByBank
		case named != "":
			continue // another bank's account
		}
		if s.score > 0 && currencyInText(a.Name) == cur {
			s.score++
		}
		eligible = append(eligible, s)
		best = max(best, s.score)
	}
	if best == 0 {
		if bankBoxes == 1 && len(eligible) == 1 {
			a := eligible[0].a
			return LedgerSuggestion{Code: a.Code, Name: a.Name, Reason: LedgerOnly}, true
		}
		return LedgerSuggestion{}, false
	}
	var hit *scored
	for i := range eligible {
		if eligible[i].score != best {
			continue
		}
		if hit != nil {
			return LedgerSuggestion{}, false // two equally good leaves: ask
		}
		hit = &eligible[i]
	}
	return LedgerSuggestion{Code: hit.a.Code, Name: hit.a.Name, Reason: hit.reason}, true
}

// ledgerRow is one bank account with its saved code ("" none).
type ledgerRow struct {
	ID   int64
	Box  LedgerBox
	Code string
}

// ledgerSuggestions proposes a leaf for every account without a saved code
// (cash box id → suggestion).
func ledgerSuggestions(ctx context.Context, q *db.Queries, sub Subject, rows []ledgerRow) (map[int64]LedgerSuggestion, error) {
	out := map[int64]LedgerSuggestion{}
	need, banks := false, 0
	for _, r := range rows {
		if r.Box.Type == "bank_account" {
			banks++
		}
		need = need || r.Code == ""
	}
	if !need {
		return out, nil
	}
	plan, err := cariPlan(ctx, q, sub, DefaultBankAccount)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.Code != "" {
			continue
		}
		if s, ok := SuggestLedgerAccount(r.Box, plan, banks); ok {
			out[r.ID] = s
		}
	}
	return out, nil
}

func ledgerRows(ctx context.Context, q *db.Queries, sub Subject) ([]db.ListBankLedgerAccountsRow, map[int64]LedgerSuggestion, error) {
	rows, err := q.ListBankLedgerAccounts(ctx, db.ListBankLedgerAccountsParams{OrganizationID: sub.OrganizationID,
		EngagementID: sub.EngagementID, TaxpayerID: sub.TaxpayerID})
	if err != nil {
		return nil, nil, err
	}
	lr := make([]ledgerRow, len(rows))
	for i, r := range rows {
		lr[i] = ledgerRow{ID: r.ID, Code: strings.TrimSpace(r.AccountCode.String), Box: LedgerBox{Type: r.Type, BankID: r.BankID.String,
			IBAN: r.Iban.String, AccountNumber: r.BankAccountNumber.String, Currency: r.Currency, Name: r.Name}}
	}
	sugg, err := ledgerSuggestions(ctx, q, sub, lr)
	return rows, sugg, err
}

// LedgerCodes is the bank-side code of every account without a saved one
// that the mizan names unambiguously (cash box id → 102 leaf). Drafts and
// the Luca bank list use it instead of the bare 102.
func LedgerCodes(ctx context.Context, q *db.Queries, sub Subject) (map[int64]string, error) {
	_, sugg, err := ledgerRows(ctx, q, sub)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]string, len(sugg))
	for id, s := range sugg {
		out[id] = s.Code
	}
	return out, nil
}
