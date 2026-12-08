package accountingexport

import (
	"context"
	"fmt"
	"strconv"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// PlanCheck is what the pre-export account check (#319) left of a file's
// vouchers (#780): every file that goes to the program — the journal
// export, the Luca list files and the expenses' Luca file — applies the
// same rule, so the same document is never refused on one screen and
// written on another.
type PlanCheck struct {
	// Kept are the vouchers that go into the file, renumbered 1…n.
	Kept []Entry
	// Dropped maps a left-out voucher's ID to its accounts the plan refuses
	// (blocker issues: not in the plan, or a group account).
	Dropped map[string][]string
	// Group maps a left-out voucher's ID to its group accounts (accounts
	// with sub-accounts; a subset of Dropped). Luca never takes a posting
	// on a group account ("alt hesap değildir"), so such a voucher is left
	// out even when the office setting only warns about unknown accounts.
	Group map[string][]string
	// NotOpen maps a left-out voucher's ID to its accounts that are not open
	// in Luca's own chart and could not be opened (a subset of Dropped).
	NotOpen map[string][]string
	// Warned maps a kept voucher's ID to its accounts the plan does not
	// have when the office setting only warns.
	Warned map[string][]string
}

// ApplyPlanIssues splits entries by the plan gate's issues: an entry with a
// blocker issue or a group account is left out of the file, other warnings
// stay in. Issues refer to
// entries by No (as numbered before the call). The kept entries are
// renumbered so the file's Fiş No stays 1…n.
func ApplyPlanIssues(entries []Entry, issues []Issue) PlanCheck {
	byNo := map[string]int{}
	for i, e := range entries {
		byNo[e.No] = i
	}
	res := PlanCheck{Dropped: map[string][]string{}, Warned: map[string][]string{}, Group: map[string][]string{}, NotOpen: map[string][]string{}}
	blocked := map[int]bool{}
	for _, is := range issues {
		i, ok := byNo[is.EntryNo]
		if !ok {
			continue
		}
		account := ""
		if v, ok := is.Params["account"]; ok {
			account = fmt.Sprint(v)
		}
		id := entries[i].ID
		group := fmt.Sprint(is.Params["reason"]) == PlanReasonGroupAccount
		if group {
			res.Group[id] = appendOnce(res.Group[id], account)
		}
		notOpen := fmt.Sprint(is.Params["reason"]) == PlanReasonNotOpen
		if notOpen {
			res.NotOpen[id] = appendOnce(res.NotOpen[id], account)
		}
		if is.Severity == SeverityBlocker || group || notOpen {
			blocked[i] = true
			res.Dropped[id] = appendOnce(res.Dropped[id], account)
		} else {
			res.Warned[id] = appendOnce(res.Warned[id], account)
		}
	}
	for i, e := range entries {
		if blocked[i] {
			delete(res.Warned, e.ID)
			continue
		}
		e.No = strconv.Itoa(len(res.Kept) + 1)
		res.Kept = append(res.Kept, e)
	}
	return res
}

// PlanReasonGroupAccount is Issue.Params["reason"] of a plan issue on a group
// account (the plan gate, accountplan.ExportGate).
const PlanReasonGroupAccount = "group_account"

// IssueAccountIsGroup is the report reason of a document left out because
// it posts on a group account; IssuePlanUnknown the report note of a file
// written without the check (no account plan loaded for the taxpayer).
const (
	IssueAccountIsGroup = "ACCOUNT_IS_GROUP"
	IssuePlanUnknown    = "PLAN_UNKNOWN"
)

// PlanKnown reports whether the engagement has an account plan loaded for
// driver; without one the plan gate checks nothing.
type PlanKnown func(ctx context.Context, scope engagementctx.Scope, driver string) (bool, error)

func appendOnce(xs []string, v string) []string {
	if v == "" {
		return xs
	}
	for _, x := range xs {
		if x == v {
			return xs
		}
	}
	return append(xs, v)
}
