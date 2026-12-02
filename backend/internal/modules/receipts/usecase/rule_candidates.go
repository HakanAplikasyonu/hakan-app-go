package usecase

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// Receipt rule candidates (#780): the accountant's approved expenses where
// the same vendor (VKN / TCKN) went to the same account at least the
// office's rule candidate threshold times. Accepting one makes it the
// vendor's receipt rule (later receipts are suggested with it, source
// "rule"); rejecting it stops the question.

// Rule candidate settings shared with the account rules (#333): the
// threshold and which decisions count. Defaults: 3, corrections and
// accepts.
const (
	defaultRuleMinCount   = 3
	ruleDecisionsAccepts  = "corrections_and_accepts"
	ReceiptRuleAccepted   = "accepted"
	ReceiptRuleRejected   = "rejected"
	maxReceiptRuleVendor  = 200
	receiptRuleQuestionTR = "%q fişleri %d kez %s hesabına işlendi. Kural yapılsın mı?"
)

var vknRe = regexp.MustCompile(`^[0-9]{10,11}$`)

// ReceiptRuleCandidate is a repeated receipt decision that could become a
// rule.
type ReceiptRuleCandidate struct {
	VendorTaxNumber string    `json:"vendor_tax_number"`
	VendorName      string    `json:"vendor_name"`
	AccountCode     string    `json:"account_code"`
	Decisions       int64     `json:"decisions"`
	LastDecidedAt   time.Time `json:"last_decided_at"`
	Question        string    `json:"question"`
}

// ReceiptRule is an accepted receipt rule.
type ReceiptRule struct {
	VendorTaxNumber string    `json:"vendor_tax_number"`
	VendorName      string    `json:"vendor_name"`
	AccountCode     string    `json:"account_code"`
	DecidedAt       time.Time `json:"decided_at"`
}

// ReceiptRuleDecision is the accountant's answer to a candidate.
type ReceiptRuleDecision struct {
	VendorTaxNumber string `json:"vendor_tax_number"`
	VendorName      string `json:"vendor_name"`
	AccountCode     string `json:"account_code"`
	Decision        string `json:"decision"` // accepted | rejected
}

// ReceiptRuleCandidates lists the open candidates of the engagement.
func (s *Service) ReceiptRuleCandidates(ctx context.Context, sc engagementctx.Scope) ([]ReceiptRuleCandidate, error) {
	minCount, accepts := int64(defaultRuleMinCount), true
	set, err := s.q.GetAccountRuleSettings(ctx, sc.OrganizationID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return nil, err
	default:
		minCount, accepts = int64(set.RuleCandidateMinCount), set.RuleCandidateDecisions == ruleDecisionsAccepts
	}
	rows, err := s.q.ReceiptRuleCandidates(ctx, db.ReceiptRuleCandidatesParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, IncludeAccepts: accepts, MinCount: minCount,
	})
	if err != nil {
		return nil, err
	}
	out := make([]ReceiptRuleCandidate, 0, len(rows))
	seen := map[string]bool{}
	for _, r := range rows {
		// One question per vendor: its most frequent account (rows come
		// ordered by decisions).
		if seen[r.VendorTaxNumber] {
			continue
		}
		seen[r.VendorTaxNumber] = true
		name := strings.TrimSpace(r.VendorName)
		if name == "" {
			name = r.VendorTaxNumber
		}
		out = append(out, ReceiptRuleCandidate{
			VendorTaxNumber: r.VendorTaxNumber, VendorName: name, AccountCode: r.AccountCode, Decisions: r.Decisions,
			LastDecidedAt: r.LastDecidedAt.Time, Question: fmt.Sprintf(receiptRuleQuestionTR, name, r.Decisions, r.AccountCode),
		})
	}
	return out, nil
}

// ReceiptRules lists the accepted receipt rules of the engagement.
func (s *Service) ReceiptRules(ctx context.Context, sc engagementctx.Scope) ([]ReceiptRule, error) {
	rows, err := s.q.ListAcceptedReceiptRules(ctx, db.ListAcceptedReceiptRulesParams{OrganizationID: sc.OrganizationID, EngagementID: sc.ID})
	if err != nil {
		return nil, err
	}
	out := make([]ReceiptRule, 0, len(rows))
	for _, r := range rows {
		out = append(out, ReceiptRule{VendorTaxNumber: r.VendorTaxNumber, VendorName: r.VendorName, AccountCode: r.AccountCode, DecidedAt: r.DecidedAt.Time})
	}
	return out, nil
}

// DecideReceiptRule stores the accountant's accept / reject.
func (s *Service) DecideReceiptRule(ctx context.Context, sc engagementctx.Scope, userID int64, in ReceiptRuleDecision) (ReceiptRule, error) {
	in.VendorTaxNumber, in.AccountCode = strings.TrimSpace(in.VendorTaxNumber), strings.TrimSpace(in.AccountCode)
	if !vknRe.MatchString(in.VendorTaxNumber) {
		return ReceiptRule{}, fmt.Errorf("%w: vendor_tax_number must be a VKN or TCKN", ErrInvalid)
	}
	if !accountRe.MatchString(in.AccountCode) {
		return ReceiptRule{}, fmt.Errorf("%w: account_code must look like 770 or 770.01.001", ErrInvalid)
	}
	if in.Decision != ReceiptRuleAccepted && in.Decision != ReceiptRuleRejected {
		return ReceiptRule{}, fmt.Errorf("%w: decision must be accepted or rejected", ErrInvalid)
	}
	name := strings.TrimSpace(in.VendorName)
	if r := []rune(name); len(r) > maxReceiptRuleVendor {
		name = string(r[:maxReceiptRuleVendor])
	}
	row, err := s.q.DecideReceiptRule(ctx, db.DecideReceiptRuleParams{
		OrganizationID: sc.OrganizationID, EngagementID: sc.ID, VendorTaxNumber: in.VendorTaxNumber, VendorName: name,
		AccountCode: in.AccountCode, Decision: in.Decision, DecidedBy: optID(userID),
	})
	if err != nil {
		return ReceiptRule{}, err
	}
	return ReceiptRule{VendorTaxNumber: row.VendorTaxNumber, VendorName: row.VendorName, AccountCode: row.AccountCode, DecidedAt: row.DecidedAt.Time}, nil
}
