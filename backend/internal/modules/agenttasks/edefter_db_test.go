package agenttasks

import (
	"context"
	"errors"
	"testing"
	"time"
)

// e-Defter uyumu kontrolü yalnızca yardımcısı açık, izinli ve aktarıcı
// bilgisayarı olan ofiste açılır; aynı mükellef + ayın ikinci açık kontrolü
// açılmaz. Uydurma veri; gerçek mükellef yok.
func TestEdefterCheckOpenRules(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	in := EdefterCheckInput{EngagementUUID: e.engID, Period: "2026-10"}
	if _, err := e.svc.StartEdefterCheck(ctx, e.sc, in); !errors.Is(err, ErrDisabled) {
		t.Fatalf("helper off = %v", err)
	}
	e.enable(t)
	if _, err := e.svc.StartEdefterCheck(ctx, e.sc, in); !errors.Is(err, ErrNoRunner) {
		t.Fatalf("no runner computer = %v", err)
	}
	ag := e.agent(t, "machine-m-edefter-kural")
	if err := e.svc.TouchHelper(ctx, e.sc, ag); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []EdefterCheckInput{
		{EngagementUUID: e.engID, Period: "2026-13"},
		{EngagementUUID: e.engID, Period: time.Now().AddDate(0, 2, 0).Format("2006-01")},
		{Period: "2026-10"},
	} {
		if _, err := e.svc.StartEdefterCheck(ctx, e.sc, bad); !errors.Is(err, ErrInvalid) {
			t.Fatalf("bad input %+v = %v", bad, err)
		}
	}
	task, err := e.svc.StartEdefterCheck(ctx, e.sc, in)
	if err != nil {
		t.Fatal(err)
	}
	if task.Kind != KindEdefterCheck || task.Status != StatusQueued || !task.Approved || task.Period == nil ||
		*task.Period != "2026-10" || task.EngagementUUID != e.engID || task.Edefter != nil {
		t.Fatalf("task %+v", task)
	}
	if _, err := e.svc.StartEdefterCheck(ctx, e.sc, in); !errors.Is(err, ErrEdefterOpen) {
		t.Fatalf("second open check = %v", err)
	}
	// Başka ay ayrı kontroldür.
	if _, err := e.svc.StartEdefterCheck(ctx, e.sc, EdefterCheckInput{EngagementUUID: e.engID, Period: "2026-09"}); err != nil {
		t.Fatalf("another month = %v", err)
	}
	// Atanmamış kullanıcı mükellefi göremez.
	other := Scope{OrganizationID: e.sc.OrganizationID, UserID: e.d.User(t)}
	if _, err := e.svc.StartEdefterCheck(ctx, other, EdefterCheckInput{EngagementUUID: e.engID, Period: "2026-08"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unassigned user = %v", err)
	}
	// İptal edilen kontrolün yerine yenisi açılır.
	if _, err := e.svc.Cancel(ctx, e.sc, task.UUID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.StartEdefterCheck(ctx, e.sc, in); err != nil {
		t.Fatalf("after cancel = %v", err)
	}
	page, err := e.svc.List(ctx, e.sc, Filter{Kind: KindEdefterCheck, EngagementUUID: &e.engID, OpenOnly: true, Limit: 10})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("open checks %+v %v", page.Items, err)
	}
}

// Yardımcının okuduğu sayı saklanır ve görev biter; sonuçsuz "done" ve
// başka türe e-Defter sonucu reddedilir; yardımcının hatası failed olur.
func TestEdefterCheckResult(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	ag := e.ready(t)
	task, err := e.svc.StartEdefterCheck(ctx, e.sc, EdefterCheckInput{EngagementUUID: e.engID, Period: "2026-10"})
	if err != nil {
		t.Fatal(err)
	}
	res := &EdefterResult{UncompliantCount: 3, Details: []EdefterDetail{{DocumentNo: "F-7", DocumentDate: "15.10.2026", Reason: "Belge türü boş"}}}
	// Üstlenilmeden sonuç alınmaz.
	if _, err := e.svc.Finish(ctx, e.sc, task.UUID, ResultInput{AgentUUID: ag, Outcome: StatusDone, Edefter: res}); !errors.Is(err, ErrState) {
		t.Fatalf("result before claim = %v", err)
	}
	claimed, err := e.svc.Claim(ctx, e.sc, task.UUID, ag)
	if err != nil || claimed.Status != StatusClaimed {
		t.Fatalf("claim %+v %v", claimed, err)
	}
	if _, err := e.svc.Finish(ctx, e.sc, task.UUID, ResultInput{AgentUUID: ag, Outcome: StatusDone}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("done without result = %v", err)
	}
	other := e.agent(t, "machine-m-edefter-baska")
	if _, err := e.svc.Finish(ctx, e.sc, task.UUID, ResultInput{AgentUUID: other, Outcome: StatusDone, Edefter: res}); !errors.Is(err, ErrState) {
		t.Fatalf("result from another agent = %v", err)
	}
	done, err := e.svc.Finish(ctx, e.sc, task.UUID, ResultInput{AgentUUID: ag, Outcome: StatusDone, Edefter: res})
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != StatusDone || done.FinishedAt == nil || done.Edefter == nil || done.Edefter.UncompliantCount != 3 ||
		done.Edefter.DuplicateCount != nil || len(done.Edefter.Details) != 1 || done.Edefter.Details[0].DocumentNo != "F-7" {
		t.Fatalf("done %+v", done)
	}
	got, err := e.svc.Get(ctx, e.sc, task.UUID)
	if err != nil || got.Edefter == nil || got.Edefter.UncompliantCount != 3 {
		t.Fatalf("stored %+v %v", got.Edefter, err)
	}
	// Görev listesi de sonucu taşır (List eşlemesi EdefterResult'u kopyalar).
	page, err := e.svc.List(ctx, e.sc, Filter{Kind: KindEdefterCheck, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	var listed *Task
	for i := range page.Items {
		if page.Items[i].UUID == task.UUID {
			listed = &page.Items[i]
		}
	}
	if listed == nil || listed.Edefter == nil || listed.Edefter.UncompliantCount != 3 {
		t.Fatalf("listed %+v", listed)
	}
	if _, err := e.svc.Finish(ctx, e.sc, task.UUID, ResultInput{AgentUUID: ag, Outcome: StatusDone, Edefter: res}); !errors.Is(err, ErrState) {
		t.Fatalf("second result = %v", err)
	}

	// Mükerrer denetimi de okunduysa saklanır.
	sep, err := e.svc.StartEdefterCheck(ctx, e.sc, EdefterCheckInput{EngagementUUID: e.engID, Period: "2026-09"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Claim(ctx, e.sc, sep.UUID, ag); err != nil {
		t.Fatal(err)
	}
	two := 2
	dup, err := e.svc.Finish(ctx, e.sc, sep.UUID, ResultInput{AgentUUID: ag, Outcome: StatusDone, Edefter: &EdefterResult{UncompliantCount: 0, DuplicateCount: &two}})
	if err != nil || dup.Edefter == nil || dup.Edefter.UncompliantCount != 0 || dup.Edefter.DuplicateCount == nil || *dup.Edefter.DuplicateCount != 2 {
		t.Fatalf("duplicate %+v %v", dup.Edefter, err)
	}

	// Harita ekranı yoksa yardımcı failed bildirir; needs_check de failed olur
	// (Luca'da hiçbir şey yazılmadı).
	aug, err := e.svc.StartEdefterCheck(ctx, e.sc, EdefterCheckInput{EngagementUUID: e.engID, Period: "2026-08"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Claim(ctx, e.sc, aug.UUID, ag); err != nil {
		t.Fatal(err)
	}
	fail, err := e.svc.Finish(ctx, e.sc, aug.UUID, ResultInput{AgentUUID: ag, Outcome: StatusNeedsCheck, ErrorCode: "MAP_UNSUPPORTED", ErrorMessage: "harita desteklemiyor"})
	if err != nil || fail.Status != StatusFailed || fail.ErrorCode != "MAP_UNSUPPORTED" || fail.Edefter != nil {
		t.Fatalf("helper failure %+v %v", fail, err)
	}

	// Başka türün sonucuna e-Defter bilgisi konmaz.
	pay, err := e.svc.StartReport(ctx, e.sc, KindPayrollExport, ReportInput{EngagementUUID: e.engID, Period: "2026-10"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Claim(ctx, e.sc, pay.UUID, ag); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Finish(ctx, e.sc, pay.UUID, ResultInput{AgentUUID: ag, Outcome: StatusFailed, Edefter: res}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("edefter on payroll = %v", err)
	}
}
