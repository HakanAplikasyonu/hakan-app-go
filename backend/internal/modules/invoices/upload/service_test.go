package upload

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jung-kurt/gofpdf/v2"
	"github.com/xuri/excelize/v2"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/storage"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

const ownVKN = "1288331521"

// makeInvoice clones a sample with a fresh ETTN and invoice number.
func makeInvoice(t *testing.T, base string, n int) ([]byte, string) {
	t.Helper()
	b, err := os.ReadFile("testdata/" + base)
	if err != nil {
		t.Fatal(err)
	}
	ettn := uuid.NewString()
	b = uuidRe.ReplaceAll(b, []byte("${1}"+ettn+"${2}"))
	b = idRe.ReplaceAll(b, []byte(fmt.Sprintf("${1}TST2026%09d${2}", n)))
	return b, ettn
}

var (
	uuidRe = regexp.MustCompile(`(<UUID[^>]*>)[^<]+(</UUID>)`)
	idRe   = regexp.MustCompile(`(<ID xmlns="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">)GIB2026[0-9]{9}(</ID>)`)
)

func zipOf(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, b := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(b)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type env struct {
	pool  *pgxpool.Pool
	svc   *Service
	scope engagementctx.Scope
	actor int64
}

func setup(t *testing.T) *env {
	t.Helper()
	d := testdb.Open(t)
	org := d.Organization(t)
	user := d.User(t)
	tp := d.Taxpayer(t, "legal", ownVKN)
	eng := d.Engagement(t, org, tp)
	return &env{
		pool:  d.Pool,
		svc:   New(d.Pool, storage.NewMemory(), nil, nil),
		scope: engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp},
		actor: user,
	}
}

func (e *env) count(t *testing.T, sql string) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, e.scope.TaxpayerID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Kabul: 100 faturalık ZIP tek işte işleniyor, rapor doğru; aynı ZIP ikinci
// kez yüklenince kayıt çoğalmıyor.
func TestUpload100InvoiceZipTwice(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	files := map[string][]byte{}
	for i := range 100 {
		base := "temelfatura-satis.xml"
		if i%4 == 0 {
			base = "temelfatura-tevkifat.xml"
		}
		b, _ := makeInvoice(t, base, i+1)
		files[fmt.Sprintf("fatura-%03d.xml", i+1)] = b
	}
	data := zipOf(t, files)

	start := time.Now()
	job, err := e.svc.Upload(ctx, e.scope, e.actor, "portal-indirme.zip", data)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("100 invoices processed in %s", time.Since(start))
	if job.Status != "done" || job.Report == nil {
		t.Fatalf("job: %+v", job)
	}
	r := job.Report
	if r.Total != 100 || r.Added != 100 || r.Duplicate != 0 || r.Failed != 0 {
		t.Fatalf("first report: total=%d added=%d dup=%d failed=%d (%+v)", r.Total, r.Added, r.Duplicate, r.Failed, r.Items[:1])
	}
	if n := e.count(t, `SELECT count(*) FROM invoices WHERE taxpayer_id = $1`); n != 100 {
		t.Fatalf("invoices = %d", n)
	}
	if n := e.count(t, `SELECT count(*) FROM attachments WHERE taxpayer_id = $1 AND kind = 'ubl_xml' AND owner_type = 'invoice'`); n != 100 {
		t.Fatalf("attachments = %d", n)
	}
	// Two counterparties in the samples: one VKN, one TCKN.
	if n := e.count(t, `SELECT count(*) FROM customers WHERE taxpayer_id = $1`); n != 2 {
		t.Fatalf("customers = %d", n)
	}
	if n := e.count(t, `SELECT count(*) FROM invoice_tax_summaries WHERE taxpayer_id = $1`); n == 0 {
		t.Fatal("no tax summaries")
	}

	// Same counterparty, date and amount, different ETTN (`01` §6 rule 3):
	// every clone after the first of its kind is flagged, none is merged.
	if n := e.count(t, `SELECT count(*) FROM data_warnings WHERE taxpayer_id = $1 AND code = 'POSSIBLE_DUPLICATE'`); n != 98 {
		t.Fatalf("possible duplicate warnings = %d", n)
	}
	if n := e.count(t, `SELECT count(*) FROM invoice_sources WHERE taxpayer_id = $1`); n != 100 {
		t.Fatalf("invoice sources = %d", n)
	}

	job2, err := e.svc.Upload(ctx, e.scope, e.actor, "portal-indirme.zip", data)
	if err != nil {
		t.Fatal(err)
	}
	r2 := job2.Report
	if r2.Total != 100 || r2.Added != 0 || r2.Duplicate != 100 || r2.Failed != 0 {
		t.Fatalf("second report: %+v", *r2)
	}
	if it := r2.Items[0]; it.Outcome != "seen" || it.MatchRule != "source" {
		t.Fatalf("second upload item: %+v", it)
	}
	if n := e.count(t, `SELECT count(*) FROM invoices WHERE taxpayer_id = $1`); n != 100 {
		t.Fatalf("invoices after re-upload = %d", n)
	}
	if n := e.count(t, `SELECT count(*) FROM attachments WHERE taxpayer_id = $1`); n != 100 {
		t.Fatalf("attachments after re-upload = %d", n)
	}
	// List and Get see the jobs.
	list, err := e.svc.List(ctx, e.scope, "", 10, 0)
	if err != nil || len(list) != 2 || list[0].Report.Items != nil {
		t.Fatalf("list: %v %d", err, len(list))
	}
	got, err := e.svc.Get(ctx, e.scope, job.UUID)
	if err != nil || got.Report.Added != 100 {
		t.Fatalf("get: %v", err)
	}
	other := e.scope
	other.ID = -1
	if _, err := e.svc.Get(ctx, other, job.UUID); err == nil {
		t.Fatal("job visible from another engagement")
	}
}

