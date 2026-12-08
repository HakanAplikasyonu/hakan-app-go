package accountingexport

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// ChartAccount is one row of Luca's own chart of accounts as the desktop
// helper read it from the "Hesap Planı Listesi" screen. Leaf is Luca's type
// "Alt": the only kind of account Luca posts a voucher line on.
type ChartAccount struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Leaf bool   `json:"leaf"`
}

// ChartNeed is an account a document needs and Luca does not have: the
// helper opens it with the plan file. For is the account the document's
// line was written on (the main account when a "<main>.01" is opened).
type ChartNeed struct {
	Code string `json:"code"`
	Name string `json:"name"`
	For  string `json:"for,omitempty"`
}

// What the chart says about a posting account.
const (
	// ChartUnjudged: no opinion; the account goes on as before (a
	// counterparty account, an account class that was not read in full, a
	// code that is not an account code).
	ChartUnjudged = iota
	// ChartPostable: Answer.Code is a sub account ("Alt") in Luca.
	ChartPostable
	// ChartOpenable: Answer.Code is not in Luca and can be opened;
	// Answer.Open lists what to open, parents first.
	ChartOpenable
	// ChartGroup: the account is a group in Luca and the chart cannot tell
	// which of its sub accounts the line belongs to.
	ChartGroup
	// ChartRefused: the account is not in Luca and cannot be opened by
	// file (its parent is a sub account, or its main account is missing).
	ChartRefused
)

// ChartAnswer is the chart's verdict on one posting account.
type ChartAnswer struct {
	State int
	// Code is where the line goes: the account itself, the only sub
	// account of a bare main account, or the "<main>.01" to open.
	Code string
	Open []ChartNeed
}

// Chart is Luca's chart of accounts of one firm, read by the helper.
// Counterparty accounts (120 / 320) are never judged: the cari step owns
// them. A class the helper could not read in full is not judged either
// (an account missing from a partial list may exist in Luca).
type Chart struct {
	acc      map[string]ChartAccount
	complete map[string]bool
	names    map[string]string
	answers  map[string]ChartAnswer
}

// chartSkipMains are the counterparty main accounts (existing cari logic).
var chartSkipMains = map[string]bool{"120": true, "320": true}

var chartCode = regexp.MustCompile(`^[0-9]{3}(\.[0-9A-Za-zÇĞİÖŞÜçğıöşü]+)*$`)

// ValidChartCode reports whether code is written like an account code.
func ValidChartCode(code string) bool { return chartCode.MatchString(code) }

// NewChart builds the chart. completeClasses are the account classes
// ("1".."7") whose list was read in full; names are the names HAKAN's own
// plan has for account codes (used when an account is opened).
func NewChart(accounts []ChartAccount, completeClasses []string, names map[string]string) *Chart {
	c := &Chart{acc: map[string]ChartAccount{}, complete: map[string]bool{}, names: names, answers: map[string]ChartAnswer{}}
	for _, a := range accounts {
		a.Code = strings.TrimSpace(a.Code)
		if chartCode.MatchString(a.Code) {
			c.acc[a.Code] = a
		}
	}
	for _, cl := range completeClasses {
		c.complete[strings.TrimSpace(cl)] = true
	}
	if c.names == nil {
		c.names = map[string]string{}
	}
	return c
}

// Judges reports whether the chart has an opinion on accounts of code's
// class at all.
func (c *Chart) Judges(code string) bool {
	if c == nil || !chartCode.MatchString(code) {
		return false
	}
	return c.complete[code[:1]] && !chartSkipMains[code[:3]]
}

