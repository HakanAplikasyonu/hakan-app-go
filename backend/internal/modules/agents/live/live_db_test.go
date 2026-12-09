package live

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/realtime"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

type published struct {
	mu   sync.Mutex
	got  []string // "channel type"
	fail bool
}

func (p *published) Publish(_ context.Context, channel string, data any) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fail {
		return errors.New("centrifugo is away")
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	// Olayda türden başka bir şey bulunmaz.
	var fields map[string]string
	if err := json.Unmarshal(raw, &fields); err != nil || len(fields) != 1 {
		return errors.New("unexpected event " + string(raw))
	}
	p.got = append(p.got, channel+" "+fields["type"])
	return nil
}

// take waits until want events arrived, waits a little more for extras and
// returns them sorted.
func (p *published) take(t *testing.T, want int) []string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		p.mu.Lock()
		n := len(p.got)
		p.mu.Unlock()
		if n >= want || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(2 * gatherWindow)
	p.mu.Lock()
	defer p.mu.Unlock()
	got := p.got
	p.got = nil
	slices.Sort(got)
	return got
}

func TestChangesReachTheOfficeAndItsComputers(t *testing.T) {
	d := testdb.Open(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	org, other := d.Organization(t), d.Organization(t)
	eng := d.Engagement(t, org, d.Taxpayer(t, "legal", "1234567890"))
	orgUUID := func(id int64) (u uuid.UUID) {
		t.Helper()
		if err := d.Pool.QueryRow(ctx, `SELECT uuid FROM organizations WHERE id = $1`, id).Scan(&u); err != nil {
			t.Fatal(err)
		}
		return u
	}
	agent := func(id int64, machine string) (u uuid.UUID) {
		t.Helper()
		if err := d.Pool.QueryRow(ctx, `INSERT INTO desktop_agents (organization_id, machine_id, name, platform)
			VALUES ($1, $2, 'Ofis', 'windows') RETURNING uuid`, id, machine).Scan(&u); err != nil {
			t.Fatal(err)
		}
		return u
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	a1, a2 := agent(org, "mach-live-0001"), agent(org, "mach-live-0002")
	agent(other, "mach-live-0003")

	pub := &published{}
	b := New(d.Pool, pub, slog.New(slog.DiscardHandler))
	ready := make(chan struct{}, 4)
	b.listening = func() { ready <- struct{}{} }
	done := make(chan struct{})
	go func() { defer close(done); b.Run(ctx) }()
	select {
	case <-ready:
	case <-time.After(10 * time.Second):
		t.Fatal("not listening")
	}

	office := func(events ...string) []string {
		var out []string
		for _, e := range events {
			out = append(out, realtime.OrganizationChannel(orgUUID(org))+" "+e,
				realtime.AgentChannel(a1)+" "+e, realtime.AgentChannel(a2)+" "+e)
		}
		slices.Sort(out)
		return out
	}
	expect := func(what string, want []string) {
		t.Helper()
		if got := pub.take(t, len(want)); !slices.Equal(got, want) {
			t.Fatalf("%s:\n got %v\nwant %v", what, got, want)
		}
	}

	// İki görev tek işlemde açılır: tek haber. Öbür ofise hiçbir şey gitmez.
	start := time.Now()
	if err := pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO agent_tasks (organization_id, engagement_id, kind, period)
			SELECT $1, $2, 'luca_bulk_export', p FROM unnest(ARRAY['2026-10', '2026-11']) p`, org, eng)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	expect("new tasks", office(EventTasksChanged))
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("the change took %s", took)
	}

	// Aynı adımın yeniden bildirilmesi haber değildir; yeni adım haberdir.
	exec(`UPDATE agent_tasks SET progress = '{"step": 1}'`)
	expect("progress", office(EventTasksChanged))
	exec(`UPDATE agent_tasks SET progress = '{"step": 1}'`)
	expect("same progress", nil)

	// Geri alınan işlem haber vermez.
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE agent_tasks SET status = 'cancelled'`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	expect("rollback", nil)

	exec(`INSERT INTO desktop_helper_settings (organization_id, luca_enabled) VALUES ($1, TRUE)`, org)
	expect("settings", office(EventSettingsChanged))

	// Sağlık bildirimi haber değildir, bağlantının kaldırılması haberdir ve
	// kaldırılan bilgisayara da gider.
	exec(`UPDATE desktop_agents SET last_seen_at = NOW(), last_heartbeat = '{"a": 1}'`)
	expect("heartbeat", nil)
	exec(`UPDATE desktop_agents SET revoked_at = NOW() WHERE uuid = $1`, a2)
	expect("revoked", office(EventAgentsChanged))

	// Centrifugo yokken dinleme sürer.
	pub.mu.Lock()
	pub.fail = true
	pub.mu.Unlock()
	exec(`UPDATE agent_tasks SET progress = '{"step": 2}'`)
	expect("centrifugo away", nil)
	pub.mu.Lock()
	pub.fail = false
	pub.mu.Unlock()

	// Veritabanı bağlantısı kopunca yeniden dinler.
	if err := pgx.BeginFunc(ctx, d.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SET LOCAL ROLE NONE`); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `SELECT pg_terminate_backend(pid) FROM pg_locks WHERE locktype = 'advisory'
			AND objid = $1 AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`, leaderLock)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ready:
	case <-time.After(10 * time.Second):
		t.Fatal("did not reconnect")
	}
	exec(`UPDATE agent_tasks SET progress = '{"step": 3}'`)
	expect("after reconnect", office(EventTasksChanged))

	// İkinci çalışan dinlemez.
	if leader, err := New(d.Pool, pub, nil).listen(ctx); leader || err != nil {
		t.Errorf("second listener: leader=%v err=%v", leader, err)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("did not stop")
	}
}

func TestDirectory(t *testing.T) {
	d := testdb.Open(t)
	ctx := context.Background()
	org := d.Organization(t)
	var agent, want uuid.UUID
	if err := d.Pool.QueryRow(ctx, `INSERT INTO desktop_agents (organization_id, machine_id, name, platform)
		VALUES ($1, 'mach-dir-0001', 'Ofis', 'macos') RETURNING uuid`, org).Scan(&agent); err != nil {
		t.Fatal(err)
	}
	if err := d.Pool.QueryRow(ctx, `SELECT uuid FROM organizations WHERE id = $1`, org).Scan(&want); err != nil {
		t.Fatal(err)
	}
	dir := Directory{Pool: d.Pool}
	if got, ok, err := dir.AgentOrganization(ctx, agent); err != nil || !ok || got != want {
		t.Fatalf("office: %v %v %v", got, ok, err)
	}
	if _, ok, err := dir.AgentOrganization(ctx, uuid.New()); ok || err != nil {
		t.Fatalf("unknown computer: %v %v", ok, err)
	}
	if _, err := d.Pool.Exec(ctx, `UPDATE desktop_agents SET revoked_at = NOW()`); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := dir.AgentOrganization(ctx, agent); ok || err != nil {
		t.Fatalf("revoked computer: %v %v", ok, err)
	}
}

type fakeChannels struct {
	channels []string
	err      error
}

func (f *fakeChannels) ActiveChannels(context.Context, string) ([]string, error) {
	return f.channels, f.err
}

// Kabul (#1034): anlık bağlantısı kopan ve ardından heartbeat göndermeyen
// bilgisayar offline olur; bağlantısı kopup heartbeat'i gelen olmaz.
func TestDroppedComputerGoesOffline(t *testing.T) {
	d := testdb.Open(t)
	ctx := context.Background()
	org, other := d.Organization(t), d.Organization(t)
	agent := func(id int64, machine string) (u uuid.UUID) {
		t.Helper()
		if err := d.Pool.QueryRow(ctx, `INSERT INTO desktop_agents (organization_id, machine_id, name, platform, last_seen_at)
			VALUES ($1, $2, 'Ofis', 'windows', NOW() - INTERVAL '2 minutes') RETURNING uuid`, id, machine).Scan(&u); err != nil {
			t.Fatal(err)
		}
		return u
	}
	crashed, beating, foreign := agent(org, "mach-pres-0001"), agent(org, "mach-pres-0002"), agent(other, "mach-pres-0003")
	status := func(id uuid.UUID) (s string) {
		t.Helper()
		if err := d.Pool.QueryRow(ctx, `SELECT status FROM desktop_agents WHERE uuid = $1`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	lister := &fakeChannels{channels: []string{
		realtime.AgentChannel(crashed), realtime.AgentChannel(beating), realtime.OrganizationChannel(uuid.New()),
	}}
	b := New(d.Pool, &published{}, slog.New(slog.DiscardHandler)).WithPresence(lister)
	p := &presence{}
	b.checkPresence(ctx, p)
	if len(p.seen) != 2 {
		t.Fatalf("seen: %v", p.seen)
	}

	// Both channels empty for a minute; one computer sent a heartbeat after.
	lister.channels = nil
	for id := range p.seen {
		p.seen[id] = p.seen[id].Add(-time.Minute)
	}
	if _, err := d.Pool.Exec(ctx, `UPDATE desktop_agents SET last_seen_at = NOW() WHERE uuid = $1`, beating); err != nil {
		t.Fatal(err)
	}
	b.checkPresence(ctx, p)
	if s := status(crashed); s != "offline" {
		t.Errorf("crashed computer: %s", s)
	}
	if s := status(beating); s != "online" {
		t.Errorf("computer with a heartbeat after the drop: %s", s)
	}
	if s := status(foreign); s != "online" {
		t.Errorf("computer never seen: %s", s)
	}
	var notified *time.Time
	if err := d.Pool.QueryRow(ctx, `SELECT offline_notified_at FROM desktop_agents WHERE uuid = $1`, crashed).Scan(&notified); err != nil || notified != nil {
		t.Errorf("the 30-minute notice must still go: %v %v", notified, err)
	}

	// Centrifugo away: nothing is known, nothing is marked.
	lister.channels = []string{realtime.AgentChannel(foreign)}
	b.checkPresence(ctx, p)
	lister.channels, lister.err = nil, errors.New("centrifugo is away")
	b.checkPresence(ctx, p)
	if len(p.seen) != 0 || status(foreign) != "online" {
		t.Fatalf("after an error: %v %s", p.seen, status(foreign))
	}
}