func TestUploadMixedFailuresAndWarnings(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	good, _ := makeInvoice(t, "temelfatura-satis.xml", 1)
	foreign := bytes.ReplaceAll(good, []byte(ownVKN), []byte("1111111111"))
	foreign = bytes.Replace(foreign, []byte("TST2026"), []byte("FRN2026"), 1)
	// Schema-valid but breaks a GİB rule: an unknown currency code.
	rule, _ := makeInvoice(t, "temelfatura-satis.xml", 2)
	rule = bytes.Replace(rule, []byte(">TRY<"), []byte(">XXX<"), 1)
	notSchema, _ := makeInvoice(t, "temelfatura-satis.xml", 3)
	notSchema = uuidRe.ReplaceAll(notSchema, []byte("${1}"+uuid.NewString()+"${2}<Bogus xmlns=\"urn:x\">x</Bogus>"))
	files := map[string][]byte{
		"a-iyi.xml":    good,
		"b-baska.xml":  foreign,
		"c-kural.xml":  rule,
		"d-sema.xml":   notSchema,
		"e-bozuk.xml":  []byte("<Invoice xmlns=\"urn:oasis:names:specification:ubl:schema:xsd:Invoice-2\"><broken"),
		"f-notlar.txt": []byte("skip"),
	}
	job, err := e.svc.Upload(ctx, e.scope, e.actor, "karisik.zip", zipOf(t, files))
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]ItemResult{}
	for _, it := range job.Report.Items {
		byName[it.Name] = it
	}
	if byName["a-iyi.xml"].Status != ItemAdded {
		t.Errorf("good: %+v", byName["a-iyi.xml"])
	}
	if it := byName["b-baska.xml"]; it.Status != ItemFailed || it.ErrorCode != CodePartyMismatch {
		t.Errorf("foreign: %+v", it)
	}
	if it := byName["d-sema.xml"]; it.Status != ItemFailed || it.ErrorCode != CodeXSD {
		t.Errorf("xsd: %+v", it)
	}
	if it := byName["e-bozuk.xml"]; it.Status != ItemFailed || it.ErrorCode != CodeUnreadable {
		t.Errorf("broken: %+v", it)
	}
	it := byName["c-kural.xml"]
	if it.Status != ItemAdded || !contains(it.Warnings, "UBL_SCHEMATRON_FAIL") {
		t.Errorf("schematron: %+v", it)
	}
	if n := e.count(t, `SELECT count(*) FROM data_warnings WHERE taxpayer_id = $1 AND code = 'UBL_SCHEMATRON_FAIL' AND status = 'open'`); n != 1 {
		t.Errorf("schematron warnings = %d", n)
	}
	if job.Report.Total != 5 || job.Report.Added != 2 || job.Report.Failed != 3 {
		t.Errorf("report: %+v", *job.Report)
	}

	if _, err := e.svc.Upload(ctx, e.scope, e.actor, "x.pdf", []byte("%PDF-1.7")); !errors.Is(err, ErrPDFWithoutUBL) || !errors.Is(err, ErrUnsupported) {
		t.Errorf("pdf upload: %v", err)
	}
}

