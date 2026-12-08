package agenttasks

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

// Görev sürerken yardımcı yoklamaz; ön kontrol bunu "kapalı" diye değil
// "meşgul" diye söylemeli (#1080).
func TestHelperCheckBusyIsNotOffline(t *testing.T) {
	now := time.Date(2026, 12, 7, 13, 10, 0, 0, time.UTC)
	seen := pgtype.Timestamptz{Time: now.Add(-4 * time.Minute), Valid: true}

	busy := helperCheck(&db.GetHelperRunnerStateRow{HelperSeenAt: seen, Busy: 1}, now)
	if busy.Status != CheckError {
		t.Fatalf("status = %q, want error", busy.Status)
	}
	if busy.Action == ActionOpenHelper {
		t.Fatalf("busy helper must not ask to open HAKAN")
	}
	if !strings.Contains(busy.Message.TR, "başka bir aktarımı sürdürüyor") || strings.Contains(busy.Message.TR, "çalışmıyor") {
		t.Fatalf("message = %q", busy.Message.TR)
	}

	off := helperCheck(&db.GetHelperRunnerStateRow{HelperSeenAt: seen}, now)
	if off.Action != ActionOpenHelper || !strings.Contains(off.Message.TR, "çalışmıyor") {
		t.Fatalf("idle stale helper should read as not running: %+v", off)
	}
}
