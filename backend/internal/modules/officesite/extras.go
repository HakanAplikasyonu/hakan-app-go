package officesite

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/brandkit"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/legislation"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

// LegislationBlockPosts is how many posts the site's Mevzuat block shows.
const LegislationBlockPosts = 5

// WithBrand lets the public site carry the office's brand kit and its
// latest legislation posts (#1167). Either may be nil.
func (s *Service) WithBrand(brands *brandkit.Service, posts *legislation.Service) *Service {
	s.brands, s.posts = brands, posts
	return s
}

// enrich adds the brand (only a saved kit: an office without one keeps the
// site's own color) and, when the site has a Mevzuat block, the latest
// posts. A failure leaves them out: the site still opens.
func (s *Service) enrich(ctx context.Context, out *Public) {
	if s.brands != nil {
		if b, saved, err := s.brands.PublicKit(ctx, out.Slug); err == nil && saved {
			out.Brand = &b
		}
	}
	if s.posts == nil {
		return
	}
	for _, b := range out.Site.Blocks {
		if b.Kind == KindLegislation {
			if posts, err := s.posts.PublicPosts(ctx, out.Slug, LegislationBlockPosts); err == nil {
				out.Legislation = posts
			}
			return
		}
	}
}

// Image is an uploaded site image.
type Image struct {
	UUID uuid.UUID `json:"uuid"`
	// URL is the image's path under /v1 for the panel preview.
	URL string `json:"url"`
}

// ImageObjectKey is where a site image is stored.
func ImageObjectKey(org, id uuid.UUID, ext string) string {
	return fmt.Sprintf("organizations/%s/site-images/%s.%s", org, id, ext)
}

// AddImage records an uploaded image.
func (s *Service) AddImage(ctx context.Context, org orgctx.Scope, userID int64, key, mime string, size int64) (Image, error) {
	id, err := s.q.CreateOfficeSiteImage(ctx, db.CreateOfficeSiteImageParams{OrganizationID: org.ID, ObjectKey: key,
		ContentType: mime, ByteSize: size, CreatedBy: user(userID)})
	if err != nil {
		return Image{}, err
	}
	return Image{UUID: id, URL: "/v1/tenant/site/images/" + id.String()}, nil
}

