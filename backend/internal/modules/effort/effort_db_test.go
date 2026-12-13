package effort

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// TestEffortDB (#1167): heartbeats fold into one automatic session and a
// gap starts a new one; the stopwatch runs once per person; manual entries
// are corrected by their owner only; the month report shows the staff member
// only their own time and the manager everyone with cost, fee and margin.
func TestEffortDB(t *testing.T) {
	d := testdb.Open(t)
	ctx := context.Background()
	org := d.Organization(t)
	tpA := d.Taxpayer(t, "legal", "9000030401")
	tpB := d.Taxpayer(t, "individual", "90000304021")
	engA := d.Engagement(t, org, tpA)
	engB := d.Engagement(t, org, tpB)
	boss, staff := d.User(t), d.User(t)
	d.Member(t, org, boss, "owner")
	d.Member(t, org, staff, "member")

	clock := time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	q := database.NewQueries(d.Pool)
	svc := New(q).WithClock(func() time.Time { return clock })
	tick := func(s time.Duration) { clock = clock.Add(s * time.Second) }

	if err := rls.System(ctx, d.Pool, "test: effort", func(ctx context.Context, tx pgx.Tx) error {
		subA := Subject{OrganizationID: org, EngagementID: engA, UserID: staff}
		var engAUUID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT uuid FROM engagements WHERE id = $1`, engA).Scan(&engAUUID); err != nil {
			t.Fatal(err)
		}

		// Three beats 30 s apart: one session, 30 + 30 + 30 s.
		b1, err := svc.Heartbeat(ctx, subA, 4)
		if err != nil {
			t.Fatal(err)
		}
		tick(30)
		if _, err := svc.Heartbeat(ctx, subA, 2); err != nil {
			t.Fatal(err)
		}
		tick(30)
		b3, err := svc.Heartbeat(ctx, subA, 0)
		if err != nil {
			t.Fatal(err)
		}
		if b3.Session != b1.Session || b3.ActiveSeconds != 90 {
			t.Fatalf("one session of 90 s: %+v %+v", b1, b3)
		}
		// A second tab 5 s later adds only 5 s.
		tick(5)
		if b, _ := svc.Heartbeat(ctx, subA, 0); b.ActiveSeconds != 95 {
			t.Fatalf("second tab: %+v", b)
		}
		// Idle for 5 minutes: a new session.
		tick(300)
		b5, err := svc.Heartbeat(ctx, subA, 1)
		if err != nil {
			t.Fatal(err)
		}
		if b5.Session == b1.Session || b5.ActiveSeconds != HeartbeatSeconds {
			t.Fatalf("new session after the gap: %+v", b5)
		}

		// Stopwatch: start, start again (the first one stops), stop.
		if _, err := svc.Start(ctx, subA, engAUUID, TimerInput{Category: "yok"}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("bad category: %v", err)
		}
		tm, err := svc.Start(ctx, subA, engAUUID, TimerInput{Category: CategoryMeeting, Note: " müşteri görüşmesi "})
		if err != nil || tm == nil || !tm.Here || tm.Note != "müşteri görüşmesi" {
			t.Fatalf("start: %+v %v", tm, err)
		}
		tick(600)
		subB := Subject{OrganizationID: org, EngagementID: engB, UserID: staff}
		if _, err := svc.Start(ctx, subB, uuid.Nil, TimerInput{Category: CategoryTaxReturn}); err != nil {
			t.Fatal(err)
		}
		tick(1200)
		stopped, err := svc.Stop(ctx, subB)
		if err != nil || stopped.ActiveSeconds != 1200 {
			t.Fatalf("stop: %+v %v", stopped, err)
		}
		if _, err := svc.Stop(ctx, subB); !errors.Is(err, ErrNoTimer) {
			t.Fatalf("second stop: %v", err)
		}

		v, err := svc.View(ctx, subA, engAUUID)
		if err != nil {
			t.Fatal(err)
		}
		if v.Timer != nil || len(v.Entries) != 3 || v.MonthSeconds != 95+30+600 {
			t.Fatalf("view: timer %v, %d entries, %d s", v.Timer, len(v.Entries), v.MonthSeconds)
		}
		var manual Entry
		for _, e := range v.Entries {
			if e.Source == SourceManual {
				manual = e
			}
		}
		if manual.ActiveSeconds != 600 || manual.Category == nil || *manual.Category != CategoryMeeting {
			t.Fatalf("manual entry: %+v", manual)
		}

		// Corrections: only the owner, only manual entries.
		fix := EntryInput{Category: CategoryAdvice, Note: "danışmanlık", StartedAt: manual.StartedAt.Add(-time.Hour), Minutes: 45}
		got, err := svc.UpdateEntry(ctx, subA, manual.UUID, fix)
		if err != nil || got.ActiveSeconds != 2700 || *got.Category != CategoryAdvice {
			t.Fatalf("update: %+v %v", got, err)
		}
		other := Subject{OrganizationID: org, EngagementID: engA, UserID: boss}
		if _, err := svc.UpdateEntry(ctx, other, manual.UUID, fix); !errors.Is(err, ErrNotFound) {
			t.Fatalf("someone else's entry: %v", err)
		}
		auto := v.Entries[0]
		if auto.Source == SourceManual {
			auto = v.Entries[1]
		}
		if err := svc.DeleteEntry(ctx, subA, auto.UUID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("automatic entry deleted: %v", err)
		}
		if _, err := svc.UpdateEntry(ctx, subA, manual.UUID, EntryInput{Category: CategoryAdvice, StartedAt: clock.Add(time.Hour), Minutes: 10}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("future entry: %v", err)
		}

		// The boss works 30 minutes on A by hand.
		if _, err := svc.Start(ctx, other, engAUUID, TimerInput{Category: CategoryOther}); err != nil {
			t.Fatal(err)
		}
		tick(1800)
		if _, err := svc.Stop(ctx, other); err != nil {
			t.Fatal(err)
		}

		// Money: staff cannot, the boss can.
		staffCaller := Caller{OrganizationID: org, UserID: staff}
		bossCaller := Caller{OrganizationID: org, UserID: boss, Manager: true}
		if _, err := svc.Rates(ctx, staffCaller); !errors.Is(err, ErrForbidden) {
			t.Fatalf("staff rates: %v", err)
		}
		rates, err := svc.Rates(ctx, bossCaller)
		if err != nil || len(rates) < 2 {
			t.Fatalf("rates: %+v %v", rates, err)
		}
		var staffUUID uuid.UUID
		for _, r := range rates {
			if r.Role == "member" {
				staffUUID = r.UserUUID
			}
		}
		cost := "600"
		if _, err := svc.SetRate(ctx, bossCaller, staffUUID, &cost); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.SetRate(ctx, bossCaller, uuid.New(), &cost); !errors.Is(err, ErrNotFound) {
			t.Fatalf("unknown staff: %v", err)
		}
		fee := "3.000,00"
		if f, err := svc.SetFee(ctx, bossCaller, engA, &fee); err != nil || *f.MonthlyFee != "3000.00" {
			t.Fatalf("fee: %+v %v", f, err)
		}
		if _, err := svc.SetFee(ctx, staffCaller, engA, &fee); !errors.Is(err, ErrForbidden) {
			t.Fatalf("staff fee: %v", err)
		}

		// Staff report: own time only, no money.
		mine, err := svc.Report(ctx, staffCaller, "2026-03")
		if err != nil {
			t.Fatal(err)
		}
		if mine.Manager || mine.Cost != nil || len(mine.Staff) != 1 || mine.Seconds != 95+30+2700+1200 {
			t.Fatalf("staff report: %+v", mine)
		}
		// Boss report: everyone, cost, fee, margin.
		all, err := svc.Report(ctx, bossCaller, "2026-03")
		if err != nil {
			t.Fatal(err)
		}
		if len(all.Staff) != 2 || all.Seconds != mine.Seconds+1800 {
			t.Fatalf("boss report: %+v", all)
		}
		var rowA ReportRow
		for _, r := range all.Rows {
			if r.Seconds == 95+30+2700+1800 {
				rowA = r
			}
		}
		// Staff on A: 2825 s × 600 TL/h = 470.83; the boss has no rate.
		if rowA.Cost == nil || *rowA.Cost != "470.83" || !rowA.CostMissing || *rowA.Fee != "3000.00" || *rowA.Margin != "2529.17" {
			t.Fatalf("row A money: %+v", rowA)
		}
		if rowA.ByCategory[CategoryAdvice] != 2700 || rowA.ByCategory[CategoryOther] != 1800 {
			t.Fatalf("row A categories: %+v", rowA.ByCategory)
		}
		if april, err := svc.Report(ctx, bossCaller, "2026-04"); err != nil || len(april.Rows) != 0 {
			t.Fatalf("april: %+v %v", april, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
