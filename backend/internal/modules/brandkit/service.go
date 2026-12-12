package brandkit

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

// ErrNotFound: no active office under that slug, or no such logo.
var ErrNotFound = errors.New("brandkit: not found")

// Logo variants.
const (
	VariantLight = "light"
	VariantDark  = "dark"
)

// ValidVariant reports whether v is a logo variant.
func ValidVariant(v string) bool { return v == VariantLight || v == VariantDark }

// LogoObjectKey builds organizations/{uuid}/brand-logo-{variant}.{ext}.
func LogoObjectKey(orgUUID uuid.UUID, variant, ext string) string {
	return fmt.Sprintf("organizations/%s/brand-logo-%s.%s", orgUUID, variant, ext)
}

// Service reads and writes brand kits.
type Service struct {
	pool database.Pool
	q    *db.Queries
}

// New builds the service.
func New(pool database.Pool) *Service { return &Service{pool: pool, q: database.QueriesFor(pool)} }

// Brand is the kit with the office's name and logo addresses: what every
// output is drawn from.
type Brand struct {
	Kit
	Name string `json:"name"`
	Slug string `json:"slug"`
	// LogoLightURL / LogoDarkURL: public logo paths under /v1 (nil: none).
	LogoLightURL *string `json:"logo_light_url"`
	LogoDarkURL  *string `json:"logo_dark_url"`
	// ContactLine joins the contact fields (" · ").
	ContactLine string `json:"contact_line"`

	logoLightKey string
	logoDarkKey  string
}

// View is the office's kit in the panel.
type View struct {
	Brand
	// Saved: the kit is stored (a new office sees the default).
	Saved bool `json:"saved"`
}

// LogoKey is the storage key of a variant ("" when none).
func (b Brand) LogoKey(variant string) string {
	if variant == VariantDark {
		return b.logoDarkKey
	}
	return b.logoLightKey
}

// AnyLogoKey is the light logo, else the dark one.
func (b Brand) AnyLogoKey() string {
	if b.logoLightKey != "" {
		return b.logoLightKey
	}
	return b.logoDarkKey
}

func logoURL(slug, variant string, key pgtype.Text, at time.Time) *string {
	if !key.Valid || key.String == "" {
		return nil
	}
	u := fmt.Sprintf("/v1/public/brand/%s/logo?variant=%s&v=%d", url.PathEscape(slug), variant, at.Unix())
	return &u
}

func text(t pgtype.Text) string {
	if t.Valid {
		return t.String
	}
	return ""
}

func fromRow(row db.OfficeBrandKit, name, slug string) Brand {
	k := Kit{PrimaryColor: row.PrimaryColor, SecondaryColor: row.SecondaryColor, Font: row.Font, Slogan: row.Slogan,
		Phone: row.Phone, Email: row.Email, Website: row.Website, Address: row.Address, PublicIndex: row.PublicIndex}
	if row.AccentColor.Valid {
		a := row.AccentColor.String
		k.AccentColor = &a
	}
	at := row.UpdatedAt.Time
	return Brand{Kit: k, Name: name, Slug: slug, ContactLine: k.ContactLine(),
		LogoLightURL: logoURL(slug, VariantLight, row.LogoLightKey, at),
		LogoDarkURL:  logoURL(slug, VariantDark, row.LogoDarkKey, at),
		logoLightKey: text(row.LogoLightKey), logoDarkKey: text(row.LogoDarkKey)}
}

func defaultBrand(name, slug string) Brand {
	k := Default()
	return Brand{Kit: k, Name: name, Slug: slug, ContactLine: k.ContactLine()}
}

// Get returns the office's kit (the default when none is saved).
func (s *Service) Get(ctx context.Context, org orgctx.Scope) (View, error) {
	row, err := s.q.GetOfficeBrandKit(ctx, org.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return View{Brand: defaultBrand(org.Name, org.Slug)}, nil
	}
	if err != nil {
		return View{}, err
	}
	return View{Brand: fromRow(row, org.Name, org.Slug), Saved: true}, nil
}

// Save validates and stores the kit.
func (s *Service) Save(ctx context.Context, org orgctx.Scope, userID int64, in Kit) (View, error) {
	if err := in.Normalize(); err != nil {
		return View{}, err
	}
	p := db.SaveOfficeBrandKitParams{OrganizationID: org.ID, PrimaryColor: in.PrimaryColor,
		SecondaryColor: in.SecondaryColor, Font: in.Font, Slogan: in.Slogan, Phone: in.Phone, Email: in.Email,
		Website: in.Website, Address: in.Address, PublicIndex: in.PublicIndex,
		UpdatedBy: pgtype.Int8{Int64: userID, Valid: userID > 0}}
	if in.AccentColor != nil {
		p.AccentColor = pgtype.Text{String: *in.AccentColor, Valid: true}
	}
	row, err := s.q.SaveOfficeBrandKit(ctx, p)
	if err != nil {
		return View{}, err
	}
	return View{Brand: fromRow(row, org.Name, org.Slug), Saved: true}, nil
}

// SetLogo stores (key) or clears ("") a logo variant. A kit row is made
// when there is none (default colors).
func (s *Service) SetLogo(ctx context.Context, org orgctx.Scope, variant, key string) (View, error) {
	k := pgtype.Text{String: key, Valid: key != ""}
	var row db.OfficeBrandKit
	var err error
	if variant == VariantDark {
		row, err = s.q.SetOfficeBrandKitLogoDark(ctx, db.SetOfficeBrandKitLogoDarkParams{OrganizationID: org.ID, LogoKey: k})
	} else {
		row, err = s.q.SetOfficeBrandKitLogoLight(ctx, db.SetOfficeBrandKitLogoLightParams{OrganizationID: org.ID, LogoKey: k})
	}
	if err != nil {
		return View{}, err
	}
	return View{Brand: fromRow(row, org.Name, org.Slug), Saved: true}, nil
}

// Public returns an active office's brand by its slug, anonymous (the
// default kit when the office never saved one).
func (s *Service) Public(ctx context.Context, slug string) (Brand, error) {
	b, _, err := s.PublicKit(ctx, slug)
	return b, err
}

// PublicKit is Public plus whether the office saved its kit (a site uses
// the kit only then, #1167).
func (s *Service) PublicKit(ctx context.Context, slug string) (Brand, bool, error) {
	var out Brand
	saved := false
	err := rls.System(ctx, s.pool, "brandkit: public brand by office slug", func(ctx context.Context, _ pgx.Tx) error {
		row, err := s.q.GetPublicOfficeBrandKit(ctx, slug)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !row.PrimaryColor.Valid {
			out = defaultBrand(row.OrganizationName, row.OrganizationSlug)
			return nil
		}
		out = fromRow(db.OfficeBrandKit{OrganizationID: row.OrganizationID, PrimaryColor: row.PrimaryColor.String,
			SecondaryColor: row.SecondaryColor.String, AccentColor: row.AccentColor, Font: row.Font.String,
			Slogan: row.Slogan.String, Phone: row.Phone.String, Email: row.Email.String, Website: row.Website.String,
			Address: row.Address.String, LogoLightKey: row.LogoLightKey, LogoDarkKey: row.LogoDarkKey,
			PublicIndex: row.PublicIndex.Bool, UpdatedAt: row.UpdatedAt}, row.OrganizationName, row.OrganizationSlug)
		saved = true
		return nil
	})
	return out, saved, err
}
