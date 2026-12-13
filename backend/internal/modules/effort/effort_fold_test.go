package effort

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

// memSession is one effort_sessions row of memQueries.
type memSession struct {
	uuid       uuid.UUID
	engagement int64
	user       int64
	source     string
	start      time.Time
	end        *time.Time
	active     int64
	actions    int64
}

// memQueries is the part of the effort queries Heartbeat, Start and Stop
// use, in memory, with the same rules as queries/effort.sql (the database
// test runs the real SQL). Other methods panic (nil interface).
type memQueries struct {
	Queries
	rows []*memSession
}

func (m *memQueries) LockEffortUser(context.Context, db.LockEffortUserParams) error { return nil }

func (m *memQueries) GetRunningEffortTimer(_ context.Context, a db.GetRunningEffortTimerParams) (db.GetRunningEffortTimerRow, error) {
	for _, r := range m.rows {
		if r.user == a.UserID && r.end == nil {
			return db.GetRunningEffortTimerRow{Uuid: r.uuid, StartedAt: ts(r.start)}, nil
		}
	}
	return db.GetRunningEffortTimerRow{}, pgx.ErrNoRows
}

func (m *memQueries) LastEffortCredit(_ context.Context, a db.LastEffortCreditParams) (pgtype.Timestamptz, error) {
	var last pgtype.Timestamptz
	for _, r := range m.rows {
		if r.user != a.UserID || r.end == nil || r.end.Before(a.Since.Time) {
			continue
		}
		if !last.Valid || r.end.After(last.Time) {
			last = ts(*r.end)
		}
	}
	return last, nil
}

func (m *memQueries) ExtendEffortSession(_ context.Context, a db.ExtendEffortSessionParams) (db.ExtendEffortSessionRow, error) {
	var hit *memSession
	idle := a.Now.Time.Add(-time.Duration(a.IdleSeconds) * time.Second)
	for _, r := range m.rows {
		if r.user != a.UserID || r.engagement != a.EngagementID || r.source != SourceAuto || r.end == nil {
			continue
		}
		if r.end.Before(idle) || r.start.Before(a.DayStart.Time) {
			continue
		}
		if hit == nil || r.end.After(*hit.end) {
			hit = r
		}
	}
	if hit == nil {
		return db.ExtendEffortSessionRow{}, pgx.ErrNoRows
	}
	if a.Now.Time.After(*hit.end) {
		e := a.Now.Time
		hit.end = &e
	}
	hit.active = min(86400, hit.active+int64(a.Credit))
	hit.actions += int64(a.Actions)
	return db.ExtendEffortSessionRow{Uuid: hit.uuid, StartedAt: ts(hit.start), EndedAt: ts(*hit.end), ActiveSeconds: int32(hit.active)}, nil
}

func (m *memQueries) InsertEffortSession(_ context.Context, a db.InsertEffortSessionParams) (db.InsertEffortSessionRow, error) {
	r := &memSession{
		uuid: uuid.New(), engagement: a.EngagementID, user: a.UserID, source: a.Source,
		start: a.StartedAt.Time, active: int64(a.ActiveSeconds), actions: int64(a.Actions),
	}
	if a.EndedAt.Valid {
		e := a.EndedAt.Time
		r.end = &e
	}
	m.rows = append(m.rows, r)
	return db.InsertEffortSessionRow{Uuid: r.uuid, Source: r.source, Category: a.Category, StartedAt: a.StartedAt, EndedAt: a.EndedAt, ActiveSeconds: a.ActiveSeconds}, nil
}

func (m *memQueries) StopEffortTimer(_ context.Context, a db.StopEffortTimerParams) (db.StopEffortTimerRow, error) {
	for _, r := range m.rows {
		if r.user != a.UserID || r.end != nil {
			continue
		}
		end := a.Now.Time
		if end.Before(r.start) {
			end = r.start
		}
		if lim := r.start.Add(24 * time.Hour); end.After(lim) {
			end = lim
		}
		r.end = &end
		r.active = min(86400, max(0, int64(a.Now.Time.Sub(r.start)/time.Second)))
		return db.StopEffortTimerRow{Uuid: r.uuid, StartedAt: ts(r.start), EndedAt: ts(end), ActiveSeconds: int32(r.active)}, nil
	}
	return db.StopEffortTimerRow{}, pgx.ErrNoRows
}

