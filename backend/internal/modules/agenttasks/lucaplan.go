package agenttasks

// Luca's own chart of accounts in a bulk export (#1080). Luca posts a
// voucher line only on an account of its own chart whose type is "Alt";
// HAKAN's copy of the plan is an imported file and can name accounts Luca
// does not have. A helper that can read the chart says so at claim
// (plan_step): the files wait, the helper sends the chart (cari step,
// plan_only), the server answers with the accounts the documents need and
// Luca lacks, the helper opens them together with the new counterparties
// and reports back; the files are then built on the accounts Luca has.

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

// ReasonAccountStepPending: the files of an export wait until the helper
// has read Luca's chart of accounts and opened the missing accounts.
const ReasonAccountStepPending = "ACCOUNT_STEP_PENDING"

// Statuses of an account the export asked the helper to open.
const (
	AccountPending = "pending"
	AccountOpened  = "opened"
	AccountFailed  = "failed"
)

// Limits of one chart report: Luca lists 150 accounts per class page and
// the helper reads at most nine classes.
const (
	maxPlanAccounts = 5000
	maxOpenAccounts = 300
)

// PlanClass is one account class of the helper's reading. Complete is
// false when the list was cut (a full page: more rows may exist) or came
// empty; such a class is not judged.
type PlanClass struct {
	Class    string `json:"class"`
	Rows     int    `json:"rows"`
	Complete bool   `json:"complete"`
}

// PlanReport is Luca's chart of accounts as the helper read it.
type PlanReport struct {
	Classes  []PlanClass       `json:"classes"`
	Accounts []ae.ChartAccount `json:"accounts"`
}

