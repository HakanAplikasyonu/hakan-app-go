package accountingexport

import (
	"context"
	"reflect"
	"testing"

	"github.com/shopspring/decimal"
)

// sampleChart is an invented Luca chart: main accounts without sub accounts
// (191, 340, 391), one with a single sub account (600), one with several
// (770) and a group below a main account (153.01).
func sampleChart(complete ...string) *Chart {
	if complete == nil {
		complete = []string{"1", "3", "6", "7"}
	}
	return NewChart([]ChartAccount{
		{Code: "102", Name: "BANKALAR"}, {Code: "102.01", Name: "ORNEK BANKA", Leaf: true},
		{Code: "120", Name: "ALICILAR"},
		{Code: "153", Name: "TICARI MALLAR"}, {Code: "153.01", Name: "ORNEK MALLAR"}, {Code: "153.01.001", Name: "ORNEK MAL", Leaf: true}, {Code: "153.02", Name: "ORNEK MAL IKI", Leaf: true},
		{Code: "191", Name: "INDIRILECEK KDV"},
		{Code: "340", Name: "ALINAN SIPARIS AVANSLARI"},
		{Code: "391", Name: "HESAPLANAN KDV"}, {Code: "391.01", Name: "ORNEK GRUP"},
		{Code: "600", Name: "YURT ICI SATISLAR"}, {Code: "600.01", Name: "ORNEK SATIS", Leaf: true},
		{Code: "770", Name: "GENEL YONETIM GIDERLERI"}, {Code: "770.01", Name: "ORNEK GIDER", Leaf: true}, {Code: "770.03", Name: "ORNEK GIDER UC", Leaf: true},
		{Code: "not a code", Name: "TOPLAM"},
	}, complete, map[string]string{"340.01": "Ornek Avans", "770.02.001": "Ornek Alt Gider"})
}

func TestChartResolveRules(t *testing.T) {
	c := sampleChart()
	cases := []struct {
		name, code string
		state      int
		to         string
		open       []ChartNeed
	}{
		{"an existing sub account stays", "102.01", ChartPostable, "102.01", nil},
		{"a missing sub code is opened under its main account, named by HAKAN's plan", "340.01", ChartOpenable, "340.01",
			[]ChartNeed{{Code: "340.01", Name: "Ornek Avans", For: "340.01"}}},
		{"missing parents come first, named like Luca's main account when HAKAN has no name", "770.02.001", ChartOpenable, "770.02.001",
			[]ChartNeed{{Code: "770.02", Name: "GENEL YONETIM GIDERLERI", For: "770.02.001"}, {Code: "770.02.001", Name: "Ornek Alt Gider", For: "770.02.001"}}},
		{"a bare main account without sub accounts gets <main>.01 named like it", "191", ChartOpenable, "191.01",
			[]ChartNeed{{Code: "191.01", Name: "INDIRILECEK KDV", For: "191"}}},
		{"a taken <main>.01 that is no sub account is skipped", "391", ChartOpenable, "391.02",
			[]ChartNeed{{Code: "391.02", Name: "HESAPLANAN KDV", For: "391"}}},
		{"a bare main account with exactly one sub account goes there", "600", ChartPostable, "600.01", nil},
		{"a bare main account with several sub accounts stays a group", "770", ChartGroup, "770", nil},
		{"a group below a main account stays a group", "153.01", ChartGroup, "153.01", nil},
		{"a child of a sub account cannot be opened", "153.02.001", ChartRefused, "153.02.001", nil},
		{"an account whose main account Luca lacks cannot be opened", "780.01", ChartRefused, "780.01", nil},
		{"counterparty accounts are left to the cari step", "120.01.001", ChartUnjudged, "120.01.001", nil},
		{"a bare counterparty main account too", "320", ChartUnjudged, "320", nil},
		{"not an account code", "120 01", ChartUnjudged, "120 01", nil},
	}
	for _, tc := range cases {
		got := c.Resolve(tc.code)
		if got.State != tc.state || got.Code != tc.to || !reflect.DeepEqual(got.Open, tc.open) {
			t.Errorf("%s: Resolve(%q) = %+v", tc.name, tc.code, got)
		}
	}
}

// A class the helper could not read in full is never judged: an account
// missing from a cut list may well exist in Luca.
func TestChartIncompleteClassIsNotJudged(t *testing.T) {
	c := sampleChart("1", "6")
	for _, code := range []string{"340.01", "770", "770.02", "391"} {
		if got := c.Resolve(code); got.State != ChartUnjudged || got.Code != code || len(got.Open) != 0 {
			t.Errorf("Resolve(%q) = %+v, want unjudged", code, got)
		}
	}
	if got := c.Resolve("191"); got.State != ChartOpenable {
		t.Errorf("a fully read class is judged: %+v", got)
	}
	var none *Chart
	if none.Judges("191") || len(none.Apply(nil, false).Issues) != 0 {
		t.Error("a nil chart judges nothing")
	}
}

func chartEntry(no, id string, accounts ...string) Entry {
	e := Entry{ID: id, No: no}
	for _, a := range accounts {
		e.Lines = append(e.Lines, Line{Account: a, Debit: decimal.NewFromInt(1)})
	}
	return e
}

