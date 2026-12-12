package rules

import (
	"context"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
)

// Document review codes (#1167, accountant office requests).
const (
	// CodeHighAmount: the document's amount is above the office's (or the
	// taxpayer's) limit; it needs a look before approval and export.
	CodeHighAmount = "HIGH_AMOUNT"
	// CodeBlacklisted: the counterparty's VKN / TCKN is on the office's
	// black list; the document stays out of every bulk / automatic step.
	CodeBlacklisted = "BLACKLISTED_PARTY"
	// CodeRounding: building the fiş left a kuruş difference larger than
	// the office's tolerance (the entry was not built).
	CodeRounding = "ROUNDING_DIFFERENCE"
)

// Param keys.
const (
	ParamAmountLimit = "amount_limit"
	ParamParties     = "parties"
	ParamTolerance   = "tolerance"
)

// DefaultRoundingTolerance is the kuruş difference absorbed when building a
// fiş when the office set none (the seed's default, 10 kuruş).
var DefaultRoundingTolerance = decimal.RequireFromString("0.10")

// MaxRoundingTolerance is the largest tolerance an office may set (5 TL):
// a bigger "rounding" is a reading or data error, not rounding.
var MaxRoundingTolerance = decimal.NewFromInt(5)

// MaxBlacklistParties caps the black list of one office.
const MaxBlacklistParties = 1000

// MaxBlacklistReason caps a reason's length (runes).
const MaxBlacklistReason = 200

// DocumentProducer raises HIGH_AMOUNT and BLACKLISTED_PARTY.
const DocumentProducer = "control:document_review"

// RoundingProducer raises ROUNDING_DIFFERENCE.
const RoundingProducer = "control:rounding"

// DocumentInput is one invoice or expense with its counterparty.
type DocumentInput struct {
	EntityType string // invoice or expense
	EntityID   int64
	Period     string
	Amount     decimal.Decimal
	// PartyTaxID is the counterparty's VKN / TCKN ("" when not read).
	PartyTaxID string
	PartyName  string
}

// Documents checks HIGH_AMOUNT (param amount_limit; null = off) and
// BLACKLISTED_PARTY (param parties: [{tax_id, reason}]).
type Documents struct{}

// Producer implements engine.Rule.
func (Documents) Producer() string { return DocumentProducer }

// Codes implements engine.Rule.
func (Documents) Codes() []string { return []string{CodeHighAmount, CodeBlacklisted} }

// Check implements engine.Rule.
func (Documents) Check(in DocumentInput, cfg map[string]engine.Effective) ([]engine.Outcome, error) {
	id := in.EntityID
	o := engine.Outcome{
		Entity: engine.Entity{Type: in.EntityType, ID: &id, Period: in.Period},
		Owned:  []string{CodeHighAmount, CodeBlacklisted},
	}
	high, err := highAmount(cfg, in.Amount)
	if err != nil {
		return nil, err
	}
	if high != nil {
		o.Findings = append(o.Findings, *high)
	}
	if p, hit := Blacklisted(cfg, in.PartyTaxID); hit {
		params := map[string]any{"tax_id": p.TaxID}
		if p.Reason != "" {
			// variant picks the text that names the reason.
			params["reason"], params["variant"] = p.Reason, "reason"
		}
		if in.PartyName != "" {
			params["name"] = in.PartyName
		}
		o.Findings = append(o.Findings, engine.Finding{Code: CodeBlacklisted, Params: params})
	}
	return []engine.Outcome{o}, nil
}

// highAmount is the HIGH_AMOUNT finding of an amount above the effective
// amount_limit (the taxpayer's limit when the engagement layer sets one,
// else the office's); nil when under it or no limit is set.
func highAmount(cfg map[string]engine.Effective, amount decimal.Decimal) (*engine.Finding, error) {
	limit, ok, err := paramDecimal(cfg, CodeHighAmount, ParamAmountLimit)
	if err != nil || !ok || !limit.IsPositive() || !amount.Abs().GreaterThan(limit) {
		return nil, err
	}
	return &engine.Finding{Code: CodeHighAmount, Params: map[string]any{
		"amount": money(amount.Abs()), "limit": money(limit),
	}}, nil
}

// ZReportInput is one Z report for the review checks (#1167).
type ZReportInput struct {
	EntityID int64
	Period   string
	// Rejected: a rejected report gets no review warning (open ones resolve).
	Rejected bool
	Total    decimal.Decimal
	// Difference is how far the VAT rate lines / header totals miss the
	// grand total (posting.ZBreakdownDifference); nil: nothing to compare.
	Difference *decimal.Decimal
}

// ZReportCodes are the review codes a Z report gets, by producer: the high
// amount limit (DocumentProducer) and the kuruş farkı eşiği
// (RoundingProducer). There is no counterparty, so no black list check.
var (
	ZReportHighCodes     = []string{CodeHighAmount}
	ZReportRoundingCodes = []string{CodeRounding}
)