// AccountResult is what became of an account the helper was asked to open.
type AccountResult struct {
	Code    string `json:"code"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

// AccountView is an account the export opened (or tried to open) in Luca.
// For is the account the documents were written on.
type AccountView struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	For     string `json:"for,omitempty"`
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}

// chartKinds are the file kinds whose lines follow Luca's chart. Approved
// journal entries are the accountant's own text and go as written.
var chartKinds = map[string]bool{FileBank: true, FileZ: true, FileIncoming: true, FileOutgoing: true, FileExpenses: true}

// checkPlan validates a chart report and drops rows that are not account
// codes (a header or total row read from the screen).
func checkPlan(p *PlanReport) error {
	if p == nil {
		return nil
	}
	if len(p.Classes) == 0 || len(p.Classes) > 9 {
		return fmt.Errorf("%w: plan.classes must name 1–9 account classes", ErrInvalid)
	}
	if len(p.Accounts) > maxPlanAccounts {
		return fmt.Errorf("%w: at most %d plan accounts", ErrInvalid, maxPlanAccounts)
	}
	seen := map[string]bool{}
	for _, c := range p.Classes {
		if len(c.Class) != 1 || c.Class[0] < '1' || c.Class[0] > '9' || seen[c.Class] || c.Rows < 0 {
			return fmt.Errorf("%w: plan.classes", ErrInvalid)
		}
		seen[c.Class] = true
	}
	kept := p.Accounts[:0:0]
	codes := map[string]bool{}
	for _, a := range p.Accounts {
		a.Code = strings.TrimSpace(a.Code)
		if !ae.ValidChartCode(a.Code) || len(a.Code) > 64 || !seen[a.Code[:1]] || codes[a.Code] {
			continue
		}
		codes[a.Code] = true
		a.Name = clip(strings.TrimSpace(a.Name), 250)
		kept = append(kept, a)
	}
	p.Accounts = kept
	return nil
}

// planClasses fixes the classes' row counts from the rows themselves and
// takes an empty class as not read: a class without a single account is a
// list that did not load, not a chart without accounts.
func planClasses(p PlanReport) []PlanClass {
	n := map[string]int{}
	for _, a := range p.Accounts {
		n[a.Code[:1]]++
	}
	out := make([]PlanClass, 0, len(p.Classes))
	for _, c := range p.Classes {
		c.Rows = n[c.Class]
		c.Complete = c.Complete && c.Rows > 0
		out = append(out, c)
	}
	return out
}

// storeChart replaces the engagement's copy of Luca's chart for the classes
// of the report and corrects the leaf flags of HAKAN's plan copy.
func storeChart(ctx context.Context, q *db.Queries, r db.GetAgentTaskRow, p PlanReport) error {
	for _, c := range planClasses(p) {
		if _, err := q.DeleteLucaChartClass(ctx, db.DeleteLucaChartClassParams{
			OrganizationID: r.OrganizationID, EngagementID: r.EngagementID, Class: c.Class,
		}); err != nil {
			return err
		}
		if err := q.UpsertLucaChartClass(ctx, db.UpsertLucaChartClassParams{
			OrganizationID: r.OrganizationID, EngagementID: r.EngagementID, Class: c.Class, Complete: c.Complete, RowCount: clamp32(c.Rows),
		}); err != nil {
			return err
		}
	}
	type row struct {
		Code   string `json:"code"`
		Name   string `json:"name"`
		IsLeaf bool   `json:"is_leaf"`
	}
	rows := make([]row, 0, len(p.Accounts))
	for _, a := range p.Accounts {
		rows = append(rows, row{Code: a.Code, Name: a.Name, IsLeaf: a.Leaf})
	}
	raw, _ := json.Marshal(rows)
	if _, err := q.UpsertLucaChartAccounts(ctx, db.UpsertLucaChartAccountsParams{
		OrganizationID: r.OrganizationID, EngagementID: r.EngagementID, Rows: raw,
	}); err != nil {
		return err
	}
	_, err := q.SyncAccountPlanLeavesFromLucaChart(ctx, db.SyncAccountPlanLeavesFromLucaChartParams{
		OrganizationID: r.OrganizationID, EngagementID: r.EngagementID, Target: lucaPlanTarget,
	})
	return err
}

// loadChart reads the engagement's copy of Luca's chart with the names
// HAKAN's plan has for the codes.
func loadChart(ctx context.Context, q *db.Queries, r db.GetAgentTaskRow) (*ae.Chart, error) {
	rows, err := q.ListLucaChartAccounts(ctx, db.ListLucaChartAccountsParams{OrganizationID: r.OrganizationID, EngagementID: r.EngagementID})
	if err != nil {
		return nil, err
	}
	classes, err := q.ListLucaChartClasses(ctx, db.ListLucaChartClassesParams{OrganizationID: r.OrganizationID, EngagementID: r.EngagementID})
	if err != nil {
		return nil, err
	}
	named, err := q.ListAccountPlanNamesOfTarget(ctx, db.ListAccountPlanNamesOfTargetParams{
		OrganizationID: r.OrganizationID, EngagementID: r.EngagementID, Target: lucaPlanTarget,
	})
	if err != nil {
		return nil, err
	}
	accounts := make([]ae.ChartAccount, 0, len(rows))
	for _, a := range rows {
		accounts = append(accounts, ae.ChartAccount{Code: a.Code, Name: a.Name, Leaf: a.IsLeaf})
	}
	var complete []string
	for _, c := range classes {
		if c.Complete {
			complete = append(complete, c.Class)
		}
	}
	names := make(map[string]string, len(named))
	for _, n := range named {
		names[n.Code] = n.Name
	}
	return ae.NewChart(accounts, complete, names), nil
}

// accountsOf reads a task's luca_accounts column; done is false while the
// account step has not run (NULL).
func accountsOf(raw []byte) (out []AccountView, done bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return []AccountView{}, false
	}
	if json.Unmarshal(raw, &out) != nil || out == nil {
		out = []AccountView{}
	}
	return out, true
}

// accountsToOpen turns the builder's needs into the task's account list,
// keeping what an earlier call of the same task already settled.
func accountsToOpen(needs []ae.ChartNeed, before []AccountView) []AccountView {
	prior := map[string]AccountView{}
	for _, a := range before {
		prior[a.Code] = a
	}
	out := make([]AccountView, 0, len(needs))
	seen := map[string]bool{}
	for _, n := range needs {
		if seen[n.Code] || len(out) >= maxOpenAccounts {
			continue
		}
		seen[n.Code] = true
		out = append(out, AccountView{Code: n.Code, Name: clip(n.Name, 250), For: n.For, Status: AccountPending})
	}
	// An account opened earlier in this task is no longer a need: it stays
	// on the list as opened.
	for _, a := range before {
		if a.Status == AccountOpened && !seen[a.Code] {
			seen[a.Code] = true
			out = append(out, a)
		}
	}
	return out
}

// settleAccounts writes the outcome of the accounts the task asked for:
// the chart read after the upload decides (an account that is now a sub
// account in Luca is opened, whatever was reported); without that reading
// the helper's own word is taken.
func settleAccounts(asked []AccountView, reported []AccountResult, chart *ae.Chart, reread bool) []AccountView {
	said := map[string]AccountResult{}
	for _, r := range reported {
		said[strings.TrimSpace(r.Code)] = r
	}
	out := make([]AccountView, 0, len(asked))
	for _, a := range asked {
		rep, ok := said[a.Code]
		state := ae.ChartUnjudged
		if reread && chart != nil {
			state = chart.Resolve(a.Code).State
		}
		switch {
		case state == ae.ChartPostable, state == ae.ChartGroup:
			// In Luca now (a parent opened for a deeper account is a group).
			a.Status, a.Message = AccountOpened, ""
		case state == ae.ChartUnjudged && ok && rep.Status == AccountOpened:
			a.Status, a.Message = AccountOpened, ""
		case ok && rep.Status == AccountPending:
			// Not tried (the helper stopped before the upload).
		default:
			a.Status = AccountFailed
			a.Message = clip(strings.TrimSpace(rep.Message), 300)
		}
		out = append(out, a)
	}
	return out
}

// heldKinds splits the report's held rows: the kinds to build now and the
// rows that stay. Invoices held for the cari step keep waiting while no
// counterparty was resolved (cariWaits).
func heldKinds(skipped []ReportRow, cariWaits bool) (build []string, rest []ReportRow) {
	want := map[string]bool{}
	rest = make([]ReportRow, 0, len(skipped))
	for _, row := range skipped {
		switch {
		case row.Reason == ReasonAccountStepPending, row.Reason == ReasonCariStepPending && !cariWaits:
			want[row.Kind] = true
		default:
			rest = append(rest, row)
		}
	}
	for _, k := range FileKinds {
		if want[k] {
			build = append(build, k)
		}
	}
	return build, rest
}

// accountStepPending reports whether files of the task still wait for the
// account step.
func accountStepPending(rep *ServerReport) bool {
	if rep == nil {
		return false
	}
	for _, r := range rep.Skipped {
		if r.Reason == ReasonAccountStepPending {
			return true
		}
	}
	return false
}

// holdForSteps says which kinds wait at claim and why: with the account
// step every kind waits (the upload order stays the same); invoices with
// counterparties still to open wait for the cari step.
func holdForSteps(kinds []string, pendingCari, planStep bool) (now []string, held []ReportRow) {
	for _, k := range kinds {
		invoice := k == FileIncoming || k == FileOutgoing
		switch {
		case invoice && pendingCari:
			held = append(held, ReportRow{Kind: k, Reason: ReasonCariStepPending})
		case planStep:
			held = append(held, ReportRow{Kind: k, Reason: ReasonAccountStepPending})
		default:
			now = append(now, k)
		}
	}
	return now, held
}

// mergeNeeds adds needs to dst, each code once, parents before children.
func mergeNeeds(dst, needs []ae.ChartNeed) []ae.ChartNeed {
	seen := map[string]bool{}
	for _, n := range dst {
		seen[n.Code] = true
	}
	for _, n := range needs {
		if !seen[n.Code] {
			seen[n.Code] = true
			dst = append(dst, n)
		}
	}
	sort.SliceStable(dst, func(i, j int) bool { return dst[i].Code < dst[j].Code })
	return dst
}