// leavesUnder lists the sub accounts ("Alt") below code, sorted.
func (c *Chart) leavesUnder(code string) []string {
	var out []string
	for k, a := range c.acc {
		if a.Leaf && strings.HasPrefix(k, code+".") {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// nameFor is the name an opened account gets: HAKAN's name for the code,
// else the name of Luca's main account, else HAKAN's name for the main
// account, else the code.
func (c *Chart) nameFor(code string) string {
	main := code[:3]
	for _, n := range []string{c.names[code], c.acc[main].Name, c.names[main]} {
		if n = strings.TrimSpace(n); n != "" {
			return n
		}
	}
	return code
}

// Resolve says where a posting on code goes in Luca:
//
//   - an existing sub account is taken as it is;
//   - a sub code missing from Luca is opened, with its missing parents;
//   - a bare main account (191, 600 …) with no sub account in Luca gets a
//     "<main>.01" named like the main account, with exactly one sub account
//     it goes there, with several it stays a group (the accountant picks);
//   - any other group account stays a group.
func (c *Chart) Resolve(code string) ChartAnswer {
	code = strings.TrimSpace(code)
	if !c.Judges(code) {
		return ChartAnswer{State: ChartUnjudged, Code: code}
	}
	if a, ok := c.answers[code]; ok {
		return a
	}
	a := c.resolve(code)
	c.answers[code] = a
	return a
}

func (c *Chart) resolve(code string) ChartAnswer {
	if a, ok := c.acc[code]; ok && a.Leaf {
		return ChartAnswer{State: ChartPostable, Code: code}
	}
	parts := strings.Split(code, ".")
	main := parts[0]
	if _, ok := c.acc[main]; !ok {
		return ChartAnswer{State: ChartRefused, Code: code}
	}
	if len(parts) == 1 {
		switch leaves := c.leavesUnder(main); len(leaves) {
		case 0:
			for i := 1; i < 100; i++ {
				sub := fmt.Sprintf("%s.%02d", main, i)
				if _, taken := c.acc[sub]; !taken {
					name := strings.TrimSpace(c.acc[main].Name)
					if name == "" {
						name = c.nameFor(main)
					}
					return ChartAnswer{State: ChartOpenable, Code: sub, Open: []ChartNeed{{Code: sub, Name: name, For: main}}}
				}
			}
			return ChartAnswer{State: ChartGroup, Code: code}
		case 1:
			return ChartAnswer{State: ChartPostable, Code: leaves[0]}
		default:
			return ChartAnswer{State: ChartGroup, Code: code}
		}
	}
	if _, ok := c.acc[code]; ok {
		return ChartAnswer{State: ChartGroup, Code: code}
	}
	var open []ChartNeed
	for i := 2; i <= len(parts); i++ {
		anc := strings.Join(parts[:i], ".")
		a, ok := c.acc[anc]
		switch {
		case !ok:
			open = append(open, ChartNeed{Code: anc, Name: c.nameFor(anc), For: code})
		case a.Leaf:
			// A sub account with a child would stop being a sub account.
			return ChartAnswer{State: ChartRefused, Code: code}
		}
	}
	return ChartAnswer{State: ChartOpenable, Code: code, Open: open}
}

// ChartResult is what Apply did to a file's vouchers.
type ChartResult struct {
	// Issues: lines on an account Luca does not have and that was not
	// opened (PlanReasonNotOpen) or on a group account
	// (PlanReasonGroupAccount); ApplyPlanIssues leaves those vouchers out.
	Issues []Issue
	// Needs: the accounts to open, parents first, each once.
	Needs []ChartNeed
	// Moved: account written by the document → account the line went to.
	Moved map[string]string
	// Judged: the accounts the chart decided; the plan gate skips them
	// (HAKAN's copy of the plan is not asked about what Luca itself said).
	Judged map[string]bool
}

// Apply writes every voucher line on the account Resolve names. With
// assumeOpened (the count made before the helper opens anything) an account
// that can be opened counts as open; without it the voucher gets a
// not-open issue.
func (c *Chart) Apply(entries []Entry, assumeOpened bool) ChartResult {
	res := ChartResult{Moved: map[string]string{}, Judged: map[string]bool{}}
	if c == nil {
		return res
	}
	asked := map[string]bool{}
	for _, e := range entries {
		for i := range e.Lines {
			from := strings.TrimSpace(e.Lines[i].Account)
			a := c.Resolve(from)
			issue := func(code, reason string) {
				res.Issues = append(res.Issues, Issue{Code: code, Severity: SeverityBlocker, EntryNo: e.No, Line: i + 1,
					Params: map[string]any{"account": a.Code, "reason": reason}})
				res.Judged[from] = true
			}
			move := func() {
				if a.Code != from {
					res.Moved[from] = a.Code
				}
				e.Lines[i].Account = a.Code
				res.Judged[a.Code] = true
			}
			switch a.State {
			case ChartPostable:
				move()
			case ChartOpenable:
				for _, n := range a.Open {
					if !asked[n.Code] {
						asked[n.Code] = true
						res.Needs = append(res.Needs, n)
					}
				}
				if assumeOpened {
					move()
				} else {
					issue(IssueAccountNotOpen, PlanReasonNotOpen)
				}
			case ChartRefused:
				issue(IssueAccountNotOpen, PlanReasonNotOpen)
			case ChartGroup:
				issue(IssueAccountIsGroup, PlanReasonGroupAccount)
			}
		}
	}
	return res
}

// PlanReasonNotOpen is Issue.Params["reason"] of a line on an account that
// is not open in Luca; IssueAccountNotOpen the report reason of a document
// left out for it.
const (
	PlanReasonNotOpen   = "not_open"
	IssueAccountNotOpen = "ACCOUNT_NOT_OPEN_IN_LUCA"
)

type judgedKey struct{}

// WithJudgedAccounts tells the plan gate which accounts Luca's own chart
// already decided: the gate neither checks nor reports them.
func WithJudgedAccounts(ctx context.Context, codes map[string]bool) context.Context {
	if len(codes) == 0 {
		return ctx
	}
	return context.WithValue(ctx, judgedKey{}, codes)
}

// JudgedAccounts are the accounts set by WithJudgedAccounts (nil: none).
func JudgedAccounts(ctx context.Context) map[string]bool {
	m, _ := ctx.Value(judgedKey{}).(map[string]bool)
	return m
}

// DroppedBy splits a left-out voucher's refused accounts by reason: group
// accounts, accounts not open in Luca, and the rest (not in the plan).
func (p PlanCheck) DroppedBy(id string) (group, notOpen, rest []string) {
	group, notOpen = p.Group[id], p.NotOpen[id]
	skip := map[string]bool{}
	for _, a := range group {
		skip[a] = true
	}
	for _, a := range notOpen {
		skip[a] = true
	}
	for _, a := range p.Dropped[id] {
		if !skip[a] {
			rest = append(rest, a)
		}
	}
	return group, notOpen, rest
}
