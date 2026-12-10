package repository

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

func TestWrittenHookReachesSavesThroughTheContext(t *testing.T) {
	var got []uuid.UUID
	hook := WrittenHook(func(_ context.Context, tp int64, id uuid.UUID) {
		if tp != 4 {
			t.Errorf("taxpayer %d", tp)
		}
		got = append(got, id)
	})
	notifyWritten(context.Background(), 4, uuid.New()) // no hook: nothing
	id := uuid.New()
	var seen context.Context
	WrittenMiddleware(hook)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = r.Context()
	})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	notifyWritten(seen, 4, id)
	notifyWritten(seen, 4, uuid.Nil) // no invoice: nothing
	if len(got) != 1 || got[0] != id {
		t.Fatalf("hook saw %v, want [%v]", got, id)
	}
	if WithWrittenHook(context.Background(), nil) != context.Background() {
		t.Fatal("a nil hook must leave the context as it is")
	}
}
