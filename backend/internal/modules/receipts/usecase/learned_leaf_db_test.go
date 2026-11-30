package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/journals"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/extract"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warnrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// #780 madde 14: Z raporunun 108 POS hesabı ÖKC'ye göre öğrenilir. İlk Z
// plandaki ada göre 108.01'e gider; ofis taslakta 108.02 yapınca aynı
// ÖKC'nin sonraki Z'si 108.02'ye yazılır.
func TestZReportLearnsPOSAccountAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Open(t).Pool
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var org, tp, eng, user int64
	tag := time.Now().Format("150405.000000")
	must(pool.QueryRow(ctx, `INSERT INTO organizations (slug, name) VALUES ($1, 'Z') RETURNING id`, "zl-"+tag).Scan(&org))
	must(pool.QueryRow(ctx, `INSERT INTO taxpayers (kind, tax_id, title) VALUES ('legal', '2981056178', 'Z') RETURNING id`).Scan(&tp))
	must(pool.QueryRow(ctx, `INSERT INTO engagements (organization_id, taxpayer_id) VALUES ($1, $2) RETURNING id`, org, tp).Scan(&eng))
	must(pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, name, surname) VALUES ($1, 'x', 'A', 'B') RETURNING id`, tag+"@example.test").Scan(&user))
	var imp int64
	must(pool.QueryRow(ctx, `INSERT INTO account_plan_imports (organization_id, engagement_id, source_format, source_kind, sha256)
		VALUES ($1, $2, 'xlsx', 'trial_balance', repeat('c', 64)) RETURNING id`, org, eng).Scan(&imp))
	_, err := pool.Exec(ctx, `INSERT INTO account_plan_accounts (organization_id, engagement_id, import_id, code, name, main_code, level, is_leaf) VALUES
		($1, $2, $3, '100.01', 'MERKEZ KASA', '100', 2, true),
		($1, $2, $3, '108.01', 'POS KREDİ KARTI AKBANK', '108', 2, true),
		($1, $2, $3, '108.02', 'GARANTİ POS', '108', 2, true),
		($1, $2, $3, '600.01', 'PERAKENDE SATIŞ', '600', 2, true),
		($1, $2, $3, '391.01', 'HESAPLANAN KDV', '391', 2, true)`, org, eng, imp)
	must(err)

	q := db.New(pool)
	reader := &fakeReader{}
	svc := New(pool, nopStore{}, reader, nil, engine.New(warnrepo.NewWarnings(q), warnrepo.NewConfig(q)), nil).
		WithJournals(journals.New(pool, nopStore{}))
	sc := engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp}
	z := func(date, number, img string) string {
		t.Helper()
		reader.answer = zAnswer(date, number, `,"total_amount":{"value":"1.200,00","confidence":0.95},"tax_amount":{"value":"200,00","confidence":0.95},
			"cash_amount":{"value":"200,00","confidence":0.95},"card_amount":{"value":"1.000,00","confidence":0.95}`)
		c, err := svc.Capture(ctx, sc, user, img, png(img), extract.KindZReport)
		must(err)
		_, err = svc.Decide(ctx, sc, c.UUID, user, true)
		must(err)
		var code string
		must(pool.QueryRow(ctx, `SELECT l.account_code FROM journal_draft_lines l
			JOIN journal_drafts d ON d.engagement_id = l.engagement_id AND d.id = l.journal_draft_id
			WHERE d.engagement_id = $1 AND l.account_code LIKE '108.%' ORDER BY d.id DESC LIMIT 1`, eng).Scan(&code))
		return code
	}
	if got := z("15.10.2026", "0123", "zl-a-"+tag); got != "108.01" {
		t.Fatalf("first Z: %s (matched by name)", got)
	}
	// The office corrects the POS line in the draft.
	_, err = pool.Exec(ctx, `UPDATE journal_draft_lines SET account_code = '108.02'
		WHERE engagement_id = $1 AND account_code = '108.01'`, eng)
	must(err)
	if got := z("16.10.2026", "0124", "zl-b-"+tag); got != "108.02" {
		t.Fatalf("second Z of the same ÖKC: %s", got)
	}
}
