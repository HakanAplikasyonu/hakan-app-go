// Package matching matches bank movements to invoices and runs the bank
// controls (issue #21, docs/kaynak/musavir-entegrasyon-paketi/21-banka-veri-modeli.md §6).
// Candidates come from SQL; scoring and the decision are here, in pure Go.
package matching

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/banking"
)

// Thresholds of 21 §6.2.
const (
	AutoScore    = 80 // and a single candidate, 20 ahead of the second
	AutoLead     = 20
	SuggestScore = 50
	// MaxCombination: a payment may close at most this many invoices of one
	// counterparty when their sum is exact.
	MaxCombination = 5
)

var cent = decimal.RequireFromString("0.01")

// Movement is the bank side of a match.
type Movement struct {
	ID          int64
	Date        time.Time
	Direction   banking.Direction
	Amount      decimal.Decimal
	TaxID       string // VKN or TCKN
	IBAN        string
	Name        string
	Description string
	// AliasTaxIDs: VKN / TCKN of the cari the alias memory names for the
	// movement's IBAN or name (#1167); empty when it names none.
	AliasTaxIDs []string
}

// Candidate is an open invoice of the same taxpayer and direction.
type Candidate struct {
	ID        int64
	Number    string
	IssueDate time.Time
	DueDate   *time.Time
	// Open is what is still unpaid, in the movement's currency.
	Open  decimal.Decimal
	TaxID string
	IBANs []string
	Name  string
}

// Score is a candidate's total and its parts (kept as evidence, G12).
type Score struct {
	Candidate Candidate
	Total     int
	Parts     map[string]int
}

// Options are office settings.
type Options struct {
	// FeeTolerance: an incoming payment may be short by the sender's EFT
	// fee; up to this much less than the invoice scores 25 (office setting),
	// but never more than FeeShare of the invoice (FeeAllowance).
	FeeTolerance decimal.Decimal
}

// FeeShare caps the fee allowance (#1167): 25 TL short of a 300 TL invoice
// is a partial payment, not an EFT fee.
var FeeShare = decimal.RequireFromString("0.02")

// FeeAllowance is how much an incoming payment may be short of amount and
// still count as paying it in full: the office's fee tolerance, at most
// FeeShare of the amount.
func (o Options) FeeAllowance(amount decimal.Decimal) decimal.Decimal {
	share := amount.Abs().Mul(FeeShare)
	if share.LessThan(o.FeeTolerance) {
		return share
	}
	return o.FeeTolerance
}

var reInvoiceNo = regexp.MustCompile(`\b[A-Z0-9]{3}20\d{2}\d{9}\b`)

// InvoiceNumbers returns the GİB invoice numbers written in a description.
func InvoiceNumbers(description string) []string {
	return reInvoiceNo.FindAllString(strings.ToUpper(description), -1)
}

// ScoreCandidate applies the 21 §6.2 table.
func ScoreCandidate(m Movement, c Candidate, opt Options) Score {
	s := Score{Candidate: c, Parts: map[string]int{}}

	diff := c.Open.Sub(m.Amount)
	switch {
	case diff.Abs().LessThanOrEqual(cent):
		s.Parts["amount_exact"] = 40
	case m.Direction == banking.DirIn && diff.IsPositive() && diff.LessThanOrEqual(opt.FeeAllowance(c.Open)):
		s.Parts["amount_less_fee"] = 25
	}

	party := 0
	if m.TaxID != "" && m.TaxID == c.TaxID {
		party = 30
		s.Parts["tax_id"] = 30
	} else if c.TaxID != "" && slices.Contains(m.AliasTaxIDs, c.TaxID) {
		// The office booked this payer to the cari of the invoice's firm
		// before (alias memory, #1167): weaker than the bank's own VKN.
		party = 25
		s.Parts["alias"] = 25
	}
	if m.IBAN != "" {
		for _, i := range c.IBANs {
			if banking.NormalizeIBAN(i) == m.IBAN {
				if party == 0 {
					s.Parts["iban"] = 30
				} else {
					s.Parts["iban"] = 0 // with the tax id at most 30 together
				}
				break
			}
		}
	}

	for _, n := range InvoiceNumbers(m.Description) {
		if n == strings.ToUpper(c.Number) {
			s.Parts["invoice_number"] = 30
			break
		}
	}

	if date := dateScore(m.Date, c); date > 0 {
		s.Parts["date"] = date
	}

	// The name: the bank's name column, or — most Excel / CSV statements
	// have none — the invoice party's name written in the description.
	if c.Name != "" && ((m.Name != "" && NamesMatch(m.Name, c.Name)) || NameInText(m.Description, c.Name)) {
		s.Parts["name"] = 10
	}
	for _, v := range s.Parts {
		s.Total += v
	}
	return s
}

