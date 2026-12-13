package jwt

import (
	"testing"
	"time"
)

func TestRefreshTTLForRemember(t *testing.T) {
	m, err := NewManager("test-secret-key-32-bytes-minimum!", time.Minute, 168*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	// Without a remember lifetime both sign-ins get the default.
	if got := m.RefreshTTLFor(true); got != 168*time.Hour {
		t.Fatalf("remember without config = %v, want default", got)
	}
	m.SetRefreshRememberTTL(0) // ignored
	m.SetRefreshRememberTTL(720 * time.Hour)
	if got := m.RefreshTTLFor(true); got != 720*time.Hour {
		t.Fatalf("remember = %v, want 720h", got)
	}
	if got := m.RefreshTTLFor(false); got != 168*time.Hour {
		t.Fatalf("not remembered = %v, want 168h", got)
	}
	if m.RefreshTTL() != 168*time.Hour {
		t.Fatalf("RefreshTTL changed: %v", m.RefreshTTL())
	}
}
