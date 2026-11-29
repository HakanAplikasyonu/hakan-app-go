package entegrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/furkanmeclis/go-ubltr/provider"
	"github.com/furkanmeclis/go-ubltr/provider/providertest"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
)

// warnings counts the taxpayer's completeness warnings of code in status.
func (e *env) warnings(t *testing.T, code, status string) int {
	t.Helper()
	return e.count(t, `SELECT count(*) FROM data_warnings WHERE taxpayer_id = $1 AND producer = 'sync_engine'
		AND entity_type = 'entegrator_document' AND code = $2 AND status = $3`, code, status)
}

// deliverBroken lists a document at the integrator whose UBL cannot be read
// and returns its ETTN, header and the good XML to deliver later.
func deliverBroken(t *testing.T, f *providertest.Fake, n int, created time.Time) (string, provider.DocumentInfo, []byte) {
	t.Helper()
	xml, ettn := invoiceXML(t, n, true, "")
	info := provider.DocumentInfo{Kind: provider.EInvoice, UUID: strings.ToUpper(ettn), ID: fmt.Sprintf("TST2026%09d", n),
		Status: provider.StatusReceived, IssueDate: "2026-11-02", CreatedAt: created,
		SenderVKN: "4840847211", SenderName: "Tedarikçi Ticaret A.Ş.", Payable: "1180.00", Currency: "TRY"}
	f.Deliver(info, []byte("bu bir fatura değil"))
	return ettn, info, xml
}

func runN(t *testing.T, svc *Service, tp int64, conn db.SourceConnection, n int) {
	t.Helper()
	for range n {
		if _, err := svc.Run(context.Background(), tp, conn.Uuid, RunIncremental); err != nil {
			t.Fatal(err)
		}
	}
}

