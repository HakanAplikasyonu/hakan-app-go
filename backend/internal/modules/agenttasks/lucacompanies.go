package agenttasks

// Luca mükellef eşleştirme (beta.12, göç 000265).
//
// The primary key of a taxpayer in Luca is its tax id (VKN / TCKN); the
// firm's name is only how the helper finds the candidate in Luca's company
// list. The helper picks the office-confirmed name (task.taxpayer.
// luca_label), then reads Luca's page header ("Şu an … şirketinin … döneminde
// çalışıyorsunuz! TC Kimlik No: … Vergi No: …") and writes nothing unless
// the tax id and the period match — every time, not only the first.
//
// When the helper cannot pick a firm (no confirmed name, the name is not in
// the list) it stops with FIRM_CHOICE_NEEDED and sends the names it read
// (POST /v1/tenant/luca-companies). The panel asks "Luca'daki hangi firma?"
// with name-similarity suggestions; the office's answer is stored per
// engagement (PUT /v1/tenant/luca-companies/matches). The same list serves
// the bulk matching: suggestions for every taxpayer, the office confirms.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/taxid"
)

// Limits of the Luca company list and of a confirmed name.
const (
	MaxLucaCompanies      = 2000
	MaxLucaCompanyLabel   = 200
	maxLucaCompanyMatches = 500
	// lucaSuggestionMin is the lowest name similarity offered as a
	// suggestion; lucaSuggestions how many are offered per taxpayer.
	lucaSuggestionMin = 0.5
	lucaSuggestions   = 3
)

// LucaCompaniesInput is the helper's read of Luca's company list. Names is
// the list as before; Companies (newer helpers) also carries the tax id an
// option's text showed next to the name (göç 000283). A tax id is kept only
// when its check digits hold; the firm is still verified from Luca's page
// header before any task reads or writes.
type LucaCompaniesInput struct {
	AgentUUID uuid.UUID          `json:"agent_uuid"`
	Names     []string           `json:"names"`
	Companies []LucaCompanyEntry `json:"companies"`
}

// LucaCompanyEntry is one firm of Luca's list with the tax id its option
// showed ("" when none).
type LucaCompanyEntry struct {
	Name  string `json:"name"`
	TaxID string `json:"tax_id"`
}

// LucaCompanyList is the office's last read of Luca's company list.
type LucaCompanyList struct {
	Names     []string   `json:"names"`
	UpdatedAt *time.Time `json:"updated_at"`
}

// LucaCompanySuggestion is a name of the Luca list close to the taxpayer's.
type LucaCompanySuggestion struct {
	Label string  `json:"label"`
	Score float64 `json:"score"`
}

// LucaCompanyMatchItem is one taxpayer of the matching screen.
type LucaCompanyMatchItem struct {
	EngagementUUID   uuid.UUID               `json:"engagement_uuid"`
	TaxpayerTitle    string                  `json:"taxpayer_title"`
	TaxpayerTaxID    string                  `json:"taxpayer_tax_id"`
	LucaCompanyLabel *string                 `json:"luca_company_label"`
	MatchedAt        *time.Time              `json:"matched_at"`
	Suggestions      []LucaCompanySuggestion `json:"suggestions"`
}

// LucaCompanyMatches is the matching screen: Luca's names and the office's
// taxpayers with their confirmed name or suggestions.
type LucaCompanyMatches struct {
	Companies   []string               `json:"companies"`
	CompaniesAt *time.Time             `json:"companies_at"`
	Items       []LucaCompanyMatchItem `json:"items"`
}

// LucaCompanyMatchInput confirms the Luca name of one or more taxpayers.
type LucaCompanyMatchInput struct {
	Items []LucaCompanyMatchChoice `json:"items"`
}

// LucaCompanyMatchChoice is one confirmed name.
type LucaCompanyMatchChoice struct {
	EngagementUUID   uuid.UUID `json:"engagement_uuid"`
	LucaCompanyLabel string    `json:"luca_company_label"`
}

var (
	lucaTaxIDRun = regexp.MustCompile(`(^|[^0-9])[0-9]{10,11}([^0-9]|$)`)
	lucaSpaces   = regexp.MustCompile(`\s+`)
	// lucaEmptyBrackets: the brackets a removed tax id leaves ("ÖRNEK LTD. ()").
	lucaEmptyBrackets = regexp.MustCompile(`[(\[]\s*[)\]]`)
)

// CleanLucaCompanyName trims a name of Luca's list: one line, single
// spaces, no 10/11 digit number (a tax id never travels with the name), at
// most MaxLucaCompanyLabel runes. Empty when nothing is left.
func CleanLucaCompanyName(s string) string {
	s = lucaTaxIDRun.ReplaceAllString(s, "$1 $2")
	s = lucaEmptyBrackets.ReplaceAllString(s, " ")
	s = strings.Trim(lucaSpaces.ReplaceAllString(strings.TrimSpace(s), " "), " -–·|:")
	if strings.Trim(s, "0123456789 .-/") == "" {
		return ""
	}
	return clip(s, MaxLucaCompanyLabel)
}