// dateScore compares the payment day with the invoice's due date when it
// has one (a payment on its due date is on time, however old the invoice),
// else with its issue date (#1167).
func dateScore(paid time.Time, c Candidate) int {
	if c.DueDate != nil {
		switch days := absDays(paid, *c.DueDate); {
		case days == 0:
			return 10
		case days <= 3:
			return 8
		case days <= 15:
			return 4
		}
		return 0
	}
	switch days := absDays(paid, c.IssueDate); {
	case days == 0:
		return 10
	case days <= 3:
		return 6
	case days <= 15:
		return 3
	}
	return 0
}

// relatedParts name the counterparty or the invoice itself.
var relatedParts = []string{"tax_id", "iban", "alias", "invoice_number", "name"}

// Related: the candidate shares something with the movement beyond amount
// and date (tax id, IBAN, the alias memory's cari, invoice number in the
// description or the name). Only such candidates are suggested (#710) or
// listed on the movement's screen (#1167): another firm's invoice of the
// same amount is a coincidence, reachable through the manual search.
func Related(s Score) bool {
	for _, k := range relatedParts {
		if _, ok := s.Parts[k]; ok {
			return true
		}
	}
	return false
}

// dueOrIssue is the day an invoice is expected to be paid.
func dueOrIssue(c Candidate) time.Time {
	if c.DueDate != nil {
		return *c.DueDate
	}
	return c.IssueDate
}

// Rank orders scores best first; among equals the invoice due first.
func Rank(ranked []Score) {
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].Total != ranked[j].Total {
			return ranked[i].Total > ranked[j].Total
		}
		return dueOrIssue(ranked[i].Candidate).Before(dueOrIssue(ranked[j].Candidate)) // oldest open first
	})
}

func absDays(a, b time.Time) int {
	d := a.Sub(b).Hours() / 24
	if d < 0 {
		d = -d
	}
	return int(d + 0.5)
}

// legalWords are dropped before comparing names.
var legalWords = map[string]bool{
	"LTD": true, "STI": true, "SIRKETI": true, "AS": true, "A": true, "S": true, "SAN": true, "VE": true,
	"TIC": true, "TICARET": true, "SANAYI": true, "LIMITED": true, "ANONIM": true, "INS": true, "PAZ": true,
}

// sectorWords are dropped too (#1167): "YILDIZ INSAAT" and "AY INSAAT"
// share a word but not a firm.
var sectorWords = map[string]bool{
	"INSAAT": true, "GIDA": true, "TURIZM": true, "TICARET": true, "SANAYI": true, "TAAHHUT": true,
	"NAKLIYAT": true, "NAKLIYE": true, "LOJISTIK": true, "PAZARLAMA": true, "ITHALAT": true, "IHRACAT": true,
	"DIS": true, "HIZMETLERI": true, "HIZMET": true, "GRUP": true, "HOLDING": true, "SIRKETLERI": true,
	"KOLLEKTIF": true, "KOMANDIT": true, "LTDSTI": true, "TAS": true, "AO": true,
}

