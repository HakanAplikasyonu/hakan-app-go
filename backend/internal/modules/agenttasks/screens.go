package agenttasks

// Luca screen reports (luca-ajan-sozlesme.md 1.5). The desktop helper's
// "Luca ekranlarını tanıt" mode reads — never clicks, types or uploads —
// the Luca screens the user opens and sends their STRUCTURE only: the
// cleaned address path, the frame tree, the interactive elements' tags and
// attributes, masked visible labels and a selector suggestion per element.
// Field values, table cells, numbers, cookies, sessions and passwords are
// never part of it. The server accepts exactly this shape (unknown fields
// are refused), masks the text again and keeps a report for a limited time.
// Only the office administrator (tenant.settings.write) sends and reads.
//
// The same mode reads the SGK İşveren Sistemi screens ("SGK ekranlarını
// tanıt"): the report's site is "luca" (also when missing: older desktops)
// or "sgk". It lives in the stored JSON, so no column is needed. An SGK
// report carries an img element only as a selector (never its address or
// content), and the 23-digit workplace registry number is masked too.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

// Screen report sites.
const (
	ScreenSiteLuca = "luca"
	ScreenSiteSGK  = "sgk"
)

// Screen report limits.
const (
	ScreenReportFormat    = "hakan.luca-screens/1"
	ScreenReportRetention = 30 * 24 * time.Hour
	ScreenReportKeep      = 20
	ScreenReportMaxBytes  = 2 << 20
	maxScreens            = 20
	maxScreenFrames       = 50
	maxScreenElements     = 600
	maxScreenLabels       = 400
	maxScreenOptions      = 30
	maxScreenText         = 80
	maxScreenAttr         = 200
	maxScreenSelector     = 300
	// Element label, selector candidates, grid summaries and the active
	// menu path (desktop beta.10).
	maxScreenLabel      = 60
	maxScreenCandidates = 5
	maxScreenGrids      = 20
	maxScreenColumns    = 40
	maxScreenMenu       = 8
)

var (
	screenStepRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)
	screenTagRe  = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	// The desktop masks these already; the server masks again.
	srvMaskEmail  = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	srvMaskIBAN   = regexp.MustCompile(`(?i)\bTR\d{2}(?:\s?\d{4}){5}\s?\d{2}\b`)
	srvMaskTaxID  = regexp.MustCompile(`\d{10,11}`)
	srvMaskAmount = regexp.MustCompile(`\d{1,3}(?:\.\d{3})+(?:,\d{1,2})?|\d+,\d{2}`)
	srvMaskDigits = regexp.MustCompile(`\d{3,}`)
	// srvMaskSicil is the SGK workplace registry number: 23 digits, single
	// spaces, dots, dashes or slashes allowed in between.
	srvMaskSicil = regexp.MustCompile(`\b\d(?:[ ./-]?\d){22}\b`)
)

// ScreenFrame is one frame of a screen (the top document is "0").
type ScreenFrame struct {
	Path       string `json:"path"`
	Parent     string `json:"parent,omitempty"`
	Name       string `json:"name,omitempty"`
	ID         string `json:"id,omitempty"`
	URLPath    string `json:"url_path,omitempty"`
	Accessible bool   `json:"accessible"`
}

