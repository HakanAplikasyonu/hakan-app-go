package officesite

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/brandkit"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/legislation"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

func extrasScope(t *testing.T, d *testdb.DB) orgctx.Scope {
	t.Helper()
	id := d.Organization(t)
	var s orgctx.Scope
	if err := d.Pool.QueryRow(context.Background(), `SELECT id, uuid, slug, name FROM organizations WHERE id = $1`, id).
		Scan(&s.ID, &s.UUID, &s.Slug, &s.Name); err != nil {
		t.Fatal(err)
	}
	return s
}

// #1167: site görselleri ofise aittir, yayındaki sitede herkese açılır;
// "Mükellefimiz olun" başvurusu yalnız yayındaki siteye gider ve yalnız o
// ofisin listesinde görünür; yayındaki site markayı ve mevzuat listesini
// taşır. Veriler uydurmadır.
func TestSiteExtrasAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	d := testdb.Open(t)
	user := d.User(t)
	a, b := extrasScope(t, d), extrasScope(t, d)
	svc := New(d.Pool, "", "https://app.example.com").
		WithBrand(brandkit.New(d.Pool), legislation.New(d.Pool, nil, nil, legislation.Config{}, nil))

	// Images: the office sees its own; not public before publishing.
	img, err := svc.AddImage(ctx, a, user, "organizations/x/site-images/y.png", "image/png", 1234)
	if err != nil || img.UUID == uuid.Nil {
		t.Fatalf("add image: %+v %v", img, err)
	}
	if key, mime, err := svc.TenantImage(ctx, a, img.UUID); err != nil || key == "" || mime != "image/png" {
		t.Fatalf("tenant image: %q %q %v", key, mime, err)
	}
	if _, _, err := svc.TenantImage(ctx, b, img.UUID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other office's image: %v", err)
	}

	sub := SubdomainFor(a.Slug)
	draft := Default(a.Name)
	draft.Blocks[0].Image = img.UUID.String()
	if _, err := svc.Save(ctx, a, user, SaveInput{Subdomain: sub, Draft: draft}); err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, _, err := svc.PublicImage(ctx, sub, img.UUID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("image before publish: %v", err)
	}
	in := ApplyInput{Name: "Ayşe Örnek", Email: "ayse@example.com", Company: "Örnek Ticaret", Message: "Görüşmek isterim.", Consent: true}
	if err := svc.Apply(ctx, sub, in); !errors.Is(err, ErrNotFound) {
		t.Fatalf("apply before publish: %v", err)
	}
	if _, err := svc.Publish(ctx, a, user); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if key, _, err := svc.PublicImage(ctx, sub, img.UUID); err != nil || key == "" {
		t.Fatalf("public image: %q %v", key, err)
	}

	pub, err := svc.Published(ctx, sub)
	if err != nil || pub.Slug != a.Slug || pub.Brand != nil || pub.Legislation == nil || pub.Site.Template != TemplateClassic {
		t.Fatalf("public site without a kit: %+v %v", pub, err)
	}
	if _, err := brandkit.New(d.Pool).Save(ctx, a, user, brandkit.Kit{PrimaryColor: "#7a1f2b", SecondaryColor: "#f4ece6",
		Font: "klasik"}); err != nil {
		t.Fatalf("save kit: %v", err)
	}
	if pub, err = svc.Published(ctx, sub); err != nil || pub.Brand == nil || pub.Brand.PrimaryColor != "#7a1f2b" {
		t.Fatalf("public site with the kit: %+v %v", pub.Brand, err)
	}

	// Applications.
	if err := svc.Apply(ctx, sub, in); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if err := svc.Apply(ctx, sub, ApplyInput{Name: "X", Email: "x@example.com", Consent: true, Website: "bot"}); !errors.Is(err, ErrSpam) {
		t.Fatalf("honeypot: %v", err)
	}
	page, err := svc.Applications(ctx, a, 20, 0)
	if err != nil || page.Total != 1 || page.New != 1 || len(page.Items) != 1 || page.Items[0].Company != "Örnek Ticaret" {
		t.Fatalf("list: %+v %v", page, err)
	}
	if other, err := svc.Applications(ctx, b, 20, 0); err != nil || other.Total != 0 {
		t.Fatalf("other office sees: %+v %v", other, err)
	}
	got, err := svc.SetApplicationStatus(ctx, a, user, page.Items[0].UUID, "contacted")
	if err != nil || got.Status != "contacted" {
		t.Fatalf("status: %+v %v", got, err)
	}
	if _, err := svc.SetApplicationStatus(ctx, b, user, page.Items[0].UUID, "closed"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other office status: %v", err)
	}
	if _, err := svc.SetApplicationStatus(ctx, a, user, page.Items[0].UUID, "silindi"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad status: %v", err)
	}
	if page, _ = svc.Applications(ctx, a, 20, 0); page.New != 0 {
		t.Fatalf("new after contact: %+v", page)
	}
}
