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
