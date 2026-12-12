package ledgers

import (
	"bytes"
	"context"
	"io"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

type memStore struct {
	mu   sync.Mutex
	objs map[string][]byte
}

func (m *memStore) Upload(_ context.Context, f storage.File, key string) error {
	b, err := io.ReadAll(f.Body)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objs[key] = b
	return nil
}

func (m *memStore) Download(_ context.Context, key string) (io.ReadCloser, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.objs[key]
	if !ok {
		return nil, 0, io.ErrUnexpectedEOF
	}
	return io.NopCloser(bytes.NewReader(b)), int64(len(b)), nil
}

func (m *memStore) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objs, key)
	return nil
}

func edefterFile(entriesType, period, vkn string, berat bool) []byte {
	root := "defter"
	if berat {
		root = "berat"
	}
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<edefter:` + root + ` xmlns:edefter="http://www.edefter.gov.tr" xmlns:gl-cor="http://www.xbrl.org/int/gl/cor/2006-10-25" xmlns:gl-bus="http://www.xbrl.org/int/gl/bus/2006-10-25">
 <gl-cor:accountingEntries>
  <gl-cor:documentInfo>
   <gl-cor:entriesType>` + entriesType + `</gl-cor:entriesType>
   <gl-cor:periodCoveredStart>` + period + `-01</gl-cor:periodCoveredStart>
  </gl-cor:documentInfo>
  <gl-cor:entityInformation><gl-bus:organizationIdentifiers>
   <gl-bus:organizationIdentifier>` + vkn + `</gl-bus:organizationIdentifier>
  </gl-bus:organizationIdentifiers></gl-cor:entityInformation>
  <gl-cor:entryHeader><gl-cor:entryDetail><gl-cor:account><gl-cor:accountMainID>100</gl-cor:accountMainID></gl-cor:account>
   <gl-cor:amount>10</gl-cor:amount><gl-cor:debitCreditCode>D</gl-cor:debitCreditCode></gl-cor:entryDetail></gl-cor:entryHeader>
 </gl-cor:accountingEntries>
</edefter:` + root + `>`)
}

// TestEDefterDB (#1167): an integrator export (ZIP) is kept file by file,
// a file of another taxpayer is refused, the same files again are replayed;
// the period grid, the office page, the office's deadline day, the year's
// ZIP and the berat warnings (opened after the deadline, closed when the
// deadline moves) follow. Runs in the row level security bypass, as the
// worker; the API path is covered by the httpserver sweeps.
func TestEDefterDB(t *testing.T) {
	d := testdb.Open(t)
	ctx := context.Background()
	org := d.Organization(t)
	const vkn = "9000030301"
	tp := d.Taxpayer(t, "legal", vkn)
	eng := d.Engagement(t, org, tp)
	user := d.User(t)
	now := time.Date(2026, 8, 20, 9, 0, 0, 0, time.UTC)
	started := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	sub := Subject{OrganizationID: org, EngagementID: eng, TaxpayerID: tp, StartedAt: started}
	store := &memStore{objs: map[string][]byte{}}

	var tx pgx.Tx
	run := func(fn func(ctx context.Context)) {
		t.Helper()
		if err := rls.System(ctx, d.Pool, "test: e-defter", func(ctx context.Context, x pgx.Tx) error {
			tx = x
			if _, err := tx.Exec(ctx, `UPDATE engagements SET started_at = $1 WHERE id = $2`, started, eng); err != nil {
				return err
			}
			fn(ctx)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	q := database.NewQueries(d.Pool)
	svc := New(q, store, nil).WithClock(func() time.Time { return now })
	chk := NewChecker(svc, q, engine.New(repository.NewWarnings(q), repository.NewConfig(q)).WithClock(func() time.Time { return now }))
	svc.WithWarnings(chk)

	openWarnings := func(ctx context.Context) []string {
		t.Helper()
		rows, err := tx.Query(ctx, `SELECT period FROM data_warnings
			WHERE organization_id = $1 AND engagement_id = $2 AND code = 'EDEFTER_BERAT_MISSING' AND status = 'open'
			ORDER BY period`, org, eng)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var p string
			if err := rows.Scan(&p); err != nil {
				t.Fatal(err)
			}
			out = append(out, p)
		}
		return out
	}

	export := zipOf(t, map[string][]byte{
		vkn + "-202601-Y-000001.xml":           edefterFile("journal", "2026-01", vkn, false),
		"GIB-" + vkn + "-202601-YB-000001.xml": edefterFile("journal", "2026-01", vkn, true),
		"GIB-" + vkn + "-202601-KB-000001.xml": edefterFile("ledger", "2026-01", vkn, true),
		vkn + "-202602-Y-000001.xml":           edefterFile("journal", "2026-02", vkn, false),
		"baska.xml":                            edefterFile("journal", "2026-02", "9000030399", false),
	})

	run(func(ctx context.Context) {
		res, err := svc.Import(ctx, sub, ImportInput{Files: []NamedFile{{Name: "export.zip", Data: export}}, UserID: user})
		if err != nil {
			t.Fatal(err)
		}
		if res.Created != 4 || res.Rejected != 1 || res.Replayed != 0 {
			t.Fatalf("import: %+v", res)
		}
		for _, f := range res.Files {
			if f.FileName == "baska.xml" && f.Reason != ReasonVKNMismatch {
				t.Errorf("other taxpayer: %+v", f)
			}
		}
		again, err := svc.Import(ctx, sub, ImportInput{Files: []NamedFile{{Name: "export.zip", Data: export}}, UserID: user})
		if err != nil || again.Replayed != 4 || again.Created != 0 {
			t.Fatalf("again: %+v %v", again, err)
		}

		view, err := svc.EDefter(ctx, sub, 2026)
		if err != nil {
			t.Fatal(err)
		}
		if len(view.Periods) != 12 || view.TaxpayerKind != "legal" || view.RetentionYears != 10 {
			t.Fatalf("view: %+v", view)
		}
		jan, feb := view.Periods[0], view.Periods[1]
		if jan.Status != EDefterComplete || !jan.YevmiyeBerat || !jan.KebirBerat || jan.Kebir {
			t.Errorf("january: %+v", jan)
		}
		if feb.Status != EDefterOverdue || feb.DueDate != "2026-06-15" {
			t.Errorf("february: %+v", feb)
		}
		// The import refreshed the warnings: February, March, April are past
		// their deadline (14 August for April).
		if got := strings.Join(openWarnings(ctx), ","); got != "2026-02,2026-03,2026-04" {
			t.Errorf("warnings = %s", got)
		}

		// GİB extended March: the office's day closes its warning.
		if _, err := svc.SetDeadline(ctx, org, "2026-03", "2026-09-30", "GİB uzattı", user); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.SetDeadline(ctx, org, "2026-03", "2026-02-01", "", user); err == nil {
			t.Error("a day before the period accepted")
		}
		if _, err := chk.Check(ctx, engine.Subject{OrganizationID: org, EngagementID: eng, TaxpayerID: tp}, started); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(openWarnings(ctx), ","); got != "2026-02,2026-04" {
			t.Errorf("warnings after the extension = %s", got)
		}

		office, err := svc.OfficeEDefter(ctx, OfficeFilter{OrganizationID: org, AllEngagements: true, Year: 2026})
		if err != nil {
			t.Fatal(err)
		}
		if len(office.Items) != 1 || office.Overdue != 1 || len(office.Overrides) != 1 {
			t.Fatalf("office: %+v", office)
		}
		row := office.Items[0]
		if row.Complete != 1 || row.Overdue != 2 || row.Incomplete != 6 || row.NextDue == nil || *row.NextDue != "2026-09-14" {
			t.Errorf("office row: %+v next %v", row, row.NextDue)
		}
		// An unassigned member sees nothing.
		mine, err := svc.OfficeEDefter(ctx, OfficeFilter{OrganizationID: org, UserID: user, Year: 2026})
		if err != nil || len(mine.Items) != 0 {
			t.Fatalf("assigned only: %+v %v", mine, err)
		}

		files, err := svc.Archive(ctx, sub, 2026)
		if err != nil || len(files) != 4 {
			t.Fatalf("archive: %+v %v", files, err)
		}
		var names []string
		for _, f := range files {
			names = append(names, f.Name)
		}
		sort.Strings(names)
		if !strings.HasPrefix(names[0], "2026-01/berat/") || !strings.HasPrefix(names[3], "2026-02/yevmiye/") {
			t.Errorf("archive names: %v", names)
		}
		var buf bytes.Buffer
		if err := svc.WriteArchive(ctx, &buf, files); err != nil || buf.Len() == 0 {
			t.Fatalf("zip: %v", err)
		}
		if _, err := svc.Archive(ctx, sub, 2025); err != ErrNotFound {
			t.Errorf("empty year: %v", err)
		}

		yes := true
		if _, err := svc.SaveSettings(ctx, sub, Settings{PeriodKind: PeriodMonthly, EDefter: &yes}, user); err != nil {
			t.Fatal(err)
		}
		list, err := svc.List(ctx, sub)
		if err != nil || !list.EDefter || list.FetchAvailable {
			t.Fatalf("list: %+v %v", list.EDefter, err)
		}
		if _, err := chk.Sweep(ctx); err != nil {
			t.Fatal(err)
		}
	})
}
