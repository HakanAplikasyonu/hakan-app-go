package agenttasks

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
)

func kindsOf(rows []ReportRow, reason string) []string {
	var out []string
	for _, r := range rows {
		if r.Reason == reason {
			out = append(out, r.Kind)
		}
	}
	return out
}

// At claim: a helper that does not read Luca's chart gets its files as
// before (only invoices with new counterparties wait). With the account
// step every kind waits, so the accounts exist before a file is built.
func TestHoldForSteps(t *testing.T) {
	kinds := []string{FileBank, FileIncoming, FileOutgoing, FileJournals}
	now, held := holdForSteps(kinds, false, false)
	if !reflect.DeepEqual(now, kinds) || len(held) != 0 {
		t.Fatalf("no step: %v %v", now, held)
	}
	now, held = holdForSteps(kinds, true, false)
	if !reflect.DeepEqual(now, []string{FileBank, FileJournals}) || !reflect.DeepEqual(kindsOf(held, ReasonCariStepPending), []string{FileIncoming, FileOutgoing}) {
		t.Fatalf("cari step only: %v %v", now, held)
	}
	now, held = holdForSteps(kinds, true, true)
	if len(now) != 0 || !reflect.DeepEqual(kindsOf(held, ReasonCariStepPending), []string{FileIncoming, FileOutgoing}) ||
		!reflect.DeepEqual(kindsOf(held, ReasonAccountStepPending), []string{FileBank, FileJournals}) {
		t.Fatalf("both steps: %v %v", now, held)
	}
	now, held = holdForSteps(kinds, false, true)
	if len(now) != 0 || len(kindsOf(held, ReasonAccountStepPending)) != 4 {
		t.Fatalf("account step only: %v %v", now, held)
	}
}

// When the step is reported: the kinds held for the account step are built
// in upload order; invoices whose counterparties were not resolved wait on.
func TestHeldKinds(t *testing.T) {
	skipped := []ReportRow{
		{Kind: FileIncoming, Reason: ReasonCariStepPending},
		{Kind: FileJournals, Reason: ReasonAccountStepPending},
		{Kind: FileBank, Reason: ReasonAccountStepPending},
		{Kind: FileZ, DocumentNo: "Z-1", Reason: "NO_DATE"},
	}
	build, rest := heldKinds(skipped, false)
	if !reflect.DeepEqual(build, []string{FileBank, FileIncoming, FileJournals}) || len(rest) != 1 || rest[0].Reason != "NO_DATE" {
		t.Fatalf("all go: %v %v", build, rest)
	}
	build, rest = heldKinds(skipped, true)
	if !reflect.DeepEqual(build, []string{FileBank, FileJournals}) || len(rest) != 2 || rest[0].Reason != ReasonCariStepPending {
		t.Fatalf("invoices wait: %v %v", build, rest)
	}
	if !accountStepPending(&ServerReport{Skipped: skipped}) || accountStepPending(&ServerReport{Skipped: rest}) || accountStepPending(nil) {
		t.Fatal("accountStepPending")
	}
}

