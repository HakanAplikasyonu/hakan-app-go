package legislation

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

func orgScope(t *testing.T, d *testdb.DB) orgctx.Scope {
	t.Helper()
	id := d.Organization(t)
	var s orgctx.Scope
	if err := d.Pool.QueryRow(context.Background(), `SELECT id, uuid, slug, name FROM organizations WHERE id = $1`, id).
		Scan(&s.ID, &s.UUID, &s.Slug, &s.Name); err != nil {
		t.Fatal(err)
	}
	return s
}

// Onaylanan madde (#1167): ofis kendi paylaşımını görür, paylaşım sayılır
// (toplu da), herkese açık sayfa ofisin kısa adıyla açılır ve görüntülenme
// sayılır; başka ofisin paylaşımı görünmez.
func TestLegislationPostsAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	d := testdb.Open(t)
	user := d.User(t)
	a, b := orgScope(t, d), orgScope(t, d)
	svc := New(d.Pool, nil, nil, Config{}, nil)
	svc.now = func() time.Time { return time.Date(2026, 12, 12, 8, 0, 0, 0, Istanbul) }
	if _, err := svc.Store(ctx, Parse(fixture(t), day11, false, DefaultBaseURL), "resmigazete"); err != nil {
		t.Fatal(err)
	}
	page, err := svc.List(ctx, a, user, ListFilter{RelevantOnly: true, Limit: 2})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("list: %+v %v", page, err)
	}
	ref1, err := svc.Approve(ctx, a, user, page.Items[0].UUID, PostInput{Title: "Birinci", Note: "Not bir."})
	if err != nil {
		t.Fatal(err)
	}
	ref2, err := svc.Approve(ctx, a, user, page.Items[1].UUID, PostInput{Title: "İkinci"})
	if err != nil {
		t.Fatal(err)
	}

	p, err := svc.Post(ctx, a, ref1.UUID)
	if err != nil || p.Title != "Birinci" || p.Note != "Not bir." || p.Status != "published" ||
		p.Item.UUID != page.Items[0].UUID || p.Item.URL == "" {
		t.Fatalf("post: %+v %v", p, err)
	}
	if _, err := svc.Post(ctx, b, ref1.UUID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other office post: %v", err)
	}

	if n, err := svc.CountShare(ctx, a, []uuid.UUID{ref1.UUID, ref2.UUID}, "whatsapp"); err != nil || n != 2 {
		t.Fatalf("bulk share: %d %v", n, err)
	}
	if n, err := svc.CountShare(ctx, a, []uuid.UUID{ref1.UUID}, "copy"); err != nil || n != 1 {
		t.Fatalf("share: %d %v", n, err)
	}
	if _, err := svc.CountShare(ctx, b, []uuid.UUID{ref1.UUID}, "copy"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other office share: %v", err)
	}
	if _, err := svc.CountShare(ctx, a, []uuid.UUID{ref1.UUID}, "faks"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad channel: %v", err)
	}
	if _, err := svc.CountShare(ctx, a, nil, "copy"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("no posts: %v", err)
	}

	pub, err := svc.Public(ctx, a.Slug, ref1.UUID)
	if err != nil || pub.Title != "Birinci" || pub.Item.URL != p.Item.URL {
		t.Fatalf("public: %+v %v", pub, err)
	}
	if _, err := svc.Public(ctx, b.Slug, ref1.UUID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("public under other slug: %v", err)
	}
	if p, err = svc.Post(ctx, a, ref1.UUID); err != nil || p.ShareCount != 2 || p.ViewCount != 1 {
		t.Fatalf("counts: %+v %v", p, err)
	}

	// Yayınlananlar: yeniden eskiye, toplamlarla; başka ofis boş görür.
	arch, err := svc.Posts(ctx, a, 1, 0)
	if err != nil || arch.Total != 2 || arch.Shares != 3 || arch.Views != 1 || len(arch.Items) != 1 ||
		arch.Items[0].UUID != ref2.UUID {
		t.Fatalf("archive: %+v %v", arch, err)
	}
	if other, err := svc.Posts(ctx, b, 50, 0); err != nil || other.Total != 0 || len(other.Items) != 0 {
		t.Fatalf("other archive: %+v %v", other, err)
	}

	// Düzenle ve geri çek: herkese açık sayfa kapanır, geri alınınca açılır.
	up, err := svc.UpdatePost(ctx, a, user, ref1.UUID, PostUpdate{Title: " Yeni başlık ", Note: "Yeni not.", Status: "withdrawn"})
	if err != nil || up.Title != "Yeni başlık" || up.Status != "withdrawn" || up.ShareCount != 2 {
		t.Fatalf("withdraw: %+v %v", up, err)
	}
	if _, err := svc.Public(ctx, a.Slug, ref1.UUID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("withdrawn public: %v", err)
	}
	if _, err := svc.UpdatePost(ctx, a, user, ref1.UUID, PostUpdate{Title: "X", Status: "published"}); err != nil {
		t.Fatal(err)
	}
	if pub, err := svc.Public(ctx, a.Slug, ref1.UUID); err != nil || pub.Title != "X" {
		t.Fatalf("republished: %+v %v", pub, err)
	}
	if _, err := svc.UpdatePost(ctx, a, user, ref1.UUID, PostUpdate{Title: "X", Status: "taslak"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad status: %v", err)
	}
	if _, err := svc.UpdatePost(ctx, a, user, ref1.UUID, PostUpdate{Title: "", Status: "published"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty title: %v", err)
	}
	if _, err := svc.UpdatePost(ctx, b, user, ref1.UUID, PostUpdate{Title: "X", Status: "published"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other office update: %v", err)
	}
}
