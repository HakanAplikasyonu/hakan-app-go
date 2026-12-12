package legislation

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
)

// PostItem is the Resmî Gazete item behind a post.
type PostItem struct {
	UUID      uuid.UUID `json:"uuid"`
	IssueDate string    `json:"issue_date"`
	Repeated  bool      `json:"repeated"`
	Section   string    `json:"section"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	URL       string    `json:"url"`
	Tags      []string  `json:"tags"`
}

// Post is the office's approved item.
type Post struct {
	UUID       uuid.UUID `json:"uuid"`
	Title      string    `json:"title"`
	Note       string    `json:"note"`
	Status     string    `json:"status"`
	ShareCount int32     `json:"share_count"`
	ViewCount  int32     `json:"view_count"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
	Item       PostItem  `json:"item"`
}

func tags(t []string) []string {
	if t == nil {
		return []string{}
	}
	return t
}

// Post returns one of the office's posts.
func (s *Service) Post(ctx context.Context, org orgctx.Scope, id uuid.UUID) (Post, error) {
	r, err := s.q.GetLegislationPost(ctx, db.GetLegislationPostParams{OrganizationID: org.ID, Uuid: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Post{}, ErrNotFound
	}
	if err != nil {
		return Post{}, err
	}
	return Post{UUID: r.Uuid, Title: r.Title, Note: r.Note, Status: r.Status, ShareCount: r.ShareCount,
		ViewCount: r.ViewCount, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time,
		Item: PostItem{UUID: r.ItemUuid, IssueDate: r.IssueDate.Time.Format("2006-01-02"), Repeated: r.Repeated,
			Section: r.Section, Kind: r.Kind, Title: r.ItemTitle, URL: r.Url, Tags: tags(r.Tags)}}, nil
}

// Share channels.
var shareChannels = map[string]bool{"whatsapp": true, "copy": true, "link": true, "pdf": true, "image": true}

// MaxSharePosts caps one bulk share.
const MaxSharePosts = 50

// CountShare adds one share to each post (the office pressed a share
// button: WhatsApp, copy text or link, PDF, image) and returns how many
// posts were counted.
func (s *Service) CountShare(ctx context.Context, org orgctx.Scope, posts []uuid.UUID, channel string) (int, error) {
	if !shareChannels[channel] {
		return 0, fmt.Errorf("%w: Bilinmeyen paylaşım türü", ErrInvalid)
	}
	if len(posts) == 0 || len(posts) > MaxSharePosts {
		return 0, fmt.Errorf("%w: 1 ile %d arasında paylaşım seçin", ErrInvalid, MaxSharePosts)
	}
	ids, err := s.q.CountLegislationPostShare(ctx, db.CountLegislationPostShareParams{OrganizationID: org.ID, N: 1, Uuids: posts})
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, ErrNotFound
	}
	return len(ids), nil
}

// PublicPost is a published post on its public page.
type PublicPost struct {
	UUID        uuid.UUID `json:"uuid"`
	Title       string    `json:"title"`
	Note        string    `json:"note"`
	PublishedAt time.Time `json:"published_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	Item        PostItem  `json:"item"`
}

// Public returns a published post by office slug and id, anonymous, and
// counts the view. A withdrawn post, an unknown one or a suspended office:
// ErrNotFound.
func (s *Service) Public(ctx context.Context, slug string, id uuid.UUID) (PublicPost, error) {
	var out PublicPost
	err := rls.System(ctx, s.pool, "legislation: public post by office slug", func(ctx context.Context, _ pgx.Tx) error {
		r, err := s.q.GetPublicLegislationPost(ctx, db.GetPublicLegislationPostParams{Slug: slug, Uuid: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		out = PublicPost{UUID: r.Uuid, Title: r.Title, Note: r.Note, PublishedAt: r.CreatedAt.Time,
			UpdatedAt: r.UpdatedAt.Time,
			Item: PostItem{IssueDate: r.IssueDate.Time.Format("2006-01-02"), Repeated: r.Repeated, Section: r.Section,
				Kind: r.Kind, Title: r.ItemTitle, URL: r.Url, Tags: tags(r.Tags)}}
		return s.q.CountLegislationPostView(ctx, r.ID)
	})
	return out, err
}
