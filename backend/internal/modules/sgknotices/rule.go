package sgknotices

import (
	"fmt"
	"math"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/catalog"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/warnings/engine"
)

// Producer of the SGK notice warnings (05 §1: control:<rule>).
const Producer = "control:sgk_notice"

// Warning codes (seed 000270_sgk_notices).
const (
	CodeDueSoon     = "SGK_NOTICE_DUE_SOON"
	CodeOverdue     = "SGK_NOTICE_OVERDUE"
	CodeExitMissing = "SGK_EXIT_NOTICE_MISSING"
)

// OpenNotice is a notice not filed yet.
type OpenNotice struct {
	ID        int64
	Kind      string
	Employee  string
	EventDate time.Time
	Due       time.Time
}

// MissingExit is an employee whose exit date has no exit notice record.
type MissingExit struct {
	EmployeeID int64
	Employee   string
	ExitDate   time.Time
}

// RuleInput is one taxpayer's open notices and unrecorded exits on one day.
type RuleInput struct {
	Today   time.Time
	Notices []OpenNotice
	Exits   []MissingExit
}

// Rule checks the notice deadlines (engine.Rule[RuleInput]).
//
// Params are stable on purpose (an acknowledged warning stays acknowledged
// until they change): names and dates, never "days left". variant (hire /
// exit) picks the warning text.
type Rule struct{}

var _ engine.Rule[RuleInput] = Rule{}

// Producer implements engine.Rule.
func (Rule) Producer() string { return Producer }

// Codes implements engine.Rule.
func (Rule) Codes() []string { return []string{CodeDueSoon, CodeOverdue, CodeExitMissing} }

// Check implements engine.Rule. Every open notice is an outcome (owning the
// two deadline codes, so a notice that moved from "due soon" to "late"
// closes the first); every unrecorded exit within lookback_days is one.
func (Rule) Check(in RuleInput, cfg map[string]engine.Effective) ([]engine.Outcome, error) {
	before, err := paramInt(cfg, CodeDueSoon, "days_before", DefaultDaysBefore)
	if err != nil {
		return nil, err
	}
	lookback, err := paramInt(cfg, CodeExitMissing, "lookback_days", DefaultLookbackDays)
	if err != nil {
		return nil, err
	}
	today := dateOnly(in.Today)
	out := make([]engine.Outcome, 0, len(in.Notices)+len(in.Exits))
	for _, n := range in.Notices {
		id := n.ID
		o := engine.Outcome{
			Entity: engine.Entity{Type: catalog.EntitySgkNotice, ID: &id, Period: n.EventDate.Format("2006-01")},
			Owned:  []string{CodeDueSoon, CodeOverdue},
		}
		status, _ := Status(n.Due, nil, today, before)
		params := map[string]any{
			"variant": n.Kind, "employee": n.Employee,
			"event_date": day(n.EventDate), "due_date": day(n.Due),
		}
		switch status {
		case StatusOverdue:
			o.Findings = []engine.Finding{{Code: CodeOverdue, Params: params}}
		case StatusDueSoon:
			o.Findings = []engine.Finding{{Code: CodeDueSoon, Params: params}}
		}
		out = append(out, o)
	}
	since := today.AddDate(0, 0, -lookback)
	for _, x := range in.Exits {
		id := x.EmployeeID
		o := engine.Outcome{
			Entity: engine.Entity{Type: catalog.EntityEmployee, ID: &id, Period: x.ExitDate.Format("2006-01")},
			Owned:  []string{CodeExitMissing},
		}
		// An exit older than lookback_days is an outcome without a finding,
		// so a warning opened while it was recent closes.
		if !x.ExitDate.Before(since) {
			o.Findings = []engine.Finding{{Code: CodeExitMissing, Params: map[string]any{
				"employee": x.Employee, "exit_date": day(x.ExitDate), "due_date": day(Due(KindExit, "", x.ExitDate)),
			}}}
		}
		out = append(out, o)
	}
	return out, nil
}

// paramInt reads a whole, non-negative number of days; a missing param or
// code falls back to def.
func paramInt(cfg map[string]engine.Effective, code, key string, def int) (int, error) {
	eff, ok := cfg[code]
	if !ok {
		return def, nil
	}
	v, ok := eff.Params[key]
	if !ok || v == nil {
		return def, nil
	}
	f, ok := v.(float64)
	if !ok || f < 0 || f > 3660 || f != math.Trunc(f) {
		return 0, fmt.Errorf("%s.%s: want a whole, non-negative number of days", code, key)
	}
	return int(f), nil
}

func day(t time.Time) string { return t.Format(time.DateOnly) }
