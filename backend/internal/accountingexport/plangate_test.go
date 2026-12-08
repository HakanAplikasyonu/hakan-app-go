package accountingexport

import (
	"reflect"
	"testing"
)

// #780: aynı plan kuralı her Luca dosyasında — engelleyen hesabı olan fiş
// dosyaya girmez, uyarılı fiş girer, kalanlar 1…n numaralanır.
func TestApplyPlanIssues(t *testing.T) {
	entries := []Entry{
		{ID: "a", No: "1", Lines: []Line{{Account: "320"}, {Account: "770.01"}}},
		{ID: "b", No: "2", Lines: []Line{{Account: "320.01.001"}}},
		{ID: "c", No: "3", Lines: []Line{{Account: "191.99"}}},
		{ID: "d", No: "4", Lines: []Line{{Account: "102"}}},
	}
	issues := []Issue{
		{Code: "ACCOUNT_NOT_IN_TARGET_PLAN", Severity: SeverityBlocker, EntryNo: "1", Line: 1, Params: map[string]any{"account": "320", "reason": "group_account"}},
		{Code: "ACCOUNT_NOT_IN_TARGET_PLAN", Severity: SeverityBlocker, EntryNo: "1", Line: 1, Params: map[string]any{"account": "320"}},
		{Code: "ACCOUNT_NOT_IN_TARGET_PLAN", Severity: SeverityWarning, EntryNo: "3", Line: 1, Params: map[string]any{"account": "191.99"}},
		{Code: "ACCOUNT_NOT_IN_TARGET_PLAN", Severity: SeverityBlocker, EntryNo: "4", Line: 1, Params: map[string]any{"account": "102"}},
		{Code: "ACCOUNT_NOT_IN_TARGET_PLAN", Severity: SeverityBlocker, EntryNo: "99"},
	}
	got := ApplyPlanIssues(entries, issues)
	if len(got.Kept) != 2 || got.Kept[0].ID != "b" || got.Kept[0].No != "1" || got.Kept[1].ID != "c" || got.Kept[1].No != "2" {
		t.Fatalf("kept = %+v", got.Kept)
	}
	if !reflect.DeepEqual(got.Dropped, map[string][]string{"a": {"320"}, "d": {"102"}}) {
		t.Fatalf("dropped = %v", got.Dropped)
	}
	if !reflect.DeepEqual(got.Warned, map[string][]string{"c": {"191.99"}}) {
		t.Fatalf("warned = %v", got.Warned)
	}
	if entries[1].No != "2" {
		t.Fatal("the input entries must not be renumbered")
	}

	none := ApplyPlanIssues(entries, nil)
	if len(none.Kept) != 4 || len(none.Dropped) != 0 {
		t.Fatalf("no issues: %+v", none)
	}
}

// Grup hesabı (alt hesabı olan hesap) ofis ayarı yalnız uyarsa bile fişi
// dosyadan çıkarır: Luca "alt hesap değildir" deyip fişi kesmez. Planda
// olmayan hesap uyarı ayarında dosyada kalır.
func TestApplyPlanIssuesDropsGroupAccountEvenAsWarning(t *testing.T) {
	entries := []Entry{
		{ID: "a", No: "1", Lines: []Line{{Account: "780"}}},
		{ID: "b", No: "2", Lines: []Line{{Account: "770.99"}}},
		{ID: "c", No: "3", Lines: []Line{{Account: "102.01"}}},
	}
	issues := []Issue{
		{Code: "ACCOUNT_NOT_IN_TARGET_PLAN", Severity: SeverityWarning, EntryNo: "1", Line: 1, Params: map[string]any{"account": "780", "reason": PlanReasonGroupAccount}},
		{Code: "ACCOUNT_NOT_IN_TARGET_PLAN", Severity: SeverityWarning, EntryNo: "2", Line: 1, Params: map[string]any{"account": "770.99"}},
	}
	got := ApplyPlanIssues(entries, issues)
	if len(got.Kept) != 2 || got.Kept[0].ID != "b" || got.Kept[1].ID != "c" || got.Kept[1].No != "2" {
		t.Fatalf("kept = %+v", got.Kept)
	}
	if !reflect.DeepEqual(got.Dropped, map[string][]string{"a": {"780"}}) || !reflect.DeepEqual(got.Group, map[string][]string{"a": {"780"}}) {
		t.Fatalf("dropped = %v group = %v", got.Dropped, got.Group)
	}
	if !reflect.DeepEqual(got.Warned, map[string][]string{"b": {"770.99"}}) {
		t.Fatalf("warned = %v", got.Warned)
	}
}