// TenantImage is the storage key and type of one of the office's images
// (the panel preview, before publishing).
func (s *Service) TenantImage(ctx context.Context, org orgctx.Scope, id uuid.UUID) (string, string, error) {
	r, err := s.q.GetOfficeSiteImage(ctx, db.GetOfficeSiteImageParams{OrganizationID: org.ID, Uuid: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	return r.ObjectKey, r.ContentType, err
}

// PublicImage is the storage key and type of a published site's image.
func (s *Service) PublicImage(ctx context.Context, subdomain string, id uuid.UUID) (string, string, error) {
	var key, mime string
	err := rls.System(ctx, s.pool, "officesite: public image by subdomain", func(ctx context.Context, _ pgx.Tx) error {
		r, err := s.q.GetPublicOfficeSiteImage(ctx, db.GetPublicOfficeSiteImageParams{Subdomain: subdomain, Uuid: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		key, mime = r.ObjectKey, r.ContentType
		return err
	})
	return key, mime, err
}

// ApplyInput is the "Mükellefimiz olun" form. Website is the honeypot: a
// person never sees it, a bot fills it.
type ApplyInput struct {
	Name    string `json:"name"`
	Phone   string `json:"phone"`
	Email   string `json:"email"`
	Company string `json:"company"`
	Message string `json:"message"`
	Consent bool   `json:"consent"`
	Website string `json:"website"`
}

// ErrSpam: the honeypot was filled (answered as success, nothing stored).
var ErrSpam = errors.New("officesite: spam")

func (in *ApplyInput) normalize() error {
	in.Name, in.Phone = strings.TrimSpace(in.Name), strings.TrimSpace(in.Phone)
	in.Email, in.Company = strings.TrimSpace(in.Email), strings.TrimSpace(in.Company)
	in.Message = strings.TrimSpace(strings.ReplaceAll(in.Message, "\r\n", "\n"))
	switch {
	case strings.TrimSpace(in.Website) != "":
		return ErrSpam
	case !in.Consent:
		return invalid("Devam etmek için aydınlatma metnini onaylayın.")
	case in.Name == "":
		return invalid("Adınızı yazın.")
	case in.Phone == "" && in.Email == "":
		return invalid("Telefon ya da e-posta adresinizi yazın.")
	case in.Phone != "" && !phoneRe.MatchString(in.Phone):
		return invalid("Telefon numarası geçersiz.")
	}
	if in.Email != "" {
		a, err := mail.ParseAddress(in.Email)
		if err != nil || a.Address != in.Email || len(in.Email) > 254 {
			return invalid("E-posta adresi geçersiz.")
		}
	}
	for _, f := range []struct {
		name, v string
		max     int
	}{{"Ad", in.Name, 120}, {"Firma", in.Company, 160}, {"Mesaj", in.Message, 2000}} {
		if err := textLen(f.name, f.v, f.max); err != nil {
			return err
		}
	}
	return nil
}

// Apply stores a visitor's application to the office of a published site.
func (s *Service) Apply(ctx context.Context, subdomain string, in ApplyInput) error {
	if err := in.normalize(); err != nil {
		return err
	}
	return rls.System(ctx, s.pool, "officesite: visitor application to a published site", func(ctx context.Context, _ pgx.Tx) error {
		_, err := s.q.CreateOfficeSiteApplication(ctx, db.CreateOfficeSiteApplicationParams{Name: in.Name,
			Phone: in.Phone, Email: in.Email, Company: in.Company, Message: in.Message, Subdomain: subdomain})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
}

// Application is a visitor's application in the panel.
type Application struct {
	UUID      uuid.UUID `json:"uuid"`
	Name      string    `json:"name"`
	Phone     string    `json:"phone"`
	Email     string    `json:"email"`
	Company   string    `json:"company"`
	Message   string    `json:"message"`
	Status    string    `json:"status"`
	ConsentAt time.Time `json:"consent_at"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ApplicationPage is the "Başvurular" list.
type ApplicationPage struct {
	Items  []Application `json:"items"`
	Total  int64         `json:"total"`
	New    int64         `json:"new"`
	Limit  int32         `json:"limit"`
	Offset int32         `json:"offset"`
}

func application(r db.ListOfficeSiteApplicationsRow) Application {
	return Application{UUID: r.Uuid, Name: r.Name, Phone: r.Phone, Email: r.Email, Company: r.Company,
		Message: r.Message, Status: r.Status, ConsentAt: r.ConsentAt.Time, CreatedAt: r.CreatedAt.Time,
		UpdatedAt: r.UpdatedAt.Time}
}

// Applications lists the office's applications, newest first.
func (s *Service) Applications(ctx context.Context, org orgctx.Scope, limit, offset int32) (ApplicationPage, error) {
	rows, err := s.q.ListOfficeSiteApplications(ctx, db.ListOfficeSiteApplicationsParams{OrganizationID: org.ID,
		Lim: limit, Off: offset})
	if err != nil {
		return ApplicationPage{}, err
	}
	c, err := s.q.CountOfficeSiteApplications(ctx, org.ID)
	if err != nil {
		return ApplicationPage{}, err
	}
	out := ApplicationPage{Items: make([]Application, 0, len(rows)), Total: c.Total, New: c.New, Limit: limit, Offset: offset}
	for _, r := range rows {
		out.Items = append(out.Items, application(r))
	}
	return out, nil
}

// SetApplicationStatus marks an application new, contacted or closed.
func (s *Service) SetApplicationStatus(ctx context.Context, org orgctx.Scope, userID int64, id uuid.UUID, status string) (Application, error) {
	switch status {
	case "new", "contacted", "closed":
	default:
		return Application{}, invalid("Durum new, contacted ya da closed olmalı.")
	}
	r, err := s.q.SetOfficeSiteApplicationStatus(ctx, db.SetOfficeSiteApplicationStatusParams{OrganizationID: org.ID,
		Uuid: id, Status: status, UpdatedBy: pgtype.Int8{Int64: userID, Valid: userID > 0}})
	if errors.Is(err, pgx.ErrNoRows) {
		return Application{}, ErrNotFound
	}
	if err != nil {
		return Application{}, err
	}
	return application(db.ListOfficeSiteApplicationsRow(r)), nil
}
