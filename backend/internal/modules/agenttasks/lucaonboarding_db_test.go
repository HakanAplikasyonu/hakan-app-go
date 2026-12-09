package agenttasks

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

// Luca'dan kurulum (göç 000283): yardımcının firma listesindeki VKN'lerle
// bağlanmamış firmalar listelenir, "Hesap planlarını Luca'dan çek" bağlı
// mükellefler için tek iş sırasında okuma açar, okunan plan saklanır ve
// HAKAN'da plan yoksa ilk plan olur. Uydurma veri; gerçek mükellef yok.
func TestLucaOnboardingChartReads(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tp2 := e.d.Taxpayer(t, "legal", "9000000017")
	eng2 := e.d.Engagement(t, e.sc.OrganizationID, tp2)
	var eng2UUID uuid.UUID
	if err := e.d.Pool.QueryRow(ctx, `SELECT uuid FROM engagements WHERE id = $1`, eng2).Scan(&eng2UUID); err != nil {
		t.Fatal(err)
	}

	if _, err := e.svc.StartChartReads(ctx, e.sc, ChartReadsInput{}); !errors.Is(err, ErrDisabled) {
		t.Fatalf("helper off = %v", err)
	}
	e.enable(t)
	if _, err := e.svc.StartChartReads(ctx, e.sc, ChartReadsInput{}); !errors.Is(err, ErrNoRunner) {
		t.Fatalf("no runner computer = %v", err)
	}
	ag := e.agent(t, "machine-luca-onboarding")
	if err := e.svc.TouchHelper(ctx, e.sc, ag); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SaveLucaCompanies(ctx, e.sc, LucaCompaniesInput{AgentUUID: ag,
		Names: []string{"MÜKELLEF A.Ş."},
		Companies: []LucaCompanyEntry{
			{Name: "Örnek Ticaret Ltd. Şti. 9000000017", TaxID: "9000000017"},
			{Name: "Deneme Gıda A.Ş.", TaxID: "9000000025"},
			{Name: "Elle Firma", TaxID: "9000000041"},
		}}); err != nil {
		t.Fatal(err)
	}
	view, err := e.svc.LucaOnboarding(ctx, e.sc)
	if err != nil {
		t.Fatal(err)
	}
	if view.CompanyCount != 4 || view.UnlinkedTaxpayers != 2 || len(view.Taxpayers) != 0 || len(view.Firms) != 4 {
		t.Fatalf("view before linking = %+v", view)
	}
	if f := view.Firms[0]; f.Status != FirmLink || f.EngagementUUID == nil || *f.EngagementUUID != eng2UUID {
		t.Fatalf("link firm = %+v", f)
	}
	if f := view.Firms[1]; f.Status != FirmAdd || f.TaxID == nil || *f.TaxID != "9000000025" {
		t.Fatalf("add firm = %+v", f)
	}

	// Ofis tek tıkla bağlar (mevcut eşleştirme ucu).
	if _, err := e.svc.SaveLucaCompanyMatches(ctx, e.sc, LucaCompanyMatchInput{Items: []LucaCompanyMatchChoice{
		{EngagementUUID: eng2UUID, LucaCompanyLabel: "Örnek Ticaret Ltd. Şti."},
		{EngagementUUID: e.engID, LucaCompanyLabel: "MÜKELLEF A.Ş."},
	}}); err != nil {
		t.Fatal(err)
	}
	view, err = e.svc.LucaOnboarding(ctx, e.sc)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Taxpayers) != 2 || view.Progress.Total != 2 || view.Progress.NotRead != 2 || len(view.Firms) != 2 {
		t.Fatalf("view after linking = %+v", view)
	}

	res, err := e.svc.StartChartReads(ctx, e.sc, ChartReadsInput{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Queued != 2 || res.RunUUID == nil || res.Onboarding.Progress.Queued != 2 {
		t.Fatalf("start = %+v", res)
	}
	again, err := e.svc.StartChartReads(ctx, e.sc, ChartReadsInput{})
	if err != nil || again.Queued != 0 || again.Skipped != 2 {
		t.Fatalf("second press = %+v %v", again, err)
	}
	page, err := e.svc.List(ctx, e.sc, Filter{Kind: KindChartRead, OpenOnly: true, Limit: 10})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("open readings = %+v %v", page.Items, err)
	}
	var first, second Task
	for _, it := range page.Items {
		if it.RunUUID == nil || *it.RunUUID != *res.RunUUID || !it.Approved {
			t.Fatalf("reading %+v", it)
		}
		switch it.Sequence {
		case 1:
			first = it
		case 2:
			second = it
		}
	}
	if first.EngagementUUID != e.engID || second.EngagementUUID != eng2UUID {
		t.Fatalf("order = %s, %s", first.EngagementUUID, second.EngagementUUID)
	}

	// Birer birer: ilki bitmeden ikincisi alınmaz.
	if _, err := e.svc.Claim(ctx, e.sc, second.UUID, ag); !errors.Is(err, ErrNotReady) {
		t.Fatalf("second before first = %v", err)
	}
	if _, err := e.svc.Claim(ctx, e.sc, first.UUID, ag); err != nil {
		t.Fatal(err)
	}
	// Yardımcı haftalarca kapalı kalsa da sıradaki okuma "almadı" diye kapanmaz.
	if n, err := e.svc.SweepUntakenTasks(ctx, time.Now().Add(24*time.Hour)); err != nil || n != 0 {
		t.Fatalf("untaken sweep = %d %v", n, err)
	}
	if _, err := e.svc.Finish(ctx, e.sc, first.UUID, ResultInput{AgentUUID: ag, Outcome: StatusDone}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("done without plan = %v", err)
	}
	full := &PlanReport{
		Classes: []PlanClass{{Class: "1", Complete: true}, {Class: "6", Complete: true}},
		Accounts: []ae.ChartAccount{
			{Code: "100", Name: "Kasa"}, {Code: "100.01", Name: "TL Kasa", Leaf: true},
			{Code: "600", Name: "Yurt İçi Satışlar"}, {Code: "600.01", Name: "Yurt İçi Satışlar", Leaf: true},
		},
	}
	done, err := e.svc.Finish(ctx, e.sc, first.UUID, ResultInput{AgentUUID: ag, Outcome: StatusDone, Plan: full})
	if err != nil || done.Status != StatusDone {
		t.Fatalf("finish first = %+v %v", done, err)
	}

	// İkinci firmada 6. sınıf yarım okundu.
	if _, err := e.svc.Claim(ctx, e.sc, second.UUID, ag); err != nil {
		t.Fatal(err)
	}
	half := &PlanReport{
		Classes:  []PlanClass{{Class: "1", Complete: true}, {Class: "6", Complete: false}},
		Accounts: []ae.ChartAccount{{Code: "100", Name: "Kasa"}, {Code: "100.01", Name: "TL Kasa", Leaf: true}},
	}
	if _, err := e.svc.Finish(ctx, e.sc, second.UUID, ResultInput{AgentUUID: ag, Outcome: StatusDone, Plan: half}); err != nil {
		t.Fatal(err)
	}

	view, err = e.svc.LucaOnboarding(ctx, e.sc)
	if err != nil {
		t.Fatal(err)
	}
	if view.Progress.Done != 1 || view.Progress.Incomplete != 1 {
		t.Fatalf("progress = %+v", view.Progress)
	}
	for _, tp := range view.Taxpayers {
		switch tp.EngagementUUID {
		case e.engID:
			if tp.State != ChartDone || tp.ChartAccounts != 4 || tp.PlanAccounts != 4 || tp.ChartReadAt == nil {
				t.Fatalf("first taxpayer = %+v", tp)
			}
		case eng2UUID:
			// Yarım okuma plana yazılmaz.
			if tp.State != ChartIncomplete || tp.ChartAccounts != 2 || tp.PlanAccounts != 0 || tp.IncompleteClass != 1 {
				t.Fatalf("second taxpayer = %+v", tp)
			}
		}
	}
	var format string
	if err := rls.System(ctx, e.d.Pool, "test: seeded plan", func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT source_format FROM account_plan_imports WHERE engagement_id = $1`, e.eng.ID).Scan(&format)
	}); err != nil || format != lucaScreenFormat {
		t.Fatalf("seeded plan format = %q %v", format, err)
	}

	// Yenile: tam okunan da sıraya girer; HAKAN'daki plan yerinde kalır.
	res, err = e.svc.StartChartReads(ctx, e.sc, ChartReadsInput{EngagementUUIDs: []uuid.UUID{e.engID}, Refresh: true})
	if err != nil || res.Queued != 1 {
		t.Fatalf("refresh = %+v %v", res, err)
	}
	page, err = e.svc.List(ctx, e.sc, Filter{Kind: KindChartRead, OpenOnly: true, Limit: 10})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("refresh reading = %+v %v", page.Items, err)
	}
	if _, err := e.svc.Claim(ctx, e.sc, page.Items[0].UUID, ag); err != nil {
		t.Fatal(err)
	}
	more := &PlanReport{Classes: full.Classes, Accounts: append(append([]ae.ChartAccount{}, full.Accounts...), ae.ChartAccount{Code: "100.02", Name: "Döviz Kasa", Leaf: true})}
	if _, err := e.svc.Finish(ctx, e.sc, page.Items[0].UUID, ResultInput{AgentUUID: ag, Outcome: StatusDone, Plan: more}); err != nil {
		t.Fatal(err)
	}
	var imports, planAccounts int
	if err := rls.System(ctx, e.d.Pool, "test: plan kept", func(ctx context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM account_plan_imports WHERE engagement_id = $1`, e.eng.ID).Scan(&imports); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT count(*) FROM account_plan_accounts WHERE engagement_id = $1`, e.eng.ID).Scan(&planAccounts)
	}); err != nil || imports != 1 || planAccounts != 4 {
		t.Fatalf("plan after refresh: imports = %d accounts = %d %v", imports, planAccounts, err)
	}

	// Sırayı durdur: alınmamış okumalar iptal edilir; başka türe plan gitmez.
	res, err = e.svc.StartChartReads(ctx, e.sc, ChartReadsInput{Refresh: true})
	if err != nil || res.Queued != 2 {
		t.Fatalf("restart = %+v %v", res, err)
	}
	if n, err := e.svc.CancelChartReads(ctx, e.sc); err != nil || n != 2 {
		t.Fatalf("cancel = %d %v", n, err)
	}
	view, err = e.svc.LucaOnboarding(ctx, e.sc)
	if err != nil || view.Progress.Queued != 0 || view.Progress.Done != 1 || view.Progress.Incomplete != 1 {
		t.Fatalf("after cancel = %+v %v", view.Progress, err)
	}
}

// D1b: Luca listesindeki VKN yalnız ofisin kendi listesi olarak saklanır.
// Başka ofisin mükellefinin VKN'si ile platformda olmayan bir VKN aynı
// yanıtı alır ve kurulum kartında ikisi de "ekle" görünür.
func TestLucaCompanyTaxIDsRevealNothing(t *testing.T) {
	e := setup(t)
	e.enable(t)
	ctx := context.Background()
	otherOrg := e.d.Organization(t)
	elsewhere := e.d.Taxpayer(t, "legal", "9000000033")
	e.d.Engagement(t, otherOrg, elsewhere)
	ag := e.agent(t, "machine-luca-d1b")

	known, err := e.svc.SaveLucaCompanies(ctx, e.sc, LucaCompaniesInput{AgentUUID: ag,
		Companies: []LucaCompanyEntry{{Name: "Başka Ofisteki Firma", TaxID: "9000000033"}}})
	if err != nil {
		t.Fatal(err)
	}
	unknown, err := e.svc.SaveLucaCompanies(ctx, e.sc, LucaCompaniesInput{AgentUUID: ag,
		Companies: []LucaCompanyEntry{{Name: "Başka Ofisteki Firma", TaxID: "9000000040"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(known.Names) != 1 || len(unknown.Names) != 1 || known.Names[0] != unknown.Names[0] {
		t.Fatalf("answers differ: %+v / %+v", known, unknown)
	}
	for _, id := range []string{"9000000033", "9000000040"} {
		if _, err := e.svc.SaveLucaCompanies(ctx, e.sc, LucaCompaniesInput{AgentUUID: ag,
			Companies: []LucaCompanyEntry{{Name: "Başka Ofisteki Firma", TaxID: id}}}); err != nil {
			t.Fatal(err)
		}
		view, err := e.svc.LucaOnboarding(ctx, e.sc)
		if err != nil {
			t.Fatal(err)
		}
		if len(view.Firms) != 1 || view.Firms[0].Status != FirmAdd || view.Firms[0].EngagementUUID != nil {
			t.Fatalf("firm with %s = %+v", id, view.Firms)
		}
	}
	if _, err := e.svc.PutSettings(ctx, e.sc, Settings{LucaEnabled: false}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SaveLucaCompanies(ctx, e.sc, LucaCompaniesInput{AgentUUID: ag,
		Companies: []LucaCompanyEntry{{Name: "Başka Ofisteki Firma", TaxID: "9000000033"}}}); !errors.Is(err, ErrDisabled) {
		t.Fatalf("helper off = %v", err)
	}
}

// Okumada eşleşmeyen sonuç: hesap planı başka görev türüne gönderilemez,
// yardımcının "kontrol edin" yanıtı okumada başarısız sayılır.
func TestChartReadResultRules(t *testing.T) {
	e := setup(t)
	e.enable(t)
	e.importedBefore(t)
	ctx := context.Background()
	task, ag := e.bankTask(t, "machine-chart-rules", "2026-10")
	if err := e.svc.TouchHelper(ctx, e.sc, ag); err != nil {
		t.Fatal(err)
	}
	plan := &PlanReport{Classes: []PlanClass{{Class: "1", Complete: true}}, Accounts: []ae.ChartAccount{{Code: "100", Name: "Kasa"}}}
	if _, err := e.svc.Finish(ctx, e.sc, task.UUID, ResultInput{AgentUUID: ag, Outcome: StatusFailed, Plan: plan}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("plan on a bulk export = %v", err)
	}
	if _, err := e.svc.SaveLucaCompanyMatches(ctx, e.sc, LucaCompanyMatchInput{Items: []LucaCompanyMatchChoice{
		{EngagementUUID: e.engID, LucaCompanyLabel: "MÜKELLEF A.Ş."},
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Finish(ctx, e.sc, task.UUID, ResultInput{AgentUUID: ag, Outcome: StatusFailed, ErrorCode: "SCREEN_CHANGED"}); err != nil {
		t.Fatal(err)
	}
	res, err := e.svc.StartChartReads(ctx, e.sc, ChartReadsInput{})
	if err != nil || res.Queued != 1 {
		t.Fatalf("start = %+v %v", res, err)
	}
	page, err := e.svc.List(ctx, e.sc, Filter{Kind: KindChartRead, OpenOnly: true, Limit: 10})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("reading = %+v %v", page.Items, err)
	}
	if _, err := e.svc.Claim(ctx, e.sc, page.Items[0].UUID, ag); err != nil {
		t.Fatal(err)
	}
	got, err := e.svc.Finish(ctx, e.sc, page.Items[0].UUID, ResultInput{AgentUUID: ag, Outcome: StatusNeedsCheck, ErrorCode: "SCREEN_CHANGED"})
	if err != nil || got.Status != StatusFailed {
		t.Fatalf("needs_check reading = %+v %v", got, err)
	}
	view, err := e.svc.LucaOnboarding(ctx, e.sc)
	if err != nil || len(view.Taxpayers) != 1 || view.Taxpayers[0].State != ChartFailed || view.Taxpayers[0].ErrorCode != "SCREEN_CHANGED" {
		t.Fatalf("failed reading view = %+v %v", view.Taxpayers, err)
	}
}
