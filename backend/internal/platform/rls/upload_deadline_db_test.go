package rls_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/authctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/orgctx"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/rls"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/uploadbody"
)

// TestMiddlewareLetsUploadsExtendTheDeadline (#780): the buffered answer must
// not hide the connection from uploadbody.Extend. A body that arrives slower
// than the server's general read timeout is read to the end.
func TestMiddlewareLetsUploadsExtendTheDeadline(t *testing.T) {
	f := setup(t)
	mw := rls.Middleware(f.d.Pool, nil, nil)
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uploadbody.Extend(w)
		b, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(uploadbody.Status(err))
			return
		}
		_, _ = w.Write(b)
	}))
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := authctx.WithPrincipal(r.Context(), authctx.Principal{UserInternal: f.ownerA})
		h.ServeHTTP(w, r.WithContext(orgctx.WithScope(ctx, orgctx.Scope{ID: f.orgA})))
	}))
	srv.Config.ReadTimeout = 500 * time.Millisecond
	srv.Config.WriteTimeout = 500 * time.Millisecond
	srv.Start()
	defer srv.Close()

	body, send := io.Pipe()
	go func() {
		_, _ = io.WriteString(send, "first half, ")
		time.Sleep(1200 * time.Millisecond)
		_, _ = io.WriteString(send, "second half")
		_ = send.Close()
	}()
	res, err := http.Post(srv.URL, "application/octet-stream", body)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	got, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK || string(got) != "first half, second half" {
		t.Fatalf("slow upload: %d %q", res.StatusCode, got)
	}
}