// textNoise are statement words that never name a firm: they are not name
// terms for the candidate query.
var textNoise = map[string]bool{
	"EFT": true, "FAST": true, "HAVALE": true, "VIRMAN": true, "GELEN": true, "GIDEN": true, "GONDEREN": true,
	"GONDERIM": true, "ALICI": true, "LEHDAR": true, "LEHTAR": true, "AMIR": true, "BORCLU": true, "ODEME": true,
	"ODEMESI": true, "FATURA": true, "FATURASI": true, "FATURALAR": true, "TAHSILAT": true, "TAHSILATI": true,
	"BEDELI": true, "HESAP": true, "HESABA": true, "HESABINDAN": true, "HESABI": true, "AIT": true, "NOLU": true,
	"ACIKLAMA": true, "IBAN": true, "REF": true, "MOBIL": true, "INTERNET": true, "SUBE": true, "ATM": true,
	"PARA": true, "ISLEMI": true, "ISLEM": true, "AVANS": true, "KIRA": true, "KIRASI": true, "CARI": true,
	"BAKIYE": true, "MAHSUBEN": true, "KARSILIGI": true, "OCAK": true, "SUBAT": true, "MART": true, "NISAN": true,
	"MAYIS": true, "HAZIRAN": true, "TEMMUZ": true, "AGUSTOS": true, "EYLUL": true, "EKIM": true, "KASIM": true,
	"ARALIK": true, "TRANSFER": true, "BANKA": true, "BANKASI": true, "MUSTERI": true, "NUMARALI": true,
}

// nameWord: a word that may name a firm (not a legal, sector or statement
// word, no digits, at least four letters).
func nameWord(w string) bool {
	return len(w) >= 4 && !legalWords[w] && !sectorWords[w] && !textNoise[w] && !hasDigit(w)
}

// maxNameTerms bounds the candidate query's name terms.
const maxNameTerms = 6

// NameTerms are the words the candidate query looks for in the invoice
// party's name (#1167): those of the bank's name column, or of the
// description when the bank sent none. They only admit candidates; the
// name part of the score needs the whole name (NamesMatch, NameInText).
func NameTerms(name, description string) []string {
	src := name
	if strings.TrimSpace(src) == "" {
		src = description
	}
	out := []string{}
	seen := map[string]bool{}
	for _, w := range strings.Fields(banking.NormalizeDescription(src)) {
		if !nameWord(w) || seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
		if len(out) == maxNameTerms {
			break
		}
	}
	return out
}

// NameInText: the invoice party's name is written in a description. Every
// distinctive word of the name (legal and sector words dropped) is a word
// of the text or the text has its cut-off start (banks cut at 30–40
// characters); the name must keep at least four letters, so "AY LTD" is
// not found in every description with "AY".
func NameInText(text, name string) bool {
	nt := tokens(name)
	letters := 0
	for w := range nt {
		letters += len(w)
	}
	if len(nt) == 0 || letters < 4 {
		return false
	}
	words := strings.Fields(banking.NormalizeDescription(text))
	have := make(map[string]bool, len(words))
	for _, w := range words {
		have[w] = true
	}
	for w := range nt {
		if have[w] {
			continue
		}
		cut := false
		for _, x := range words {
			if len(x) >= 4 && len(x) < len(w) && strings.HasPrefix(w, x) {
				cut = true
				break
			}
		}
		if !cut {
			return false
		}
	}
	return true
}

// NameSimilarity is the token overlap of two normalized names (Jaccard),
// legal-form words ignored: "YILDIZ MARKET LTD STI" ~ "Yıldız Market Ltd. Şti." = 1.
func NameSimilarity(a, b string) float64 {
	ta, tb := tokens(a), tokens(b)
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	inter := 0
	for t := range ta {
		if tb[t] {
			inter++
		}
	}
	return float64(inter) / float64(len(ta)+len(tb)-inter)
}

// NamesMatch: the bank's name is the invoice party's. Either the names are
// near equal (NameSimilarity ≥ 0.8) or the bank wrote a shortened name:
// every word of the shorter one (at least two) is a word of the longer one
// or its cut-off start, as banks cut the name to 30–40 characters
// ("YILDIZ YAZILIM TEKNOLOJ" ~ "Yıldız Yazılım Teknolojileri A.Ş.").
func NamesMatch(a, b string) bool {
	if NameSimilarity(a, b) >= 0.8 {
		return true
	}
	ta, tb := tokens(a), tokens(b)
	if len(ta) > len(tb) {
		ta, tb = tb, ta
	}
	if len(ta) < 2 {
		return false
	}
	for w := range ta {
		if tb[w] {
			continue
		}
		cut := false
		if len(w) >= 4 {
			for v := range tb {
				if strings.HasPrefix(v, w) {
					cut = true
					break
				}
			}
		}
		if !cut {
			return false
		}
	}
	return true
}

