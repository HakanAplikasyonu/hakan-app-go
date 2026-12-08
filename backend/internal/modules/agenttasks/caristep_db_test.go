package agenttasks

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func heldInvoices(t Task) int {
	n := 0
	if t.ServerReport == nil {
		return 0
	}
	for _, r := range t.ServerReport.Skipped {
		if r.Reason == ReasonCariStepPending {
			n++
		}
	}
	return n
}

// Aktarımın cari adımı: görev alınırken faturalar bekler, yardımcı yeni
// carileri Luca'da açıp bildirince cari hafızası yazılır ve fatura dosyası
// eldeki dosyaların ardından kurulur. Adım ikinci kez bildirilirse dosya
// yeniden kurulmaz; görevin sahibi olmayan bilgisayar bildiremez.
func TestCariStepBuildsHeldInvoices(t *testing.T) {
	e := setup(t)
	e.enable(t)
	ctx := context.Background()
	e.invoice(t, "ORN2026000000021", "incoming", "1111111111", "2026-10")
	run, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: "2026-10", Kinds: []string{FileBank, FileIncoming}})
	if err != nil || len(run.Items) != 1 || len(run.Items[0].Counterparties) != 1 {
		t.Fatalf("run %+v %v", run.Items, err)
	}
	id := run.Items[0].UUID
	ag := e.agent(t, "machine-m-caristep")
	task, err := e.svc.ClaimWith(ctx, e.sc, id, ag, ClaimOptions{CariStep: true})
	if err != nil || task.Status != StatusClaimed || len(task.Files) != 1 || task.Files[0].Kind != FileBank || heldInvoices(task) != 1 {
		t.Fatalf("claim %+v %v", task, err)
	}

	other := e.agent(t, "machine-m-caristep-other")
	if _, err := e.svc.CariStep(ctx, e.sc, id, CariStepInput{AgentUUID: other}); !errors.Is(err, ErrState) {
		t.Fatalf("another computer's cari step = %v", err)
	}
	// The step failed for the only counterparty: the invoices keep waiting.
	task, err = e.svc.CariStep(ctx, e.sc, id, CariStepInput{AgentUUID: ag})
	if err != nil || len(task.Files) != 1 || heldInvoices(task) != 1 {
		t.Fatalf("empty cari step %+v %v", task, err)
	}

	e.lists.invoices = true
	opened := []CounterpartyResult{
		{TaxID: "1111111111", MainCode: "320", Status: CariCreated, AccountCode: "320.01.E11", Title: "Tedarikçi A"},
		// Not asked by the task: ignored.
		{TaxID: "9876543210", MainCode: "320", Status: CariCreated, AccountCode: "320.01.E91"},
	}
	task, err = e.svc.CariStep(ctx, e.sc, id, CariStepInput{AgentUUID: ag, Counterparties: opened})
	if err != nil || task.Status != StatusClaimed || len(task.Files) != 2 || heldInvoices(task) != 0 {
		t.Fatalf("cari step %+v %v", task, err)
	}
	if f := task.Files[1]; f.Kind != FileIncoming || f.Sequence != 2 || len(f.SHA256) != 64 {
		t.Fatalf("invoice file %+v", f)
	}
	if len(task.Counterparties) != 1 || task.Counterparties[0].Status != CariCreated {
		t.Fatalf("counterparties %+v", task.Counterparties)
	}
	var code string
	if err := e.d.Pool.QueryRow(ctx, `SELECT account_code FROM counterparty_accounts WHERE engagement_id = $1 AND counterparty_tax_id = '1111111111' AND main_code = '320'`, e.eng.ID).Scan(&code); err != nil || code != "320.01.E11" {
		t.Fatalf("memory %q %v", code, err)
	}
	var stray int
	if err := e.d.Pool.QueryRow(ctx, `SELECT count(*) FROM counterparty_accounts WHERE engagement_id = $1 AND counterparty_tax_id = '9876543210'`, e.eng.ID).Scan(&stray); err != nil || stray != 0 {
		t.Fatalf("unasked tax id written: %d %v", stray, err)
	}
	// Reported again (a retried request): the invoices are built once.
	task, err = e.svc.CariStep(ctx, e.sc, id, CariStepInput{AgentUUID: ag, Counterparties: opened})
	if err != nil || len(task.Files) != 2 {
		t.Fatalf("second cari step %+v %v", task, err)
	}
	if _, err := e.svc.File(ctx, e.sc, id, task.Files[1].UUID); err != nil {
		t.Fatalf("invoice file download %v", err)
	}
}

// Dönemde yalnız fatura varsa: cari adımını çalıştıran yardımcı görevi
// alınca görev kapanmaz (eskiden NOTHING_TO_EXPORT ile biterdi ve cariler
// hiç açılmazdı). Adımdan sonra da gidecek belge çıkmazsa görev o an biter.
func TestCariStepKeepsInvoiceOnlyTaskOpen(t *testing.T) {
	e := setup(t)
	e.enable(t)
	ctx := context.Background()
	e.invoice(t, "ORN2026000000031", "incoming", "2222222222", "2026-10")
	start := func(period string) uuid.UUID {
		t.Helper()
		run, err := e.svc.startExport(ctx, e.sc, ExportInput{EngagementUUIDs: []uuid.UUID{e.engID}, Period: period, Kinds: []string{FileIncoming}})
		if err != nil || len(run.Items) != 1 {
			t.Fatalf("run %+v %v", run.Items, err)
		}
		return run.Items[0].UUID
	}
	id := start("2026-10")
	ag := e.agent(t, "machine-m-caristep-only")
	task, err := e.svc.ClaimWith(ctx, e.sc, id, ag, ClaimOptions{CariStep: true})
	if err != nil || task.Status != StatusClaimed || len(task.Files) != 0 || heldInvoices(task) != 1 {
		t.Fatalf("claim %+v %v", task, err)
	}
	// The fake invoice list has nothing to send: the task ends here.
	task, err = e.svc.CariStep(ctx, e.sc, id, CariStepInput{AgentUUID: ag, Counterparties: []CounterpartyResult{
		{TaxID: "2222222222", MainCode: "320", Status: CariFound, AccountCode: "320.01.E12"},
	}})
	if err != nil || task.Status != StatusDone || task.ErrorCode != "NOTHING_TO_EXPORT" || len(task.Files) != 0 {
		t.Fatalf("cari step without documents %+v %v", task, err)
	}
	if _, err := e.svc.CariStep(ctx, e.sc, id, CariStepInput{AgentUUID: ag}); !errors.Is(err, ErrState) {
		t.Fatalf("cari step on an ended task = %v", err)
	}

	// A helper that does not run the step: the task ends at claim, as before.
	e.invoice(t, "ORN2026000000032", "incoming", "3333333333", "2026-11")
	old := start("2026-11")
	task, err = e.svc.Claim(ctx, e.sc, old, e.agent(t, "machine-m-caristep-old"))
	if err != nil || task.Status != StatusDone || task.ErrorCode != "NOTHING_TO_EXPORT" {
		t.Fatalf("claim without the cari step %+v %v", task, err)
	}
}