// Kabul (#780): entegratörde listelenip UBL'i inmeyen belge deneme hakkı
// bitince UBL_MISSING uyarısı açar ve dönem özetinde "eksik" görünür;
// "yeniden dene" sonrası fatura inince uyarı kendiliğinden kapanır.
func TestUBLMissingWarningOpensAndCloses(t *testing.T) {
	ctx := context.Background()
	e := setup(t, Config{})
	created := mustTime(t, "2026-11-14T09:00:00+03:00")
	e.deliver(t, 1, "TEMELFATURA", provider.StatusReceived, created)
	bad, info, goodXML := deliverBroken(t, e.fake, 2, created.Add(time.Hour))

	runN(t, e.svc, e.tp, e.conn, defaultUBLAttempts-1)
	if d := e.doc(t, bad, "incoming"); d.UblStatus != "failed" || int(d.UblAttempts) != defaultUBLAttempts-1 {
		t.Fatalf("document %+v", d)
	}
	if n := e.warnings(t, CodeUBLMissing, "open"); n != 0 {
		t.Fatalf("warning before the attempts ran out: %d", n)
	}
	conns := NewConnections(e.pool, nil, nil).WithClock(func() time.Time { return e.now })
	sum, err := conns.Completeness(ctx, e.tp, e.conn.Uuid, "")
	if err != nil {
		t.Fatal(err)
	}
	if sum.Period != "2026-11" || sum.Listed != 2 || sum.InPanel != 1 || sum.Missing != 0 || sum.Pending != 1 {
		t.Fatalf("summary while retrying %+v", sum.CompletenessMonth)
	}

	runN(t, e.svc, e.tp, e.conn, 1)
	if n := e.warnings(t, CodeUBLMissing, "open"); n != 1 {
		t.Fatalf("open UBL_MISSING = %d, want 1", n)
	}
	var period string
	var entity int64
	if err := e.pool.QueryRow(ctx, `SELECT period, entity_id FROM data_warnings WHERE taxpayer_id = $1 AND code = 'UBL_MISSING'`, e.tp).Scan(&period, &entity); err != nil {
		t.Fatal(err)
	}
	if d := e.doc(t, bad, "incoming"); period != "2026-11" || entity != d.ID {
		t.Fatalf("warning period %s entity %d, document %d", period, entity, d.ID)
	}

	sum, err = conns.Completeness(ctx, e.tp, e.conn.Uuid, "2026-11")
	if err != nil {
		t.Fatal(err)
	}
	if sum.Listed != 2 || sum.InPanel != 1 || sum.Missing != 1 || sum.Pending != 0 || len(sum.Items) != 1 {
		t.Fatalf("summary %+v items %d", sum.CompletenessMonth, len(sum.Items))
	}
	it := sum.Items[0]
	if it.ETTN != bad || it.State != "missing" || it.Reason == nil || *it.Reason != "payload_unknown" || it.InPanel {
		t.Fatalf("item %+v", it)
	}
	if it.CounterpartyTaxID == nil || *it.CounterpartyTaxID != "4840847211" || it.Amount == nil || *it.Amount != "1180.00" || it.IssueDate == nil || *it.IssueDate != "2026-11-02" {
		t.Fatalf("item header %+v", it)
	}
	if len(sum.Months) != 1 || sum.Months[0].Missing != 1 {
		t.Fatalf("months %+v", sum.Months)
	}

	// The integrator gives the file now; the exhausted document waits for
	// "yeniden dene".
	e.fake.Deliver(info, goodXML)
	runN(t, e.svc, e.tp, e.conn, 1)
	if n := e.warnings(t, CodeUBLMissing, "open"); n != 1 {
		t.Fatalf("exhausted document retried without the button: open = %d", n)
	}
	res, err := conns.RetryMissing(ctx, e.tp, e.conn.Uuid, "2026-11")
	if err != nil {
		t.Fatal(err)
	}
	if res.Reset != 1 || res.Queued {
		t.Fatalf("retry %+v", res)
	}
	runN(t, e.svc, e.tp, e.conn, 1)
	if d := e.doc(t, bad, "incoming"); d.UblStatus != "ok" || !d.InvoiceID.Valid {
		t.Fatalf("document after retry %+v", d)
	}
	if n := e.warnings(t, CodeUBLMissing, "open"); n != 0 {
		t.Fatalf("open UBL_MISSING after the invoice came in = %d", n)
	}
	if n := e.warnings(t, CodeUBLMissing, "auto_resolved"); n != 1 {
		t.Fatalf("auto-resolved UBL_MISSING = %d", n)
	}
	sum, err = conns.Completeness(ctx, e.tp, e.conn.Uuid, "2026-11")
	if err != nil {
		t.Fatal(err)
	}
	if sum.Listed != 2 || sum.InPanel != 2 || sum.Missing != 0 || len(sum.Items) != 0 {
		t.Fatalf("summary after retry %+v items %d", sum.CompletenessMonth, len(sum.Items))
	}

	if _, err := conns.Completeness(ctx, e.tp, e.conn.Uuid, "2026-13"); !errors.Is(err, ErrBadPeriod) {
		t.Fatalf("bad period err = %v", err)
	}
}

