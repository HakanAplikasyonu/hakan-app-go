package repository

import (
	"context"
	"net/http"

	"github.com/google/uuid"
)

// WrittenHook hears about an invoice whose content a save has just written
// (a new invoice, or new content from a higher-priority source). It is called
// inside the write transaction and must only schedule work: anything that
// reads the invoice belongs after the commit (dbtx.AfterCommit). #1167: every
// ingestion path (UBL, e-Fatura pull, Excel, sources, change requests) goes
// through SaveInvoiceGuarded, so this is where account code suggestions start.
type WrittenHook func(ctx context.Context, taxpayerID int64, invoiceUUID uuid.UUID)

type writtenKey struct{}

// WithWrittenHook returns a child context whose invoice saves call hook.
func WithWrittenHook(ctx context.Context, hook WrittenHook) context.Context {
	if hook == nil {
		return ctx
	}
	return context.WithValue(ctx, writtenKey{}, hook)
}

// WrittenMiddleware puts hook on every request's context.
func WrittenMiddleware(hook WrittenHook) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if hook == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithWrittenHook(r.Context(), hook)))
		})
	}
}

// WrittenHookFrom is the hook on ctx, if any.
func WrittenHookFrom(ctx context.Context) (WrittenHook, bool) {
	hook, ok := ctx.Value(writtenKey{}).(WrittenHook)
	return hook, ok
}

func notifyWritten(ctx context.Context, taxpayerID int64, invoiceUUID uuid.UUID) {
	if hook, ok := WrittenHookFrom(ctx); ok && invoiceUUID != uuid.Nil {
		hook(ctx, taxpayerID, invoiceUUID)
	}
}
