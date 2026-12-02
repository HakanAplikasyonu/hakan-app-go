package payroll

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/excelimport/parse"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// SGK hizmet listesi: bordrodan satır üretimi, eksik gün nedeni
// zorunluluğu, şifreli TCKN, maskeli liste, dosya ve logda tam TCKN
// olmaması. Yalnızca sahte TCKN kullanılır.
func TestSGKServiceListAgainstPostgres(t *testing.T) {
	installTestCipher(t)
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	d := testdb.Open(t)
	ctx := context.Background()
	tp := d.Taxpayer(t, "legal", "9000000017")
	org := d.Organization(t)
	eng := d.Engagement(t, org, tp)
	user := d.User(t)
	sc := engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp}
	svc := New(database.Ambient{Pool: d.Pool}, nil, "test-secret")

	file := "Adı Soyadı;TC Kimlik No;Gün;Brüt Ücret;SGK İşçi Payı;İşsizlik İşçi Payı;Net Ücret\n" +
		"Ayşe Yılmaz;" + fakeTCKN + ";30;30.000,00;4.200,00;300,00;25.500,00\n" +
		"Mehmet Kaya;" + fakeTCKN2 + ";20;20.000,00;2.800,00;200,00;17.000,00\n"
	if _, err := svc.Import(ctx, sc, user, "bordro.csv", []byte(file), ImportOptions{Period: "2026-10"}); err != nil {
		t.Fatal(err)
	}

	// Veritabanında yalnızca mühürlü değer: düz TCKN hiçbir yerde yok.
	var dump string
	if err := d.Pool.QueryRow(ctx, `SELECT COALESCE(string_agg(sealed::text, '|'), '') FROM employee_national_ids
		WHERE taxpayer_id = $1 AND sealed ? '$enc'`, tp).Scan(&dump); err != nil {
		t.Fatal(err)
	}
	if strings.Count(dump, `"$enc"`) != 2 || strings.Contains(dump, fakeTCKN) || strings.Contains(dump, fakeTCKN2) {
		t.Fatalf("sealed column %q", dump)
	}

	list, err := svc.ServiceList(ctx, tp, "2026-10")
	if err != nil {
		t.Fatal(err)
	}
	if !list.HasPayroll || len(list.Lines) != 2 || list.Ready || list.Errors != 1 {
		t.Fatalf("list %+v", list)
	}
	ayse, mehmet := list.Lines[0], list.Lines[1]
	if !ayse.NationalIDStored || ayse.DocumentType != "01" || ayse.IncentiveLaw != "00000" || ayse.PremiumDays != 30 ||
		ayse.PEK.StringFixed(2) != "30000.00" {
		t.Fatalf("ayşe %+v", ayse)
	}
	// Ekim 31 gün: 20 prim günü = 11 eksik gün (takvim günü - prim günü).
	if mehmet.MissingDays != 11 || codes(mehmet)[IssueSGKMissingDayReason] != SeverityError || mehmet.EmployeeUUID == nil {
		t.Fatalf("mehmet %+v", mehmet)
	}
	raw, _ := json.Marshal(list)
	if bytes.Contains(raw, []byte(fakeTCKN)) || bytes.Contains(raw, []byte(fakeTCKN2)) {
		t.Fatalf("list leaks a national id: %s", raw)
	}

	// Eksik gün nedeni yokken dosya üretilmez.
	_, err = svc.ExportServiceList(ctx, tp, "2026-10", "xlsx")
	var ie *ServiceIncompleteError
	if !errors.As(err, &ie) || !errors.Is(err, ErrServiceIncomplete) || len(ie.Findings) != 1 ||
		ie.Findings[0].Code != IssueSGKMissingDayReason || ie.Findings[0].Row != 2 {
		t.Fatalf("incomplete export: %v", err)
	}

	reason, occ := "01", "2411.01"
	line, err := svc.UpdateServiceEntry(ctx, tp, user, "2026-10", *mehmet.EmployeeUUID,
		ServiceEntryInput{MissingDayReason: &reason, OccupationCode: &occ})
	if err != nil {
		t.Fatal(err)
	}
	if line.MissingDayReason == nil || *line.MissingDayReason != "01" || len(line.Issues) != 0 {
		t.Fatalf("updated line %+v", line)
	}
	// Bordro yeniden yüklenince elle girilen bildirge alanları kalır.
	if _, err := svc.Import(ctx, sc, user, "bordro.csv", []byte(file), ImportOptions{Period: "2026-10"}); err != nil {
		t.Fatal(err)
	}
	if list, err = svc.ServiceList(ctx, tp, "2026-10"); err != nil || !list.Ready {
		t.Fatalf("after re-import ready=%v err=%v %+v", list.Ready, err, list.Lines)
	}

	// Dosya: tam TCKN yalnızca burada.
	f, err := svc.ExportServiceList(ctx, tp, "2026-10", "")
	if err != nil {
		t.Fatal(err)
	}
	_, sheets, err := parse.Read(f.Name, f.Data)
	if err != nil {
		t.Fatal(err)
	}
	rows := sheets[0].Rows
	if len(rows) != 3 || rows[0][1] != "TC Kimlik No" || rows[1][1] != fakeTCKN || rows[1][2] != "Ayşe" || rows[1][3] != "Yılmaz" ||
		rows[2][1] != fakeTCKN2 || rows[2][4] != "01" || rows[2][5] != "00000" || rows[2][6] != "20" ||
		rows[2][10] != "11" || rows[2][11] != "01" || rows[2][15] != "2411.01" {
		t.Fatalf("xlsx rows %q", rows)
	}
	c, err := svc.ExportServiceList(ctx, tp, "2026-10", "csv")
	if err != nil || !strings.Contains(string(c.Data), ";"+fakeTCKN2+";Mehmet;Kaya;01;00000;20;") || !strings.HasSuffix(c.Name, ".csv") {
		t.Fatalf("csv %v %q", err, c.Data)
	}
	if _, err := svc.ExportServiceList(ctx, tp, "2026-10", "pdf"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad format: %v", err)
	}
	if _, err := svc.ExportServiceList(ctx, tp, "2026-09", "csv"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no payroll: %v", err)
	}

	// TCKN silinince mühür de silinir; satır yeniden engellenir.
	empty := ""
	if _, err := svc.UpdateEmployee(ctx, tp, *list.Lines[0].EmployeeUUID, EmployeeInput{NationalID: &empty}); err != nil {
		t.Fatal(err)
	}
	if list, err = svc.ServiceList(ctx, tp, "2026-10"); err != nil || list.Lines[0].NationalIDStored || list.Ready {
		t.Fatalf("after clearing: %v %+v", err, list.Lines[0])
	}
	// Elle eklenen personelin TCKN'si de mühürlenir; bordroda olmayan
	// personelin hizmet satırı düzeltilemez.
	name, id := "Yeni Kişi", fakeTCKN
	emp, err := svc.CreateEmployee(ctx, tp, user, EmployeeInput{FullName: &name, NationalID: &id})
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := d.Pool.QueryRow(ctx, `SELECT count(*) FROM employee_national_ids WHERE taxpayer_id = $1`, tp).Scan(&n); err != nil || n != 2 {
		t.Fatalf("sealed rows %d %v", n, err)
	}
	if _, err := svc.UpdateServiceEntry(ctx, tp, user, "2026-10", emp.UUID, ServiceEntryInput{MissingDayReason: &reason}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("employee outside the payroll: %v", err)
	}
	bad := "99"
	if _, err := svc.UpdateServiceEntry(ctx, tp, user, "2026-10", *mehmet.EmployeeUUID, ServiceEntryInput{DocumentType: &bad}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad document type: %v", err)
	}

	if out := logs.String(); strings.Contains(out, fakeTCKN) || strings.Contains(out, fakeTCKN2) {
		t.Fatalf("a full national id reached the log:\n%s", out)
	}
}
