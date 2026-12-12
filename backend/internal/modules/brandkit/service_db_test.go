package brandkit

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

func scope(t *testing.T, d *testdb.DB) orgctx.Scope {
	t.Helper()
	id := d.Organization(t)
	var s orgctx.Scope
	if err := d.Pool.QueryRow(context.Background(), `SELECT id, uuid, slug, name FROM organizations WHERE id = $1`, id).
		Scan(&s.ID, &s.UUID, &s.Slug, &s.Name); err != nil {
		t.Fatal(err)
	}
	return s
}

// Kurumsal kimlik (#1167): kaydedilmemiş ofis varsayılanı görür; kayıt,
// logo ve herkese açık marka ofis başınadır.
func TestBrandKitAgainstPostgres(t *testing.T) {
	ctx := context.Background()
	d := testdb.Open(t)
	user := d.User(t)
	a, b := scope(t, d), scope(t, d)
	svc := New(d.Pool)

	v, err := svc.Get(ctx, a)
	if err != nil || v.Saved || v.Brand.PrimaryColor != Default().PrimaryColor || v.Brand.Name != a.Name {
		t.Fatalf("default: %+v %v", v, err)
	}
	if pub, err := svc.Public(ctx, a.Slug); err != nil || pub.PrimaryColor != Default().PrimaryColor {
		t.Fatalf("public default: %+v %v", pub, err)
	}

	in := Default()
	in.PrimaryColor = "#0F766E"
	in.Slogan = "Örnek slogan"
	in.Phone = "0212 555 00 00"
	if v, err = svc.Save(ctx, a, user, in); err != nil || !v.Saved || v.Brand.PrimaryColor != "#0f766e" ||
		v.Brand.ContactLine != "0212 555 00 00" {
		t.Fatalf("save: %+v %v", v, err)
	}
	in.PrimaryColor = "mavi"
	if _, err := svc.Save(ctx, a, user, in); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid: %v", err)
	}

	key := LogoObjectKey(a.UUID, VariantDark, "png")
	if v, err = svc.SetLogo(ctx, a, VariantDark, key); err != nil || v.Brand.LogoDarkURL == nil ||
		v.Brand.LogoLightURL != nil || v.Brand.AnyLogoKey() != key {
		t.Fatalf("logo: %+v %v", v, err)
	}
	if !strings.Contains(*v.Brand.LogoDarkURL, "/v1/public/brand/"+a.Slug+"/logo?variant=dark") {
		t.Fatalf("logo url %q", *v.Brand.LogoDarkURL)
	}
	// Logo first on an office without a kit: a default kit row is made.
	if v, err := svc.SetLogo(ctx, b, VariantLight, LogoObjectKey(b.UUID, VariantLight, "png")); err != nil ||
		v.Brand.PrimaryColor != Default().PrimaryColor || v.Brand.LogoLightURL == nil {
		t.Fatalf("logo without kit: %+v %v", v, err)
	}

	pub, err := svc.Public(ctx, a.Slug)
	if err != nil || pub.PrimaryColor != "#0f766e" || pub.Slogan != "Örnek slogan" || pub.LogoKey(VariantDark) != key {
		t.Fatalf("public: %+v %v", pub, err)
	}
	if _, err := svc.Public(ctx, "olmayan-ofis"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown slug: %v", err)
	}
	if v, err := svc.Get(ctx, b); err != nil || v.Brand.PrimaryColor == "#0f766e" {
		t.Fatalf("other office: %+v %v", v, err)
	}
}
