package accountrules

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/usecase"
	invoicerepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/dbtx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/queue"
)

type enqueued struct {
	p    queue.AccountSuggestPayload
	opts map[asynq.OptionType]any
}

type fakeEnq struct {
	got      []enqueued
	conflict bool
}

func (f *fakeEnq) Enqueue(task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error) {
	if task.Type() != queue.TaskAccountSuggest {
		return nil, nil
	}
	var p queue.AccountSuggestPayload
	if err := json.Unmarshal(task.Payload(), &p); err != nil {
		return nil, err
	}
	m := map[asynq.OptionType]any{}
	for _, o := range opts {
		m[o.Type()] = o.Value()
	}
	if f.conflict {
		return nil, asynq.ErrTaskIDConflict
	}
	f.got = append(f.got, enqueued{p: p, opts: m})
	return &asynq.TaskInfo{}, nil
}

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestInvoiceWrittenBatchesPerTaxpayerAfterCommit(t *testing.T) {
	enq := &fakeEnq{}
	tr := NewTrigger(enq, nil, quietLog())
	ctx, hooks := dbtx.WithCommitHooks(context.Background())
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	tr.InvoiceWritten(ctx, 7, a)
	tr.InvoiceWritten(ctx, 7, b)
	tr.InvoiceWritten(ctx, 8, c)
	if len(enq.got) != 0 {
		t.Fatalf("enqueued before the commit: %+v", enq.got)
	}
	hooks.Run(context.Background())
	if len(enq.got) != 2 {
		t.Fatalf("want one job per taxpayer, got %d", len(enq.got))
	}
	first := enq.got[0]
	if first.p.TaxpayerID != 7 || len(first.p.Invoices) != 2 || first.p.Invoices[0] != a || first.p.EngagementID != 0 {
		t.Fatalf("taxpayer 7 job: %+v", first.p)
	}
	if enq.got[1].p.TaxpayerID != 8 || len(enq.got[1].p.Invoices) != 1 {
		t.Fatalf("taxpayer 8 job: %+v", enq.got[1].p)
	}
	if first.opts[asynq.QueueOpt] != queue.QueueImports {
		t.Fatalf("queue = %v", first.opts[asynq.QueueOpt])
	}
	if _, delayed := first.opts[asynq.ProcessInOpt]; delayed {
		t.Fatal("a committed batch must not be delayed")
	}
}

func TestInvoiceWrittenWithoutCommitHooksIsDelayed(t *testing.T) {
	enq := &fakeEnq{}
	NewTrigger(enq, nil, quietLog()).InvoiceWritten(context.Background(), 7, uuid.New())
	if len(enq.got) != 1 || enq.got[0].opts[asynq.ProcessInOpt] != writtenDelay {
		t.Fatalf("want one delayed job, got %+v", enq.got)
	}
	// No queue and no commit hooks: nothing can run safely, nothing runs.
	ran := false
	NewTrigger(nil, func(context.Context, queue.AccountSuggestPayload) error { ran = true; return nil }, quietLog()).
		InvoiceWritten(context.Background(), 7, uuid.New())
	if ran {
		t.Fatal("ran before the invoice's transaction committed")
	}
}

func TestInvoiceWrittenWithoutQueueRunsInlineAfterCommit(t *testing.T) {
	var got []queue.AccountSuggestPayload
	tr := NewTrigger(nil, func(_ context.Context, p queue.AccountSuggestPayload) error { got = append(got, p); return nil }, quietLog())
	ctx, hooks := dbtx.WithCommitHooks(context.Background())
	tr.InvoiceWritten(ctx, 7, uuid.New())
	if len(got) != 0 {
		t.Fatal("ran before the commit")
	}
	hooks.Run(context.Background())
	if len(got) != 1 || got[0].TaxpayerID != 7 {
		t.Fatalf("inline run: %+v", got)
	}
}

func TestCollectFlushesOnceAfterTheTask(t *testing.T) {
	enq := &fakeEnq{}
	tr := NewTrigger(enq, nil, quietLog())
	ctx, flush := tr.Collect(context.Background())
	hook, ok := invoicerepository.WrittenHookFrom(ctx)
	if !ok {
		t.Fatal("Collect put no hook on the context")
	}
	hook(ctx, 5, uuid.New())
	hook(ctx, 5, uuid.New())
	hook(ctx, 6, uuid.New())
	if len(enq.got) != 0 {
		t.Fatal("enqueued before the task ended")
	}
	flush()
	flush()
	if len(enq.got) != 2 || enq.got[0].p.TaxpayerID != 5 || len(enq.got[0].p.Invoices) != 2 || enq.got[1].p.TaxpayerID != 6 {
		t.Fatalf("want one job per taxpayer once, got %+v", enq.got)
	}
}

func TestBackfillIsOnePendingJobPerEngagement(t *testing.T) {
	enq := &fakeEnq{}
	tr := NewTrigger(enq, nil, quietLog())
	sub := usecase.Subject{OrganizationID: 1, EngagementID: 2, TaxpayerID: 3}
	ctx, hooks := dbtx.WithCommitHooks(context.Background())
	tr.Backfill(ctx, sub)
	if len(enq.got) != 0 {
		t.Fatal("backfill enqueued before the commit")
	}
	hooks.Run(context.Background())
	if len(enq.got) != 1 {
		t.Fatalf("want one backfill job, got %d", len(enq.got))
	}
	j := enq.got[0]
	if !j.p.Backfill || j.p.EngagementID != 2 || j.p.TaxpayerID != 3 || len(j.p.Invoices) != 0 {
		t.Fatalf("payload %+v", j.p)
	}
	if j.opts[asynq.TaskIDOpt] != "account-suggest-backfill:2" {
		t.Fatalf("task id %v", j.opts[asynq.TaskIDOpt])
	}
	if d, _ := j.opts[asynq.ProcessInOpt].(time.Duration); d <= 0 {
		t.Fatal("backfill should wait for a burst of changes")
	}
	// A backfill already waiting: the conflict is not an error.
	enq.conflict = true
	tr.Backfill(context.Background(), sub)
	// No engagement, no queue: nothing.
	enq.conflict = false
	tr.Backfill(context.Background(), usecase.Subject{OrganizationID: 1})
	NewTrigger(nil, nil, quietLog()).Backfill(context.Background(), sub)
	if len(enq.got) != 1 {
		t.Fatalf("unexpected jobs: %+v", enq.got)
	}
}
