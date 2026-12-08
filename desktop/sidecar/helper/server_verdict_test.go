package helper

import "testing"

// Sunucu görevi "kontrol edin" diye kapattıysa (ör. firmaya ilk aktarım)
// geçmiş satırı "Aktarıldı" demez; panelle aynı nedeni gösterir.
func TestFinishFollowsServerVerdict(t *testing.T) {
	fl := newFakeLuca(t)
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	ctx := testCtx(t)
	task := Task{UUID: "task-1", Kind: KindBulkExport, Taxpayer: Taxpayer{Title: "Ornek Ltd. Şti."}}

	api := &fakeAPI{resultReply: &Task{UUID: "task-1", Status: OutcomeNeedsCheck, DisplayReason: "Luca'ya 3 fiş gitti: 3 kontrol bekliyor."}}
	r, _ := newTestRunner(t, h, api, events)
	r.finish(ctx, "ajan-1", task, TaskResult{Outcome: OutcomeDone})
	ev := r.Status().Recent
	if len(ev) == 0 || ev[0].Outcome != OutcomeNeedsCheck || ev[0].Reason != "Luca'ya 3 fiş gitti: 3 kontrol bekliyor." {
		t.Fatalf("geçmiş = %+v", ev)
	}
	var sent TaskResult
	lastBody(t, api, "/task-1/result", &sent)
	if sent.Outcome != OutcomeDone {
		t.Fatalf("sunucuya giden sonuç değişmemeli: %+v", sent)
	}

	// Sunucu "bitti" dediyse satır "Aktarıldı" kalır.
	api2 := &fakeAPI{resultReply: &Task{UUID: "task-1", Status: OutcomeDone}}
	r2, _ := newTestRunner(t, h, api2, events)
	r2.finish(ctx, "ajan-1", task, TaskResult{Outcome: OutcomeDone})
	if ev := r2.Status().Recent; len(ev) == 0 || ev[0].Outcome != OutcomeDone {
		t.Fatalf("geçmiş = %+v", ev)
	}
}
