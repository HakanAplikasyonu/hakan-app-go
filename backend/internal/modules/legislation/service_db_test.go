package legislation

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/provider"
	aiusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// fixtureSource serves the synthetic 11 December page for that day only.
type fixtureSource struct {
	page  []byte
	calls int
}

func (f *fixtureSource) Index(_ context.Context, d time.Time, _, repeated bool) ([]byte, error) {
	f.calls++
	if repeated || !d.Equal(day11) {
		return nil, ErrNoIssue
	}
	return f.page, nil
}

type fakeAI struct {
	calls int
	orgs  []int64
}

func (*fakeAI) Enabled() bool { return true }

func (f *fakeAI) Complete(_ context.Context, c aiusecase.Call) (aiusecase.Result, error) {
	f.calls++
	f.orgs = append(f.orgs, c.OrganizationID)
	return aiusecase.Result{Message: provider.Message{Role: provider.RoleAssistant,
		Content: []provider.Block{provider.TextBlock("KDV uygulamasında değişiklik yapıldı; KDV mükelleflerini ilgilendirir.")}}}, nil
}

// Mevzuat akışı (#1167): fihrist bir kez saklanır, ofise ilgili / tümü
// süzgeciyle ve "yeni" işaretiyle listelenir; AI notu yalnız ilgili
// maddeye, günlük sınıra kadar yazılır ve herkes için saklanır; onay ofis
// başına birdir. Veriler uydurmadır, ağa çıkılmaz.
func TestLegislationAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	d := testdb.Open(t)
	user := d.User(t)
	a := orgctx.Scope{ID: d.Organization(t), Slug: "ornek-ofis", Name: "Örnek Mali Müşavirlik"}
	b := orgctx.Scope{ID: d.Organization(t), Slug: "baska-ofis", Name: "Başka Ofis"}
	src := &fixtureSource{page: fixture(t)}
	ai := &fakeAI{}
	svc := New(d.Pool, src, ai, Config{AISummary: true, AIDailyMax: 1}, nil)
	now := time.Date(2026, 12, 12, 8, 0, 0, 0, Istanbul)
	svc.now = func() time.Time { return now }

	// 12 Aralık henüz yok (sayfa 11'in sayısı değil); 11 Aralık saklanır.
	n, err := svc.Fetch(ctx)
	if err != nil || n != 9 {
		t.Fatalf("fetch: %d %v", n, err)
	}
	// İkinci çekme: dün artık dolu, bir şey eklenmez.
	if n, err := svc.Fetch(ctx); err != nil || n != 0 {
		t.Fatalf("refetch: %d %v", n, err)
	}
	if n, err := svc.Store(ctx, Parse(fixture(t), day11, false, DefaultBaseURL), "resmigazete"); err != nil || n != 0 {
		t.Fatalf("store again: %d %v", n, err)
	}

	page, err := svc.List(ctx, a, user, ListFilter{RelevantOnly: true, Limit: 50})
	if err != nil || page.Total != 6 || len(page.Items) != 6 || page.NewCount != 6 || !page.SummariesOn {
		t.Fatalf("relevant: %+v %v", page, err)
	}
	all, err := svc.List(ctx, a, user, ListFilter{Limit: 2, Offset: 0})
	if err != nil || all.Total != 9 || len(all.Items) != 2 || all.Items[0].Relevant {
		t.Fatalf("all: %+v %v", all, err)
	}
	kdv := page.Items[3]
	if kdv.Tags[0] != "KDV" || !kdv.New || kdv.Post != nil || kdv.IssueDate != "2026-12-11" {
		t.Fatalf("kdv item: %+v", kdv)
	}

	// Sayfa açıldı: artık yeni yok.
	if err := svc.MarkSeen(ctx, a, user); err != nil {
		t.Fatal(err)
	}
	svc.now = func() time.Time { return time.Now().Add(time.Minute) }
	page, err = svc.List(ctx, a, user, ListFilter{RelevantOnly: true, Limit: 50})
	if err != nil || page.NewCount != 0 || page.Items[0].New {
		t.Fatalf("after seen: %+v %v", page, err)
	}
	svc.now = func() time.Time { return now }

	// AI notu: ilgili maddeye yazılır, ikinci istek saklananı döner.
	s, err := svc.Summary(ctx, a, user, kdv.UUID)
	if err != nil || s.Status != SummaryReady || s.Summary == nil || ai.calls != 1 || ai.orgs[0] != a.ID {
		t.Fatalf("summary: %+v %v (calls %d)", s, err, ai.calls)
	}
	if s, err := svc.Summary(ctx, b, user, kdv.UUID); err != nil || s.Status != SummaryReady || ai.calls != 1 {
		t.Fatalf("cached summary: %+v %v", s, err)
	}
	// Günlük sınır (1) doldu.
	sgk := page.Items[1]
	if s, err := svc.Summary(ctx, a, user, sgk.UUID); err != nil || s.Status != SummaryLimit || ai.calls != 1 {
		t.Fatalf("limit: %+v %v", s, err)
	}
	// İlgisiz maddeye not yazılmaz.
	irrelevant := all.Items[0]
	if s, err := svc.Summary(ctx, a, user, irrelevant.UUID); err != nil || s.Status != SummaryNotRelevant {
		t.Fatalf("irrelevant: %+v %v", s, err)
	}
	if _, err := svc.Summary(ctx, a, user, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
	off := New(d.Pool, nil, ai, Config{AISummary: false, AIDailyMax: 5}, nil)
	if s, err := off.Summary(ctx, a, user, sgk.UUID); err != nil || s.Status != SummaryOff {
		t.Fatalf("ai off: %+v %v", s, err)
	}

	// Onay: ofis başına bir; başka ofis kendi onayını verir.
	if _, err := svc.Approve(ctx, a, user, kdv.UUID, PostInput{Title: "  "}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty title: %v", err)
	}
	post, err := svc.Approve(ctx, a, user, kdv.UUID, PostInput{Title: "KDV tebliğinde değişiklik", Note: *s.Summary})
	if err != nil || post.Status != "published" {
		t.Fatalf("approve: %+v %v", post, err)
	}
	if _, err := svc.Approve(ctx, a, user, kdv.UUID, PostInput{Title: "Yine"}); !errors.Is(err, ErrAlreadyApproved) {
		t.Fatalf("twice: %v", err)
	}
	if _, err := svc.Approve(ctx, b, user, kdv.UUID, PostInput{Title: "Başka ofisin başlığı"}); err != nil {
		t.Fatalf("other office: %v", err)
	}
	if _, err := svc.Approve(ctx, a, user, uuid.New(), PostInput{Title: "Yok"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown item: %v", err)
	}
	page, err = svc.List(ctx, a, user, ListFilter{RelevantOnly: true, Limit: 50})
	if err != nil || page.Items[3].Post == nil || page.Items[3].Post.UUID != post.UUID || page.Items[3].Summary == nil {
		t.Fatalf("listed approval: %+v %v", page.Items[3], err)
	}

	// Süzgeçler (ilgili maddeler içinde): arama, kategori, tarih, durum;
	// toplam süzülmüş sayıdır.
	day12 := day11.AddDate(0, 0, 1)
	for name, c := range map[string]struct {
		f    ListFilter
		want int64
	}{
		"search":         {ListFilter{Search: "katma"}, 1},
		"search like":    {ListFilter{Search: "%"}, 0},
		"category":       {ListFilter{Category: "ticaret"}, 2},
		"category vergi": {ListFilter{Category: "vergi"}, 2},
		"approved":       {ListFilter{Status: "approved"}, 1},
		"published":      {ListFilter{Status: "published"}, 1},
		"pending":        {ListFilter{Status: "pending"}, 5},
		"new after seen": {ListFilter{Status: "new"}, 0},
		"from":           {ListFilter{From: day12}, 0},
		"to":             {ListFilter{To: day11}, 6},
		"combined":       {ListFilter{Category: "vergi", Status: "pending", From: day11, To: day11}, 1},
	} {
		c.f.RelevantOnly, c.f.Limit = true, 50
		got, err := svc.List(ctx, a, user, c.f)
		if err != nil || got.Total != c.want || int64(len(got.Items)) != c.want {
			t.Errorf("%s: total %d, %d items, want %d (%v)", name, got.Total, len(got.Items), c.want, err)
		}
	}
}
