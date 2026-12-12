package legislation

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
)

// PostPage is the office's "Yayınlananlar" archive.
type PostPage struct {
	Items  []Post `json:"items"`
	Total  int64  `json:"total"`
	Shares int64  `json:"shares"`
	Views  int64  `json:"views"`
	Limit  int32  `json:"limit"`
	Offset int32  `json:"offset"`
}

// Posts lists the office's posts, newest first, with the totals.
func (s *Service) Posts(ctx context.Context, org orgctx.Scope, limit, offset int32) (PostPage, error) {
	rows, err := s.q.ListLegislationPosts(ctx, db.ListLegislationPostsParams{OrganizationID: org.ID,
		Lim: limit, Off: offset})
	if err != nil {
		return PostPage{}, err
	}
	sum, err := s.q.CountLegislationPosts(ctx, org.ID)
	if err != nil {
		return PostPage{}, err
	}
	out := PostPage{Items: make([]Post, 0, len(rows)), Total: sum.Total, Shares: sum.Shares, Views: sum.Views,
		Limit: limit, Offset: offset}
	for _, r := range rows {
		out.Items = append(out.Items, Post{UUID: r.Uuid, Title: r.Title, Note: r.Note, Status: r.Status,
			ShareCount: r.ShareCount, ViewCount: r.ViewCount, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time,
			Item: PostItem{UUID: r.ItemUuid, IssueDate: r.IssueDate.Time.Format("2006-01-02"), Repeated: r.Repeated,
				Section: r.Section, Kind: r.Kind, Title: r.ItemTitle, URL: r.Url, Tags: tags(r.Tags)}})
	}
	return out, nil
}

// PostUpdate edits a post: title, note and status (published shows the
// public page, withdrawn hides it).
type PostUpdate struct {
	Title  string `json:"title"`
	Note   string `json:"note"`
	Status string `json:"status"`
}

// UpdatePost edits one of the office's posts.
func (s *Service) UpdatePost(ctx context.Context, org orgctx.Scope, userID int64, id uuid.UUID, in PostUpdate) (Post, error) {
	p := PostInput{Title: in.Title, Note: in.Note}
	if err := p.normalize(); err != nil {
		return Post{}, err
	}
	if in.Status != "published" && in.Status != "withdrawn" {
		return Post{}, fmt.Errorf("%w: Durum yayında ya da geri çekildi olmalı", ErrInvalid)
	}
	_, err := s.q.UpdateLegislationPost(ctx, db.UpdateLegislationPostParams{OrganizationID: org.ID, Uuid: id,
		Title: p.Title, Note: p.Note, Status: in.Status, UpdatedBy: pgtype.Int8{Int64: userID, Valid: userID > 0}})
	if errors.Is(err, pgx.ErrNoRows) {
		return Post{}, ErrNotFound
	}
	if err != nil {
		return Post{}, err
	}
	return s.Post(ctx, org, id)
}
