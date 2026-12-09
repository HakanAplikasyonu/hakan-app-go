package webservice_test

import (
	"context"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking/webservice"
)

// TestRemove: the office cancels a bank connection. The movements already
// fetched stay, the credentials leave the vault, the connection is no
// longer listed or synced, and the same bank can be connected again.
func TestRemove(t *testing.T) {
	svc, _, d, tp, now := setup(t, "9000000017")
	ctx := context.Background()
	c, err := svc.Create(ctx, tp, "vakifbank", "test", []string{"TR59 0001 5001 5800 7301 2345 67"})
	if err != nil {
		t.Fatal(err)
	}
	c, err = svc.SetCredentials(ctx, tp, c.UUID, map[string]string{"customer_no": "000000", "username": "fake_ws", "password": "fake-pass"})
	if err != nil || c.SetupState != "active" {
		t.Fatalf("verified: %+v %v", c, err)
	}
	day := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	if res, err := svc.Sync(ctx, tp, c.UUID, day, day); err != nil || res.Inserted == 0 {
		t.Fatalf("sync: %+v %v", res, err)
	}
	var ref string
	if err := d.Pool.QueryRow(ctx, `SELECT credentials_ref FROM source_connections WHERE uuid = $1`, c.UUID).Scan(&ref); err != nil {
		t.Fatal(err)
	}

	if err := svc.Remove(ctx, tp+1000000, c.UUID); err != webservice.ErrNotFound {
		t.Fatalf("other taxpayer: %v", err)
	}
	if err := svc.Remove(ctx, tp, c.UUID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Remove(ctx, tp, c.UUID); err != webservice.ErrNotFound {
		t.Fatalf("second remove: %v", err)
	}

	var status string
	var removed, hasRef bool
	if err := d.Pool.QueryRow(ctx, `SELECT status, removed_at IS NOT NULL, credentials_ref IS NOT NULL FROM source_connections WHERE uuid = $1`,
		c.UUID).Scan(&status, &removed, &hasRef); err != nil {
		t.Fatal(err)
	}
	if status != "disabled" || !removed || hasRef {
		t.Fatalf("removed row: status=%s removed=%v ref=%v", status, removed, hasRef)
	}
	var secretsLeft, movements int
	_ = d.Pool.QueryRow(ctx, `SELECT count(*) FROM secret_records WHERE 'vault:' || uuid::text = $1`, ref).Scan(&secretsLeft)
	if secretsLeft != 0 {
		t.Fatalf("credentials still in the vault: %d", secretsLeft)
	}
	_ = d.Pool.QueryRow(ctx, `SELECT count(*) FROM bank_transactions WHERE taxpayer_id = $1`, tp).Scan(&movements)
	if movements == 0 {
		t.Fatal("fetched movements were dropped")
	}

	if list, err := svc.List(ctx, tp); err != nil || len(list) != 0 {
		t.Fatalf("list after remove: %d %v", len(list), err)
	}
	if _, err := svc.Get(ctx, tp, c.UUID); err != webservice.ErrNotFound {
		t.Fatalf("get after remove: %v", err)
	}
	*now = now.Add(webservice.SyncThrottle)
	if _, err := svc.Sync(ctx, tp, c.UUID, day, day); err != webservice.ErrNotFound {
		t.Fatalf("sync after remove: %v", err)
	}

	// Re-add after remove.
	again, err := svc.Create(ctx, tp, "vakifbank", "test", nil)
	if err != nil {
		t.Fatalf("re-add: %v", err)
	}
	if list, _ := svc.List(ctx, tp); len(list) != 1 || list[0].UUID != again.UUID || again.HasCredentials {
		t.Fatalf("list after re-add: %+v", list)
	}
}