// Çoklu entegratör ve mükellef: uyarı ve dönem özeti bağlantıya ve
// mükellefe göre ayrılır.
func TestCompletenessSeparatesConnectionsAndTaxpayers(t *testing.T) {
	ctx := context.Background()
	e := setup(t, Config{})
	created := mustTime(t, "2026-11-14T09:00:00+03:00")
	bad, _, _ := deliverBroken(t, e.fake, 1, created)

	// A second integrator of the same taxpayer: everything comes in.
	conn2, err := e.q.CreateSourceConnection(ctx, db.CreateSourceConnectionParams{
		TaxpayerID: e.tp, SourceSystem: "entegrator_fake2", SetupState: "active", Meta: []byte(`{}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	fake2 := providertest.NewFake()
	fake2.SetClock(func() time.Time { return created })
	xml, good := invoiceXML(t, 2, true, "")
	fake2.Deliver(provider.DocumentInfo{Kind: provider.EInvoice, UUID: strings.ToUpper(good), ID: "TST2026000000002",
		Status: provider.StatusReceived, IssueDate: "2026-11-03", CreatedAt: created}, xml)

	// Another office's taxpayer with an unreadable document.
	org2 := e.d.Organization(t)
	tp2 := e.d.Taxpayer(t, "legal", "4840847211")
	e.d.Engagement(t, org2, tp2)
	conn3, err := e.q.CreateSourceConnection(ctx, db.CreateSourceConnectionParams{
		TaxpayerID: tp2, SourceSystem: "entegrator_fake", SetupState: "active", Meta: []byte(`{}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	fake3 := providertest.NewFake()
	fake3.SetClock(func() time.Time { return created })
	other, _, _ := deliverBroken(t, fake3, 3, created)

	spies := map[int64]*spy{e.conn.ID: e.spy, conn2.ID: {Fake: fake2}, conn3.ID: {Fake: fake3}}
	svc := New(e.pool, nil, storage.NewMemory(), Config{RequestGap: -1}, nil).
		WithOpener(func(_ context.Context, c db.SourceConnection, _ string) (*Client, error) {
			s, ok := spies[c.ID]
			if !ok {
				return nil, errors.New("unexpected connection")
			}
			return Wrap(s), nil
		}).
		WithClock(func() time.Time { return e.now })
	runN(t, svc, e.tp, e.conn, defaultUBLAttempts)
	runN(t, svc, e.tp, conn2, defaultUBLAttempts)
	runN(t, svc, tp2, conn3, defaultUBLAttempts)

	var docTP, docOther int64
	if err := e.pool.QueryRow(ctx, `SELECT d.id FROM data_warnings w JOIN entegrator_documents d ON d.id = w.entity_id
		WHERE w.taxpayer_id = $1 AND w.code = 'UBL_MISSING' AND w.status = 'open'`, e.tp).Scan(&docTP); err != nil {
		t.Fatalf("taxpayer warning: %v", err)
	}
	if d := e.doc(t, bad, "incoming"); d.ID != docTP {
		t.Fatalf("warning on document %d, want %d", docTP, d.ID)
	}
	if n := e.warnings(t, CodeUBLMissing, "open"); n != 1 {
		t.Fatalf("taxpayer open UBL_MISSING = %d, want 1 (second integrator complete)", n)
	}
	if err := e.pool.QueryRow(ctx, `SELECT w.entity_id FROM data_warnings w JOIN engagements g ON g.id = w.engagement_id
		WHERE w.taxpayer_id = $1 AND g.organization_id = $2 AND w.code = 'UBL_MISSING' AND w.status = 'open'`, tp2, org2).Scan(&docOther); err != nil {
		t.Fatalf("other office warning: %v", err)
	}
	var otherID int64
	if err := e.pool.QueryRow(ctx, `SELECT id FROM entegrator_documents WHERE taxpayer_id = $1 AND ettn = $2`, tp2, other).Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	if docOther != otherID {
		t.Fatalf("other office warning on %d, want %d", docOther, otherID)
	}

	conns := NewConnections(e.pool, nil, nil).WithClock(func() time.Time { return e.now })
	s1, err := conns.Completeness(ctx, e.tp, e.conn.Uuid, "2026-11")
	if err != nil {
		t.Fatal(err)
	}
	s2, err := conns.Completeness(ctx, e.tp, conn2.Uuid, "2026-11")
	if err != nil {
		t.Fatal(err)
	}
	if s1.Listed != 1 || s1.Missing != 1 || s1.InPanel != 0 || len(s1.Items) != 1 || s1.Items[0].ETTN != bad {
		t.Fatalf("first integrator %+v", s1)
	}
	if s2.Listed != 1 || s2.Missing != 0 || s2.InPanel != 1 || len(s2.Items) != 0 {
		t.Fatalf("second integrator %+v", s2)
	}
	if _, err := conns.Completeness(ctx, e.tp, conn3.Uuid, "2026-11"); !errors.Is(err, ErrConnectionNotFound) {
		t.Fatalf("another taxpayer's connection: err = %v", err)
	}
	if _, err := conns.RetryMissing(ctx, e.tp, conn3.Uuid, ""); !errors.Is(err, ErrConnectionNotFound) {
		t.Fatalf("retry on another taxpayer's connection: err = %v", err)
	}
}

// Önceden görülen belge iki ardışık tam taramada entegratörde yoksa
// MISSING_AT_SOURCE açılır (37 §5.5); yeniden listelenince kapanır.
func TestMissingAtSourceAfterTwoFullScans(t *testing.T) {
	ctx := context.Background()
	e := setup(t, Config{})
	gone := e.deliver(t, 1, "TEMELFATURA", provider.StatusReceived, mustTime(t, "2026-11-10T09:00:00+03:00"))
	kept := e.deliver(t, 2, "TEMELFATURA", provider.StatusReceived, mustTime(t, "2026-11-11T09:00:00+03:00"))
	if _, err := e.svc.Run(ctx, e.tp, e.conn.Uuid, RunFullScan); err != nil {
		t.Fatal(err)
	}
	goneXML, _ := e.fake.Fetch(ctx, provider.FetchQuery{Kind: provider.EInvoice, Direction: provider.Inbound, UUID: strings.ToUpper(gone)})
	keptXML, _ := e.fake.Fetch(ctx, provider.FetchQuery{Kind: provider.EInvoice, Direction: provider.Inbound, UUID: strings.ToUpper(kept)})
	e.fake = providertest.NewFake()
	e.spy.Fake = e.fake
	e.fake.Deliver(provider.DocumentInfo{Kind: provider.EInvoice, UUID: strings.ToUpper(kept), Status: provider.StatusReceived,
		CreatedAt: mustTime(t, "2026-11-11T09:00:00+03:00")}, keptXML.Data)

	if _, err := e.svc.Run(ctx, e.tp, e.conn.Uuid, RunFullScan); err != nil {
		t.Fatal(err)
	}
	if n := e.warnings(t, CodeMissingAtSource, "open"); n != 0 {
		t.Fatalf("warning after one full scan: %d", n)
	}
	if _, err := e.svc.Run(ctx, e.tp, e.conn.Uuid, RunFullScan); err != nil {
		t.Fatal(err)
	}
	if n := e.warnings(t, CodeMissingAtSource, "open"); n != 1 {
		t.Fatalf("open MISSING_AT_SOURCE after two full scans = %d", n)
	}
	// An incremental run in between keeps it.
	if _, err := e.svc.Run(ctx, e.tp, e.conn.Uuid, RunIncremental); err != nil {
		t.Fatal(err)
	}
	if n := e.warnings(t, CodeMissingAtSource, "open"); n != 1 {
		t.Fatalf("open MISSING_AT_SOURCE after an incremental run = %d", n)
	}
	conns := NewConnections(e.pool, nil, nil).WithClock(func() time.Time { return e.now })
	sum, err := conns.Completeness(ctx, e.tp, e.conn.Uuid, "2026-11")
	if err != nil {
		t.Fatal(err)
	}
	if sum.NotAtSource != 1 || sum.Missing != 0 || len(sum.Items) != 1 || sum.Items[0].State != "not_at_source" || !sum.Items[0].InPanel {
		t.Fatalf("summary %+v items %+v", sum.CompletenessMonth, sum.Items)
	}

	// Listed again: the warning closes by itself.
	e.fake.Deliver(provider.DocumentInfo{Kind: provider.EInvoice, UUID: strings.ToUpper(gone), Status: provider.StatusReceived,
		CreatedAt: mustTime(t, "2026-11-10T09:00:00+03:00")}, goneXML.Data)
	if _, err := e.svc.Run(ctx, e.tp, e.conn.Uuid, RunFullScan); err != nil {
		t.Fatal(err)
	}
	if n := e.warnings(t, CodeMissingAtSource, "open"); n != 0 {
		t.Fatalf("open MISSING_AT_SOURCE after relisting = %d", n)
	}
	if n := e.warnings(t, CodeMissingAtSource, "auto_resolved"); n != 1 {
		t.Fatalf("auto-resolved MISSING_AT_SOURCE = %d", n)
	}
}