// ScreenElement is an interactive element (input, select, button, a,
// [role], [onclick]). It never carries a value.
type ScreenElement struct {
	Frame       string   `json:"frame"`
	Tag         string   `json:"tag"`
	Type        string   `json:"type,omitempty"`
	ID          string   `json:"id,omitempty"`
	Name        string   `json:"name,omitempty"`
	Class       string   `json:"class,omitempty"`
	Role        string   `json:"role,omitempty"`
	AriaLabel   string   `json:"aria_label,omitempty"`
	Title       string   `json:"title,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Text        string   `json:"text,omitempty"`
	Options     []string `json:"options,omitempty"`
	Selector    string   `json:"selector,omitempty"`
	Unique      bool     `json:"unique"`
	// Label is the element's visible label (label, aria-label, title,
	// placeholder, button / tab text or column header).
	Label string `json:"label,omitempty"`
	// SelectorCandidates are CSS or XPath selectors, best first.
	SelectorCandidates []string `json:"selector_candidates,omitempty"`
	// StableID is false for generated ids (digits, jqxWidget…).
	StableID bool `json:"stable_id"`
}

// ScreenGrid summarises a grid or data table: row count and column
// headers only, never cell contents.
type ScreenGrid struct {
	Frame      string   `json:"frame"`
	Selector   string   `json:"selector,omitempty"`
	Rows       int      `json:"rows"`
	SampleRows int      `json:"sample_rows"`
	Columns    []string `json:"columns,omitempty"`
}

// ScreenLabel is a visible label (label, h1–h4, th).
type ScreenLabel struct {
	Frame string `json:"frame"`
	Tag   string `json:"tag"`
	Text  string `json:"text"`
	For   string `json:"for,omitempty"`
}

// Screen is one captured Luca screen.
type Screen struct {
	Step       string          `json:"step"`
	CapturedAt time.Time       `json:"captured_at"`
	URLPath    string          `json:"url_path"`
	Title      string          `json:"title,omitempty"`
	Frames     []ScreenFrame   `json:"frames"`
	Elements   []ScreenElement `json:"elements"`
	Labels     []ScreenLabel   `json:"labels"`
	Truncated  bool            `json:"truncated"`
	// MenuPath is the active menu / tree path and selected tab (labels).
	MenuPath []string `json:"menu_path,omitempty"`
	// Grids are the screen's grid summaries (optional).
	Grids []ScreenGrid `json:"grids,omitempty"`
	// Source is where the desktop read the screen (diagnostics; optional,
	// older desktops do not send it).
	Source *ScreenSource `json:"source,omitempty"`
}

// ScreenSource tells which window / frame a screen was read from, so the
// developer sees Luca's real window and frame layout. It holds no values.
type ScreenSource struct {
	URLPath    string `json:"url_path,omitempty"`
	Title      string `json:"title,omitempty"`
	Window     bool   `json:"window"`
	Pages      int    `json:"pages"`
	Visible    bool   `json:"visible"`
	Focused    bool   `json:"focused"`
	PickedBy   string `json:"picked_by,omitempty"`
	FrameDepth int    `json:"frame_depth"`
	Unreadable int    `json:"unreadable_frames"`
	Separate   int    `json:"separate_frames"`
}

// cleanSource masks the source text and clamps the counters.
func cleanSource(src *ScreenSource) {
	if src == nil {
		return
	}
	clampCount := func(n int) int {
		return max(0, min(n, 1000))
	}
	src.URLPath = screenPath(src.URLPath)
	src.Title = screenText(src.Title, maxScreenText)
	switch src.PickedBy {
	case "focused", "recent":
	default:
		src.PickedBy = ""
	}
	src.Pages, src.FrameDepth = clampCount(src.Pages), clampCount(src.FrameDepth)
	src.Unreadable, src.Separate = clampCount(src.Unreadable), clampCount(src.Separate)
}

// ScreenReport is what the desktop collected.
type ScreenReport struct {
	Format string `json:"format"`
	// Site is "luca" or "sgk"; a report without it is a Luca report.
	Site       string    `json:"site,omitempty"`
	MapVersion string    `json:"map_version"`
	CreatedAt  time.Time `json:"created_at"`
	Screens    []Screen  `json:"screens"`
}

// ScreenReportInput is POST /v1/tenant/luca-screen-reports.
type ScreenReportInput struct {
	AgentUUID uuid.UUID       `json:"agent_uuid"`
	Report    json.RawMessage `json:"report"`
}

// ScreenReportInfo is a stored report (Report only on the detail).
type ScreenReportInfo struct {
	UUID          uuid.UUID     `json:"uuid"`
	Site          string        `json:"site"`
	MapVersion    string        `json:"map_version"`
	ScreenCount   int           `json:"screen_count"`
	SizeBytes     int           `json:"size_bytes"`
	CreatedByName string        `json:"created_by_name"`
	AgentName     string        `json:"agent_name"`
	CreatedAt     time.Time     `json:"created_at"`
	ExpiresAt     time.Time     `json:"expires_at"`
	Report        *ScreenReport `json:"report,omitempty"`
}

func screenText(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	s = srvMaskEmail.ReplaceAllString(s, "<e-posta>")
	s = srvMaskIBAN.ReplaceAllString(s, "<iban>")
	s = srvMaskSicil.ReplaceAllString(s, "<sicil>")
	s = srvMaskTaxID.ReplaceAllString(s, "<vkn>")
	s = srvMaskAmount.ReplaceAllString(s, "<tutar>")
	s = srvMaskDigits.ReplaceAllString(s, "#")
	return clipRunes(s, limit)
}

// screenAttr keeps an attribute (id, name, class, selector) but masks a
// VKN, IBAN, workplace registry number or e-mail that slipped in.
func screenAttr(s string, limit int) string {
	s = strings.TrimSpace(s)
	s = srvMaskEmail.ReplaceAllString(s, "<e-posta>")
	s = srvMaskIBAN.ReplaceAllString(s, "<iban>")
	s = srvMaskSicil.ReplaceAllString(s, "<sicil>")
	s = srvMaskTaxID.ReplaceAllString(s, "#")
	return clipRunes(s, limit)
}

// screenPath keeps host and path; the desktop removed query and jsessionid.
func screenPath(s string) string {
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	if i := strings.Index(strings.ToLower(s), ";jsessionid="); i >= 0 {
		j := strings.IndexByte(s[i+1:], '/')
		if j < 0 {
			s = s[:i]
		} else {
			s = s[:i] + s[i+1+j:]
		}
	}
	return screenAttr(s, maxScreenSelector)
}

// screenSite reads a stored report's site: reports stored before the site
// field are Luca reports.
func screenSite(s string) string {
	if s == ScreenSiteSGK {
		return ScreenSiteSGK
	}
	return ScreenSiteLuca
}

func clipRunes(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return string([]rune(s)[:limit])
}

func screenTag(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if !screenTagRe.MatchString(s) {
		return "", fmt.Errorf("%w: element tag is invalid", ErrInvalid)
	}
	return s, nil
}

// CleanScreenReport parses the desktop's report strictly (unknown fields are
// refused), checks the limits and masks the text again.
func CleanScreenReport(raw []byte) (ScreenReport, error) {
	var rep ScreenReport
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&rep); err != nil {
		return ScreenReport{}, fmt.Errorf("%w: report is not a Luca screen report", ErrInvalid)
	}
	if rep.Format != ScreenReportFormat {
		return ScreenReport{}, fmt.Errorf("%w: report format must be %s", ErrInvalid, ScreenReportFormat)
	}
	switch rep.Site {
	case "":
		rep.Site = ScreenSiteLuca
	case ScreenSiteLuca, ScreenSiteSGK:
	default:
		return ScreenReport{}, fmt.Errorf("%w: report site must be luca or sgk", ErrInvalid)
	}
	if len(rep.Screens) == 0 || len(rep.Screens) > maxScreens {
		return ScreenReport{}, fmt.Errorf("%w: a report has 1–%d screens", ErrInvalid, maxScreens)
	}
	rep.MapVersion = screenAttr(rep.MapVersion, 64)
	for i := range rep.Screens {
		sc := &rep.Screens[i]
		if !screenStepRe.MatchString(sc.Step) {
			return ScreenReport{}, fmt.Errorf("%w: screen step is invalid", ErrInvalid)
		}
		if len(sc.Frames) > maxScreenFrames || len(sc.Elements) > maxScreenElements || len(sc.Labels) > maxScreenLabels ||
			len(sc.Grids) > maxScreenGrids || len(sc.MenuPath) > maxScreenMenu {
			return ScreenReport{}, fmt.Errorf("%w: screen %s is too large", ErrInvalid, sc.Step)
		}
		sc.URLPath = screenPath(sc.URLPath)
		sc.Title = screenText(sc.Title, maxScreenText)
		cleanSource(sc.Source)
		for j := range sc.MenuPath {
			sc.MenuPath[j] = screenText(sc.MenuPath[j], maxScreenLabel)
		}
		for j := range sc.Grids {
			g := &sc.Grids[j]
			g.Frame, g.Selector = screenAttr(g.Frame, 64), screenAttr(g.Selector, maxScreenSelector)
			g.Rows, g.SampleRows = max(0, min(g.Rows, 1_000_000)), max(0, min(g.SampleRows, 3))
			if len(g.Columns) > maxScreenColumns {
				g.Columns = g.Columns[:maxScreenColumns]
			}
			for k := range g.Columns {
				g.Columns[k] = screenText(g.Columns[k], maxScreenLabel)
			}
		}
		for j := range sc.Frames {
			f := &sc.Frames[j]
			f.Path, f.Parent = screenAttr(f.Path, 64), screenAttr(f.Parent, 64)
			f.Name, f.ID = screenAttr(f.Name, maxScreenAttr), screenAttr(f.ID, maxScreenAttr)
			f.URLPath = screenPath(f.URLPath)
		}
		for j := range sc.Elements {
			e := &sc.Elements[j]
			tag, err := screenTag(e.Tag)
			if err != nil {
				return ScreenReport{}, err
			}
			e.Tag = tag
			e.Frame, e.Type = screenAttr(e.Frame, 64), screenAttr(e.Type, 32)
			e.ID, e.Name = screenAttr(e.ID, maxScreenAttr), screenAttr(e.Name, maxScreenAttr)
			e.Class, e.Role = screenAttr(e.Class, maxScreenAttr), screenAttr(e.Role, 64)
			e.AriaLabel, e.Title = screenText(e.AriaLabel, maxScreenText), screenText(e.Title, maxScreenText)
			e.Placeholder, e.Text = screenText(e.Placeholder, maxScreenText), screenText(e.Text, maxScreenText)
			e.Selector = screenAttr(e.Selector, maxScreenSelector)
			e.Label = screenText(e.Label, maxScreenLabel)
			if len(e.SelectorCandidates) > maxScreenCandidates {
				e.SelectorCandidates = e.SelectorCandidates[:maxScreenCandidates]
			}
			for k := range e.SelectorCandidates {
				e.SelectorCandidates[k] = screenAttr(e.SelectorCandidates[k], maxScreenSelector)
			}
			if len(e.Options) > maxScreenOptions {
				e.Options = e.Options[:maxScreenOptions]
			}
			for k := range e.Options {
				e.Options[k] = screenText(e.Options[k], maxScreenText)
			}
		}
		for j := range sc.Labels {
			l := &sc.Labels[j]
			tag, err := screenTag(l.Tag)
			if err != nil {
				return ScreenReport{}, err
			}
			l.Tag, l.Frame = tag, screenAttr(l.Frame, 64)
			l.Text, l.For = screenText(l.Text, maxScreenText), screenAttr(l.For, maxScreenAttr)
		}
	}
	return rep, nil
}

// SaveScreenReport stores the report for ScreenReportRetention. The office's
// expired reports and those beyond the newest ScreenReportKeep are removed.
func (s *Service) SaveScreenReport(ctx context.Context, sc Scope, in ScreenReportInput) (ScreenReportInfo, error) {
	if len(in.Report) == 0 {
		return ScreenReportInfo{}, fmt.Errorf("%w: report is required", ErrInvalid)
	}
	rep, err := CleanScreenReport(in.Report)
	if err != nil {
		return ScreenReportInfo{}, err
	}
	var agentID int64
	if in.AgentUUID != uuid.Nil {
		if agentID, err = s.agentID(ctx, sc, in.AgentUUID); err != nil {
			return ScreenReportInfo{}, err
		}
	}
	data, err := json.Marshal(rep)
	if err != nil {
		return ScreenReportInfo{}, err
	}
	if len(data) > ScreenReportMaxBytes {
		return ScreenReportInfo{}, fmt.Errorf("%w: report is larger than 2 MB", ErrInvalid)
	}
	expires := time.Now().Add(ScreenReportRetention)
	row, err := s.q.InsertLucaScreenReport(ctx, db.InsertLucaScreenReportParams{
		OrganizationID: sc.OrganizationID, AgentID: optInt8(agentID), CreatedBy: optInt8(sc.UserID),
		MapVersion: rep.MapVersion, ScreenCount: clamp32(len(rep.Screens)), SizeBytes: clamp32(len(data)),
		Report: data, ExpiresAt: pgtype.Timestamptz{Time: expires, Valid: true},
	})
	if err != nil {
		return ScreenReportInfo{}, err
	}
	if _, err := s.q.PurgeLucaScreenReports(ctx, db.PurgeLucaScreenReportsParams{
		OrganizationID: sc.OrganizationID, KeepCount: ScreenReportKeep,
	}); err != nil {
		return ScreenReportInfo{}, err
	}
	return s.GetScreenReport(ctx, sc, row.Uuid)
}

// ListScreenReports lists the office's live reports (without the report).
func (s *Service) ListScreenReports(ctx context.Context, sc Scope) ([]ScreenReportInfo, error) {
	rows, err := s.q.ListLucaScreenReports(ctx, sc.OrganizationID)
	if err != nil {
		return nil, err
	}
	out := make([]ScreenReportInfo, 0, len(rows))
	for _, r := range rows {
		out = append(out, ScreenReportInfo{
			UUID: r.Uuid, Site: screenSite(r.Site), MapVersion: r.MapVersion, ScreenCount: int(r.ScreenCount), SizeBytes: int(r.SizeBytes),
			CreatedByName: r.CreatedByName, AgentName: r.AgentName, CreatedAt: r.CreatedAt.Time, ExpiresAt: r.ExpiresAt.Time,
		})
	}
	return out, nil
}

// GetScreenReport returns one live report of the office with its content.
func (s *Service) GetScreenReport(ctx context.Context, sc Scope, id uuid.UUID) (ScreenReportInfo, error) {
	r, err := s.q.GetLucaScreenReport(ctx, db.GetLucaScreenReportParams{OrganizationID: sc.OrganizationID, Uuid: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return ScreenReportInfo{}, ErrNotFound
	}
	if err != nil {
		return ScreenReportInfo{}, err
	}
	var rep ScreenReport
	if err := json.Unmarshal(r.Report, &rep); err != nil {
		return ScreenReportInfo{}, err
	}
	rep.Site = screenSite(rep.Site)
	return ScreenReportInfo{
		UUID: r.Uuid, Site: rep.Site, MapVersion: r.MapVersion, ScreenCount: int(r.ScreenCount), SizeBytes: int(r.SizeBytes),
		CreatedByName: r.CreatedByName, AgentName: r.AgentName, CreatedAt: r.CreatedAt.Time, ExpiresAt: r.ExpiresAt.Time,
		Report: &rep,
	}, nil
}
