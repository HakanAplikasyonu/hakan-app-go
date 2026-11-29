package followup

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/posting"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/ledger"
)

type calls struct{ log []string }

type fakeMatch struct {
	c   *calls
	err error
}

func (f fakeMatch) MatchPeriod(_ context.Context, _ engagementctx.Scope, p string) error {
	f.c.log = append(f.c.log, "match "+p)
	return f.err
}

type fakePost struct {
	c   *calls
	err error
	sub *posting.Subject
}

func (f fakePost) Run(_ context.Context, sub posting.Subject, p string) (posting.RunResult, error) {
	f.c.log = append(f.c.log, "post "+p)
	if f.sub != nil {
		*f.sub = sub
	}
	return posting.RunResult{}, f.err
}

func TestAfterImportMatchesThenSuggestsEachPeriod(t *testing.T) {
	c := &calls{}
	var sub posting.Subject
	r := &Runner{Match: fakeMatch{c: c}, Post: fakePost{c: c, sub: &sub}}
	r.AfterImport(context.Background(), engagementctx.Scope{ID: 7, OrganizationID: 3, TaxpayerID: 5}, []string{"2026-09", "2026-10"})
	want := []string{"match 2026-09", "post 2026-09", "match 2026-10", "post 2026-10"}
	if !slices.Equal(c.log, want) {
		t.Fatalf("calls = %v, want %v", c.log, want)
	}
	if sub != (posting.Subject{OrganizationID: 3, EngagementID: 7, TaxpayerID: 5}) {
		t.Fatalf("subject = %+v", sub)
	}
}

func TestAfterImportIsBestEffort(t *testing.T) {
	c := &calls{}
	r := &Runner{Match: fakeMatch{c: c, err: errors.New("boom")}, Post: fakePost{c: c, err: ledger.ErrNotBalanceSheet}}
	r.AfterImport(context.Background(), engagementctx.Scope{}, []string{"2026-10"})
	if !slices.Equal(c.log, []string{"match 2026-10", "post 2026-10"}) {
		t.Fatalf("a failed match must not stop the suggestions: %v", c.log)
	}
	var nilRunner *Runner
	nilRunner.AfterImport(context.Background(), engagementctx.Scope{}, []string{"2026-10"})
	(&Runner{}).AfterImport(context.Background(), engagementctx.Scope{}, []string{"2026-10"})
}

func TestMonths(t *testing.T) {
	d := func(s string) time.Time { v, _ := time.Parse("2006-01-02", s); return v }
	if got := Months(d("2026-09-20"), d("2026-11-02")); !slices.Equal(got, []string{"2026-09", "2026-10", "2026-11"}) {
		t.Fatalf("months = %v", got)
	}
	if got := Months(d("2024-01-01"), d("2026-11-02")); len(got) != MaxPeriods || got[len(got)-1] != "2026-11" {
		t.Fatalf("capped months = %v", got)
	}
	if got := Months(d("2026-11-02"), d("2026-10-01")); got != nil {
		t.Fatalf("reversed range = %v", got)
	}
}