// cleanLucaCompanies cleans, de-duplicates (same normalised name) and sorts
// the names.
func cleanLucaCompanies(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, n := range in {
		n = CleanLucaCompanyName(n)
		key := strings.Join(nameTokens(n, false), " ")
		if n == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, n)
		if len(out) == MaxLucaCompanies {
			break
		}
	}
	sort.Strings(out)
	return out
}

// SaveLucaCompanies stores the names the helper read in Luca's company
// list (replaces the previous read).
func (s *Service) SaveLucaCompanies(ctx context.Context, sc Scope, in LucaCompaniesInput) (LucaCompanyList, error) {
	if len(in.Names) > 2*MaxLucaCompanies || len(in.Companies) > 2*MaxLucaCompanies {
		return LucaCompanyList{}, fmt.Errorf("%w: at most %d names", ErrInvalid, 2*MaxLucaCompanies)
	}
	if err := s.lucaEnabled(ctx, sc); err != nil {
		return LucaCompanyList{}, err
	}
	if _, err := s.agentID(ctx, sc, in.AgentUUID); err != nil {
		return LucaCompanyList{}, err
	}
	all := append([]string{}, in.Names...)
	for _, c := range in.Companies {
		all = append(all, c.Name)
	}
	names := cleanLucaCompanies(all)
	raw, _ := json.Marshal(names)
	ids, _ := json.Marshal(lucaCompanyTaxIDs(in.Companies, names))
	if err := s.q.SetLucaCompanyList(ctx, db.SetLucaCompanyListParams{
		OrganizationID: sc.OrganizationID, LucaCompanies: raw, LucaCompanyTaxIds: ids,
	}); err != nil {
		return LucaCompanyList{}, err
	}
	return s.lucaCompanyList(ctx, sc)
}

// lucaCompanyTaxIDs maps the kept names to the tax id their option showed:
// only a number whose check digits hold, and only when the same name does
// not show two different numbers (then neither is trusted).
func lucaCompanyTaxIDs(companies []LucaCompanyEntry, names []string) map[string]string {
	kept := map[string]string{}
	for _, n := range names {
		kept[strings.Join(nameTokens(n, false), " ")] = n
	}
	out := map[string]string{}
	bad := map[string]bool{}
	for _, c := range companies {
		n, _, err := taxid.Parse(c.TaxID)
		if err != nil {
			continue
		}
		name, ok := kept[strings.Join(nameTokens(CleanLucaCompanyName(c.Name), false), " ")]
		if !ok || bad[name] {
			continue
		}
		if prev, seen := out[name]; seen && prev != n {
			delete(out, name)
			bad[name] = true
			continue
		}
		out[name] = n
	}
	return out
}

func (s *Service) lucaCompanyList(ctx context.Context, sc Scope) (LucaCompanyList, error) {
	out := LucaCompanyList{Names: []string{}}
	row, err := s.q.GetLucaCompanyList(ctx, sc.OrganizationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return LucaCompanyList{}, err
	}
	_ = json.Unmarshal(row.LucaCompanies, &out.Names)
	if out.Names == nil {
		out.Names = []string{}
	}
	out.UpdatedAt = tsPtr(row.LucaCompaniesAt)
	return out, nil
}

// LucaCompanyMatches lists the office's active taxpayers (those the user
// sees) with their confirmed Luca name or name suggestions from the list.
func (s *Service) LucaCompanyMatches(ctx context.Context, sc Scope) (LucaCompanyMatches, error) {
	list, err := s.lucaCompanyList(ctx, sc)
	if err != nil {
		return LucaCompanyMatches{}, err
	}
	rows, err := s.q.ListLucaMatchEngagements(ctx, db.ListLucaMatchEngagementsParams{
		OrganizationID: sc.OrganizationID, AllEngagements: sc.ReadAll, UserID: sc.UserID,
	})
	if err != nil {
		return LucaCompanyMatches{}, err
	}
	out := LucaCompanyMatches{Companies: list.Names, CompaniesAt: list.UpdatedAt, Items: make([]LucaCompanyMatchItem, 0, len(rows))}
	for _, r := range rows {
		it := LucaCompanyMatchItem{
			EngagementUUID: r.EngagementUuid, TaxpayerTitle: r.TaxpayerTitle, TaxpayerTaxID: r.TaxpayerTaxID,
			MatchedAt: tsPtr(r.MatchedAt), Suggestions: []LucaCompanySuggestion{},
		}
		if r.LucaCompanyLabel != "" {
			label := r.LucaCompanyLabel
			it.LucaCompanyLabel = &label
		} else {
			it.Suggestions = SuggestLucaCompanies(r.TaxpayerTitle, list.Names)
		}
		out.Items = append(out.Items, it)
	}
	return out, nil
}

