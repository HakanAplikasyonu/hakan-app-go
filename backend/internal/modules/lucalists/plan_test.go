package lucalists

import (
	"testing"

	ae "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
)

// #780: liste dosyası yevmiye çıktısının plan kuralını uygular — planda
// olmayan ya da grup hesabı içeren belge dosyaya ve çift aktarım kaydına
// girmez, "atlandı" listesinde hesabıyla görünür; uyarı ayarında belge
// girer, "kontrol" listesinde görünür.
func TestApplyPlanLeavesRefusedDocumentsOut(t *testing.T) {
	kept := []Doc{{Key: "inv:a", No: "A1"}, {Key: "inv:b", No: "B1"}, {Key: "inv:c", No: "C1"}}
	entries := []ae.Entry{{ID: "inv:a", No: "1"}, {ID: "inv:b", No: "2"}, {ID: "inv:c", No: "3"}}
	issues := []ae.Issue{
		{Code: SkipNotInPlan, Severity: ae.SeverityBlocker, EntryNo: "1", Params: map[string]any{"account": "320"}},
		{Code: SkipNotInPlan, Severity: ae.SeverityWarning, EntryNo: "3", Params: map[string]any{"account": "770.09"}},
	}
	es, docs, dropped, warned := applyPlan(entries, kept, issues)
	if len(es) != 2 || es[0].ID != "inv:b" || es[0].No != "1" || es[1].ID != "inv:c" || es[1].No != "2" {
		t.Fatalf("entries = %+v", es)
	}
	if len(docs) != 2 || docs[0].Key != "inv:b" || docs[1].Key != "inv:c" {
		t.Fatalf("recorded docs = %+v", docs)
	}
	if len(dropped) != 1 || dropped[0].DocumentNo != "A1" || dropped[0].Reason != SkipNotInPlan || dropped[0].Account != "320" {
		t.Fatalf("dropped = %+v", dropped)
	}
	if len(warned) != 1 || warned[0].DocumentNo != "C1" || warned[0].Account != "770.09" {
		t.Fatalf("warned = %+v", warned)
	}
}

// Banka masrafı satırı grup hesabına yazıyorsa (Luca: "<kod> alt hesap
// değildir") belge dosyaya girmez ve satırı planda olmayan hesaptan ayrı
// nedenle görünür; ofis ayarı uyarı olsa da grup hesabı dışarıda kalır.
func TestApplyPlanNamesGroupAccounts(t *testing.T) {
	kept := []Doc{{Key: "bank:a", Description: "Havale masrafı"}, {Key: "bank:b", No: "B1"}, {Key: "bank:c", No: "C1"}}
	entries := []ae.Entry{{ID: "bank:a", No: "1"}, {ID: "bank:b", No: "2"}, {ID: "bank:c", No: "3"}}
	issues := []ae.Issue{
		{Code: SkipNotInPlan, Severity: ae.SeverityWarning, EntryNo: "1", Params: map[string]any{"account": "780", "reason": ae.PlanReasonGroupAccount}},
		{Code: SkipNotInPlan, Severity: ae.SeverityBlocker, EntryNo: "2", Params: map[string]any{"account": "653", "reason": ae.PlanReasonGroupAccount}},
		{Code: SkipNotInPlan, Severity: ae.SeverityBlocker, EntryNo: "2", Params: map[string]any{"account": "120.99"}},
	}
	es, docs, dropped, warned := applyPlan(entries, kept, issues)
	if len(es) != 1 || es[0].ID != "bank:c" || len(docs) != 1 || len(warned) != 0 {
		t.Fatalf("entries = %+v docs = %+v warned = %+v", es, docs, warned)
	}
	want := []Row{
		{DocumentNo: "Havale masrafı", Reason: SkipGroupAccount, Account: "780"},
		{DocumentNo: "B1", Reason: SkipGroupAccount, Account: "653"},
		{DocumentNo: "B1", Reason: SkipNotInPlan, Account: "120.99"},
	}
	if len(dropped) != len(want) {
		t.Fatalf("dropped = %+v", dropped)
	}
	for i, w := range want {
		if dropped[i] != w {
			t.Errorf("dropped[%d] = %+v, want %+v", i, dropped[i], w)
		}
	}
}

// #1080: Luca'nın kendi hesap planında açık olmayan (ve açılamayan) hesap
// ayrı nedenle, koduyla görünür; plandan taşınan hesabın kontrol satırı
// yeni kodu gösterir.
func TestApplyPlanNamesAccountsNotOpenInLuca(t *testing.T) {
	kept := []Doc{{Key: "inv:a", No: "A1"}, {Key: "inv:b", No: "B1"}}
	entries := []ae.Entry{{ID: "inv:a", No: "1"}, {ID: "inv:b", No: "2"}}
	issues := []ae.Issue{
		{Code: SkipNotInPlan, Severity: ae.SeverityBlocker, EntryNo: "1", Params: map[string]any{"account": "340.01", "reason": ae.PlanReasonNotOpen}},
	}
	es, docs, dropped, warned := applyPlan(entries, kept, issues)
	if len(es) != 1 || es[0].ID != "inv:b" || len(docs) != 1 || len(warned) != 0 {
		t.Fatalf("entries = %+v docs = %+v warned = %+v", es, docs, warned)
	}
	if len(dropped) != 1 || dropped[0] != (Row{DocumentNo: "A1", Reason: SkipNotOpen, Account: "340.01"}) {
		t.Fatalf("dropped = %+v", dropped)
	}
	rows := moveChecks([]Row{{DocumentNo: "A1", Account: "191"}, {DocumentNo: "B1", Account: "600.01"}}, map[string]string{"191": "191.01"})
	if rows[0].Account != "191.01" || rows[1].Account != "600.01" {
		t.Fatalf("moved checks = %+v", rows)
	}
}
