package posting

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
)

// #1167: a decision on a bare 120 / 320 teaches nothing; the next movement
// of the firm is not proposed the bare main account again.
func TestLearnSkipsGroupAccounts(t *testing.T) {
	f := setupAliases(t)
	ctx := context.Background()
	payer := Counterparty{Name: "Deneme Yapı Malzemeleri Ltd", IBAN: payerIBAN, TaxID: "9100000021", Direction: banking.DirIn}
	for _, code := range []string{"120", "320"} {
		if err := Learn(ctx, f.q, f.sub, payer, Decision{Correction: true, AccountCode: code}); err != nil {
			t.Fatal(err)
		}
	}
	if m, err := Resolve(ctx, f.q, f.sub, payer); err != nil || m != nil {
		t.Fatalf("bare main account learned: %+v %v", m, err)
	}
	if _, err := f.q.GetCounterpartyAccount(ctx, db.GetCounterpartyAccountParams{OrganizationID: f.sub.OrganizationID,
		EngagementID: f.sub.EngagementID, CounterpartyTaxID: "9100000021", MainCode: "120"}); err == nil {
		t.Fatal("bare 120 written to the cari memory")
	}
	// A sub account is learned as before.
	if err := Learn(ctx, f.q, f.sub, payer, Decision{Correction: true, AccountCode: "120.01.004"}); err != nil {
		t.Fatal(err)
	}
	if m, err := Resolve(ctx, f.q, f.sub, payer); err != nil || m == nil || m.Alias.AccountCode != "120.01.004" {
		t.Fatalf("sub account not learned: %+v %v", m, err)
	}
}

// #1167: a learned name alias is a hint below any review threshold; two
// consistent decisions raise it, still below the default threshold.
func TestNameAliasConfidence(t *testing.T) {
	f := setupAliases(t)
	ctx := context.Background()
	byName := Counterparty{Name: "Deneme Lojistik", Direction: banking.DirOut}
	if err := Learn(ctx, f.q, f.sub, byName, Decision{Correction: true, AccountCode: "320.01.009"}); err != nil {
		t.Fatal(err)
	}
	if m, _ := Resolve(ctx, f.q, f.sub, byName); m == nil || !m.Confidence.Equal(nameAliasHint) {
		t.Fatalf("one decision: %+v", m)
	}
	if err := Learn(ctx, f.q, f.sub, byName, Decision{AccountCode: "320.01.009"}); err != nil {
		t.Fatal(err)
	}
	if m, _ := Resolve(ctx, f.q, f.sub, byName); m == nil || !m.Confidence.Equal(nameAliasLearned) {
		t.Fatalf("two decisions: %+v", m)
	}
}

// #1167: the matched invoice's cari wins over a disagreeing alias, flagged
// as a conflict below the review threshold; an agreeing alias stays.
func TestInvoiceCariBeatsAlias(t *testing.T) {
	f := setupAliases(t)
	ctx := context.Background()
	if err := f.q.UpsertCounterpartyAccount(ctx, db.UpsertCounterpartyAccountParams{OrganizationID: f.sub.OrganizationID,
		EngagementID: f.sub.EngagementID, TaxpayerID: f.sub.TaxpayerID, CounterpartyTaxID: "9200000035", MainCode: "120",
		AccountCode: "120.01.002", AccountName: "Deneme Gıda"}); err != nil {
		t.Fatal(err)
	}
	payer := Counterparty{Name: "Deneme Grup", IBAN: payerIBAN, Direction: banking.DirIn}
	if err := Learn(ctx, f.q, f.sub, payer, Decision{Correction: true, AccountCode: "120.01.001", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	m := Movement{Direction: banking.DirIn, Detail: banking.DetailCustomerCollection, Counterparty: payer,
		MatchedTaxID: "9200000035", MatchedName: "Deneme Gıda"}
	s, err := Suggest(ctx, f.q, f.sub, m)
	if err != nil || s == nil || s.AccountCode != "120.01.002" || s.Source != SourceInvoiceMatch ||
		!s.Confidence.Equal(conflictConfidence) || ReasonCodeOf(s.Source, s.AccountCode, s.Reason, false) != ReasonInvoiceCariConflict {
		t.Fatalf("conflict %+v %v", s, err)
	}
	// Without an invoice match the alias is proposed.
	m.MatchedTaxID = ""
	if s, err = Suggest(ctx, f.q, f.sub, m); err != nil || s == nil || s.Source != SourceAlias || s.AccountCode != "120.01.001" {
		t.Fatalf("alias %+v %v", s, err)
	}
}

// #1167: a bare 120 is proposed with the main account's own name, never the
// payer's, and can be neither set by hand nor approved in bulk.
func TestGroupAccountIsNotApproved(t *testing.T) {
	f := setupFlow(t)
	ctx := context.Background()
	day := time.Date(2026, 10, 7, 0, 0, 0, 0, time.UTC)
	f.ingest(t, mv("g1", day, banking.DirIn, "4200", "FAST GELEN ODEME", "Deneme Tekstil", "", ""))
	if _, err := f.flow.Run(ctx, f.sub, "2026-10"); err != nil {
		t.Fatal(err)
	}
	it := f.item(t, "2026-10", "FAST GELEN ODEME")
	if it.AccountCode != "120" || it.AccountName != "Alıcılar" || !it.NeedsSubAccount {
		t.Fatalf("bare 120 %+v", it)
	}
	// Nothing to approve: the hint stays on the movement, off the review
	// queue (it would top the queue with an "Onayla" that can only fail).
	if it.SuggestionUUID != nil || it.SuggestionStatus != "" {
		t.Fatalf("bare 120 entered the review queue: %+v", it)
	}
	if res, err := f.flow.Run(ctx, f.sub, "2026-10"); err != nil || res.Unchanged != 1 || res.Suggested != 0 {
		t.Fatalf("second run %+v %v", res, err)
	}
	if ap, err := f.flow.Approve(ctx, f.sub, f.user, []uuid.UUID{it.UUID}); err != nil || ap.Approved != 0 || ap.Skipped != 1 {
		t.Fatalf("approve %+v %v", ap, err)
	}
	if err := f.flow.SetAccount(ctx, f.sub, f.user, it.UUID, "120", ""); !errors.Is(err, ErrNeedsSubAccount) {
		t.Fatalf("set bare 120: %v", err)
	}
	if err := f.flow.SetAccount(ctx, f.sub, f.user, it.UUID, "120.01.003", "Deneme Tekstil"); err != nil {
		t.Fatal(err)
	}
	if it = f.item(t, "2026-10", "FAST GELEN ODEME"); it.Status != "approved" || it.NeedsSubAccount || !strings.HasPrefix(it.AccountCode, "120.01") {
		t.Fatalf("after sub account %+v", it)
	}
}
