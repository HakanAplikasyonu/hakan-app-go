package agenttasks

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

func TestHelperBeatOf(t *testing.T) {
	if h := helperBeatOf(nil); h.DiscoveryActive || h.BrowserOpen != nil || h.Enabled != nil {
		t.Fatalf("empty %+v", h)
	}
	h := helperBeatOf([]byte(`{"luca_map":{"version":"8"},"helper":{"enabled":true,"discovery_active":true,"login_wait":true,"browser_open":false,"last_error":"  pencere kapandı  "}}`))
	if !h.DiscoveryActive || !h.LoginWait || h.Enabled == nil || !*h.Enabled || h.BrowserOpen == nil || *h.BrowserOpen || h.LastError != "pencere kapandı" {
		t.Fatalf("beat %+v", h)
	}
}

func TestUntakenReason(t *testing.T) {
	now := time.Date(2026, 12, 2, 18, 0, 0, 0, time.UTC)
	seen := func(ago time.Duration, beat string) *db.GetHelperRunnerStateRow {
		return &db.GetHelperRunnerStateRow{HelperSeenAt: pgtype.Timestamptz{Time: now.Add(-ago), Valid: true}, LastHeartbeat: []byte(beat)}
	}
	cases := []struct {
		r    *db.GetHelperRunnerStateRow
		want string
	}{
		{nil, "aktarıcı bilgisayar yok"},
		{seen(26*time.Minute, `{}`), "yardımcı kapalı (son görülme 26 dk önce)"},
		{seen(3*time.Minute, `{"helper":{"browser_open":false}}`), "Edge penceresi kapandı"},
		{seen(10*time.Second, `{"helper":{"discovery_active":true}}`), "ekran tanıtma açık"},
		{seen(10*time.Second, `{"helper":{"login_wait":true}}`), "Luca girişi bekleniyor"},
		{&db.GetHelperRunnerStateRow{HelperSeenAt: pgtype.Timestamptz{Time: now, Valid: true}, Busy: 1}, "başka bir görevi sürdürüyor"},
		{seen(2*time.Minute, `{"helper":{"enabled":false}}`), "“Yardımcıyı aç” kapalı"},
		{seen(10*time.Second, `{"helper":{"map_placeholder":true}}`), "ekran haritası henüz tanıtılmadı"},
		{seen(5*time.Second, `{}`), "sebep bilinmiyor"},
	}
	for _, c := range cases {
		if got := untakenReason(c.r, now); !strings.Contains(got, c.want) || !strings.Contains(got, "Tekrar dene") {
			t.Errorf("reason %q, want %q", got, c.want)
		}
	}
}
