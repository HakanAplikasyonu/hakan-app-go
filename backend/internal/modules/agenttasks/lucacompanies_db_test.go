package agenttasks

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

// Eşleştirme (beta.12): yardımcı Luca firma adlarını gönderir (VKN'siz),
// panel ad benzerliğiyle önerir, müşavirin onayı mükellefe yazılır ve
// görevde taxpayer.luca_label olarak yardımcıya gider.
func TestLucaCompanyMatching(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	agent := e.agent(t, "machine-luca-companies")
	names := []string{"MÜKELLEF A.Ş.", "Başka Firma 1111111111", "  ", "MÜKELLEF A.Ş."}

	// Yardımcı kapalıyken liste alınmaz.
	if _, err := e.svc.SaveLucaCompanies(ctx, e.sc, LucaCompaniesInput{AgentUUID: agent, Names: names}); !errors.Is(err, ErrDisabled) {
		t.Fatalf("save while off = %v", err)
	}
	e.enable(t)
	if _, err := e.svc.SaveLucaCompanies(ctx, e.sc, LucaCompaniesInput{AgentUUID: uuid.New(), Names: names}); !errors.Is(err, ErrAgentUnknown) {
		t.Fatalf("unknown agent = %v", err)
	}
	list, err := e.svc.SaveLucaCompanies(ctx, e.sc, LucaCompaniesInput{AgentUUID: agent, Names: names})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Names) != 2 || list.Names[0] != "Başka Firma" || list.Names[1] != "MÜKELLEF A.Ş." || list.UpdatedAt == nil {
		t.Fatalf("list = %+v", list)
	}

	m, err := e.svc.LucaCompanyMatches(ctx, e.sc)
	if err != nil {
		t.Fatal(err)
	}
	item := findMatch(t, m, e.engID)
	if item.LucaCompanyLabel != nil || len(item.Suggestions) == 0 || item.Suggestions[0].Label != "MÜKELLEF A.Ş." {
		t.Fatalf("item before matching = %+v", item)
	}

	// Doğrulama: boş ad 400, görünmeyen mükellef 404.
	if _, err := e.svc.SaveLucaCompanyMatches(ctx, e.sc, LucaCompanyMatchInput{Items: []LucaCompanyMatchChoice{{EngagementUUID: e.engID, LucaCompanyLabel: "  "}}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty label = %v", err)
	}
	if _, err := e.svc.SaveLucaCompanyMatches(ctx, e.sc, LucaCompanyMatchInput{Items: []LucaCompanyMatchChoice{{EngagementUUID: uuid.New(), LucaCompanyLabel: "X"}}}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown engagement = %v", err)
	}

	m, err = e.svc.SaveLucaCompanyMatches(ctx, e.sc, LucaCompanyMatchInput{Items: []LucaCompanyMatchChoice{{EngagementUUID: e.engID, LucaCompanyLabel: "MÜKELLEF A.Ş."}}})
	if err != nil {
		t.Fatal(err)
	}
	item = findMatch(t, m, e.engID)
	if item.LucaCompanyLabel == nil || *item.LucaCompanyLabel != "MÜKELLEF A.Ş." || item.MatchedAt == nil || len(item.Suggestions) != 0 {
		t.Fatalf("item after matching = %+v", item)
	}
	// Değiştirmek aynı satırı günceller.
	if _, err := e.svc.SaveLucaCompanyMatches(ctx, e.sc, LucaCompanyMatchInput{Items: []LucaCompanyMatchChoice{{EngagementUUID: e.engID, LucaCompanyLabel: "Başka Firma"}}}); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := rls.System(ctx, e.d.Pool, "test: count matches", func(ctx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM luca_company_matches WHERE engagement_id = $1`, e.eng.ID).Scan(&rows)
	}); err != nil || rows != 1 {
		t.Fatalf("match rows = %d %v", rows, err)
	}

	// Görev yardımcıya kayıtlı adı taşır; VKN yine görevde.
	run, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-10"})
	if err != nil {
		t.Fatal(err)
	}
	var bulk Task
	for _, it := range run.Items {
		if it.Kind == KindBulkExport {
			bulk = it
		}
	}
	got, err := e.svc.Get(ctx, e.sc, bulk.UUID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Taxpayer.LucaLabel != "Başka Firma" || got.Taxpayer.TaxID != "1288331521" {
		t.Fatalf("task taxpayer = %+v", got.Taxpayer)
	}
	page, err := e.svc.List(ctx, e.sc, Filter{Kind: KindBulkExport, Limit: 10})
	if err != nil || len(page.Items) != 1 || page.Items[0].Taxpayer.LucaLabel != "Başka Firma" {
		t.Fatalf("list taxpayer = %+v %v", page.Items, err)
	}
}

func findMatch(t *testing.T, m LucaCompanyMatches, eng uuid.UUID) LucaCompanyMatchItem {
	t.Helper()
	for _, it := range m.Items {
		if it.EngagementUUID == eng {
			return it
		}
	}
	t.Fatalf("engagement %s not in %+v", eng, m.Items)
	return LucaCompanyMatchItem{}
}

// Yardımcı firmayı ünvanla tek adaydan seçip VKN'yi doğruladıysa Luca adı
// sonuçla gelir ve mükellefin luca_label'ı olur (VKN gibi sayı saklanmaz);
// sonraki görev bu adı taşır.
func TestLucaLabelLearnedFromResult(t *testing.T) {
	e := setup(t)
	e.enable(t)
	e.importedBefore(t)
	ctx := context.Background()
	task, ag := e.bankTask(t, "machine-learn", "2026-10")
	if _, err := e.svc.Finish(ctx, e.sc, task.UUID, ResultInput{AgentUUID: ag, Outcome: StatusFailed, ErrorCode: "PERIOD_MISMATCH",
		LucaLabel: "ORNEK FIRMA 1111111111"}); err != nil {
		t.Fatal(err)
	}
	m, err := e.svc.LucaCompanyMatches(ctx, e.sc)
	if err != nil {
		t.Fatal(err)
	}
	item := findMatch(t, m, e.engID)
	if item.LucaCompanyLabel == nil || *item.LucaCompanyLabel != "ORNEK FIRMA" {
		t.Fatalf("learned label = %+v", item)
	}
	got, err := e.svc.Get(ctx, e.sc, task.UUID)
	if err != nil || got.Taxpayer.LucaLabel != "ORNEK FIRMA" {
		t.Fatalf("task taxpayer = %+v %v", got.Taxpayer, err)
	}
}
