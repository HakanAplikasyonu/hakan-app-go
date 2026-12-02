package sgknotices

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// TestNoticesDB: notices are recorded with their last day, validated
// (kind, exit code, dates), marked as filed; the warnings follow (due soon,
// late, exit on the payroll without a notice) and close once the notice is
// filed or recorded; the cross-office sweep does the same. Everything runs
// in the row level security bypass, as in the worker; the API path is
// covered by the httpserver sweeps.
func TestNoticesDB(t *testing.T) {
	d := testdb.Open(t)
	ctx := context.Background()
	org := d.Organization(t)
	tp := d.Taxpayer(t, "legal", "9000026801")
	eng := d.Engagement(t, org, tp)
	sc := engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp}
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	sys := func(fn func(ctx context.Context, tx pgx.Tx) error) {
		t.Helper()
		if err := rls.System(ctx, d.Pool, "test: sgk notices", fn); err != nil {
			t.Fatal(err)
		}
	}
	employee := func(name, hire, exit string) (id int64, uid string) {
		t.Helper()
		sys(func(ctx context.Context, tx pgx.Tx) error {
			return tx.QueryRow(ctx, `
				INSERT INTO employees (taxpayer_id, full_name, national_id_masked, national_id_digest, hire_date, exit_date)
				VALUES ($1, $2, '100******46', md5($2) || md5($2), NULLIF($3, '')::date, NULLIF($4, '')::date)
				RETURNING id, uuid::text`, tp, name, hire, exit).Scan(&id, &uid)
		})
		return id, uid
	}
	_, ayse := employee("Ayşe Demir", "2026-12-04", "")
	_, can := employee("Can Öz", "2024-03-01", "2026-11-20")
	_, deniz := employee("Deniz Ak", "2025-01-15", "2026-11-28")

	newService := func() *Service {
		q := database.NewQueries(d.Pool)
		chk := NewChecker(q, engine.New(repository.NewWarnings(q), repository.NewConfig(q))).WithClock(clock)
		return New(database.Ambient{Pool: d.Pool}).WithWarnings(chk).WithClock(clock)
	}
	str := func(s string) *string { return &s }
	open := func() map[string]string {
		t.Helper()
		out := map[string]string{}
		sys(func(ctx context.Context, tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `
				SELECT entity_type || ':' || COALESCE(params->>'employee', ''), code FROM data_warnings
				WHERE engagement_id = $1 AND producer = $2 AND status = 'open'`, eng, Producer)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var k, c string
				if err := rows.Scan(&k, &c); err != nil {
					return err
				}
				out[k] = c
			}
			return rows.Err()
		})
		return out
	}

	var hire, exit Notice
	sys(func(ctx context.Context, _ pgx.Tx) error {
		svc := newService()
		var err error
		// İşe giriş: tarih personel kartından, son gün bir gün önce.
		hire, err = svc.Create(ctx, sc, 0, Input{EmployeeUUID: &ayse, Kind: str(KindHire)})
		if err != nil {
			return err
		}
		// İşten çıkış: kod zorunlu ve katalogda olmalı.
		if _, err := svc.Create(ctx, sc, 0, Input{EmployeeUUID: &can, Kind: str(KindExit)}); !errors.Is(err, ErrInvalid) {
			t.Errorf("exit without code: %v", err)
		}
		if _, err := svc.Create(ctx, sc, 0, Input{EmployeeUUID: &can, Kind: str(KindExit), ExitCode: str("06")}); !errors.Is(err, ErrInvalid) {
			t.Errorf("exit code 06: %v", err)
		}
		if _, err := svc.Create(ctx, sc, 0, Input{EmployeeUUID: &can, Kind: str(KindExit), ExitCode: str("03"), EventDate: str("2024-01-01")}); !errors.Is(err, ErrInvalid) {
			t.Errorf("exit before hire: %v", err)
		}
		if _, err := svc.Create(ctx, sc, 0, Input{EmployeeUUID: &ayse, Kind: str(KindHire), ExitCode: str("03")}); !errors.Is(err, ErrInvalid) {
			t.Errorf("hire with exit code: %v", err)
		}
		if _, err := svc.Create(ctx, sc, 0, Input{EmployeeUUID: &ayse, Kind: str("transfer")}); !errors.Is(err, ErrInvalid) {
			t.Errorf("unknown kind: %v", err)
		}
		if _, err := svc.Create(ctx, sc, 0, Input{EmployeeUUID: str("00000000-0000-0000-0000-000000000000"), Kind: str(KindHire), EventDate: str("2026-12-10")}); !errors.Is(err, ErrEmployeeNotFound) {
			t.Errorf("unknown employee: %v", err)
		}
		exit, err = svc.Create(ctx, sc, 0, Input{EmployeeUUID: &can, Kind: str(KindExit), ExitCode: str("03"), Note: str("İstifa dilekçesi arşivde")})
		if err != nil {
			return err
		}
		return nil
	})
	// The same exit twice is a conflict (in its own transaction: the unique
	// violation aborts it).
	if err := rls.System(ctx, d.Pool, "test: sgk notices", func(ctx context.Context, _ pgx.Tx) error {
		_, err := newService().Create(ctx, sc, 0, Input{EmployeeUUID: &can, Kind: str(KindExit), ExitCode: str("04")})
		return err
	}); !errors.Is(err, ErrDuplicate) {
		t.Errorf("same exit twice: %v", err)
	}
	if hire.EventDate != "2026-12-04" || hire.DueDate != "2026-12-03" || hire.Status != StatusDueSoon || *hire.HireRule != HireStandard ||
		hire.ExitCode != nil || hire.NationalIDMasked == nil || *hire.NationalIDMasked != "100******46" {
		t.Fatalf("hire notice %+v", hire)
	}
	if exit.EventDate != "2026-11-20" || exit.DueDate != "2026-11-30" || exit.Status != StatusOverdue || *exit.DaysLeft != -2 ||
		*exit.ExitCode != "03" || exit.ExitCodeName == nil || exit.HireRule != nil {
		t.Fatalf("exit notice %+v", exit)
	}
	// Due soon, late, and Deniz's payroll exit without a notice.
	want := map[string]string{
		"sgk_notice:Ayşe Demir": CodeDueSoon,
		"sgk_notice:Can Öz":     CodeOverdue,
		"employee:Deniz Ak":     CodeExitMissing,
	}
	if got := open(); len(got) != len(want) || got["sgk_notice:Ayşe Demir"] != CodeDueSoon ||
		got["sgk_notice:Can Öz"] != CodeOverdue || got["employee:Deniz Ak"] != CodeExitMissing {
		t.Fatalf("open warnings %v, want %v", got, want)
	}

	var page Page
	sys(func(ctx context.Context, _ pgx.Tx) error {
		svc := newService()
		var err error
		page, err = svc.List(ctx, tp, Filter{Limit: 50})
		if err != nil {
			return err
		}
		if len(page.MissingExits) != 1 || page.MissingExits[0].EmployeeUUID.String() != deniz ||
			page.MissingExits[0].DueDate != "2026-12-08" || page.MissingExits[0].Status != StatusPending {
			t.Errorf("missing exits %+v", page.MissingExits)
		}
		// "Bildirge verildi": gelecek tarih olmaz.
		if _, err := svc.Update(ctx, sc, exit.UUID, Input{FiledAt: str("2026-12-03")}); !errors.Is(err, ErrInvalid) {
			t.Errorf("filed in the future: %v", err)
		}
		if _, err := svc.Update(ctx, sc, exit.UUID, Input{Kind: str(KindHire)}); !errors.Is(err, ErrInvalid) {
			t.Errorf("kind change: %v", err)
		}
		exit, err = svc.Update(ctx, sc, exit.UUID, Input{FiledAt: str("2026-12-01")})
		if err != nil {
			return err
		}
		hire, err = svc.Update(ctx, sc, hire.UUID, Input{FiledAt: str("2026-12-02"), HireRule: str(HireSameDay)})
		if err != nil {
			return err
		}
		// Deniz's exit gets its record.
		if _, err := svc.Create(ctx, sc, 0, Input{EmployeeUUID: &deniz, Kind: str(KindExit), ExitCode: str("05")}); err != nil {
			return err
		}
		return nil
	})
	if page.Total != 2 || len(page.Items) != 2 || page.Items[0].Kind == "" {
		t.Fatalf("page %+v", page)
	}
	if exit.Status != StatusFiledLate || exit.FiledAt == nil || *exit.FiledAt != "2026-12-01" || exit.DaysLeft != nil {
		t.Fatalf("filed late %+v", exit)
	}
	if hire.Status != StatusFiled || hire.DueDate != "2026-12-04" {
		t.Fatalf("filed on time (same_day rule) %+v", hire)
	}
	if got := open(); len(got) != 0 {
		t.Fatalf("warnings still open after filing: %v", got)
	}

	// A new exit on the payroll: the sweep (across offices) opens the
	// warning, and closes it when the exit date is removed.
	sys(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE employees SET exit_date = '2026-12-10' WHERE taxpayer_id = $1 AND full_name = 'Ayşe Demir'`, tp)
		return err
	})
	sweep := func() int {
		t.Helper()
		var n int
		sys(func(ctx context.Context, _ pgx.Tx) error {
			q := database.NewQueries(d.Pool)
			var err error
			n, err = NewChecker(q, engine.New(repository.NewWarnings(q), repository.NewConfig(q))).WithClock(clock).Sweep(ctx)
			return err
		})
		return n
	}
	if n := sweep(); n != 1 {
		t.Fatalf("sweep opened %d warnings, want 1", n)
	}
	if got := open(); got["employee:Ayşe Demir"] != CodeExitMissing || len(got) != 1 {
		t.Fatalf("after sweep %v", got)
	}
	sys(func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE employees SET exit_date = NULL WHERE taxpayer_id = $1 AND full_name = 'Ayşe Demir'`, tp)
		return err
	})
	if n := sweep(); n != 0 {
		t.Fatalf("second sweep opened %d", n)
	}
	if got := open(); len(got) != 0 {
		t.Fatalf("warning not closed after the exit date was removed: %v", got)
	}
}
