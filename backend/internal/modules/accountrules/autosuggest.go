package accountrules

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/accountrules/usecase"
	invoicerepository "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/invoices/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/dbtx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/queue"
)

// Enqueuer is the Asynq client subset.
type Enqueuer interface {
	Enqueue(task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error)
}

const (
	// backfillMax bounds one backfill: the newest invoices first.
	backfillMax = 2000
	// backfillPage is one backfill transaction.
	backfillPage = 200
	// writtenDelay: invoices saved without a transaction owner that runs
	// commit hooks are suggested once their transaction has surely committed.
	writtenDelay = time.Minute
	// backfillDelay gathers a burst of rule edits into one backfill.
	backfillDelay = 15 * time.Second
)

// RunAutoSuggest runs usecase.AutoSuggest for one queue payload (#319). In
// a worker it opens the job's row level security scope (office + taxpayer);
// inside a scoped request it joins that scope. A payload without an
// engagement (an invoice saved by any ingestion path, #1167) is resolved to
// the taxpayer's active engagement; a taxpayer no office serves is skipped.
// A backfill payload suggests the engagement's invoices that never had a
// suggestion, newest first, at most backfillMax, one page per transaction.
func RunAutoSuggest(pool rls.Beginner, svc *usecase.Service, log *slog.Logger) func(ctx context.Context, p queue.AccountSuggestPayload) error {
	return func(ctx context.Context, p queue.AccountSuggestPayload) error {
		if p.EngagementID == 0 {
			ok, err := resolveEngagement(ctx, pool, &p)
			if err != nil || !ok {
				return err
			}
		}
		sub := usecase.Subject{OrganizationID: p.OrganizationID, EngagementID: p.EngagementID, TaxpayerID: p.TaxpayerID}
		scoped := func(fn func(ctx context.Context) error) error {
			if rls.InScope(ctx) {
				return fn(ctx)
			}
			return rls.WithScope(ctx, pool, rls.Job(p.OrganizationID, p.TaxpayerID), func(ctx context.Context, _ pgx.Tx) error {
				return fn(ctx)
			})
		}
		suggest := func(ctx context.Context, ids []uuid.UUID) (usecase.AutoResult, error) {
			res, err := svc.AutoSuggest(ctx, sub, ids)
			if err != nil {
				return res, err
			}
			log.Info("account_auto_suggest", "engagement", p.EngagementID, "invoices", res.Invoices,
				"suggestions", res.Suggestions, "applied", res.Applied, "skipped", res.Skipped, "backfill", p.Backfill)
			return res, nil
		}
		if !p.Backfill {
			return scoped(func(ctx context.Context) error {
				_, err := suggest(ctx, p.Invoices)
				return err
			})
		}
		var before int64
		for done := 0; done < backfillMax; {
			var page []usecase.InvoiceRef
			var res usecase.AutoResult
			err := scoped(func(ctx context.Context) error {
				var err error
				if page, err = svc.AwaitingSuggestions(ctx, sub, before, int32(min(backfillPage, backfillMax-done))); err != nil || len(page) == 0 { //nolint:gosec // at most backfillPage
					return err
				}
				ids := make([]uuid.UUID, len(page))
				for i, r := range page {
					ids[i] = r.UUID
				}
				res, err = suggest(ctx, ids)
				return err
			})
			if err != nil || len(page) < backfillPage || res.Skipped {
				return err
			}
			done += len(page)
			before = page[len(page)-1].ID
		}
		return nil
	}
}

