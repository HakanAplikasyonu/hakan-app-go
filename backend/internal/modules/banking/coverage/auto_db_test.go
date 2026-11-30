package coverage

import (
	"context"
	"testing"
	"time"
)

// #780 ay başı otomatik ekstre talebi: with the office setting on, last
// month's missing statement is requested on days 1–5 once; off, on day 6 or
// with the follow-up off nothing is requested.
func TestAutoRequest(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	w.box(t, "Akbank TL", "akbank", ibanAkbank, "TRY")

	// The first day of next month: the account (added now) is expected from
	// last month, so this month is the missing one.
	n := w.now.In(istanbul)
	first := time.Date(n.Year(), n.Month()+1, 1, 10, 0, 0, 0, istanbul)
	svc := New(w.q, w.svc.docs).WithClock(func() time.Time { return first })
	period := Periods(first)[WindowMonths-1]
	title := Title("akbank", "TRY", ibanAkbank, "Akbank TL", period, false)
	open := func() int {
		t.Helper()
		var c int
		if err := w.d.Pool.QueryRow(ctx, `SELECT count(*) FROM document_tasks
			WHERE engagement_id = $1 AND title = $2 AND status = 'open'`, w.scope.ID, title).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	auto := func(on bool) {
		t.Helper()
		if _, err := w.d.Pool.Exec(ctx,
			`UPDATE organizations SET settings = COALESCE(settings, '{}'::jsonb) || jsonb_build_object('bank_statement_auto_request', $2::bool) WHERE id = $1`,
			w.scope.OrganizationID, on); err != nil {
			t.Fatal(err)
		}
	}

	// Setting off (default): nothing.
	if _, err := svc.AutoRequest(ctx, w.q); err != nil || open() != 0 {
		t.Fatalf("off: open %d, err %v", open(), err)
	}
	auto(true)
	if n, err := svc.AutoRequest(ctx, w.q); err != nil || n < 1 || open() != 1 {
		t.Fatalf("on: created %d, open %d, err %v", n, open(), err)
	}
	// Again the same day: not opened twice.
	if _, err := svc.AutoRequest(ctx, w.q); err != nil || open() != 1 {
		t.Fatalf("repeat: open %d, err %v", open(), err)
	}

	// Day 6 does nothing; the follow-up off does nothing.
	w2 := setup(t)
	w2.box(t, "Ziraat TL", "ziraat", ibanZiraat, "TRY")
	if _, err := w2.d.Pool.Exec(ctx, `UPDATE organizations SET settings = '{"bank_statement_auto_request": true}'::jsonb WHERE id = $1`, w2.scope.OrganizationID); err != nil {
		t.Fatal(err)
	}
	title2 := Title("ziraat", "TRY", ibanZiraat, "Ziraat TL", period, false)
	open2 := func() int {
		t.Helper()
		var c int
		if err := w2.d.Pool.QueryRow(ctx, `SELECT count(*) FROM document_tasks WHERE engagement_id = $1 AND title = $2`, w2.scope.ID, title2).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	sixth := New(w2.q, w2.svc.docs).WithClock(func() time.Time { return first.AddDate(0, 0, 5) })
	if n, err := sixth.AutoRequest(ctx, w2.q); err != nil || n != 0 || open2() != 0 {
		t.Fatalf("day 6: created %d, open %d, err %v", n, open2(), err)
	}
	w2.setting(t, false)
	if _, err := New(w2.q, w2.svc.docs).WithClock(func() time.Time { return first }).AutoRequest(ctx, w2.q); err != nil || open2() != 0 {
		t.Fatalf("follow-up off: open %d, err %v", open2(), err)
	}
}
