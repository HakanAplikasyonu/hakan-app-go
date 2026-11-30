package agenttasks

// Luca'da e-Defter uyumu kontrolü (salt okuma). The office asks, for one
// taxpayer and month, how many vouchers Luca marks as not fit for the
// e-Defter (and, when the screen shows it, the duplicate-entry check). The
// task goes to the office's desktop helper, which selects the firm, opens
// Luca's listing screen and reads the counts. The helper never writes,
// saves or fixes anything in Luca. The e-Defter itself is sent with
// Nilvera; Luca's e-Defter desktop application and signing are out of
// scope.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/periodq"
)

// KindEdefterCheck reads the e-Defter compliance of a month in Luca.
const KindEdefterCheck = "luca_edefter_check"

// Limits of the helper's e-Defter result.
const (
	// MaxEdefterCount is the largest count the server takes.
	MaxEdefterCount = 1_000_000
	// MaxEdefterDetails is the most screen rows kept with the result.
	MaxEdefterDetails = 200
	maxEdefterText    = 200
)

// ErrEdefterOpen: the taxpayer already has an open e-Defter check for the
// month.
var ErrEdefterOpen = errors.New("agenttasks: an open e-Defter check exists for the taxpayer and month")

// EdefterCheckInput is POST /v1/tenant/agent-tasks/luca-edefter-check.
type EdefterCheckInput struct {
	EngagementUUID uuid.UUID `json:"engagement_uuid"`
	// Period "YYYY-MM": the month checked.
	Period string `json:"period"`
}

// EdefterDetail is one row the helper saw on Luca's screen (optional).
type EdefterDetail struct {
	DocumentNo   string `json:"document_no,omitempty"`
	DocumentDate string `json:"document_date,omitempty"`
	Reason       string `json:"reason,omitempty"`
}

// EdefterResult is what the helper read in Luca.
type EdefterResult struct {
	// UncompliantCount is the number of vouchers Luca lists as not fit for
	// the e-Defter.
	UncompliantCount int `json:"uncompliant_count"`
	// DuplicateCount is the duplicate-entry check's count; null when the
	// helper's map has no such screen.
	DuplicateCount *int `json:"duplicate_count"`
	// Details are the first rows of the screen (optional, at most 200).
	Details []EdefterDetail `json:"details"`
}

// EdefterPeriod checks the month: a valid YYYY-MM, not after this month.
func EdefterPeriod(period string, now time.Time) (string, error) {
	p := strings.TrimSpace(period)
	if !periodq.Valid(p) {
		return "", fmt.Errorf("%w: period must be YYYY-MM", ErrInvalid)
	}
	if p > now.Format("2006-01") {
		return "", fmt.Errorf("%w: period cannot be in the future", ErrInvalid)
	}
	return p, nil
}

// CheckEdefterResult validates and trims the helper's result.
func CheckEdefterResult(in *EdefterResult) (EdefterResult, error) {
	if in == nil {
		return EdefterResult{}, fmt.Errorf("%w: an e-Defter check ends done with its result (edefter)", ErrInvalid)
	}
	if in.UncompliantCount < 0 || in.UncompliantCount > MaxEdefterCount {
		return EdefterResult{}, fmt.Errorf("%w: edefter.uncompliant_count", ErrInvalid)
	}
	out := EdefterResult{UncompliantCount: in.UncompliantCount, Details: []EdefterDetail{}}
	if in.DuplicateCount != nil {
		if *in.DuplicateCount < 0 || *in.DuplicateCount > MaxEdefterCount {
			return EdefterResult{}, fmt.Errorf("%w: edefter.duplicate_count", ErrInvalid)
		}
		n := *in.DuplicateCount
		out.DuplicateCount = &n
	}
	for i, d := range in.Details {
		if i >= MaxEdefterDetails {
			break
		}
		out.Details = append(out.Details, EdefterDetail{
			DocumentNo:   clip(strings.TrimSpace(d.DocumentNo), maxEdefterText),
			DocumentDate: clip(strings.TrimSpace(d.DocumentDate), maxEdefterText),
			Reason:       clip(strings.TrimSpace(d.Reason), maxEdefterText),
		})
	}
	return out, nil
}

// StartEdefterCheck opens an e-Defter compliance check for one taxpayer and
// month. The office must have the helper turned on, its Luca consent and a
// computer that runs the helper. The caller's request is the approval. An
// open check for the taxpayer and month answers ErrEdefterOpen.
func (s *Service) StartEdefterCheck(ctx context.Context, sc Scope, in EdefterCheckInput) (Task, error) {
	period, err := EdefterPeriod(in.Period, time.Now())
	if err != nil {
		return Task{}, err
	}
	if in.EngagementUUID == uuid.Nil {
		return Task{}, fmt.Errorf("%w: engagement_uuid is required", ErrInvalid)
	}
	if err := s.lucaEnabled(ctx, sc); err != nil {
		return Task{}, err
	}
	if err := s.lucaConsented(ctx, sc); err != nil {
		return Task{}, err
	}
	runner, err := s.lucaRunner(ctx, sc)
	if err != nil {
		return Task{}, err
	}
	if runner == nil {
		return Task{}, ErrNoRunner
	}
	engs, err := s.q.ListHelperEngagements(ctx, db.ListHelperEngagementsParams{
		OrganizationID: sc.OrganizationID, Uuids: []uuid.UUID{in.EngagementUUID}, AllEngagements: sc.ReadAll, UserID: sc.UserID,
	})
	if err != nil {
		return Task{}, err
	}
	if len(engs) == 0 {
		return Task{}, ErrNotFound
	}
	t, err := s.q.InsertEdefterAgentTask(ctx, db.InsertEdefterAgentTaskParams{
		OrganizationID: sc.OrganizationID, EngagementID: engs[0].ID,
		Period: pgtype.Text{String: period, Valid: true}, RequestedBy: optInt8(sc.UserID),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Task{}, ErrEdefterOpen
	}
	if err != nil {
		return Task{}, err
	}
	return s.Get(ctx, sc, t.Uuid)
}

// finishEdefter stores the helper's reading and ends the check as done.
func (s *Service) finishEdefter(ctx context.Context, sc Scope, r db.GetAgentTaskRow, agentID int64, in *EdefterResult) (Task, error) {
	res, err := CheckEdefterResult(in)
	if err != nil {
		return Task{}, err
	}
	raw, err := json.Marshal(res)
	if err != nil {
		return Task{}, err
	}
	if _, err := s.q.FinishEdefterAgentTask(ctx, db.FinishEdefterAgentTaskParams{
		EdefterResult: raw, OrganizationID: sc.OrganizationID, EngagementID: r.EngagementID, ID: r.ID, AgentID: optInt8(agentID),
	}); errors.Is(err, pgx.ErrNoRows) {
		return Task{}, ErrState
	} else if err != nil {
		return Task{}, err
	}
	return s.Get(ctx, sc, r.Uuid)
}

// edefterView reads the stored result for the API view.
func edefterView(raw []byte) *EdefterResult {
	if len(raw) == 0 {
		return nil
	}
	var res EdefterResult
	if json.Unmarshal(raw, &res) != nil {
		return nil
	}
	if res.Details == nil {
		res.Details = []EdefterDetail{}
	}
	return &res
}