// #963: a PDF with its UBL attached is stored like the XML itself; the XML
// uploaded later is the same invoice.
func TestUploadPDFWithEmbeddedUBL(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	xml, _ := makeInvoice(t, "temelfatura-satis.xml", 1)
	p := gofpdf.New("P", "mm", "A4", "")
	p.SetAttachments([]gofpdf.Attachment{{Content: xml, Filename: "fatura.xml"}})
	p.AddPage()
	var b bytes.Buffer
	if err := p.Output(&b); err != nil {
		t.Fatal(err)
	}
	for i, f := range []struct {
		name string
		data []byte
		want string
	}{{"fatura.pdf", b.Bytes(), ItemAdded}, {"fatura.xml", xml, ItemDuplicate}} {
		job, err := e.svc.Upload(ctx, e.scope, e.actor, f.name, f.data)
		if err != nil || job.Report == nil || len(job.Report.Items) != 1 || job.Report.Items[0].Status != f.want {
			t.Fatalf("%d: %v %+v", i, err, job.Report)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM invoices WHERE taxpayer_id = $1`); n != 1 {
		t.Fatalf("invoices = %d", n)
	}
}

func TestUploadWithoutOwnTaxIDFailsJob(t *testing.T) {
	e := setup(t)
	e.svc.WithOwnTaxIDResolver(func(context.Context, int64) (string, error) { return "", nil })
	good, _ := makeInvoice(t, "temelfatura-satis.xml", 1)
	job, err := e.svc.Upload(context.Background(), e.scope, e.actor, "a.xml", good)
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "failed" || !strings.Contains(job.Error, "VKN") {
		t.Fatalf("job: %+v", job)
	}
}

// #1167: an e-Müstahsil makbuzu (UBL-TR CreditNote) is stored as an
// incoming invoice of class mustahsil: gross, stopaj and net paid; a
// second upload is a duplicate. Other credit notes stay unsupported.
func TestUploadMustahsilMakbuzu(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	xml, err := os.ReadFile("testdata/e-mustahsil.xml")
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{ItemAdded, ItemDuplicate} {
		job, err := e.svc.Upload(ctx, e.scope, e.actor, "makbuz.xml", xml)
		if err != nil || job.Report == nil || len(job.Report.Items) != 1 || job.Report.Items[0].Status != want {
			t.Fatalf("%d: %v %+v", i, err, job.Report)
		}
	}
	var class, dir, typ, gross, stopaj, net string
	if err := e.pool.QueryRow(ctx, `SELECT document_class, direction, type, tax_exclusive_amount::text,
		income_tax_withholding_amount::text, payable_amount::text FROM invoices WHERE taxpayer_id = $1`, e.scope.TaxpayerID).
		Scan(&class, &dir, &typ, &gross, &stopaj, &net); err != nil {
		t.Fatal(err)
	}
	if class != "mustahsil" || dir != "incoming" || typ != "ALIS" {
		t.Fatalf("class / direction / type = %s / %s / %s", class, dir, typ)
	}
	if !strings.HasPrefix(gross, "14000.00") || !strings.HasPrefix(stopaj, "280.00") || !strings.HasPrefix(net, "13692.00") {
		t.Fatalf("gross / stopaj / net = %s / %s / %s", gross, stopaj, net)
	}
	other := bytes.Replace(xml, []byte("MUSTAHSILMAKBUZ"), []byte("IADE"), 1)
	other = bytes.Replace(other, []byte("3f2a6b1c-0d4e-4c5f-9a8b-7c6d5e4f3a21"), []byte(uuid.NewString()), 1)
	job, err := e.svc.Upload(ctx, e.scope, e.actor, "alacak.xml", other)
	if err != nil || job.Report == nil || len(job.Report.Items) != 1 || job.Report.Items[0].ErrorCode != CodeUnsupported {
		t.Fatalf("plain credit note: %v %+v", err, job.Report)
	}
}

// mustahsilList builds a synthetic GİB portal e-Müstahsil list (.xlsx).
func mustahsilList(t *testing.T, rows [][]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	sheet := f.GetSheetName(0)
	for i := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := f.SetSheetRow(sheet, cell, &rows[i]); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// #1167: the GİB portal's Excel list of e-Müstahsil makbuzları goes
// through the same job: each makbuz is stored like one read from its XML
// (no XML attachment), a makbuz already uploaded as XML is a duplicate,
// a bad row is a failed item with its row, and the same list again adds
// nothing.
func TestUploadMustahsilList(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	xml, err := os.ReadFile("testdata/e-mustahsil.xml")
	if err != nil {
		t.Fatal(err)
	}
	if job, err := e.svc.Upload(ctx, e.scope, e.actor, "makbuz.xml", xml); err != nil || job.Report == nil || job.Report.Added != 1 {
		t.Fatalf("xml: %v %+v", err, job.Report)
	}
	list := mustahsilList(t, [][]any{
		{"Makbuz No", "Makbuz Tarihi", "Satıcı Adı Soyadı", "Satıcı TCKN/VKN", "Malın Cinsi", "Brüt Tutar",
			"Gelir Vergisi Stopajı", "Borsa Tescil Ücreti", "Net Ödenen Tutar"},
		{"MM12026000000001", "05.11.2026", "Deneme Üretici", "10000000146", "Buğday", 14000, 280, 28, 13692},
		{"MM12026000000201", "06.11.2026", "Deneme Üretici", "10000000146", "Arpa", 5000, 100, 10, 4890},
		{"MM12026000000202", "32.11.2026", "Deneme Üretici", "10000000146", "Arpa", 1000, 20, 2, 978},
	})
	for i, want := range []struct{ added, duplicate, failed int }{{1, 1, 1}, {0, 2, 1}} {
		job, err := e.svc.Upload(ctx, e.scope, e.actor, "makbuzlar.xlsx", list)
		if err != nil || job.Status != "done" || job.Report == nil {
			t.Fatalf("%d: %v %+v", i, err, job)
		}
		r := job.Report
		if r.Total != 3 || r.Added != want.added || r.Duplicate != want.duplicate || r.Failed != want.failed {
			t.Fatalf("%d: report %+v", i, r)
		}
		for _, it := range r.Items {
			if it.Status != ItemFailed {
				continue
			}
			if it.ErrorCode != "row_date_invalid" || len(it.Rows) != 1 || it.Rows[0] != 4 || it.InvoiceNumber != "MM12026000000202" {
				t.Fatalf("%d: failed item %+v", i, it)
			}
		}
	}
	if n := e.count(t, `SELECT count(*) FROM invoices WHERE taxpayer_id = $1 AND document_class = 'mustahsil'`); n != 2 {
		t.Fatalf("makbuzlar = %d, want 2", n)
	}
	var capture, gross, stopaj, net string
	if err := e.pool.QueryRow(ctx, `SELECT capture_method, tax_exclusive_amount::text, income_tax_withholding_amount::text,
		payable_amount::text FROM invoices WHERE taxpayer_id = $1 AND invoice_number = 'MM12026000000201'`, e.scope.TaxpayerID).
		Scan(&capture, &gross, &stopaj, &net); err != nil {
		t.Fatal(err)
	}
	if capture != "excel_import" || !strings.HasPrefix(gross, "5000.00") || !strings.HasPrefix(stopaj, "100.00") || !strings.HasPrefix(net, "4890.00") {
		t.Fatalf("capture / gross / stopaj / net = %s / %s / %s / %s", capture, gross, stopaj, net)
	}
	// Only the XML is kept as an attachment.
	if n := e.count(t, `SELECT count(*) FROM attachments WHERE taxpayer_id = $1 AND kind = 'ubl_xml'`); n != 1 {
		t.Fatalf("attachments = %d", n)
	}

	// Another workbook is not a makbuz list.
	other := mustahsilList(t, [][]any{{"Hesap Kodu", "Hesap Adı", "Borç"}, {"100", "Kasa", 1000}})
	job, err := e.svc.Upload(ctx, e.scope, e.actor, "mizan.xlsx", other)
	if err != nil || job.Report == nil || len(job.Report.Items) != 1 || job.Report.Items[0].ErrorCode != CodeListHeader {
		t.Fatalf("not a list: %v %+v", err, job.Report)
	}
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
