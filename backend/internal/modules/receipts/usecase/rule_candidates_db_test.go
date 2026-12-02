package usecase

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
	warnrepo "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// #780: onaylı masraflarda aynı satıcı aynı hesaba 3 kez işlenince fiş kural
// adayı çıkar; kabul edilince satıcının yeni fişi o hesapla önerilir, ret
// edilen aday bir daha gelmez. Tüm veriler uydurmadır.
func TestReceiptRuleCandidatesAgainstPostgres(t *testing.T) {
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
	must(pool.QueryRow(ctx, `INSERT INTO organizations (slug, name) VALUES ($1, 'R') RETURNING id`, "rc-"+tag).Scan(&org))
	must(pool.QueryRow(ctx, `INSERT INTO taxpayers (kind, tax_id, title) VALUES ('legal', '2981056178', 'R') RETURNING id`).Scan(&tp))
	must(pool.QueryRow(ctx, `INSERT INTO engagements (organization_id, taxpayer_id) VALUES ($1, $2) RETURNING id`, org, tp).Scan(&eng))
	must(pool.QueryRow(ctx, `INSERT INTO users (email, password_hash, name, surname) VALUES ($1, 'x', 'A', 'B') RETURNING id`, tag+"@example.test").Scan(&user))
	expense := func(n int, vkn, vendor, account, status, source string) {
		t.Helper()
		var id int64
		must(pool.QueryRow(ctx, `INSERT INTO expenses (taxpayer_id, source_system, source_id, capture_method, expense_date, period, amount,
			approval_status, approved_at, vendor_tax_number, vendor_name)
			VALUES ($1, 'test', $2, 'manual', '2026-10-09', '2026-10', 100, $3, NOW(), $4, $5) RETURNING id`,
			tp, fmt.Sprintf("rc-%d", n), status, vkn, vendor).Scan(&id))
		_, err := pool.Exec(ctx, `INSERT INTO receipt_postings (organization_id, engagement_id, taxpayer_id, target_type, target_id, account_code, account_source)
			VALUES ($1, $2, $3, 'expense', $4, $5, $6)`, org, eng, tp, id, account, source)
		must(err)
	}
	for i := 1; i <= 3; i++ {
		expense(i, "1234567890", "Örnek Petrol AŞ", "770.01", "approved", "manual")
	}
	expense(4, "1234567890", "Örnek Petrol AŞ", "770.02", "approved", "manual") // tek karar: aday değil
	expense(5, "9876543210", "Örnek Kırtasiye", "760.01", "approved", "vendor_memory")
	expense(6, "9876543210", "Örnek Kırtasiye", "760.01", "approved", "vendor_memory")
	expense(7, "9876543210", "Örnek Kırtasiye", "760.01", "pending", "vendor_memory") // onaysız sayılmaz

	q := db.New(pool)
	svc := New(pool, nopStore{}, &fakeReader{}, nil, engine.New(warnrepo.NewWarnings(q), warnrepo.NewConfig(q)), nil)
	sc := engagementctx.Scope{ID: eng, OrganizationID: org, TaxpayerID: tp}
	cs, err := svc.ReceiptRuleCandidates(ctx, sc)
	must(err)
	if len(cs) != 1 || cs[0].VendorTaxNumber != "1234567890" || cs[0].AccountCode != "770.01" || cs[0].Decisions != 3 {
		t.Fatalf("candidates %+v", cs)
	}

	// Kabul: satıcının yeni fişi kuralın hesabıyla önerilir.
	_, err = svc.DecideReceiptRule(ctx, sc, user, ReceiptRuleDecision{VendorTaxNumber: "1234567890", VendorName: "Örnek Petrol AŞ",
		AccountCode: "770.01", Decision: ReceiptRuleAccepted})
	must(err)
	cs, err = svc.ReceiptRuleCandidates(ctx, sc)
	must(err)
	if len(cs) != 0 {
		t.Fatalf("after accept %+v", cs)
	}
	sg, err := svc.suggester(ctx, sc)
	must(err)
	if m := sg.memory(ctx, "1234567890", 0); m == nil || !m.Rule || m.AccountCode != "770.01" {
		t.Fatalf("memory %+v", m)
	}
	rules, err := svc.ReceiptRules(ctx, sc)
	must(err)
	if len(rules) != 1 || rules[0].AccountCode != "770.01" {
		t.Fatalf("rules %+v", rules)
	}

	// Ret: üçüncü onaydan sonra çıkan aday reddedilince bir daha gelmez.
	expense(8, "9876543210", "Örnek Kırtasiye", "760.01", "approved", "vendor_memory")
	cs, err = svc.ReceiptRuleCandidates(ctx, sc)
	must(err)
	if len(cs) != 1 || cs[0].VendorTaxNumber != "9876543210" {
		t.Fatalf("second candidate %+v", cs)
	}
	_, err = svc.DecideReceiptRule(ctx, sc, user, ReceiptRuleDecision{VendorTaxNumber: "9876543210", AccountCode: "760.01", Decision: ReceiptRuleRejected})
	must(err)
	cs, err = svc.ReceiptRuleCandidates(ctx, sc)
	must(err)
	if len(cs) != 0 {
		t.Fatalf("after reject %+v", cs)
	}
	if _, err := svc.DecideReceiptRule(ctx, sc, user, ReceiptRuleDecision{VendorTaxNumber: "12", AccountCode: "760.01", Decision: ReceiptRuleRejected}); err == nil {
		t.Fatal("bad VKN accepted")
	}
}