func tokens(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(banking.NormalizeDescription(s)) {
		if !legalWords[w] && !sectorWords[w] {
			out[w] = true
		}
	}
	return out
}

// Outcome of a decision.
type Outcome string

const (
	OutcomeAuto    Outcome = "auto"
	OutcomeSuggest Outcome = "suggest"
	OutcomeNone    Outcome = "none"
)

// Decision is what to do with a movement.
type Decision struct {
	Outcome Outcome
	// Picks are the invoices to match: one, or several for a combination.
	Picks  []Score
	Ranked []Score
	// Combination: Picks close several invoices whose sum is the amount.
	Combination bool
}

// Decide ranks the candidates and applies 21 §6.2:
// auto: ≥ 80, a single candidate at that level and ≥ 20 ahead of the second;
// suggest: 50–79, or several strong candidates, or an exact combination;
// none: < 50.
func Decide(m Movement, cands []Candidate, opt Options) Decision {
	ranked := make([]Score, 0, len(cands))
	for _, c := range cands {
		if !c.Open.IsPositive() {
			continue
		}
		ranked = append(ranked, ScoreCandidate(m, c, opt))
	}
	Rank(ranked)
	d := Decision{Outcome: OutcomeNone, Ranked: ranked}
	if len(ranked) > 0 {
		best := ranked[0]
		second := 0
		if len(ranked) > 1 {
			second = ranked[1].Total
		}
		switch {
		case best.Total >= AutoScore && best.Total-second >= AutoLead:
			d.Outcome, d.Picks = OutcomeAuto, []Score{best}
			return d
		case best.Total >= SuggestScore && Related(best):
			// Amount and date alone are a coincidence (#710): another
			// company's invoice of the same amount is not suggested.
			d.Outcome, d.Picks = OutcomeSuggest, []Score{best}
			return d
		}
	}
	// A bulk payment: invoices of one counterparty whose open amounts add
	// up exactly to the movement.
	if combo := findCombination(m, ranked); combo != nil {
		d.Outcome, d.Picks, d.Combination = OutcomeSuggest, combo, true
	}
	return d
}

// findCombination looks for invoices of one firm whose open amounts add up
// to the movement. Only invoices the movement points at count (#1167): its
// VKN / IBAN, the alias memory's cari or the firm's name; otherwise any
// firm's invoices that happen to add up would be proposed.
func findCombination(m Movement, ranked []Score) []Score {
	groups := map[string][]Score{}
	for _, s := range ranked {
		if !Related(s) {
			continue
		}
		key := s.Candidate.TaxID
		if key == "" {
			key = "name:" + banking.NormalizeName(s.Candidate.Name)
		}
		if key == "name:" {
			continue
		}
		// Only the movement's own counterparty when it is known.
		if m.TaxID != "" && key != m.TaxID {
			continue
		}
		groups[key] = append(groups[key], s)
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		g := groups[k]
		if len(g) < 2 {
			continue
		}
		sort.SliceStable(g, func(i, j int) bool { return g[i].Candidate.IssueDate.Before(g[j].Candidate.IssueDate) })
		if len(g) > 12 {
			g = g[:12] // bounds the search: C(12,≤5) is small
		}
		if pick := subsetSum(g, m.Amount, MaxCombination); pick != nil {
			return pick
		}
	}
	return nil
}

func subsetSum(g []Score, target decimal.Decimal, maxN int) []Score {
	var best []Score
	var walk func(i int, acc decimal.Decimal, cur []Score)
	walk = func(i int, acc decimal.Decimal, cur []Score) {
		if best != nil {
			return
		}
		if len(cur) >= 2 && acc.Sub(target).Abs().LessThanOrEqual(cent) {
			best = append([]Score(nil), cur...)
			return
		}
		if i == len(g) || len(cur) == maxN || acc.GreaterThan(target.Add(cent)) {
			return
		}
		walk(i+1, acc.Add(g[i].Candidate.Open), append(cur, g[i]))
		walk(i+1, acc, cur)
	}
	walk(0, decimal.Zero, nil)
	return best
}
