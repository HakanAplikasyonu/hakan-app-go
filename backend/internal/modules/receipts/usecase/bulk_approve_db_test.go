package usecase

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warnrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// failingJournals fails the n-th draft: a bulk approval must roll back.
type failingJournals struct {
	inner  JournalWriter
	calls  int
	failAt int
}

func (f *failingJournals) CreateDraft(ctx context.Context, sc engagementctx.Scope, actor int64, in journals.DraftInput) (journals.Draft, error) {
	f.calls++
	if f.calls == f.failAt {
		return journals.Draft{}, errors.New("test: journal draft fails")
	}
	return f.inner.CreateDraft(ctx, sc, actor, in)
}

// ocrClean: every field read at 0,85 (the office picks its account below).
const ocrClean = `{"kind":"expense_receipt","kind_confidence":0.95,"fields":{
"date":{"value":"14.10.2026","confidence":0.85},"vendor_tax_number":{"value":"5555555553","confidence":0.85},
"vendor_name":{"value":"Petrol Ofisi Bayi","confidence":0.85},"receipt_number":{"value":"0077","confidence":0.85},
"total_amount":{"value":"600,00","confidence":0.85},"tax_amount":{"value":"100,00","confidence":0.85},
"tax_rate":{"value":"20","confidence":0.85}}}`

