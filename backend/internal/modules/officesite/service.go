package officesite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/brandkit"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/legislation"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

var (
	// ErrNotFound: no published site under that subdomain (or no logo).
	ErrNotFound = errors.New("officesite: not found")
	// ErrSubdomainTaken: another office uses the subdomain.
	ErrSubdomainTaken = errors.New("officesite: subdomain taken")
	// ErrNotSaved: publishing before the draft was ever saved.
	ErrNotSaved = errors.New("officesite: draft not saved")
)

// Service reads and writes office sites.
type Service struct {
	pool database.Pool
	q    *db.Queries
	// base is the site domain (SITE_BASE_DOMAIN, e.g. ofis.example.com):
	// a site lives at https://<subdomain>.<base>. Empty: the app's own
	// /site/<subdomain> path under frontend.
	base     string
	frontend string
	// brands / posts: the brand kit and legislation posts on the public
	// site (#1167); nil leaves them out.
	brands *brandkit.Service
	posts  *legislation.Service
}

// New builds the service. base is the site domain, frontend the app URL.
func New(pool database.Pool, base, frontend string) *Service {
	return &Service{pool: pool, q: database.QueriesFor(pool), base: strings.Trim(strings.ToLower(strings.TrimSpace(base)), "."),
		frontend: strings.TrimRight(frontend, "/")}
}

// View is the office's site in the panel.
type View struct {
	Subdomain string `json:"subdomain"`
	Draft     Site   `json:"draft"`
	// Saved: the draft is stored (a new office sees the default, unsaved).
	Saved       bool       `json:"saved"`
	Published   bool       `json:"published"`
	PublishedAt *time.Time `json:"published_at"`
	// Changed: the draft differs from what is live.
	Changed bool `json:"changed"`
	// URL: where the site is (or will be) live.
	URL     string  `json:"url"`
	LogoURL *string `json:"logo_url"`
}

// Public is the published site, for everyone.
type Public struct {
	Subdomain   string    `json:"subdomain"`
	Name        string    `json:"name"`
	Site        Site      `json:"site"`
	PublishedAt time.Time `json:"published_at"`
	LogoURL     *string   `json:"logo_url"`
	// Slug is the office's short name (its legislation pages, #1167).
	Slug string `json:"slug"`
	// Brand is the office's brand kit (colors, font, logos); nil when not
	// available.
	Brand *brandkit.Brand `json:"brand"`
	// Legislation: the latest published posts for the Mevzuat block.
	Legislation []legislation.PublicPostRef `json:"legislation"`
}

// SiteURL is where a subdomain's site is live.
func (s *Service) SiteURL(subdomain string) string {
	if s.base != "" {
		return "https://" + subdomain + "." + s.base
	}
	return s.frontend + "/site/" + url.PathEscape(subdomain)
}

func logoURL(subdomain string, key pgtype.Text, at time.Time) *string {
	if !key.Valid || key.String == "" {
		return nil
	}
	u := fmt.Sprintf("/v1/public/sites/%s/logo?v=%d", url.PathEscape(subdomain), at.Unix())
	return &u
}

// Get returns the office's site, or the default draft when none is saved.
func (s *Service) Get(ctx context.Context, org orgctx.Scope) (View, error) {
	row, err := s.q.GetOfficeSite(ctx, org.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		sub := SubdomainFor(org.Slug)
		return View{Subdomain: sub, Draft: Default(org.Name), URL: s.SiteURL(sub)}, nil
	}
	if err != nil {
		return View{}, err
	}
	return s.view(row)
}

func (s *Service) view(row db.OfficeSite) (View, error) {
	v := View{Subdomain: row.Subdomain, Saved: true, Published: row.Published != nil, URL: s.SiteURL(row.Subdomain),
		LogoURL: logoURL(row.Subdomain, row.LogoObjectKey, row.UpdatedAt.Time)}
	if err := json.Unmarshal(row.Draft, &v.Draft); err != nil {
		return View{}, fmt.Errorf("officesite: draft: %w", err)
	}
	if v.Draft.Blocks == nil {
		v.Draft.Blocks = []Block{}
	}
	if row.PublishedAt.Valid {
		t := row.PublishedAt.Time
		v.PublishedAt = &t
	}
	if v.Published {
		var live Site
		if err := json.Unmarshal(row.Published, &live); err != nil {
			return View{}, fmt.Errorf("officesite: published: %w", err)
		}
		a, _ := json.Marshal(v.Draft)
		b, _ := json.Marshal(live)
		v.Changed = string(a) != string(b)
	}
	return v, nil
}

// SaveInput is a draft save.
type SaveInput struct {
	Subdomain string `json:"subdomain"`
	Draft     Site   `json:"draft"`
}

