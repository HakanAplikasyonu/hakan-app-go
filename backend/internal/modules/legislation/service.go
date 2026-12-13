package legislation

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/provider"
	aiusecase "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/ai/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
)

var (
	// ErrNotFound: no such item or post.
	ErrNotFound = errors.New("legislation: not found")
	// ErrAlreadyApproved: the office already approved the item.
	ErrAlreadyApproved = errors.New("legislation: already approved")
	// ErrInvalid wraps validation errors; the text after ": " is shown.
	ErrInvalid = errors.New("legislation: invalid")
)

// Istanbul is the office time zone (the Resmî Gazete is dated in it).
var Istanbul = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Istanbul")
	if err != nil {
		return time.FixedZone("TRT", 3*60*60)
	}
	return loc
}()

// Limits of an office's post.
const (
	MaxTitle = 300
	MaxNote  = 3000
)

// Source reads index pages (Client).
type Source interface {
	Index(ctx context.Context, day time.Time, today, repeated bool) ([]byte, error)
}

// Summarizer is the AI service (aiusecase.Service).
type Summarizer interface {
	Enabled() bool
	Complete(ctx context.Context, call aiusecase.Call) (aiusecase.Result, error)
}

// Config tunes the service.
type Config struct {
	// BaseURL: the Resmî Gazete site (links are kept only on its host).
	BaseURL string
	// AISummary turns the short AI notes on (LEGISLATION_AI_SUMMARY).
	AISummary bool
	// AIDailyMax caps the AI notes written per day, platform-wide
	// (LEGISLATION_AI_DAILY_MAX).
	AIDailyMax int
}

// Service fetches the feed and serves it to offices.
type Service struct {
	pool database.Pool
	q    *db.Queries
	src  Source
	ai   Summarizer
	cfg  Config
	log  *slog.Logger
	now  func() time.Time
}

// New builds the service; src and ai may be nil (no fetching, no notes).
func New(pool database.Pool, src Source, ai Summarizer, cfg Config, log *slog.Logger) *Service {
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	if log == nil {
		log = slog.Default()
	}
	return &Service{pool: pool, q: database.QueriesFor(pool), src: src, ai: ai, cfg: cfg, log: log, now: time.Now}
}

