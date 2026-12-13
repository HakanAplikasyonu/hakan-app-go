package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/demo"
	authmodel "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/auth/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/effort"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ledgers"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/legislation"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/officesite"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// TestSeedNewOfficePages (#1167): the demo office's site is published
// with its articles and legislation posts, the e-Defter page shows every
// status and the effort report of both months has money and a loss; a
// second run of the steps adds nothing.
func TestSeedNewOfficePages(t *testing.T) {
	d := testdb.Open(t)
	ctx := context.Background()
	if err := seed(ctx, d.Pool, "Demo-Test-1!", ""); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	var org orgctx.Scope
	if err := d.Pool.QueryRow(ctx, `SELECT id, uuid, slug, name FROM organizations WHERE slug = $1`, demo.OrgSlug).
		Scan(&org.ID, &org.UUID, &org.Slug, &org.Name); err != nil {
		t.Fatal(err)
	}

	// Web sitesi: yayında, iki yazı, Mevzuat bloğunda üç madde.
	site, err := officesite.New(d.Pool, "", "").WithBrand(nil, legislation.New(d.Pool, nil, nil, legislation.Config{}, nil)).
		Published(ctx, officesite.SubdomainFor(demo.OrgSlug))
	if err != nil {
		t.Fatalf("published site: %v", err)
	}
	articles := 0
	for _, b := range site.Site.Blocks {
		if b.Kind == officesite.KindArticles {
			articles = len(b.Items)
		}
	}
	if articles != 2 {
		t.Errorf("articles = %d, want 2", articles)
	}
	if len(site.Legislation) != 3 {
		t.Errorf("site legislation posts = %d, want 3", len(site.Legislation))
	}
	if n := count(t, d, `SELECT count(*) FROM legislation_items WHERE source = 'demo' AND relevant AND summary IS NOT NULL AND summarized_at IS NULL`); n < 7 {
		t.Errorf("demo summaries = %d, want ≥ 7", n)
	}

	// e-Defter: üç mükellef, bütün durumlar.
	var office ledgers.Office
	statuses := map[string]int{}
	var rep, prev effort.Report
	err = rls.System(ctx, d.Pool, "test: demo pages", func(ctx context.Context, _ pgx.Tx) error {
		svc := ledgers.New(database.NewQueries(d.Pool), payrollStore{up: seedStore}, nil)
		var err error
		if office, err = svc.OfficeEDefter(ctx, ledgers.OfficeFilter{OrganizationID: org.ID, AllEngagements: true}); err != nil {
			return err
		}
		ef := effort.New(database.NewQueries(d.Pool))
		caller := effort.Caller{OrganizationID: org.ID, Manager: true}
		m := now.In(effort.Istanbul)
		if rep, err = ef.Report(ctx, caller, m.Format("2006-01")); err != nil {
			return err
		}
		first := time.Date(m.Year(), m.Month(), 1, 12, 0, 0, 0, effort.Istanbul)
		prev, err = ef.Report(ctx, caller, first.AddDate(0, -1, 0).Format("2006-01"))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if office.Taxpayers != 3 {
		t.Errorf("e-defter taxpayers = %d, want 3", office.Taxpayers)
	}
	for _, r := range office.Items {
		for _, p := range r.Periods {
			statuses[p.Status]++
		}
	}
	for _, s := range []string{ledgers.EDefterComplete, ledgers.EDefterBeratWaiting, ledgers.EDefterMissing, ledgers.EDefterOverdue} {
		// Ocak–Mayıs arası bazı aylar geçen yılda kalır; dönem tablosu
		// son biten ayın yılını gösterir.
		if statuses[s] == 0 && now.In(effort.Istanbul).Month() > time.June {
			t.Errorf("no %s period on the e-Defter page: %v", s, statuses)
		}
	}

	// Efor: geçen ay 6 mükellef, maliyet ve ücret; Çelik zararda.
	if len(prev.Rows) != 6 {
		t.Errorf("previous month effort rows = %d, want 6", len(prev.Rows))
	}
	loss := 0
	for _, r := range prev.Rows {
		if r.Cost == nil || r.Fee == nil || r.Margin == nil || r.CostMissing {
			t.Errorf("%s: cost %v fee %v margin %v", r.TaxpayerTitle, r.Cost, r.Fee, r.Margin)
			continue
		}
		if decimal.RequireFromString(*r.Margin).IsNegative() {
			loss++
			if !strings.Contains(r.TaxpayerTitle, "Çelik") {
				t.Errorf("unexpected loss: %s %s", r.TaxpayerTitle, *r.Margin)
			}
		}
	}
	if loss != 1 {
		t.Errorf("loss-making taxpayers = %d, want 1", loss)
	}
	if len(prev.Staff) < 3 {
		t.Errorf("previous month staff = %d, want 3", len(prev.Staff))
	}
	if now.In(effort.Istanbul).Day() > 7 && len(rep.Rows) == 0 {
		t.Error("current month effort is empty")
	}

	// İkinci çalıştırma çoğaltmaz.
	tables := []string{"legislation_posts", "ledger_files", "effort_sessions", "effort_fees", "effort_rates", "office_sites"}
	before := map[string]int{}
	for _, tb := range tables {
		before[tb] = count(t, d, `SELECT count(*) FROM `+tb+` WHERE organization_id = $1`, org.ID)
	}
	byEmail := map[string]authmodel.User{}
	for _, m := range demo.Members {
		var u authmodel.User
		if err := d.Pool.QueryRow(ctx, `SELECT id, uuid FROM users WHERE email = $1`, m.Email).Scan(&u.ID, &u.UUID); err != nil {
			t.Fatal(err)
		}
		byEmail[m.Email] = u
	}
	owner := byEmail[demo.Members[0].Email].ID
	if err := seedLegislation(ctx, d.Pool, now); err != nil {
		t.Fatal(err)
	}
	if err := seedLegislationPosts(ctx, d.Pool, org, owner, now); err != nil {
		t.Fatal(err)
	}
	if err := seedOfficeSite(ctx, d.Pool, org, owner, now); err != nil {
		t.Fatal(err)
	}
	if err := seedEDefter(ctx, d.Pool, org.ID, owner, now); err != nil {
		t.Fatal(err)
	}
	if err := seedEffort(ctx, d.Pool, org.ID, byEmail, now); err != nil {
		t.Fatal(err)
	}
	for _, tb := range tables {
		if n := count(t, d, `SELECT count(*) FROM `+tb+` WHERE organization_id = $1`, org.ID); n != before[tb] {
			t.Errorf("%s: %d rows after a second run, want %d", tb, n, before[tb])
		}
	}

	// -reset hepsini kaldırır.
	if err := dropDemo(ctx, d.Pool); err != nil {
		t.Fatal(err)
	}
	for _, tb := range tables {
		if n := count(t, d, `SELECT count(*) FROM `+tb+` WHERE organization_id = $1`, org.ID); n != 0 {
			t.Errorf("%s: %d rows after reset", tb, n)
		}
	}
}