// Save validates and stores the draft (what is live does not change).
func (s *Service) Save(ctx context.Context, org orgctx.Scope, userID int64, in SaveInput) (View, error) {
	sub := strings.ToLower(strings.TrimSpace(in.Subdomain))
	if err := CheckSubdomain(sub); err != nil {
		return View{}, err
	}
	if err := in.Draft.Normalize(); err != nil {
		return View{}, err
	}
	taken, err := s.q.OfficeSiteSubdomainTaken(ctx, db.OfficeSiteSubdomainTakenParams{Subdomain: sub, OrganizationID: org.ID})
	if err != nil {
		return View{}, err
	}
	if taken {
		return View{}, ErrSubdomainTaken
	}
	draft, err := json.Marshal(in.Draft)
	if err != nil {
		return View{}, err
	}
	row, err := s.q.SaveOfficeSiteDraft(ctx, db.SaveOfficeSiteDraftParams{OrganizationID: org.ID, Subdomain: sub,
		Draft: draft, UpdatedBy: user(userID)})
	if isUnique(err) {
		return View{}, ErrSubdomainTaken
	}
	if err != nil {
		return View{}, err
	}
	return s.view(row)
}

// Publish puts the saved draft live.
func (s *Service) Publish(ctx context.Context, org orgctx.Scope, userID int64) (View, error) {
	row, err := s.q.PublishOfficeSite(ctx, db.PublishOfficeSiteParams{OrganizationID: org.ID, PublishedBy: user(userID)})
	if errors.Is(err, pgx.ErrNoRows) {
		return View{}, ErrNotSaved
	}
	if err != nil {
		return View{}, err
	}
	return s.view(row)
}

// Unpublish takes the site offline; the draft stays.
func (s *Service) Unpublish(ctx context.Context, org orgctx.Scope) (View, error) {
	row, err := s.q.UnpublishOfficeSite(ctx, org.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return s.Get(ctx, org)
	}
	if err != nil {
		return View{}, err
	}
	return s.view(row)
}

// LogoKey is the office's current site logo key ("" when none).
func (s *Service) LogoKey(ctx context.Context, org orgctx.Scope) (string, error) {
	row, err := s.q.GetOfficeSite(ctx, org.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return row.LogoObjectKey.String, nil
}

// SetLogo stores (key) or clears ("") the site logo. The draft must be
// saved first.
func (s *Service) SetLogo(ctx context.Context, org orgctx.Scope, key string) (View, error) {
	row, err := s.q.SetOfficeSiteLogo(ctx, db.SetOfficeSiteLogoParams{OrganizationID: org.ID,
		LogoObjectKey: pgtype.Text{String: key, Valid: key != ""}})
	if errors.Is(err, pgx.ErrNoRows) {
		return View{}, ErrNotSaved
	}
	if err != nil {
		return View{}, err
	}
	return s.view(row)
}

// Published returns the live site of a subdomain, hidden blocks left out.
// It runs before any office context (the visitor is anonymous).
func (s *Service) Published(ctx context.Context, subdomain string) (Public, error) {
	var out Public
	err := rls.System(ctx, s.pool, "officesite: public site by subdomain", func(ctx context.Context, _ pgx.Tx) error {
		row, err := s.q.GetPublishedOfficeSite(ctx, subdomain)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		var site Site
		if err := json.Unmarshal(row.Published, &site); err != nil {
			return fmt.Errorf("officesite: published: %w", err)
		}
		visible := make([]Block, 0, len(site.Blocks))
		for _, b := range site.Blocks {
			if !b.Hidden {
				visible = append(visible, b)
			}
		}
		site.Blocks = visible
		out = Public{Subdomain: row.Subdomain, Name: row.OrganizationName, Site: site, PublishedAt: row.PublishedAt.Time,
			LogoURL: logoURL(row.Subdomain, row.LogoObjectKey, row.UpdatedAt.Time), Slug: row.OrganizationSlug,
			Legislation: []legislation.PublicPostRef{}}
		return nil
	})
	if err != nil {
		return out, err
	}
	s.enrich(ctx, &out)
	return out, nil
}

// PublicLogo is the storage key of a subdomain's site logo.
func (s *Service) PublicLogo(ctx context.Context, subdomain string) (string, error) {
	var key string
	err := rls.System(ctx, s.pool, "officesite: public logo by subdomain", func(ctx context.Context, _ pgx.Tx) error {
		k, err := s.q.GetOfficeSiteLogoBySubdomain(ctx, subdomain)
		if errors.Is(err, pgx.ErrNoRows) || !k.Valid {
			return ErrNotFound
		}
		key = k.String
		return err
	})
	return key, err
}

func user(id int64) pgtype.Int8 { return pgtype.Int8{Int64: id, Valid: id != 0} }

func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}
