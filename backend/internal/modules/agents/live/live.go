// Package live tells the desktop apps and the office panel that something
// changed, the moment it is committed (issue #1034).
//
// The tables the desktop app depends on have triggers (migration 000277) that
// send a Postgres notification. One process listens and publishes a small
// "changed" event to the office channel (org:{uuid}) and to the office's
// computers (agent:{uuid}). Receivers then read the data from the API with
// their own permissions, so an event never carries names, tax numbers,
// amounts or task contents, and a lost or repeated event does no harm:
// polling stays as the fallback.
//
// The same process also notices computers whose realtime connection dropped
// (presence.go), so the office sees a computer go offline within a minute.
package live

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/realtime"
)

// Event types, also used by the panel (frontend/src/lib/realtime/events.ts)
// and the desktop helper.
const (
	EventTasksChanged     = "desktop.tasks_changed"
	EventTransfersChanged = "desktop.transfers_changed"
	EventSettingsChanged  = "desktop.settings_changed"
	EventAgentsChanged    = "desktop.agents_changed"
)

// eventTypes maps the trigger argument (migration 000277) to the event.
var eventTypes = map[string]string{
	"tasks":     EventTasksChanged,
	"transfers": EventTransfersChanged,
	"settings":  EventSettingsChanged,
	"agents":    EventAgentsChanged,
}

const (
	// notifyChannel is the Postgres channel of migration 000277.
	notifyChannel = "desktop_changes"
	// leaderLock keeps one listener per database: with several workers every
	// event would otherwise be published several times.
	leaderLock = 1034_0277

	gatherWindow   = 150 * time.Millisecond
	idleCheck      = 30 * time.Second
	leaderRetry    = 15 * time.Second
	publishTimeout = 10 * time.Second
	retryMin       = time.Second
	retryMax       = time.Minute
)

// Event is what subscribers receive.
type Event struct {
	Type string `json:"type"`
}

type change struct {
	orgID int64
	event string
}

// Broadcaster listens for changes and publishes them.
type Broadcaster struct {
	pool *pgxpool.Pool
	pub  realtime.Publisher
	log  *slog.Logger
	// channels finds the computers with a realtime connection (optional).
	channels ChannelLister
	// listening is called whenever this process starts to listen (tests).
	listening func()
}

// New builds a Broadcaster.
func New(pool *pgxpool.Pool, pub realtime.Publisher, log *slog.Logger) *Broadcaster {
	if log == nil {
		log = slog.Default()
	}
	return &Broadcaster{pool: pool, pub: pub, log: log}
}