func lineAccounts(e Entry) []string {
	var out []string
	for _, l := range e.Lines {
		out = append(out, l.Account)
	}
	return out
}

// Before the helper opens anything (the dry count) an account that can be
// opened counts as open and the lines move there; the needs name each
// account once, parents first.
func TestChartApplyCountsOpenableAsOpen(t *testing.T) {
	entries := []Entry{chartEntry("1", "a", "153.02", "191", "320.01.001"), chartEntry("2", "b", "600", "391", "120"), chartEntry("3", "c", "770.02.001", "191", "770")}
	res := sampleChart().Apply(entries, true)
	if got := lineAccounts(entries[0]); !reflect.DeepEqual(got, []string{"153.02", "191.01", "320.01.001"}) {
		t.Errorf("entry 1 = %v", got)
	}
	if got := lineAccounts(entries[1]); !reflect.DeepEqual(got, []string{"600.01", "391.02", "120"}) {
		t.Errorf("entry 2 = %v", got)
	}
	want := []ChartNeed{
		{Code: "191.01", Name: "INDIRILECEK KDV", For: "191"},
		{Code: "391.02", Name: "HESAPLANAN KDV", For: "391"},
		{Code: "770.02", Name: "GENEL YONETIM GIDERLERI", For: "770.02.001"},
		{Code: "770.02.001", Name: "Ornek Alt Gider", For: "770.02.001"},
	}
	if !reflect.DeepEqual(res.Needs, want) {
		t.Errorf("needs = %+v", res.Needs)
	}
	if !reflect.DeepEqual(res.Moved, map[string]string{"191": "191.01", "600": "600.01", "391": "391.02"}) {
		t.Errorf("moved = %v", res.Moved)
	}
	// Only the group account is an issue; counterparty accounts are not judged.
	if len(res.Issues) != 1 || res.Issues[0].EntryNo != "3" || res.Issues[0].Params["reason"] != PlanReasonGroupAccount || res.Issues[0].Params["account"] != "770" {
		t.Errorf("issues = %+v", res.Issues)
	}
	if res.Judged["120"] || res.Judged["320.01.001"] || !res.Judged["191.01"] || !res.Judged["770"] {
		t.Errorf("judged = %v", res.Judged)
	}
}

// When the files are built the chart is the one read after the upload: an
// account that is still missing leaves its document out, named by the code
// that could not be opened.
func TestChartApplyLeavesOutWhatWasNotOpened(t *testing.T) {
	entries := []Entry{chartEntry("1", "a", "102.01", "191"), chartEntry("2", "b", "102.01", "600"), chartEntry("3", "c", "340.01", "153.02.001")}
	res := sampleChart().Apply(entries, false)
	if got := lineAccounts(entries[0]); !reflect.DeepEqual(got, []string{"102.01", "191"}) {
		t.Errorf("an unopened account must not be written: %v", got)
	}
	pc := ApplyPlanIssues(entries, res.Issues)
	if len(pc.Kept) != 1 || pc.Kept[0].ID != "b" || pc.Kept[0].No != "1" || pc.Kept[0].Lines[1].Account != "600.01" {
		t.Fatalf("kept = %+v", pc.Kept)
	}
	if !reflect.DeepEqual(pc.NotOpen, map[string][]string{"a": {"191.01"}, "c": {"340.01", "153.02.001"}}) {
		t.Errorf("not open = %v", pc.NotOpen)
	}
	group, notOpen, rest := pc.DroppedBy("c")
	if len(group) != 0 || len(rest) != 0 || !reflect.DeepEqual(notOpen, []string{"340.01", "153.02.001"}) {
		t.Errorf("DroppedBy = %v %v %v", group, notOpen, rest)
	}
}

func TestDroppedBySplitsReasons(t *testing.T) {
	entries := []Entry{chartEntry("1", "a", "770", "191", "999.01")}
	issues := []Issue{
		{Code: IssueAccountIsGroup, Severity: SeverityBlocker, EntryNo: "1", Params: map[string]any{"account": "770", "reason": PlanReasonGroupAccount}},
		{Code: IssueAccountNotOpen, Severity: SeverityBlocker, EntryNo: "1", Params: map[string]any{"account": "191.01", "reason": PlanReasonNotOpen}},
		{Code: IssueAccountNotInPlan, Severity: SeverityBlocker, EntryNo: "1", Params: map[string]any{"account": "999.01"}},
	}
	group, notOpen, rest := ApplyPlanIssues(entries, issues).DroppedBy("a")
	if !reflect.DeepEqual(group, []string{"770"}) || !reflect.DeepEqual(notOpen, []string{"191.01"}) || !reflect.DeepEqual(rest, []string{"999.01"}) {
		t.Errorf("DroppedBy = %v %v %v", group, notOpen, rest)
	}
}

func TestJudgedAccountsTravelInContext(t *testing.T) {
	ctx := context.Background()
	if JudgedAccounts(ctx)["191.01"] || WithJudgedAccounts(ctx, nil) != ctx {
		t.Fatal("no judged accounts by default")
	}
	if !JudgedAccounts(WithJudgedAccounts(ctx, map[string]bool{"191.01": true}))["191.01"] {
		t.Fatal("judged account lost")
	}
}