// SaveLucaCompanyMatches stores the office's confirmed Luca names. Every
// taxpayer must be active and visible to the user (else 404).
func (s *Service) SaveLucaCompanyMatches(ctx context.Context, sc Scope, in LucaCompanyMatchInput) (LucaCompanyMatches, error) {
	if len(in.Items) == 0 || len(in.Items) > maxLucaCompanyMatches {
		return LucaCompanyMatches{}, fmt.Errorf("%w: 1 to %d items", ErrInvalid, maxLucaCompanyMatches)
	}
	ids := make([]uuid.UUID, 0, len(in.Items))
	labels := make(map[uuid.UUID]string, len(in.Items))
	for _, it := range in.Items {
		label := CleanLucaCompanyName(it.LucaCompanyLabel)
		if it.EngagementUUID == uuid.Nil || label == "" {
			return LucaCompanyMatches{}, fmt.Errorf("%w: engagement_uuid and luca_company_label are required", ErrInvalid)
		}
		if _, dup := labels[it.EngagementUUID]; dup {
			return LucaCompanyMatches{}, fmt.Errorf("%w: an engagement appears twice", ErrInvalid)
		}
		labels[it.EngagementUUID] = label
		ids = append(ids, it.EngagementUUID)
	}
	engs, err := s.q.ListHelperEngagements(ctx, db.ListHelperEngagementsParams{
		OrganizationID: sc.OrganizationID, Uuids: ids, AllEngagements: sc.ReadAll, UserID: sc.UserID,
	})
	if err != nil {
		return LucaCompanyMatches{}, err
	}
	if len(engs) != len(ids) {
		return LucaCompanyMatches{}, ErrNotFound
	}
	err = database.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		for _, e := range engs {
			if err := q.UpsertLucaCompanyMatch(ctx, db.UpsertLucaCompanyMatchParams{
				OrganizationID: sc.OrganizationID, EngagementID: e.ID, LucaCompanyLabel: labels[e.Uuid],
				DecidedBy: optInt8(sc.UserID),
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return LucaCompanyMatches{}, err
	}
	return s.LucaCompanyMatches(ctx, sc)
}

// SuggestLucaCompanies returns the names of Luca's list closest to the
// taxpayer's title (at most lucaSuggestions, score ≥ lucaSuggestionMin),
// best first.
func SuggestLucaCompanies(title string, names []string) []LucaCompanySuggestion {
	out := []LucaCompanySuggestion{}
	for _, n := range names {
		if sc := CompanyNameScore(title, n); sc >= lucaSuggestionMin {
			out = append(out, LucaCompanySuggestion{Label: n, Score: sc})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Label < out[j].Label
	})
	if len(out) > lucaSuggestions {
		out = out[:lucaSuggestions]
	}
	return out
}

// legalWords are company form words that say nothing about which firm it
// is ("Ltd. Şti.", "A.Ş.", "Ticaret ve Sanayi" …).
var legalWords = map[string]bool{
	"ltd": true, "limited": true, "sti": true, "sirketi": true, "sirket": true, "as": true, "anonim": true,
	"a": true, "s": true, "ve": true, "tic": true, "ticaret": true, "san": true, "sanayi": true,
	"ith": true, "ihr": true, "ithalat": true, "ihracat": true, "paz": true, "pazarlama": true,
	"ltdsti": true, "koop": true, "kooperatifi": true,
}

var turkishFold = strings.NewReplacer("ç", "c", "ğ", "g", "ı", "i", "ö", "o", "ş", "s", "ü", "u", "â", "a", "î", "i", "û", "u")

// nameTokens lowers (Turkish casing), folds Turkish letters and splits a
// name into words; legal form words are dropped when stripLegal is set and
// something else is left.
func nameTokens(s string, stripLegal bool) []string {
	s = turkishFold.Replace(strings.ToLowerSpecial(unicode.TurkishCase, s))
	words := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if !stripLegal {
		return words
	}
	var kept []string
	for _, w := range words {
		if !legalWords[w] {
			kept = append(kept, w)
		}
	}
	if len(kept) == 0 {
		return words
	}
	return kept
}

// CompanyNameScore is the similarity of two firm names in [0, 1]: the
// share of words they have in common (Dice), legal form words left out; a
// word matches another that starts with it when it has 4 letters or more
// ("zeytin" ~ "zeytincilik").
func CompanyNameScore(a, b string) float64 {
	ta, tb := nameTokens(a, true), nameTokens(b, true)
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	if strings.Join(ta, "") == strings.Join(tb, "") {
		return 1
	}
	used := make([]bool, len(tb))
	common := 0
	for _, x := range ta {
		for j, y := range tb {
			if used[j] {
				continue
			}
			if x == y || (len(x) >= 4 && len(y) >= 4 && (strings.HasPrefix(x, y) || strings.HasPrefix(y, x))) {
				used[j] = true
				common++
				break
			}
		}
	}
	score := 2 * float64(common) / float64(len(ta)+len(tb))
	return float64(int(score*100+0.5)) / 100
}
