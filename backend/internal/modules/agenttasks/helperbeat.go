package agenttasks

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// HelperOnlineWithin: a helper that polled for tasks within this window is
// working (Luca aktarım akışı tasarımı, 1 ve 6).
const HelperOnlineWithin = 60 // seconds

// helperBeat is the helper's part of the desktop heartbeat (`stats.helper`,
// the same object as HelperState): "Yardımcıyı aç" on, screen discovery
// open, waiting for the Luca sign-in; later desktops (design §6) may add
// the Edge window and the last error. Older desktops do not send it; every
// field is then its zero value (unknown).
type helperBeat struct {
	Enabled         *bool  `json:"enabled"`
	DiscoveryActive bool   `json:"discovery_active"`
	LoginWait       bool   `json:"login_wait"`
	MapPlaceholder  bool   `json:"map_placeholder"`
	BrowserOpen     *bool  `json:"browser_open"`
	LastError       string `json:"last_error"`
}

// helperBeatOf reads `stats.helper` of a heartbeat; anything else is the
// zero value.
func helperBeatOf(heartbeat []byte) helperBeat {
	var hb struct {
		Helper *helperBeat `json:"helper"`
	}
	if len(heartbeat) == 0 || json.Unmarshal(heartbeat, &hb) != nil || hb.Helper == nil {
		return helperBeat{}
	}
	h := *hb.Helper
	h.LastError = strings.TrimSpace(h.LastError)
	if utf8.RuneCountInString(h.LastError) > 200 {
		h.LastError = string([]rune(h.LastError)[:200])
	}
	return h
}