// resolveEngagement fills the office and engagement of p's taxpayer: the
// active engagement, whichever office it is with (one per taxpayer). The
// lookup crosses offices by design, so it runs outside row level security;
// the suggestions themselves run in that office's scope.
func resolveEngagement(ctx context.Context, pool rls.Beginner, p *queue.AccountSuggestPayload) (bool, error) {
	var row db.GetActiveEngagementOfTaxpayerRow
	err := rls.System(ctx, pool, "accountrules: office of a new invoice's taxpayer", func(ctx context.Context, tx pgx.Tx) error {
		var err error
		row, err = db.New(tx).GetActiveEngagementOfTaxpayer(ctx, p.TaxpayerID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("accountrules: active engagement: %w", err)
	}
	p.OrganizationID, p.EngagementID = row.OrganizationID, row.ID
	return true, nil
}

// Trigger starts automatic account code suggestions (#319, #1167). With a
// queue the work is a TaskAccountSuggest job; without one it runs inline
// after the commit. A failure is only logged: the write that caused it has
// succeeded, and the invoice page suggests again when it opens.
type Trigger struct {
	enq Enqueuer
	run func(ctx context.Context, p queue.AccountSuggestPayload) error
	log *slog.Logger
}

// NewTrigger builds the trigger; enq may be nil (no Redis: inline).
func NewTrigger(enq Enqueuer, run func(ctx context.Context, p queue.AccountSuggestPayload) error, log *slog.Logger) *Trigger {
	if log == nil {
		log = slog.Default()
	}
	return &Trigger{enq: enq, run: run, log: log}
}

type writtenBatch struct{ taxpayerID int64 }

// InvoiceWritten is the invoice repository's WrittenHook: every invoice a
// save writes (UBL upload, e-Fatura pull, Excel, sources, change requests)
// is suggested. The invoices of one transaction and taxpayer become one job,
// enqueued once the transaction commits; without commit hooks the job is
// delayed instead (and with no queue at all, skipped: the page suggests).
func (t *Trigger) InvoiceWritten(ctx context.Context, taxpayerID int64, invoiceUUID uuid.UUID) {
	if t == nil || taxpayerID == 0 {
		return
	}
	flush := func(ctx context.Context, ids []uuid.UUID) {
		t.dispatch(ctx, queue.AccountSuggestPayload{TaxpayerID: taxpayerID, Invoices: ids})
	}
	if dbtx.AfterCommitBatch(ctx, writtenBatch{taxpayerID}, invoiceUUID, flush) {
		return
	}
	if t.enq == nil {
		return
	}
	t.enqueue(queue.AccountSuggestPayload{TaxpayerID: taxpayerID, Invoices: []uuid.UUID{invoiceUUID}}, asynq.ProcessIn(writtenDelay))
}

// Collect returns ctx whose invoice saves are gathered, and the flush that
// starts their suggestions: one job per taxpayer. For a worker task, whose
// items often commit in transactions of their own without commit hooks:
// flushed after the task, every item transaction has ended (an invoice
// rolled back is skipped by the job).
func (t *Trigger) Collect(ctx context.Context) (context.Context, func()) {
	if t == nil {
		return ctx, func() {}
	}
	var (
		mu    sync.Mutex
		order []int64
		byTP  = map[int64][]uuid.UUID{}
	)
	hook := func(_ context.Context, taxpayerID int64, id uuid.UUID) {
		if taxpayerID == 0 {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if _, ok := byTP[taxpayerID]; !ok {
			order = append(order, taxpayerID)
		}
		byTP[taxpayerID] = append(byTP[taxpayerID], id)
	}
	flush := func() {
		mu.Lock()
		tps, ids := order, byTP
		order, byTP = nil, map[int64][]uuid.UUID{}
		mu.Unlock()
		for _, tp := range tps {
			t.dispatch(context.WithoutCancel(ctx), queue.AccountSuggestPayload{TaxpayerID: tp, Invoices: ids[tp]})
		}
	}
	return invoicerepository.WithWrittenHook(ctx, hook), flush
}

// Backfill suggests the engagement's invoices that never had a suggestion
// (an account plan was imported, a rule was added: #1167). One pending
// backfill per engagement: a burst of changes runs it once. Without a
// queue nothing runs (the invoice page suggests on its own).
func (t *Trigger) Backfill(ctx context.Context, sub usecase.Subject) {
	if t == nil || t.enq == nil || sub.EngagementID == 0 || sub.TaxpayerID == 0 {
		return
	}
	p := queue.AccountSuggestPayload{OrganizationID: sub.OrganizationID, EngagementID: sub.EngagementID, TaxpayerID: sub.TaxpayerID, Backfill: true}
	opts := []asynq.Option{asynq.TaskID(fmt.Sprintf("account-suggest-backfill:%d", sub.EngagementID)), asynq.ProcessIn(backfillDelay)}
	enqueue := func(context.Context) { t.enqueue(p, opts...) }
	if !dbtx.AfterCommit(ctx, enqueue) {
		enqueue(ctx)
	}
}

func (t *Trigger) dispatch(ctx context.Context, p queue.AccountSuggestPayload) {
	if t.enq != nil {
		t.enqueue(p)
		return
	}
	if t.run == nil {
		return
	}
	if err := t.run(ctx, p); err != nil {
		t.log.Warn("account_auto_suggest_failed", "taxpayer", p.TaxpayerID, "error", err)
	}
}

func (t *Trigger) enqueue(p queue.AccountSuggestPayload, opts ...asynq.Option) {
	task, err := queue.NewAccountSuggestTask(p)
	if err == nil {
		_, err = t.enq.Enqueue(task, append([]asynq.Option{asynq.Queue(queue.QueueImports), asynq.MaxRetry(3)}, opts...)...)
	}
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		return // a backfill of this engagement is already waiting
	}
	if err != nil {
		t.log.Warn("account_auto_suggest_enqueue_failed", "taxpayer", p.TaxpayerID, "engagement", p.EngagementID, "error", err)
	}
}
