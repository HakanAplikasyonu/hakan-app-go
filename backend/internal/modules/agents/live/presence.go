package live

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/realtime"
)

// Presence (#1034): a computer that crashed, went to sleep or lost its network
// stays "online" until the 30-minute sweep. Its realtime subscription to
// agent:{uuid} is gone much sooner, though: Centrifugo drops a dead
// connection within about half a minute. The listening process asks which
// agent channels have a subscriber and marks a computer offline when its
// channel has been empty for dropAfter and no heartbeat came since it was
// last seen. The desktop app sends a heartbeat right after its realtime
// connection drops, so a computer whose network still works (Centrifugo
// restarting, WebSocket blocked) is not marked. The status change itself
// reaches the office panel as desktop.agents_changed (migration 000277).
//
// A computer that never had a realtime connection is never marked here.

const (
	presenceEvery = 10 * time.Second
	// dropAfter is longer than the desktop app needs for its heartbeat after
	// a drop (up to 10 s spread and 5 s gap, desktop/sidecar/main.go), counted
	// from the last check that still saw the channel.
	dropAfter = 30 * time.Second
)

// ChannelLister answers which channels have subscribers (Centrifugo).
type ChannelLister interface {
	ActiveChannels(ctx context.Context, pattern string) ([]string, error)
}

// WithPresence turns on the presence check while this process listens.
func (b *Broadcaster) WithPresence(l ChannelLister) *Broadcaster {
	b.channels = l
	return b
}

// presence remembers when each computer's channel was last seen in use. It
// lives only while this process is the listener: a new listener starts empty
// and only misses drops until it has seen the computers once.
type presence struct {
	seen map[uuid.UUID]time.Time
}

type dropped struct {
	agent    uuid.UUID
	lastSeen time.Time
}

// observe records the computers present at now and returns those absent for
// at least dropAfter, with the last time they were present. A returned
// computer is forgotten: it is reported once per drop.
func (p *presence) observe(now time.Time, present []uuid.UUID) []dropped {
	if p.seen == nil {
		p.seen = map[uuid.UUID]time.Time{}
	}
	here := make(map[uuid.UUID]bool, len(present))
	for _, id := range present {
		here[id] = true
		p.seen[id] = now
	}
	var out []dropped
	for id, at := range p.seen {
		if here[id] || now.Sub(at) < dropAfter {
			continue
		}
		out = append(out, dropped{agent: id, lastSeen: at})
		delete(p.seen, id)
	}
	return out
}

// forget drops everything: without an answer from Centrifugo nothing is known
// about who left.
func (p *presence) forget() { clear(p.seen) }

func (b *Broadcaster) watchPresence(ctx context.Context) {
	p := &presence{}
	t := time.NewTicker(presenceEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			b.checkPresence(ctx, p)
		}
	}
}

func (b *Broadcaster) checkPresence(ctx context.Context, p *presence) {
	ctx, cancel := context.WithTimeout(ctx, publishTimeout)
	defer cancel()
	// The database clock, read before asking: a heartbeat that arrives after
	// the answer is always later than this moment.
	var now time.Time
	if err := b.pool.QueryRow(ctx, `SELECT now()`).Scan(&now); err != nil {
		b.log.Warn("desktop_presence_clock_failed", "error", err)
		return
	}
	channels, err := b.channels.ActiveChannels(ctx, realtime.AgentChannelPrefix+"*")
	if err != nil {
		p.forget()
		b.log.Warn("desktop_presence_channels_failed", "error", err)
		return
	}
	present := make([]uuid.UUID, 0, len(channels))
	for _, ch := range channels {
		if id, ok := realtime.ParseAgentChannel(ch); ok {
			present = append(present, id)
		}
	}
	gone := p.observe(now, present)
	if len(gone) == 0 {
		return
	}
	params := db.MarkDroppedDesktopAgentsOfflineParams{}
	for _, d := range gone {
		params.Uuids = append(params.Uuids, d.agent)
		params.DroppedAt = append(params.DroppedAt, pgtype.Timestamptz{Time: d.lastSeen, Valid: true})
	}
	var rows []db.MarkDroppedDesktopAgentsOfflineRow
	err = rls.System(ctx, b.pool, "agents: computers whose live connection dropped, across offices", func(ctx context.Context, tx pgx.Tx) error {
		var err error
		rows, err = db.New(tx).MarkDroppedDesktopAgentsOffline(ctx, params)
		return err
	})
	if err != nil {
		b.log.Warn("desktop_presence_mark_failed", "error", err)
		return
	}
	for _, r := range rows {
		b.log.Info("desktop_agent_dropped", "organization_id", r.OrganizationID, "agent", r.Uuid)
	}
}