// Run listens until ctx ends. A lost connection is opened again with a growing
// pause; the events of that gap are caught by polling.
func (b *Broadcaster) Run(ctx context.Context) {
	pause := retryMin
	for ctx.Err() == nil {
		started := time.Now()
		leader, err := b.listen(ctx)
		if ctx.Err() != nil {
			return
		}
		wait := leaderRetry
		if err != nil {
			if time.Since(started) > retryMax {
				pause = retryMin
			}
			wait, pause = pause, min(pause*2, retryMax)
			b.log.Warn("desktop_live_listen_failed", "leader", leader, "retry_in", wait.String(), "error", err)
		}
		// Jitter: the workers do not all come back at the same moment.
		wait += rand.N(wait/4 + 1) //nolint:gosec // G404: not a secret
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// listen holds one dedicated connection (not one of the pool's: it would be
// taken for good). It returns without an error when another process listens.
func (b *Broadcaster) listen(ctx context.Context) (leader bool, err error) {
	conn, err := pgx.ConnectConfig(ctx, b.pool.Config().ConnConfig.Copy())
	if err != nil {
		return false, err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		_ = conn.Close(closeCtx)
	}()
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, int64(leaderLock)).Scan(&leader); err != nil || !leader {
		return false, err
	}
	if _, err := conn.Exec(ctx, "LISTEN "+notifyChannel); err != nil {
		return true, err
	}
	if b.channels != nil {
		// Only the listener checks presence: one check per database.
		pctx, stop := context.WithCancel(ctx)
		watching := make(chan struct{})
		go func() { defer close(watching); b.watchPresence(pctx) }()
		defer func() { stop(); <-watching }()
	}
	if b.listening != nil {
		b.listening()
	}
	for {
		first, err := waitFor(ctx, conn, idleCheck)
		if err != nil {
			return true, err
		}
		if first == nil {
			// Quiet for a while: a dead connection must not go unnoticed.
			if err := conn.Ping(ctx); err != nil {
				return true, err
			}
			continue
		}
		changes := map[change]bool{}
		add(changes, first)
		// One click changes many rows in several transactions; gather them.
		for until := time.Now().Add(gatherWindow); ; {
			left := time.Until(until)
			if left <= 0 {
				break
			}
			n, err := waitFor(ctx, conn, left)
			if err != nil {
				return true, err
			}
			if n == nil {
				break
			}
			add(changes, n)
		}
		b.publish(ctx, changes)
	}
}

// waitFor returns nil without an error when nothing arrived in time.
func waitFor(ctx context.Context, conn *pgx.Conn, d time.Duration) (*pgconn.Notification, error) {
	waitCtx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	n, err := conn.WaitForNotification(waitCtx)
	if err != nil && ctx.Err() == nil && waitCtx.Err() != nil && !conn.IsClosed() {
		return nil, nil
	}
	return n, err
}

// add parses "tasks:12"; unknown kinds (a newer migration) are ignored.
func add(changes map[change]bool, n *pgconn.Notification) {
	kind, rawID, _ := strings.Cut(n.Payload, ":")
	event, ok := eventTypes[kind]
	orgID, err := strconv.ParseInt(rawID, 10, 64)
	if !ok || err != nil {
		return
	}
	changes[change{orgID: orgID, event: event}] = true
}

func (b *Broadcaster) publish(ctx context.Context, changes map[change]bool) {
	ctx, cancel := context.WithTimeout(ctx, publishTimeout)
	defer cancel()
	events := map[int64][]string{}
	for c := range changes {
		events[c.orgID] = append(events[c.orgID], c.event)
	}
	ids := make([]int64, 0, len(events))
	for id := range events {
		slices.Sort(events[id])
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return
	}
	var rows []db.ListDesktopChannelsRow
	err := rls.System(ctx, b.pool, "agents: live change events across offices", func(ctx context.Context, tx pgx.Tx) error {
		var err error
		rows, err = db.New(tx).ListDesktopChannels(ctx, ids)
		return err
	})
	if err != nil {
		b.log.Warn("desktop_live_channels_failed", "error", err)
		return
	}
	last := int64(0)
	for _, row := range rows {
		channels := []string{}
		if row.OrganizationID != last {
			last = row.OrganizationID
			channels = append(channels, realtime.OrganizationChannel(row.OrganizationUuid))
		}
		if row.AgentUuid.Valid {
			channels = append(channels, realtime.AgentChannel(uuid.UUID(row.AgentUuid.Bytes)))
		}
		for _, channel := range channels {
			for _, event := range events[row.OrganizationID] {
				if err := b.pub.Publish(ctx, channel, Event{Type: event}); err != nil {
					// The realtime server is away: polling takes over, the
					// rest would only wait for the same answer.
					b.log.Warn("desktop_live_publish_failed", "error", err)
					return
				}
			}
		}
	}
}

// Directory answers which office a computer belongs to (channel access).
type Directory struct{ Pool *pgxpool.Pool }

// AgentOrganization implements the auth module's AgentDirectory.
func (d Directory) AgentOrganization(ctx context.Context, agentUUID uuid.UUID) (uuid.UUID, bool, error) {
	var orgUUID uuid.UUID
	err := rls.System(ctx, d.Pool, "agents: office of a computer for channel access", func(ctx context.Context, tx pgx.Tx) error {
		var err error
		orgUUID, err = db.New(tx).GetDesktopAgentOrganization(ctx, agentUUID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	return orgUUID, err == nil, err
}
