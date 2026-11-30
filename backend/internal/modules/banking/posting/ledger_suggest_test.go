package posting

import (
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/engine"
)

// #780: a bank account without a saved code is proposed the mizan's 102
// leaf that names it; an unclear case proposes nothing (bare 102 + warning).
func TestSuggestLedgerAccount(t *testing.T) {
	plan := []engine.PlanAccount{
		{Code: "102", Name: "BANKALAR"},
		{Code: "102.01", Name: "TL HESAPLAR"},
		{Code: "102.01.001", Name: "GARANTİ BANKASI TL", IsLeaf: true},
		{Code: "102.01.002", Name: "T. İŞ BANKASI 1234567", IsLeaf: true},
		{Code: "102.01.003", Name: "ZİRAAT KATILIM TL", IsLeaf: true},
		{Code: "102.01.004", Name: "ZİRAAT BANKASI", IsLeaf: true},
		{Code: "102.02.001", Name: "GARANTİ BANKASI USD", IsLeaf: true},
		{Code: "120.01.001", Name: "GARANTİ ALICI", IsLeaf: true},
	}
	cases := []struct {
		name   string
		box    LedgerBox
		code   string
		reason string
	}{
		{"bank and currency", LedgerBox{Type: "bank_account", BankID: "garanti", Currency: "TRY"}, "102.01.001", LedgerByBank},
		{"foreign currency picks the USD leaf", LedgerBox{Type: "bank_account", BankID: "garanti", Currency: "USD"}, "102.02.001", LedgerByBank},
		{"account number in the name", LedgerBox{Type: "bank_account", BankID: "isbank", AccountNumber: "1234567", Currency: "TRY"}, "102.01.002", LedgerByNumber},
		{"longest bank name wins", LedgerBox{Type: "bank_account", BankID: "ziraat", Currency: "TRY"}, "102.01.004", LedgerByBank},
		{"katılım bank", LedgerBox{Type: "bank_account", BankID: "ziraat_katilim", Currency: "TRY"}, "102.01.003", LedgerByBank},
		{"bank read from the box name", LedgerBox{Type: "bank_account", Name: "Garanti TL hesabı", Currency: "TRY"}, "102.01.001", LedgerByBank},
		{"unknown bank: nothing", LedgerBox{Type: "bank_account", BankID: "akbank", Currency: "TRY"}, "", ""},
		{"credit card: nothing", LedgerBox{Type: "credit_card", BankID: "garanti", Currency: "TRY"}, "", ""},
	}
	for _, c := range cases {
		s, ok := SuggestLedgerAccount(c.box, plan, 3)
		if c.code == "" {
			if ok {
				t.Errorf("%s: want none, got %+v", c.name, s)
			}
			continue
		}
		if !ok || s.Code != c.code || s.Reason != c.reason {
			t.Errorf("%s: got %+v (ok %v), want %s/%s", c.name, s, ok, c.code, c.reason)
		}
	}

	// Two leaves for the same bank and currency: ask, do not guess.
	twice := append([]engine.PlanAccount{}, plan...)
	twice = append(twice, engine.PlanAccount{Code: "102.01.009", Name: "GARANTİ BANKASI 2. HESAP", IsLeaf: true})
	if s, ok := SuggestLedgerAccount(LedgerBox{Type: "bank_account", BankID: "garanti", Currency: "TRY"}, twice, 2); ok && s.Code != "102.01.001" {
		t.Fatalf("currency-stated leaf should win or none: %+v", s)
	}
	tie := []engine.PlanAccount{{Code: "102.01", Name: "AKBANK MERKEZ", IsLeaf: true}, {Code: "102.02", Name: "AKBANK ŞUBE", IsLeaf: true}}
	if s, ok := SuggestLedgerAccount(LedgerBox{Type: "bank_account", BankID: "akbank", Currency: "TRY"}, tie, 1); ok {
		t.Fatalf("tie must propose nothing: %+v", s)
	}

	// The only bank account and the only 102 leaf (a nameless one).
	only := []engine.PlanAccount{{Code: "102", Name: "BANKALAR"}, {Code: "102.01", Name: "BANKA HESABI", IsLeaf: true}}
	if s, ok := SuggestLedgerAccount(LedgerBox{Type: "bank_account", Currency: "TRY"}, only, 1); !ok || s.Code != "102.01" || s.Reason != LedgerOnly {
		t.Fatalf("only leaf: %+v %v", s, ok)
	}
	if _, ok := SuggestLedgerAccount(LedgerBox{Type: "bank_account", Currency: "TRY"}, only, 2); ok {
		t.Fatal("two bank accounts sharing the only leaf must not be proposed")
	}
}