// ZReport checks a Z report: HIGH_AMOUNT when its grand total is above the
// limit, ROUNDING_DIFFERENCE when its rate lines or header totals miss the
// grand total by more than the kuruş farkı eşiği (the approval would refuse
// the fiş). cfg holds HIGH_AMOUNT and ROUNDING_DIFFERENCE.
func ZReport(in ZReportInput, cfg map[string]engine.Effective) (high, rounding []engine.Finding, err error) {
	if in.Rejected {
		return nil, nil, nil
	}
	f, err := highAmount(cfg, in.Total)
	if err != nil {
		return nil, nil, err
	}
	if f != nil {
		high = append(high, *f)
	}
	if in.Difference != nil {
		if tol := RoundingTolerance(cfg); in.Difference.Abs().GreaterThan(tol) {
			rounding = append(rounding, RoundingFinding(*in.Difference, tol))
		}
	}
	return high, rounding, nil
}

// Party is one black list entry.
type Party struct {
	TaxID  string `json:"tax_id"`
	Reason string `json:"reason,omitempty"`
}

// Parties reads the black list from the effective config (invalid entries
// are skipped; the API validates on save).
func Parties(cfg map[string]engine.Effective) []Party {
	eff, ok := cfg[CodeBlacklisted]
	if !ok || !eff.Enabled {
		return nil
	}
	list, _ := eff.Params[ParamParties].([]any)
	out := make([]Party, 0, len(list))
	for _, x := range list {
		switch t := x.(type) {
		case map[string]any:
			id, _ := t["tax_id"].(string)
			reason, _ := t["reason"].(string)
			if id = strings.TrimSpace(id); id != "" {
				out = append(out, Party{TaxID: id, Reason: strings.TrimSpace(reason)})
			}
		case string:
			if id := strings.TrimSpace(t); id != "" {
				out = append(out, Party{TaxID: id})
			}
		}
	}
	return out
}

// Blacklisted returns the black list entry of taxID, if any.
func Blacklisted(cfg map[string]engine.Effective, taxID string) (Party, bool) {
	taxID = strings.TrimSpace(taxID)
	if taxID == "" {
		return Party{}, false
	}
	for _, p := range Parties(cfg) {
		if p.TaxID == taxID {
			return p, true
		}
	}
	return Party{}, false
}

// ValidateParties checks a black list as sent by the API: a list of
// {tax_id: 10 or 11 digits, reason: optional text}, no duplicates.
func ValidateParties(v any) error {
	list, ok := v.([]any)
	if !ok {
		return fmt.Errorf("parties must be a list")
	}
	if len(list) > MaxBlacklistParties {
		return fmt.Errorf("parties: at most %d entries", MaxBlacklistParties)
	}
	seen := map[string]bool{}
	for i, x := range list {
		m, ok := x.(map[string]any)
		if !ok {
			return fmt.Errorf("parties[%d] must be an object {tax_id, reason}", i)
		}
		for k := range m {
			if k != "tax_id" && k != "reason" {
				return fmt.Errorf("parties[%d]: unknown field %q", i, k)
			}
		}
		id, _ := m["tax_id"].(string)
		if !validTaxID(id) {
			return fmt.Errorf("parties[%d]: tax_id must be 10 or 11 digits", i)
		}
		if seen[id] {
			return fmt.Errorf("parties[%d]: tax_id listed twice", i)
		}
		seen[id] = true
		if r, ok := m["reason"]; ok && r != nil {
			s, ok := r.(string)
			if !ok || len([]rune(s)) > MaxBlacklistReason {
				return fmt.Errorf("parties[%d]: reason must be text of at most %d characters", i, MaxBlacklistReason)
			}
		}
	}
	return nil
}

// RoundingTolerance is the effective kuruş difference tolerance:
// ROUNDING_DIFFERENCE's tolerance param, else DefaultRoundingTolerance.
// The tolerance applies even when the warning itself is turned off.
func RoundingTolerance(cfg map[string]engine.Effective) decimal.Decimal {
	d, ok, err := paramDecimal(cfg, CodeRounding, ParamTolerance)
	if err != nil || !ok || d.IsNegative() || d.GreaterThan(MaxRoundingTolerance) {
		return DefaultRoundingTolerance
	}
	return d
}

// ResolveRoundingTolerance reads the tolerance for a subject; on a read
// error the default.
func ResolveRoundingTolerance(ctx context.Context, r engine.ConfigResolver, s engine.Subject) decimal.Decimal {
	if r == nil {
		return DefaultRoundingTolerance
	}
	cfg, err := r.Resolve(ctx, s, []string{CodeRounding})
	if err != nil {
		return DefaultRoundingTolerance
	}
	return RoundingTolerance(cfg)
}

// RoundingFinding is the ROUNDING_DIFFERENCE finding of a fiş that could not
// be built: the difference and the tolerance it exceeded.
func RoundingFinding(diff, tolerance decimal.Decimal) engine.Finding {
	return engine.Finding{Code: CodeRounding, Params: map[string]any{
		"difference": money(diff.Abs()), "tolerance": money(tolerance),
	}}
}

// RoundingEntity is where a rounding warning sits.
func RoundingEntity(entityType string, id int64, period string) engine.Entity {
	return engine.Entity{Type: entityType, ID: &id, Period: period}
}

var _ engine.Rule[DocumentInput] = Documents{}