// "Temiz olanları toplu onayla" (#780): önizleme nedenleri, eşik sınırı,
// atomik onay, başka ofis yalıtımı, geri alma ve ayar.
func TestBulkApproveAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t).Pool
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	tag := time.Now().Format("150405.000000")
	newOffice := func(slug, vkn string) (org, tp, eng int64) {
		must(pool.QueryRow(ctx, `INSERT INTO organizations (slug, name) VALUES ($1, 'B') RETURNING id`, slug+tag).Scan(&org))
		must(pool.QueryRow(ctx, `INSERT INTO taxpayers (kind, tax_id, title) VALUES ('legal', $1, 'T') RETURNING id`, vkn).Scan(&tp))
		must(pool.QueryRow(ctx, `INSERT INTO engagements (organization_id, taxpayer_id) VALUES ($1, $2) RETURNING id`, org, tp).Scan(&eng))
		return org, tp, eng
	}
	org, tp, eng := newOffice("bulk-", "4730074556")
	var user int64
	must(pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, name, surname) VALUES ($1, 'x', 'A', 'B') RETURNING id`, "bulk"+tag+"@example.test").Scan(&user))
	var imp int64
	must(pool.QueryRow(ctx, `INSERT INTO account_plan_imports (organization_id, engagement_id, source_format, source_kind, sha256)
		VALUES ($1, $2, 'xlsx', 'trial_balance', repeat('b', 64)) RETURNING id`, org, eng).Scan(&imp))
	_, err := pool.Exec(ctx, `INSERT INTO account_plan_accounts (organization_id, engagement_id, import_id, code, name, main_code, level, is_leaf) VALUES
		($1, $2, $3, '770', 'GENEL YÖNETİM GİDERLERİ', '770', 1, false),
		($1, $2, $3, '770.02', 'AKARYAKIT GİDERLERİ', '770', 2, true),
		($1, $2, $3, '191.01', 'İNDİRİLECEK KDV %20', '191', 2, true),
		($1, $2, $3, '100.01', 'MERKEZ KASA', '100', 2, true)`, org, eng, imp)
	must(err)

	q := db.New(pool)
	real := journals.New(pool, nopStore{})
	svc := New(pool, nopStore{}, &fakeReader{answer: ocrClean}, nil, engine.New(warnrepo.NewWarnings(q), warnrepo.NewConfig(q)), nil).WithJournals(real)
	sc := engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp}

	manual := func(sc engagementctx.Scope, date, vkn, kind, amount string) ExpenseView {
		t.Helper()
		a := decimal.RequireFromString(amount)
		v, err := svc.CreateManualExpense(ctx, sc, user, ManualExpenseInput{Date: date, VendorTaxNumber: vkn, VendorName: "Satıcı " + vkn,
			ReceiptNumber: "F" + vkn[:3], ReceiptType: kind, PaymentMethod: "cash", Amount: &a})
		must(err)
		return v
	}
	idOf := func(u uuid.UUID) int64 {
		var id int64
		must(pool.QueryRow(ctx, `SELECT id FROM expenses WHERE uuid = $1`, u).Scan(&id))
		return id
	}
	cleanA := manual(sc, "2026-10-03", "1111111114", "fuel_receipt", "120")
	cleanB := manual(sc, "2026-10-04", "2222222224", "fuel_receipt", "240")
	dup1 := manual(sc, "2026-10-05", "3333333339", "fuel_receipt", "300")
	_ = manual(sc, "2026-10-05", "3333333339", "fuel_receipt", "300")
	warned := manual(sc, "2026-10-06", "4444444444", "fuel_receipt", "80")
	svc.applyCheck(ctx, sc, idOf(warned.UUID), "2026-10", PlateProducer, []string{CodePlateNotRegistered},
		[]engine.Finding{{Code: CodePlateNotRegistered, Params: map[string]any{"plate": "34 X 1"}}})
	unclear := manual(sc, "2026-10-07", "6666666667", "okc_receipt", "50")
	ocr, err := svc.Capture(ctx, sc, user, "fis.png", png("bulk-ocr"), "")
	must(err)
	if ocr.Status != StatusDraft {
		t.Fatalf("ocr capture %+v", ocr)
	}
	// Temiz belgelerin hesabını ofis seçer: hesap kesin, eşikten bağımsız.
	// Böylece eşik sınırında yalnız okuma güveni (0,85) belirleyici olur;
	// ofis seçmeden kalan öneriler (güveni 0,85) 0,86'da haklı olarak
	// "hesap belirsiz" sayılır.
	office := "770.02"
	var ocrExpense uuid.UUID
	must(pool.QueryRow(ctx, `SELECT uuid FROM expenses WHERE taxpayer_id = $1 AND vendor_tax_number = '5555555553'`, tp).Scan(&ocrExpense))
	for _, u := range []uuid.UUID{cleanA.UUID, cleanB.UUID, ocrExpense} {
		_, err := svc.SetExpensePosting(ctx, sc, u, user, PostingInput{AccountCode: &office})
		must(err)
	}

	reasonsOf := func(p BulkPreview) map[uuid.UUID][]string {
		out := map[uuid.UUID][]string{}
		for _, d := range p.Documents {
			out[d.UUID] = nil
		}
		for _, g := range p.Groups {
			for _, d := range g.Documents {
				out[d.UUID] = append(out[d.UUID], g.Reason)
			}
		}
		return out
	}
	p, err := svc.PreviewBulkApprove(ctx, sc, TargetExpense, "2026-10")
	must(err)
	got := reasonsOf(p)
	if p.Count != 3 || !p.Total.Equal(decimal.RequireFromString("960")) || p.Excluded != 4 {
		t.Fatalf("preview count %d total %s excluded %d: %+v", p.Count, p.Total, p.Excluded, got)
	}
	for u, want := range map[uuid.UUID][]string{cleanA.UUID: nil, cleanB.UUID: nil, dup1.UUID: {SkipDuplicate},
		warned.UUID: {SkipOpenWarning}, unclear.UUID: {SkipAccount}} {
		if r, ok := got[u]; !ok || !slices.Equal(r, want) {
			t.Errorf("%s: reasons %v, want %v", u, r, want)
		}
	}

	// Eşik sınırı: 0,85 okunan fiş 0,85'te temiz, 0,86'da dışarıda.
	th := func(v string) {
		d := decimal.RequireFromString(v)
		_, err := svc.SaveBulkSettings(ctx, org, user, BulkSettingsInput{Threshold: &d})
		must(err)
	}
	th("0.86")
	p, err = svc.PreviewBulkApprove(ctx, sc, TargetExpense, "2026-10")
	must(err)
	if p.Count != 2 {
		t.Fatalf("threshold 0.86: count %d groups %+v", p.Count, p.Groups)
	}
	low := false
	for _, g := range p.Groups {
		low = low || (g.Reason == SkipLowConfidence && g.Count == 1)
	}
	if !low {
		t.Fatalf("threshold 0.86: no low_confidence group %+v", p.Groups)
	}
	if r := reasonsOf(p)[ocrExpense]; !slices.Equal(r, []string{SkipLowConfidence}) {
		t.Fatalf("threshold 0.86: ocr reasons %v, want only low_confidence", r)
	}
	th("0.85")
	p, err = svc.PreviewBulkApprove(ctx, sc, TargetExpense, "2026-10")
	must(err)
	if p.Count != 3 {
		t.Fatalf("threshold 0.85: count %d", p.Count)
	}
	docs := make([]uuid.UUID, 0, len(p.Documents))
	for _, d := range p.Documents {
		docs = append(docs, d.UUID)
	}

	pending := func() int {
		var n int
		must(pool.QueryRow(ctx, `SELECT count(*) FROM expenses WHERE taxpayer_id = $1 AND approval_status = 'pending'`, tp).Scan(&n))
		return n
	}
	drafts := func() int {
		var n int
		must(pool.QueryRow(ctx, `SELECT count(*) FROM journal_drafts WHERE engagement_id = $1`, eng).Scan(&n))
		return n
	}

	// Kirli belge istenirse hiçbiri onaylanmaz.
	if _, err := svc.BulkApprove(ctx, sc, TargetExpense, user, BulkApproveInput{Period: "2026-10", Documents: append(slices.Clone(docs), warned.UUID)}); !errors.Is(err, ErrBulkStale) {
		t.Fatalf("dirty document: %v", err)
	}
	// Atomik: ikinci yevmiye taslağı hata verirse ilki de geri alınır.
	failing := New(pool, nopStore{}, nil, nil, engine.New(warnrepo.NewWarnings(q), warnrepo.NewConfig(q)), nil).
		WithJournals(&failingJournals{inner: real, failAt: 2})
	if _, err := failing.BulkApprove(ctx, sc, TargetExpense, user, BulkApproveInput{Period: "2026-10", Documents: docs}); !errors.Is(err, ErrBulkFailed) {
		t.Fatalf("failing journal: %v", err)
	}
	if n := pending(); n != 7 || drafts() != 0 {
		t.Fatalf("after rollback pending %d drafts %d", n, drafts())
	}

	// Başka ofis / mükellef: bu belgeyi göremez, onaylayamaz.
	org2, tp2, eng2 := newOffice("bulk2-", "1234567890")
	sc2 := engagementctx.Scope{ID: eng2, OrganizationID: org2, TaxpayerID: tp2}
	other := manual(sc2, "2026-10-03", "7777777770", "fuel_receipt", "99")
	p2, err := svc.PreviewBulkApprove(ctx, sc2, TargetExpense, "2026-10")
	must(err)
	if _, ok := reasonsOf(p2)[cleanA.UUID]; ok {
		t.Fatal("other office sees the expense")
	}
	if _, ok := reasonsOf(p2)[other.UUID]; !ok {
		t.Fatal("other office misses its own expense")
	}
	if _, err := svc.BulkApprove(ctx, sc2, TargetExpense, user, BulkApproveInput{Period: "2026-10", Documents: []uuid.UUID{cleanA.UUID}}); !errors.Is(err, ErrBulkStale) {
		t.Fatalf("cross-office approval: %v", err)
	}
	if pending() != 7 {
		t.Fatal("cross-office approval changed a document")
	}

	// Onay: tek işlem, kayıt (kim, kaç, eşik), yevmiye taslakları.
	b, err := svc.BulkApprove(ctx, sc, TargetExpense, user, BulkApproveInput{Period: "2026-10", Documents: docs})
	must(err)
	if b.Count != 3 || !b.Threshold.Equal(decimal.RequireFromString("0.85")) || pending() != 4 || drafts() != 3 {
		t.Fatalf("approval %+v pending %d drafts %d", b, pending(), drafts())
	}
	var by int64
	must(pool.QueryRow(ctx, `SELECT approved_by FROM receipt_bulk_approvals WHERE uuid = $1`, b.UUID).Scan(&by))
	if by != user {
		t.Fatalf("approved_by %d", by)
	}
	list, err := svc.BulkApprovals(ctx, sc, TargetExpense, "2026-10")
	must(err)
	if len(list) != 1 || list[0].UUID != b.UUID {
		t.Fatalf("list %+v", list)
	}
	if l2, err := svc.BulkApprovals(ctx, sc2, TargetExpense, "2026-10"); err != nil || len(l2) != 0 {
		t.Fatalf("other office list %v %v", l2, err)
	}

	// Geri alma: gerekçe zorunlu; belgeler bekler, taslaklar gider.
	if _, err := svc.UndoBulkApproval(ctx, sc, b.UUID, user, "  "); !errors.Is(err, ErrUndoReason) {
		t.Fatalf("undo without reason: %v", err)
	}
	if _, err := svc.UndoBulkApproval(ctx, sc2, b.UUID, user, "yanlış"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-office undo: %v", err)
	}
	u, err := svc.UndoBulkApproval(ctx, sc, b.UUID, user, "Yanlış dönem")
	must(err)
	if u.UndoneAt == nil || u.UndoReason == nil || *u.UndoReason != "Yanlış dönem" || pending() != 7 || drafts() != 0 {
		t.Fatalf("undo %+v pending %d drafts %d", u, pending(), drafts())
	}
	if _, err := svc.UndoBulkApproval(ctx, sc, b.UUID, user, "tekrar"); !errors.Is(err, ErrState) {
		t.Fatalf("second undo: %v", err)
	}

	// Onaylanmış yevmiye fişi varken geri alınmaz (önce Yevmiye'den).
	b, err = svc.BulkApprove(ctx, sc, TargetExpense, user, BulkApproveInput{Period: "2026-10", Documents: docs})
	must(err)
	_, err = pool.Exec(ctx, `UPDATE journal_drafts SET status = 'approved', approved_at = NOW()
		WHERE id = (SELECT min(id) FROM journal_drafts WHERE engagement_id = $1)`, eng)
	must(err)
	if _, err := svc.UndoBulkApproval(ctx, sc, b.UUID, user, "Yanlış"); !errors.Is(err, ErrUndoBlocked) {
		t.Fatalf("undo with an approved journal: %v", err)
	}
	if pending() != 4 || drafts() != 3 {
		t.Fatalf("blocked undo changed data: pending %d drafts %d", pending(), drafts())
	}

	// Kilitli dönem ve gelecek tarih.
	locked := manual(sc, "2026-09-10", "8888888889", "fuel_receipt", "70")
	_, err = pool.Exec(ctx, `INSERT INTO period_locks (organization_id, engagement_id, taxpayer_id, period) VALUES ($1, $2, $3, '2026-09')`, org, eng, tp)
	must(err)
	p, err = svc.PreviewBulkApprove(ctx, sc, TargetExpense, "2026-09")
	must(err)
	if r := reasonsOf(p)[locked.UUID]; p.Count != 0 || !slices.Contains(r, SkipPeriodLocked) {
		t.Fatalf("locked period: count %d reasons %v", p.Count, r)
	}
	future := manual(sc, "2099-01-05", "9999999994", "fuel_receipt", "70")
	p, err = svc.PreviewBulkApprove(ctx, sc, TargetExpense, "2099-01")
	must(err)
	if r := reasonsOf(p)[future.UUID]; p.Count != 0 || !slices.Equal(r, []string{SkipFutureDate}) {
		t.Fatalf("future date: count %d reasons %v", p.Count, r)
	}

	// Ofis ayarı kapalı: önizleme boş, onay reddedilir.
	off := false
	_, err = svc.SaveBulkSettings(ctx, org, user, BulkSettingsInput{Enabled: &off})
	must(err)
	p, err = svc.PreviewBulkApprove(ctx, sc, TargetExpense, "2026-10")
	must(err)
	if p.Enabled || p.Count != 0 {
		t.Fatalf("off preview %+v", p)
	}
	if _, err := svc.BulkApprove(ctx, sc, TargetExpense, user, BulkApproveInput{Period: "2026-10", Documents: []uuid.UUID{unclear.UUID}}); !errors.Is(err, ErrBulkOff) {
		t.Fatalf("off approval: %v", err)
	}
	_ = extract.KindExpense
}