func TestCheckPlan(t *testing.T) {
	if err := checkPlan(nil); err != nil {
		t.Fatal(err)
	}
	p := &PlanReport{
		Classes: []PlanClass{{Class: "1", Rows: 9, Complete: true}, {Class: "7", Complete: true}, {Class: "6", Rows: 150}},
		Accounts: []ae.ChartAccount{
			{Code: " 191 ", Name: " INDIRILECEK KDV "}, {Code: "191.01", Name: "ORNEK", Leaf: true}, {Code: "191.01", Name: "IKINCI KEZ"},
			{Code: "GENEL TOPLAM"}, {Code: "320.01", Name: "OKUNMAYAN SINIF"}, {Code: "600", Name: "YURT ICI SATISLAR"},
		},
	}
	if err := checkPlan(p); err != nil {
		t.Fatal(err)
	}
	if len(p.Accounts) != 3 || p.Accounts[0].Code != "191" || p.Accounts[0].Name != "INDIRILECEK KDV" || p.Accounts[2].Code != "600" {
		t.Fatalf("kept accounts = %+v", p.Accounts)
	}
	// Row counts come from the rows; a class without a row was not read.
	got := planClasses(*p)
	want := []PlanClass{{Class: "1", Rows: 2, Complete: true}, {Class: "7", Rows: 0, Complete: false}, {Class: "6", Rows: 1, Complete: false}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("classes = %+v", got)
	}
	for name, bad := range map[string]*PlanReport{
		"no class":        {},
		"class not 1..9":  {Classes: []PlanClass{{Class: "0"}}},
		"class twice":     {Classes: []PlanClass{{Class: "1"}, {Class: "1"}}},
		"too many rows":   {Classes: []PlanClass{{Class: "1"}}, Accounts: make([]ae.ChartAccount, maxPlanAccounts+1)},
		"ten classes":     {Classes: make([]PlanClass, 10)},
		"negative count":  {Classes: []PlanClass{{Class: "1", Rows: -1}}},
		"two-digit class": {Classes: []PlanClass{{Class: "12"}}},
	} {
		if err := checkPlan(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestAccountsOf(t *testing.T) {
	if list, done := accountsOf(nil); done || list == nil || len(list) != 0 {
		t.Fatalf("NULL column: %v %v", list, done)
	}
	if list, done := accountsOf([]byte("[]")); !done || list == nil {
		t.Fatalf("empty list: %v %v", list, done)
	}
	raw, _ := json.Marshal([]AccountView{{Code: "191.01", Name: "INDIRILECEK KDV", For: "191", Status: AccountPending}})
	if list, done := accountsOf(raw); !done || len(list) != 1 || list[0].For != "191" {
		t.Fatalf("list: %v %v", list, done)
	}
}

func TestAccountsToOpen(t *testing.T) {
	needs := []ae.ChartNeed{{Code: "191.01", Name: "INDIRILECEK KDV", For: "191"}, {Code: "340.01", Name: "ORNEK AVANS", For: "340.01"}, {Code: "191.01", Name: "IKINCI"}}
	got := accountsToOpen(needs, nil)
	want := []AccountView{{Code: "191.01", Name: "INDIRILECEK KDV", For: "191", Status: AccountPending}, {Code: "340.01", Name: "ORNEK AVANS", For: "340.01", Status: AccountPending}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("to open = %+v", got)
	}
	// The step asked again after a broken report: what was opened stays on
	// the list, a failed account is asked again.
	before := []AccountView{{Code: "770.02", Name: "ORNEK GIDER", Status: AccountOpened}, {Code: "340.01", Name: "ORNEK AVANS", Status: AccountFailed, Message: "x"}}
	got = accountsToOpen(needs[1:2], before)
	if len(got) != 2 || got[0].Code != "340.01" || got[0].Status != AccountPending || got[0].Message != "" || got[1].Code != "770.02" || got[1].Status != AccountOpened {
		t.Fatalf("asked again = %+v", got)
	}
	many := make([]ae.ChartNeed, 0, maxOpenAccounts+50)
	for i := 0; i < maxOpenAccounts+50; i++ {
		many = append(many, ae.ChartNeed{Code: "770." + strings.Repeat("9", 1+i%5) + string(rune('A'+i%26)) + string(rune('a'+(i/26)%26)) + string(rune('a'+(i/676)%26))})
	}
	if n := len(accountsToOpen(many, nil)); n != maxOpenAccounts {
		t.Fatalf("capped at %d, got %d", maxOpenAccounts, n)
	}
}

// What was opened is decided by Luca's chart read after the upload, not by
// the helper's word; without that reading the helper's word is taken.
func TestSettleAccounts(t *testing.T) {
	asked := []AccountView{
		{Code: "191.01", Name: "INDIRILECEK KDV", For: "191", Status: AccountPending},
		{Code: "770.02", Name: "ORNEK", For: "770.02.001", Status: AccountPending},
		{Code: "770.02.001", Name: "ORNEK ALT", For: "770.02.001", Status: AccountPending},
		{Code: "340.01", Name: "ORNEK AVANS", For: "340.01", Status: AccountPending},
	}
	chart := ae.NewChart([]ae.ChartAccount{
		{Code: "191", Name: "INDIRILECEK KDV"}, {Code: "191.01", Name: "INDIRILECEK KDV", Leaf: true},
		{Code: "340", Name: "ALINAN SIPARIS AVANSLARI"},
		{Code: "770", Name: "GENEL YONETIM GIDERLERI"}, {Code: "770.02", Name: "ORNEK"}, {Code: "770.02.001", Name: "ORNEK ALT", Leaf: true},
	}, []string{"1", "3", "7"}, nil)
	reported := []AccountResult{
		{Code: "191.01", Status: AccountFailed, Message: "helper could not see it"},
		{Code: "340.01", Status: AccountOpened},
	}
	got := settleAccounts(asked, reported, chart, true)
	status := map[string]string{}
	for _, a := range got {
		status[a.Code] = a.Status
	}
	want := map[string]string{"191.01": AccountOpened, "770.02": AccountOpened, "770.02.001": AccountOpened, "340.01": AccountFailed}
	if !reflect.DeepEqual(status, want) {
		t.Fatalf("with the chart read again: %v", status)
	}
	got = settleAccounts(asked, []AccountResult{{Code: "191.01", Status: AccountOpened}, {Code: "340.01", Status: AccountFailed, Message: " Luca refused "}}, chart, false)
	if got[0].Status != AccountOpened || got[1].Status != AccountFailed || got[3].Status != AccountFailed || got[3].Message != "Luca refused" {
		t.Fatalf("without the chart: %+v", got)
	}
}

func TestMergeNeeds(t *testing.T) {
	got := mergeNeeds([]ae.ChartNeed{{Code: "770.02.001"}}, []ae.ChartNeed{{Code: "770.02"}, {Code: "191.01"}, {Code: "770.02.001"}})
	var codes []string
	for _, n := range got {
		codes = append(codes, n.Code)
	}
	if !reflect.DeepEqual(codes, []string{"191.01", "770.02", "770.02.001"}) {
		t.Fatalf("needs = %v", codes)
	}
}

// The new reasons read in plain words, in both languages, and name the code.
func TestAccountReasonsHaveText(t *testing.T) {
	h := rowHint(ReportRow{Kind: FileIncoming, DocumentNo: "ORN2026000000041", Reason: ae.IssueAccountNotOpen, Account: "340.01"})
	if h == nil || !strings.Contains(h.TR, "340.01") || !strings.Contains(h.EN, "340.01") || !strings.Contains(h.TR, "Luca'da açık değil") || !strings.Contains(h.EN, "not open in Luca") {
		t.Fatalf("hint = %+v", h)
	}
	if h := rowHint(ReportRow{Kind: FileBank, Reason: ReasonAccountStepPending}); h == nil || h.TR == "" || h.EN == "" {
		t.Fatalf("pending hint = %+v", h)
	}
	if !kindWide(ReasonAccountStepPending) || kindWide(ae.IssueAccountNotOpen) {
		t.Fatal("kindWide")
	}
}

// Revision 14 (#1080): the served Luca map knows the Hesap Planı Listesi
// screen. The section is additive (an older helper ignores it and does not
// claim with plan_step), so the schema is not raised; no selector is a
// placeholder and the classes are 1–7.
func TestLucaMapRevision14(t *testing.T) {
	m, err := LoadHelperMap(ScreenSiteLuca)
	if err != nil {
		t.Fatal(err)
	}
	if m.Revision < 14 {
		t.Fatalf("revision %d, want >= 14", m.Revision)
	}
	if m.RequiredSchema() != 4 {
		t.Fatalf("required schema %d, want 4", m.RequiredSchema())
	}
	var v map[string]any
	if err := json.Unmarshal([]byte(m.Content), &v); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"plan.url", "plan.ready", "plan.row", "plan.code", "plan.name", "plan.type", "plan.leaf_text", "plan.group_text", "plan.class_select"} {
		x, _ := lookupPath(v, p)
		s, _ := x.(string)
		if strings.TrimSpace(s) == "" || strings.Contains(s, lucaTodoMark) {
			t.Errorf("%s = %q", p, s)
		}
	}
	x, _ := lookupPath(v, "plan.classes")
	classes, _ := x.([]any)
	if len(classes) != 7 || classes[0] != "1" || classes[6] != "7" {
		t.Errorf("plan.classes = %v", classes)
	}
	if n, _ := lookupPath(v, "plan.page_size"); n != float64(150) {
		t.Errorf("plan.page_size = %v", n)
	}
	// The plan file follows Luca's own template (ten columns).
	cols, _ := lookupPath(v, "plan_file.columns")
	if list, _ := cols.([]any); len(list) != 10 {
		t.Errorf("plan_file.columns = %d", len(list))
	}
}
