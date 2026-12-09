package entegrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/secrets"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// Bağlantıyı kaldırma: satır ve çalışma geçmişi kalır, kimlik kasadan
// silinir, bağlantı listede görünmez, senkron edilemez; aynı entegratör
// yeniden eklenebilir.
func TestConnectionRemove(t *testing.T) {
	ctx := context.Background()
	d := testdb.Open(t)
	org := d.Organization(t)
	tp := d.Taxpayer(t, "legal", ownVKN)
	d.Engagement(t, org, tp)
	kr, err := secrets.ParseKeyring("", "", "test-legacy-key-32-bytes-long!!!")
	if err != nil {
		t.Fatal(err)
	}
	vault := secrets.New(kr, secrets.NewPGStore(db.New(d.Pool)))
	svc := NewConnections(d.Pool, vault, func(context.Context, int64, uuid.UUID, string) error { return nil })
	q := db.New(d.Pool)

	c, err := svc.Create(ctx, tp, "izibiz", "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetCredentials(ctx, tp, c.UUID, map[string]string{"username": "fake-user", "password": "fake-pass"}); err != nil {
		t.Fatal(err)
	}
	row, _ := q.GetSourceConnection(ctx, db.GetSourceConnectionParams{TaxpayerID: tp, Uuid: c.UUID})
	ref := secrets.Ref(row.CredentialsRef.String)
	if _, err := q.StartSyncRun(ctx, db.StartSyncRunParams{TaxpayerID: tp, ConnectionID: row.ID, Kind: RunBackfill}); err != nil {
		t.Fatal(err)
	}

	// Another taxpayer cannot remove it.
	other := d.Taxpayer(t, "legal", "9000000017")
	if err := svc.Remove(ctx, other, c.UUID); !errors.Is(err, ErrConnectionNotFound) {
		t.Fatalf("other taxpayer: %v", err)
	}
	if err := svc.Remove(ctx, tp, c.UUID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Remove(ctx, tp, c.UUID); !errors.Is(err, ErrConnectionNotFound) {
		t.Fatalf("second remove: %v", err)
	}

	row, err = q.GetSourceConnection(ctx, db.GetSourceConnectionParams{TaxpayerID: tp, Uuid: c.UUID})
	if err != nil {
		t.Fatal(err)
	}
	if !row.RemovedAt.Valid || row.Status != "disabled" || row.CredentialsRef.Valid {
		t.Fatalf("removed row: removed=%v status=%s ref=%v", row.RemovedAt.Valid, row.Status, row.CredentialsRef.Valid)
	}
	var got Credentials
	if err := secrets.GetJSON(ctx, vault, CredentialsPurpose, ref, &got); err == nil {
		t.Fatal("credentials still in the vault")
	}
	var runs int
	if err := d.Pool.QueryRow(ctx, `SELECT count(*) FROM sync_runs WHERE connection_id = $1`, row.ID).Scan(&runs); err != nil || runs != 1 {
		t.Fatalf("history kept: %d %v", runs, err)
	}

	if list, err := svc.List(ctx, tp); err != nil || len(list) != 0 {
		t.Fatalf("list after remove: %d %v", len(list), err)
	}
	if _, err := svc.Get(ctx, tp, c.UUID); !errors.Is(err, ErrConnectionNotFound) {
		t.Fatalf("get after remove: %v", err)
	}
	if _, err := svc.Sync(ctx, tp, c.UUID); !errors.Is(err, ErrConnectionNotFound) {
		t.Fatalf("sync after remove: %v", err)
	}
	if _, err := svc.SetCredentials(ctx, tp, c.UUID, map[string]string{"username": "fake-user", "password": "fake-pass"}); !errors.Is(err, ErrConnectionNotFound) {
		t.Fatalf("credentials after remove: %v", err)
	}

	// Re-add after remove: a new connection to the same integrator.
	again, err := svc.Create(ctx, tp, "izibiz", "test")
	if err != nil {
		t.Fatalf("re-add: %v", err)
	}
	if again.UUID == c.UUID || again.State != "draft" || again.HasCredentials {
		t.Fatalf("re-added: %+v", again)
	}
	if list, _ := svc.List(ctx, tp); len(list) != 1 || list[0].UUID != again.UUID {
		t.Fatalf("list after re-add: %+v", list)
	}
	if _, err := svc.Create(ctx, tp, "izibiz", ""); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("duplicate after re-add: %v", err)
	}
}

// Kaldırılmış bağlantıyı zamanlayıcı (artımlı ve gece taraması) seçmez;
// kuyrukta kalmış bir çalışması bırakılır.
func TestScheduleSkipsRemoved(t *testing.T) {
	ctx := context.Background()
	e, _ := scheduledEnv(t)
	past := e.now.Add(-time.Minute)
	tp2 := e.d.Taxpayer(t, "legal", "4840847211")
	kept := e.addConnection(t, tp2, "entegrator_isnet", "active", "active", &past)
	gone := e.addConnection(t, e.tp, "entegrator_isnet", "active", "active", &past)

	conns := NewConnections(e.pool, nil, nil)
	if err := conns.Remove(ctx, e.tp, gone); err != nil {
		t.Fatal(err)
	}
	// A run finishing after the removal may still write a status: the
	// schedule must keep skipping the connection.
	row, _ := e.q.GetSourceConnection(ctx, db.GetSourceConnectionParams{TaxpayerID: e.tp, Uuid: gone})
	if _, err := e.q.SetSourceConnectionStatus(ctx, db.SetSourceConnectionStatusParams{TaxpayerID: e.tp, ID: row.ID, Status: "active"}); err != nil {
		t.Fatal(err)
	}

	var got []uuid.UUID
	collect := func(_ context.Context, _ int64, id uuid.UUID, _ string) error {
		got = append(got, id)
		return nil
	}
	if _, err := e.svc.EnqueueDue(ctx, collect); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.EnqueueNightly(ctx, collect); err != nil {
		t.Fatal(err)
	}
	sawKept := false
	for _, id := range got {
		if id == gone {
			t.Fatalf("removed connection scheduled: %v", got)
		}
		sawKept = sawKept || id == kept
	}
	if !sawKept {
		t.Fatalf("active connection not scheduled: %v", got)
	}

	if _, err := e.svc.Run(ctx, e.tp, gone, RunIncremental); !errors.Is(err, ErrRemoved) {
		t.Fatalf("run of removed: %v", err)
	}
	if err := e.svc.RunTask(ctx, e.tp, gone, RunIncremental); err != nil {
		t.Fatalf("queued run of removed must be dropped: %v", err)
	}
}
