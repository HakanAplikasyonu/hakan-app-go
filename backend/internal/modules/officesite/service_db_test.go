package officesite

import (
	"context"
	"errors"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// O1: taslak kaydedilir, yayına alınır, yayından kaldırılır; alt alan adı
// ofisler arasında tektir; herkese açık okuma yalnız yayındaki siteyi ve
// görünür blokları verir. Veriler uydurmadır.
func TestOfficeSiteAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	d := testdb.Open(t)
	user := d.User(t)
	a := orgctx.Scope{ID: d.Organization(t), Slug: "ornek-ofis", Name: "Örnek Mali Müşavirlik"}
	b := orgctx.Scope{ID: d.Organization(t), Slug: "baska", Name: "Başka Ofis"}
	svc := New(d.Pool, "ofis.example.com", "https://app.example.com")

	v, err := svc.Get(ctx, a)
	if err != nil || v.Saved || v.Published || v.Subdomain != "ornek-ofis" || len(v.Draft.Blocks) != len(Kinds) ||
		v.URL != "https://ornek-ofis.ofis.example.com" {
		t.Fatalf("default: %+v %v", v, err)
	}
	if _, err := svc.Publish(ctx, a, user); !errors.Is(err, ErrNotSaved) {
		t.Fatalf("publish before save: %v", err)
	}
	if _, err := svc.SetLogo(ctx, a, "organizations/x/site-logo.png"); !errors.Is(err, ErrNotSaved) {
		t.Fatalf("logo before save: %v", err)
	}
	if _, err := svc.Published(ctx, "ornek-ofis"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("public before save: %v", err)
	}

	v, err = svc.Save(ctx, a, user, SaveInput{Subdomain: v.Subdomain, Draft: v.Draft})
	if err != nil || !v.Saved || v.Published {
		t.Fatalf("save: %+v %v", v, err)
	}
	if _, err := svc.Published(ctx, "ornek-ofis"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("saved but not published is not public: %v", err)
	}
	// Another office cannot take the subdomain; an invalid draft is refused.
	if _, err := svc.Save(ctx, b, user, SaveInput{Subdomain: "ornek-ofis", Draft: Default(b.Name)}); !errors.Is(err, ErrSubdomainTaken) {
		t.Fatalf("taken: %v", err)
	}
	bad := Default(b.Name)
	bad.Color = "kırmızı"
	if _, err := svc.Save(ctx, b, user, SaveInput{Subdomain: "baska", Draft: bad}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid: %v", err)
	}

	v, err = svc.Publish(ctx, a, user)
	if err != nil || !v.Published || v.PublishedAt == nil || v.Changed {
		t.Fatalf("publish: %+v %v", v, err)
	}
	pub, err := svc.Published(ctx, "ornek-ofis")
	if err != nil || pub.Name == "" || pub.Site.Title != a.Name || pub.LogoURL != nil {
		t.Fatalf("public: %+v %v", pub, err)
	}
	// Team and announcements are hidden in the default draft.
	for _, blk := range pub.Site.Blocks {
		if blk.Hidden || blk.Kind == KindTeam || blk.Kind == KindAnnouncements {
			t.Fatalf("hidden block is public: %+v", blk)
		}
	}

	// Editing the draft does not touch the live site until it is published.
	draft := v.Draft
	draft.Blocks[0].Title = "Yeni başlık"
	v, err = svc.Save(ctx, a, user, SaveInput{Subdomain: "ornek-ofis", Draft: draft})
	if err != nil || !v.Changed {
		t.Fatalf("changed: %+v %v", v, err)
	}
	if pub, _ = svc.Published(ctx, "ornek-ofis"); pub.Site.Blocks[0].Title == "Yeni başlık" {
		t.Fatal("unpublished edit is live")
	}

	v, err = svc.SetLogo(ctx, a, "organizations/x/site-logo.png")
	if err != nil || v.LogoURL == nil {
		t.Fatalf("logo: %+v %v", v, err)
	}
	if key, err := svc.PublicLogo(ctx, "ornek-ofis"); err != nil || key != "organizations/x/site-logo.png" {
		t.Fatalf("public logo: %q %v", key, err)
	}

	// Suspended office: its site is not served.
	if _, err := d.Pool.Exec(ctx, `UPDATE organizations SET status = 'suspended' WHERE id = $1`, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Published(ctx, "ornek-ofis"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("suspended: %v", err)
	}
	if _, err := d.Pool.Exec(ctx, `UPDATE organizations SET status = 'active' WHERE id = $1`, a.ID); err != nil {
		t.Fatal(err)
	}

	v, err = svc.Unpublish(ctx, a)
	if err != nil || v.Published || !v.Saved || v.Draft.Blocks[0].Title != "Yeni başlık" {
		t.Fatalf("unpublish: %+v %v", v, err)
	}
	if _, err := svc.Published(ctx, "ornek-ofis"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("offline: %v", err)
	}
}
