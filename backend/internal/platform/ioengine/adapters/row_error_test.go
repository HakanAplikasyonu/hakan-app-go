package adapters

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/ioengine"
)

// A failed insert shows "already exists" for a unique conflict and a fixed
// text otherwise, never the database error.
func TestRowSaveError(t *testing.T) {
	t.Parallel()
	dup := fmt.Errorf("create user: %w", &pgconn.PgError{Code: "23505", Message: `duplicate key value violates unique constraint "users_email_key"`})
	if got := rowSaveError(context.Background(), dup); got != ioengine.RowAlreadyExists {
		t.Fatalf("unique conflict: %q", got)
	}
	other := errors.New(`ERROR: column "x" does not exist (SQLSTATE 42703)`)
	if got := rowSaveError(context.Background(), other); got != ioengine.RowSaveFailed {
		t.Fatalf("other error: %q", got)
	}
}
