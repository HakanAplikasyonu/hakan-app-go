package journals

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

func TestAccountChangeInputNormalize(t *testing.T) {
	ok := AccountChangeInput{AccountChangeFilter: AccountChangeFilter{Period: " 2026-10 ", Kind: "expense", AccountPrefix: "770", Text: " yakıt "}, TargetAccount: " 770.02 "}
	if err := ok.normalize(); err != nil {
		t.Fatal(err)
	}
	if ok.Period != "2026-10" || ok.Text != "yakıt" || ok.TargetAccount != "770.02" {
		t.Fatalf("trimmed: %+v", ok)
	}
	for name, in := range map[string]AccountChangeInput{
		"no period":    {TargetAccount: "770.02"},
		"bad period":   {AccountChangeFilter: AccountChangeFilter{Period: "2026-13"}, TargetAccount: "770.02"},
		"bad kind":     {AccountChangeFilter: AccountChangeFilter{Period: "2026-10", Kind: "fuel"}, TargetAccount: "770.02"},
		"bad prefix":   {AccountChangeFilter: AccountChangeFilter{Period: "2026-10", AccountPrefix: "77%"}, TargetAccount: "770.02"},
		"no target":    {AccountChangeFilter: AccountChangeFilter{Period: "2026-10", AccountPrefix: "770"}},
		"bad target":   {AccountChangeFilter: AccountChangeFilter{Period: "2026-10", AccountPrefix: "770"}, TargetAccount: "yedi yüz"},
		"long text":    {AccountChangeFilter: AccountChangeFilter{Period: "2026-10", AccountPrefix: "770", Text: string(make([]rune, 101))}, TargetAccount: "770.02"},
		"short target": {AccountChangeFilter: AccountChangeFilter{Period: "2026-10", AccountPrefix: "770"}, TargetAccount: "77"},
	} {
		if err := in.normalize(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// The current code's prefix is required, even with a text filter.
	for name, in := range map[string]AccountChangeInput{
		"no prefix":    {AccountChangeFilter: AccountChangeFilter{Period: "2026-10", Text: "yakıt"}, TargetAccount: "770.02"},
		"blank prefix": {AccountChangeFilter: AccountChangeFilter{Period: "2026-10", AccountPrefix: "  "}, TargetAccount: "770.02"},
	} {
		if err := in.normalize(); !errors.Is(err, ErrPrefixRequired) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestMatchAccountChange(t *testing.T) {
	text := func(s string) pgtype.Text { return pgtype.Text{String: s, Valid: true} }
	line := func(draft int64, no int32, code, desc string) db.JournalDraftLine {
		return db.JournalDraftLine{JournalDraftID: draft, LineNo: no, AccountCode: code, Description: desc}
	}
	drafts := []db.JournalDraft{
		{ID: 1, Uuid: uuid.New(), Status: "draft", Description: "AKARYAKIT FİŞİ", Origin: []byte(`{"source":"receipt","target_type":"expense"}`)},
		{ID: 2, Uuid: uuid.New(), Status: "approved", Description: "akaryakıt", DocumentType: text("fuel_receipt")},
		{ID: 3, Uuid: uuid.New(), Status: "draft", Description: "fatura", DocumentType: text("invoice_purchase")},
		{ID: 4, Uuid: uuid.New(), Status: "draft", Description: "kırtasiye", DocumentType: text("receipt")},
	}
	lines := map[int64][]db.JournalDraftLine{
		1: {line(1, 1, "770.01", ""), line(1, 2, "191.01", ""), line(1, 3, "100", "")},
		2: {line(2, 1, "770.01", ""), line(2, 2, "100", "")},
		3: {line(3, 1, "770.01", "akaryakıt"), line(3, 2, "320.01", "")},
		4: {line(4, 1, "770.01", ""), line(4, 2, "770.02", "akaryakıt"), line(4, 3, "100", "")},
	}

	// Expense vouchers, 770 lines, "Akaryakıt" in the voucher or the line
	// (Turkish case folding), not already on the target.
	in := AccountChangeInput{AccountChangeFilter: AccountChangeFilter{Period: "2026-10", Kind: PreviewExpense, AccountPrefix: "770", Text: "Akaryakıt"}, TargetAccount: "770.02"}
	got, skipped := matchAccountChange(drafts, lines, in)
	if len(got) != 1 || skipped != 1 {
		t.Fatalf("matched %d skipped %d: %+v", len(got), skipped, got)
	}
	g := got[0]
	if g.DraftID != 1 || g.LineNo != 1 || g.Before != "770.01" || g.After != "770.02" || g.Kind != PreviewExpense || g.Description != "AKARYAKIT FİŞİ" {
		t.Fatalf("line: %+v", g)
	}

	// No kind and no text: every 770 line off the target, approved skipped.
	in = AccountChangeInput{AccountChangeFilter: AccountChangeFilter{Period: "2026-10", AccountPrefix: "770"}, TargetAccount: "770.02"}
	got, skipped = matchAccountChange(drafts, lines, in)
	if len(got) != 3 || skipped != 1 {
		t.Fatalf("all 770: matched %d skipped %d", len(got), skipped)
	}
	for _, l := range got {
		if l.Before == "770.02" {
			t.Fatalf("a line already on the target was taken: %+v", l)
		}
	}

	// A text found only in the voucher's description takes the voucher's
	// lines under the prefix, never its balancing lines (191, 100).
	in = AccountChangeInput{AccountChangeFilter: AccountChangeFilter{Period: "2026-10", AccountPrefix: "770", Text: "fişi"}, TargetAccount: "770.02"}
	got, _ = matchAccountChange(drafts, lines, in)
	if len(got) != 1 || got[0].Before != "770.01" || got[0].DraftID != 1 {
		t.Fatalf("voucher text: %+v", got)
	}

	// Without a prefix nothing matches, whatever the text.
	in = AccountChangeInput{AccountChangeFilter: AccountChangeFilter{Period: "2026-10", Text: "akaryakıt"}, TargetAccount: "770.02"}
	if got, skipped = matchAccountChange(drafts, lines, in); len(got) != 0 || skipped != 0 {
		t.Fatalf("no prefix: matched %d skipped %d", len(got), skipped)
	}
}