func day(t time.Time) time.Time {
	t = t.In(Istanbul)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// Fetch reads today's index (and its mükerrer issue), and yesterday's when
// nothing of yesterday is stored yet, and stores the new items. It returns
// how many were new. A day whose page is not that day's issue yet (the
// home page shortly after midnight) is skipped.
func (s *Service) Fetch(ctx context.Context) (int, error) {
	if s.src == nil {
		return 0, nil
	}
	today := day(s.now())
	days := []time.Time{today}
	yesterday := today.AddDate(0, 0, -1)
	if n, err := s.q.CountLegislationItemsOn(ctx, pgtype.Date{Time: yesterday, Valid: true}); err == nil && n == 0 {
		days = append(days, yesterday)
	}
	added := 0
	var errs []error
	for _, d := range days {
		for _, repeated := range []bool{false, true} {
			page, err := s.src.Index(ctx, d, d.Equal(today), repeated)
			if errors.Is(err, ErrNoIssue) {
				continue
			}
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if !ForDay(page, d) {
				continue
			}
			n, err := s.Store(ctx, Parse(page, d, repeated, s.cfg.BaseURL), "resmigazete")
			added += n
			if err != nil {
				errs = append(errs, err)
			}
		}
	}
	return added, errors.Join(errs...)
}

// Store writes items once (same day and link: skipped) and returns how
// many were new.
func (s *Service) Store(ctx context.Context, items []Item, source string) (int, error) {
	n := 0
	for _, it := range items {
		tags := it.Tags
		if tags == nil {
			tags = []string{}
		}
		_, err := s.q.InsertLegislationItem(ctx, db.InsertLegislationItemParams{
			IssueDate: pgtype.Date{Time: it.Date, Valid: true}, Repeated: it.Repeated, Position: int32(it.Position), //nolint:gosec // index position
			Section: it.Section, Kind: it.Kind, Title: it.Title, Url: it.URL, Relevant: it.Relevant(), Tags: tags,
			Source: source,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return n, fmt.Errorf("legislation: store: %w", err)
		}
		n++
	}
	return n, nil
}

// PostRef is the office's approval of an item.
type PostRef struct {
	UUID   uuid.UUID `json:"uuid"`
	Status string    `json:"status"`
}

// ListItem is one item for an office.
type ListItem struct {
	UUID      uuid.UUID `json:"uuid"`
	IssueDate string    `json:"issue_date"`
	Repeated  bool      `json:"repeated"`
	Section   string    `json:"section"`
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	URL       string    `json:"url"`
	Relevant  bool      `json:"relevant"`
	Tags      []string  `json:"tags"`
	Summary   *string   `json:"summary"`
	FetchedAt time.Time `json:"fetched_at"`
	// New: fetched after the user last opened the page.
	New  bool     `json:"new"`
	Post *PostRef `json:"post"`
}

// Page is a page of the feed.
type Page struct {
	Items []ListItem `json:"items"`
	Total int64      `json:"total"`
	// NewCount: items (in the filter) fetched since the user last opened
	// the page.
	NewCount int64 `json:"new_count"`
	// SummariesOn: the AI notes are available.
	SummariesOn bool  `json:"summaries_on"`
	Limit       int32 `json:"limit"`
	Offset      int32 `json:"offset"`
}

// ListFilter selects a page.
type ListFilter struct {
	RelevantOnly bool
	// Search: words in the title or the short note (case-insensitive).
	Search string
	// Category: a key of Categories (empty: any).
	Category string
	// From, To: issue dates, inclusive (zero: open).
	From, To time.Time
	// Status: "" (any), "new" (since the user's last visit), "pending"
	// (not approved by the office), "approved" or "published".
	Status string
	Limit  int32
	Offset int32
}

// Statuses of ListFilter.Status.
var Statuses = map[string]bool{"": true, "new": true, "pending": true, "approved": true, "published": true}

// likePattern escapes the LIKE wildcards of a search text.
func likePattern(s string) string {
	return strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(strings.TrimSpace(s))
}

func pgDate(t time.Time) pgtype.Date {
	if t.IsZero() {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: t, Valid: true}
}

// List returns the feed for the office, newest first. "New" is relative
// to the user's last visit (MarkSeen); a user who never opened the page
// sees the last two days as new.
func (s *Service) List(ctx context.Context, org orgctx.Scope, userID int64, f ListFilter) (Page, error) {
	seen := s.now().Add(-48 * time.Hour)
	if userID > 0 {
		at, err := s.q.GetLegislationSeenAt(ctx, db.GetLegislationSeenAtParams{OrganizationID: org.ID, UserID: userID})
		switch {
		case err == nil:
			seen = at.Time
		case !errors.Is(err, pgx.ErrNoRows):
			return Page{}, err
		}
	}
	tags := Categories[f.Category]
	if tags == nil {
		tags = []string{}
	}
	since := pgtype.Timestamptz{Time: seen, Valid: true}
	rows, err := s.q.ListLegislationItems(ctx, db.ListLegislationItemsParams{OrganizationID: org.ID,
		RelevantOnly: f.RelevantOnly, Search: likePattern(f.Search), AnyTags: tags, DateFrom: pgDate(f.From),
		DateTo: pgDate(f.To), Status: f.Status, SeenSince: since, Lim: f.Limit, Off: f.Offset})
	if err != nil {
		return Page{}, err
	}
	total, err := s.q.CountLegislationItems(ctx, db.CountLegislationItemsParams{OrganizationID: org.ID,
		RelevantOnly: f.RelevantOnly, Search: likePattern(f.Search), AnyTags: tags, DateFrom: pgDate(f.From),
		DateTo: pgDate(f.To), Status: f.Status, SeenSince: since})
	if err != nil {
		return Page{}, err
	}
	fresh, err := s.q.CountLegislationItemsSince(ctx, db.CountLegislationItemsSinceParams{
		Since: since, RelevantOnly: f.RelevantOnly})
	if err != nil {
		return Page{}, err
	}
	out := Page{Items: make([]ListItem, 0, len(rows)), Total: total, NewCount: fresh, Limit: f.Limit, Offset: f.Offset,
		SummariesOn: s.summariesOn()}
	for _, r := range rows {
		it := ListItem{UUID: r.Uuid, IssueDate: r.IssueDate.Time.Format("2006-01-02"), Repeated: r.Repeated,
			Section: r.Section, Kind: r.Kind, Title: r.Title, URL: r.Url, Relevant: r.Relevant, Tags: r.Tags,
			FetchedAt: r.FetchedAt.Time, New: r.FetchedAt.Time.After(seen)}
		if it.Tags == nil {
			it.Tags = []string{}
		}
		if r.Summary.Valid {
			v := r.Summary.String
			it.Summary = &v
		}
		if r.PostUuid.Valid {
			it.Post = &PostRef{UUID: r.PostUuid.Bytes, Status: r.PostStatus.String}
		}
		out.Items = append(out.Items, it)
	}
	return out, nil
}

// MarkSeen records that the user opened the page now.
func (s *Service) MarkSeen(ctx context.Context, org orgctx.Scope, userID int64) error {
	if userID <= 0 {
		return nil
	}
	return s.q.MarkLegislationSeen(ctx, db.MarkLegislationSeenParams{OrganizationID: org.ID, UserID: userID})
}

func (s *Service) summariesOn() bool {
	return s.cfg.AISummary && s.cfg.AIDailyMax > 0 && s.ai != nil && s.ai.Enabled()
}

// Summary states.
const (
	SummaryReady       = "ready"
	SummaryOff         = "off"
	SummaryLimit       = "limit"
	SummaryNotRelevant = "not_relevant"
	SummaryFailed      = "failed"
)

// SummaryResult is the item's short note, or why there is none.
type SummaryResult struct {
	Status  string  `json:"status"`
	Summary *string `json:"summary"`
}

// summaryPrompt asks for three labeled lines (SummaryLabels); tidySummary
// keeps them, the web app shows them as "Kimi ilgilendirir / Ne değişti /
// Ne yapmalı". A reply without the labels is kept as one paragraph.
const summaryPrompt = `Bir mali müşavirlik ofisinin müşterilerine (işletme sahiplerine) kısa bilgi notu yazıyorsun.
Sana Resmî Gazete'de yayımlanan bir düzenlemenin bölümü, türü ve başlığı verilir. Yalnız bu bilgilere dayanarak sade Türkçeyle tam olarak şu üç satırı yaz:
Kimi ilgilendirir: <etkilenebilecek işletmeler ya da kişiler, tek kısa cümle>
Ne değişti: <düzenlemenin ne hakkında olduğu, tek kısa cümle>
Ne yapmalı: <işletmenin atabileceği genel bir adım, ör. mali müşaviriyle görüşmek ya da belgelerini gözden geçirmek, tek kısa cümle>
Kurallar: Başlıkta olmayan oran, tutar, tarih ya da ayrıntı uydurma. Hukuki yorum ve kesin tavsiye verme. Selamlama, başlık, madde işareti, kalın yazı kullanma. Bu üç satırdan başka bir şey yazma.`

// SummaryLabels are the labels of a structured short note, in order.
var SummaryLabels = []string{"Kimi ilgilendirir", "Ne değişti", "Ne yapmalı"}

// Summary returns the item's short note, writing it with AI on first use
// (only relevant items, with AI on and the daily cap not reached). The
// call is billed to the office that asked; the note is kept on the item
// for every office.
func (s *Service) Summary(ctx context.Context, org orgctx.Scope, userID int64, itemUUID uuid.UUID) (SummaryResult, error) {
	it, err := s.q.GetLegislationItem(ctx, itemUUID)
	if errors.Is(err, pgx.ErrNoRows) {
		return SummaryResult{}, ErrNotFound
	}
	if err != nil {
		return SummaryResult{}, err
	}
	if it.Summary.Valid {
		v := it.Summary.String
		return SummaryResult{Status: SummaryReady, Summary: &v}, nil
	}
	if !it.Relevant {
		return SummaryResult{Status: SummaryNotRelevant}, nil
	}
	if !s.summariesOn() {
		return SummaryResult{Status: SummaryOff}, nil
	}
	startOfDay := day(s.now())
	startOfDay = time.Date(startOfDay.Year(), startOfDay.Month(), startOfDay.Day(), 0, 0, 0, 0, Istanbul)
	used, err := s.q.CountLegislationSummariesSince(ctx, pgtype.Timestamptz{Time: startOfDay, Valid: true})
	if err != nil {
		return SummaryResult{}, err
	}
	if used >= int64(s.cfg.AIDailyMax) {
		return SummaryResult{Status: SummaryLimit}, nil
	}
	var uid *int64
	if userID > 0 {
		uid = &userID
	}
	input := fmt.Sprintf("Bölüm: %s\nTür: %s\nBaşlık: %s", it.Section, it.Kind, it.Title)
	res, err := s.ai.Complete(ctx, aiusecase.Call{
		OrganizationID: org.ID, UserID: uid, Purpose: "legislation_summary", MaxTokens: 400,
		System:   []provider.SystemBlock{{Text: summaryPrompt}},
		Messages: []provider.Message{{Role: provider.RoleUser, Content: []provider.Block{provider.TextBlock(input)}}},
	})
	if err != nil {
		s.log.WarnContext(ctx, "legislation_summary_failed", "item", it.Uuid, "error", err)
		return SummaryResult{Status: SummaryFailed}, nil
	}
	note := tidySummary(res.Message.Text())
	if note == "" {
		return SummaryResult{Status: SummaryFailed}, nil
	}
	if err := s.q.SetLegislationItemSummary(ctx, db.SetLegislationItemSummaryParams{ID: it.ID,
		Summary: pgtype.Text{String: note, Valid: true}}); err != nil {
		return SummaryResult{}, err
	}
	return SummaryResult{Status: SummaryReady, Summary: &note}, nil
}

// tidySummary keeps plain text without markup. A reply with at least two
// of the SummaryLabels lines becomes those lines ("Label: text", in
// order, each at most 260 characters); anything else becomes one
// paragraph of at most 600 characters.
func tidySummary(s string) string {
	s = tagRe.ReplaceAllString(s, "")
	s = strings.NewReplacer("<", "", ">", "", "*", "", "#", "", "`", "").Replace(s)
	found := map[string]string{}
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimLeft(strings.TrimSpace(line), "-•–· ")
		label, text, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		for _, l := range SummaryLabels {
			if lower(strings.TrimSpace(label)) == lower(l) {
				if t := clipSentence(strings.Join(strings.Fields(text), " "), 260); t != "" && found[l] == "" {
					found[l] = t
				}
			}
		}
	}
	if len(found) >= 2 {
		lines := make([]string, 0, len(found))
		for _, l := range SummaryLabels {
			if t := found[l]; t != "" {
				lines = append(lines, l+": "+t)
			}
		}
		return strings.Join(lines, "\n")
	}
	return clipSentence(strings.Join(strings.Fields(s), " "), 600)
}

// clipSentence cuts s to n runes, at the last full sentence when there is
// one past a third of the way.
func clipSentence(s string, n int) string {
	if utf8.RuneCountInString(s) > n {
		s = string([]rune(s)[:n])
		if i := strings.LastIndex(s, ". "); i > len(s)/3 {
			s = s[:i+1]
		}
	}
	return strings.TrimSpace(s)
}

// PostInput is the office's title and note for an approved item.
type PostInput struct {
	Title string `json:"title"`
	Note  string `json:"note"`
}

func (in *PostInput) normalize() error {
	in.Title = strings.TrimSpace(in.Title)
	in.Note = strings.TrimSpace(strings.ReplaceAll(in.Note, "\r\n", "\n"))
	switch {
	case in.Title == "":
		return fmt.Errorf("%w: Başlık boş olamaz", ErrInvalid)
	case utf8.RuneCountInString(in.Title) > MaxTitle:
		return fmt.Errorf("%w: Başlık en fazla %d karakter olabilir", ErrInvalid, MaxTitle)
	case utf8.RuneCountInString(in.Note) > MaxNote:
		return fmt.Errorf("%w: Not en fazla %d karakter olabilir", ErrInvalid, MaxNote)
	}
	return nil
}

// Approve creates the office's post for an item (once per item).
func (s *Service) Approve(ctx context.Context, org orgctx.Scope, userID int64, itemUUID uuid.UUID, in PostInput) (PostRef, error) {
	if err := in.normalize(); err != nil {
		return PostRef{}, err
	}
	it, err := s.q.GetLegislationItem(ctx, itemUUID)
	if errors.Is(err, pgx.ErrNoRows) {
		return PostRef{}, ErrNotFound
	}
	if err != nil {
		return PostRef{}, err
	}
	_, err = s.q.CreateLegislationPost(ctx, db.CreateLegislationPostParams{OrganizationID: org.ID, ItemID: it.ID,
		Title: in.Title, Note: in.Note, CreatedBy: pgtype.Int8{Int64: userID, Valid: userID > 0}})
	if errors.Is(err, pgx.ErrNoRows) {
		return PostRef{}, ErrAlreadyApproved
	}
	if err != nil {
		return PostRef{}, err
	}
	id, err := s.q.GetLegislationPostByItem(ctx, db.GetLegislationPostByItemParams{OrganizationID: org.ID, ItemID: it.ID})
	if err != nil {
		return PostRef{}, err
	}
	return PostRef{UUID: id, Status: "published"}, nil
}