// step is one event of a fold scenario at a second offset from the start.
type step struct {
	at         int
	engagement int64
	kind       string // beat, start, stop
}

func beat(at int, e int64) step  { return step{at: at, engagement: e, kind: "beat"} }
func start(at int, e int64) step { return step{at: at, engagement: e, kind: "start"} }
func stop(at int) step           { return step{at: at, kind: "stop"} }

const engA, engB = int64(1), int64(2)

// TestHeartbeatFolding (#1167): the person's time is counted once, whatever
// the tabs, taxpayers, gaps and stopwatch.
func TestHeartbeatFolding(t *testing.T) {
	base := time.Date(2026, 3, 10, 9, 0, 0, 0, Istanbul)
	cases := []struct {
		name     string
		steps    []step
		auto     map[int64]int64 // automatic seconds per engagement
		manual   int64
		sessions int // automatic sessions
	}{
		{
			name:  "steady beats: first one credits one interval",
			steps: []step{beat(30, engA), beat(60, engA), beat(90, engA)},
			auto:  map[int64]int64{engA: 90}, sessions: 1,
		},
		{
			name:  "two tabs on the same taxpayer: wall time once",
			steps: []step{beat(30, engA), beat(35, engA), beat(60, engA), beat(65, engA), beat(90, engA), beat(95, engA)},
			auto:  map[int64]int64{engA: 95}, sessions: 1,
		},
		{
			name:  "two tabs in the same second: the second adds nothing",
			steps: []step{beat(30, engA), beat(30, engA), beat(60, engA), beat(60, engA)},
			auto:  map[int64]int64{engA: 60}, sessions: 1,
		},
		{
			name:  "two taxpayers side by side: the time is shared, not doubled",
			steps: []step{beat(30, engA), beat(45, engB), beat(60, engA), beat(75, engB), beat(90, engA)},
			auto:  map[int64]int64{engA: 30 + 15 + 15, engB: 15 + 15}, sessions: 2,
		},
		{
			name:  "idle gap over two minutes: a new session of one interval",
			steps: []step{beat(30, engA), beat(60, engA), beat(400, engA), beat(430, engA)},
			auto:  map[int64]int64{engA: 60 + 30 + 30}, sessions: 2,
		},
		{
			name:  "sleeping laptop: the gap is not added",
			steps: []step{beat(30, engA), beat(30+3*3600, engA)},
			auto:  map[int64]int64{engA: 60}, sessions: 2,
		},
		{
			name:  "skipped tick (hidden page): one interval plus jitter, not the gap",
			steps: []step{beat(30, engA), beat(90, engA)},
			auto:  map[int64]int64{engA: 30 + MaxCredit}, sessions: 1,
		},
		{
			name:  "exactly at the idle limit: still the same session, capped",
			steps: []step{beat(30, engA), beat(30+IdleSeconds, engA)},
			auto:  map[int64]int64{engA: 30 + MaxCredit}, sessions: 1,
		},
		{
			name:  "stopwatch runs: heartbeats on any taxpayer add nothing",
			steps: []step{start(0, engA), beat(30, engA), beat(45, engB), beat(60, engA), beat(90, engA), stop(120)},
			auto:  map[int64]int64{}, manual: 120, sessions: 0,
		},
		{
			name:  "after the stopwatch: only the seconds since it stopped",
			steps: []step{beat(30, engA), start(40, engA), beat(60, engA), stop(100), beat(110, engA), beat(140, engA)},
			// The automatic session goes on after the stopwatch: its span covers
			// the stopwatch, its seconds do not.
			auto: map[int64]int64{engA: 30 + 10 + 30}, manual: 60, sessions: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := &memQueries{}
			clock := base
			svc := New(m).WithClock(func() time.Time { return clock })
			ctx := context.Background()
			for _, s := range tc.steps {
				clock = base.Add(time.Duration(s.at) * time.Second)
				sub := Subject{OrganizationID: 1, EngagementID: s.engagement, UserID: 7}
				var err error
				switch s.kind {
				case "beat":
					_, err = svc.Heartbeat(ctx, sub, 1)
				case "start":
					_, err = svc.Start(ctx, sub, uuid.Nil, TimerInput{Category: CategoryMeeting})
				case "stop":
					_, err = svc.Stop(ctx, sub)
				}
				if err != nil {
					t.Fatalf("%s at %d: %v", s.kind, s.at, err)
				}
			}
			auto := map[int64]int64{}
			var manual int64
			sessions := 0
			for _, r := range m.rows {
				if r.source == SourceAuto {
					auto[r.engagement] += r.active
					sessions++
				} else {
					manual += r.active
				}
			}
			for e, want := range tc.auto {
				if auto[e] != want {
					t.Errorf("auto on %d = %d, want %d", e, auto[e], want)
				}
			}
			for e, got := range auto {
				if _, ok := tc.auto[e]; !ok && got != 0 {
					t.Errorf("unexpected auto on %d: %d", e, got)
				}
			}
			if manual != tc.manual || sessions != tc.sessions {
				t.Errorf("manual %d (want %d), sessions %d (want %d)", manual, tc.manual, sessions, tc.sessions)
			}
		})
	}
}

