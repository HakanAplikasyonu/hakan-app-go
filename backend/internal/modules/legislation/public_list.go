package legislation

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/brandkit"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/pkg/response"
)

// PublicPostRef is a published post in the office's public list (the
// site's Mevzuat block and the "tümü" page).
type PublicPostRef struct {
	UUID        uuid.UUID `json:"uuid"`
	Title       string    `json:"title"`
	Note        string    `json:"note"`
	Kind        string    `json:"kind"`
	IssueDate   string    `json:"issue_date"`
	PublishedAt time.Time `json:"published_at"`
	// Path is the post's public page under the app.
	Path string `json:"path"`
}

// MaxPublicPosts caps the public list.
const MaxPublicPosts = 50

// PublicPosts lists an office's published posts by its slug, newest first,
// anonymous (an unknown or suspended office: empty).
func (s *Service) PublicPosts(ctx context.Context, slug string, limit int32) ([]PublicPostRef, error) {
	if limit <= 0 || limit > MaxPublicPosts {
		limit = MaxPublicPosts
	}
	out := []PublicPostRef{}
	err := rls.System(ctx, s.pool, "legislation: public post list by office slug", func(ctx context.Context, _ pgx.Tx) error {
		rows, err := s.q.ListPublicLegislationPosts(ctx, db.ListPublicLegislationPostsParams{Slug: slug, Lim: limit})
		if err != nil {
			return err
		}
		for _, r := range rows {
			out = append(out, PublicPostRef{UUID: r.Uuid, Title: r.Title, Note: r.Note, Kind: r.Kind,
				IssueDate: r.IssueDate.Time.Format("2006-01-02"), PublishedAt: r.CreatedAt.Time,
				Path: PublicPath(slug, r.Uuid)})
		}
		return nil
	})
	return out, err
}

// PublicListView is the office's public legislation page.
type PublicListView struct {
	Items []PublicPostRef `json:"items"`
	Brand brandkit.Brand  `json:"brand"`
}

// PublicList: GET /v1/public/legislation/{slug}?limit (the office's
// published posts and its brand).
func (h *Handler) PublicList(w http.ResponseWriter, r *http.Request) {
	if !h.ready(w, r) {
		return
	}
	if h.brands == nil {
		h.fail(w, r, errNoService)
		return
	}
	slug := strings.ToLower(r.PathValue("slug"))
	if !brandkit.SlugOK(slug) {
		response.NotFound(w, r, "Bulunamadı.")
		return
	}
	limit := int32(MaxPublicPosts)
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			response.BadRequest(w, r, response.CodeValidationError, "limit must be a positive number")
			return
		}
		limit = int32(min(n, MaxPublicPosts)) //nolint:gosec // bounded above
	}
	b, err := h.brands.Public(r.Context(), slug)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	items, err := h.svc.PublicPosts(r.Context(), slug, limit)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	response.JSON(w, r, http.StatusOK, PublicListView{Items: items, Brand: b})
}
