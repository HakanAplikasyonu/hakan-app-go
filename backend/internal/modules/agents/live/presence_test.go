package live

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPresenceReportsAComputerOnceAfterItsChannelStaysEmpty(t *testing.T) {
	p := &presence{}
	a, b := uuid.New(), uuid.New()
	t0 := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)

	if got := p.observe(t0, []uuid.UUID{a, b}); len(got) != 0 {
		t.Fatalf("both here: %v", got)
	}
	// b disappears; a short gap (a reconnect) is not a drop.
	for _, s := range []int{10, 20} {
		if got := p.observe(t0.Add(time.Duration(s)*time.Second), []uuid.UUID{a}); len(got) != 0 {
			t.Fatalf("%d s: %v", s, got)
		}
	}
	got := p.observe(t0.Add(30*time.Second), []uuid.UUID{a})
	if len(got) != 1 || got[0].agent != b || !got[0].lastSeen.Equal(t0) {
		t.Fatalf("30 s: %+v", got)
	}
	// Reported once.
	if got := p.observe(t0.Add(35*time.Second), []uuid.UUID{a}); len(got) != 0 {
		t.Fatalf("again: %v", got)
	}
	// Back again, then gone: the drop counts from the last time it was here.
	p.observe(t0.Add(40*time.Second), []uuid.UUID{a, b})
	got = p.observe(t0.Add(70*time.Second), nil)
	if len(got) != 2 {
		t.Fatalf("both gone: %+v", got)
	}
	for _, d := range got {
		if want := t0.Add(40 * time.Second); !d.lastSeen.Equal(want) {
			t.Fatalf("%s last seen %v, want %v", d.agent, d.lastSeen, want)
		}
	}
}

func TestPresenceForgetsWhenCentrifugoDoesNotAnswer(t *testing.T) {
	p := &presence{}
	a := uuid.New()
	t0 := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	p.observe(t0, []uuid.UUID{a})
	p.forget()
	// Centrifugo answers again after a restart, before the app reconnected:
	// nothing is reported for a computer seen before the gap.
	if got := p.observe(t0.Add(time.Minute), nil); len(got) != 0 {
		t.Fatalf("after forget: %v", got)
	}
}