// TestHeartbeatTimerReported: a beat while the stopwatch runs says so.
func TestHeartbeatTimerReported(t *testing.T) {
	m := &memQueries{}
	clock := time.Date(2026, 3, 10, 9, 0, 0, 0, Istanbul)
	svc := New(m).WithClock(func() time.Time { return clock })
	sub := Subject{OrganizationID: 1, EngagementID: engA, UserID: 7}
	if _, err := svc.Start(context.Background(), sub, uuid.Nil, TimerInput{Category: CategoryOther}); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(30 * time.Second)
	b, err := svc.Heartbeat(context.Background(), sub, 3)
	if err != nil || !b.TimerRunning || b.Credited != 0 || b.Session != nil {
		t.Fatalf("beat during the stopwatch: %+v %v", b, err)
	}
}

// TestHeartbeatMidnight: beats across midnight (Istanbul) give every day
// and every month exactly its own seconds.
func TestHeartbeatMidnight(t *testing.T) {
	m := &memQueries{}
	at := func(h, mi, s int) time.Time { return time.Date(2026, 3, 31, h, mi, s, 0, Istanbul) }
	clock := at(23, 59, 30)
	svc := New(m).WithClock(func() time.Time { return clock })
	sub := Subject{OrganizationID: 1, EngagementID: engA, UserID: 7}
	for _, c := range []time.Time{at(23, 59, 30), at(24, 0, 0), at(24, 0, 30), at(24, 1, 0)} {
		clock = c
		if _, err := svc.Heartbeat(context.Background(), sub, 0); err != nil {
			t.Fatal(err)
		}
	}
	mar, marTo, _ := ParseMonth("2026-03")
	apr, aprTo, _ := ParseMonth("2026-04")
	var march, april int64
	for _, r := range m.rows {
		s := Session{EngagementID: r.engagement, UserID: r.user, Source: r.source, StartedAt: r.start, EndedAt: *r.end, Seconds: r.active}
		for _, c := range MonthCells(mar, marTo, s) {
			march += c.Seconds
		}
		for _, c := range MonthCells(apr, aprTo, s) {
			april += c.Seconds
		}
		if r.start.Before(DayStart(*r.end)) && r.end.Sub(r.start) > time.Duration(MaxCredit)*time.Second {
			t.Errorf("automatic session runs past midnight: %v – %v", r.start, *r.end)
		}
	}
	if march != 60 || april != 60 {
		t.Fatalf("march %d s, april %d s; want 60 and 60", march, april)
	}
}

func TestCredit(t *testing.T) {
	now := time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		last time.Time
		want int
	}{
		{"nothing counted recently: one interval", time.Time{}, HeartbeatSeconds},
		{"steady beat", now.Add(-30 * time.Second), 30},
		{"second tab", now.Add(-5 * time.Second), 5},
		{"same second", now, 0},
		{"last counted moment in the future (clock skew)", now.Add(3 * time.Second), 0},
		{"late beat is capped", now.Add(-50 * time.Second), MaxCredit},
		{"at the idle limit", now.Add(-IdleSeconds * time.Second), MaxCredit},
		{"past the idle limit: a fresh interval", now.Add(-(IdleSeconds + 1) * time.Second), HeartbeatSeconds},
	}
	for _, tc := range cases {
		if got := Credit(now, tc.last); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
	if MaxCredit > HeartbeatSeconds+10 {
		t.Fatalf("MaxCredit %d lets one beat stand for more than an interval", MaxCredit)
	}
}
