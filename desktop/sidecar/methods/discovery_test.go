package methods

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/helper"
	"github.com/HakanAplikasyonu/hakan-app-go/desktop/sidecar/rpc"
)

// Ekran tanıtma hataları arayüze sade Türkçe ve kodla gider; teknik neden
// (CDP / tarayıcı iletisi) metne girmez.
func TestDiscErrPlainTurkish(t *testing.T) {
	cases := []struct {
		err  error
		code string
	}{
		{helper.ErrBusy, "HELPER_BUSY"},
		{helper.ErrNotLuca, "NOT_LUCA"},
		{helper.ErrPreviewStale, "PREVIEW_STALE"},
		{helper.ErrUnknownStep, "UNKNOWN_STEP"},
		{errors.Join(helper.ErrScreenUnreadable, errors.New("cdp: -32000 Cannot find context")), "SCREEN_UNREADABLE"},
		{errors.New("websocket: close 1006 (abnormal closure)"), "DISCOVERY_FAILED"},
		{context.DeadlineExceeded, "DISCOVERY_FAILED"},
	}
	for _, c := range cases {
		var re *rpc.Error
		if !errors.As(discErr(c.err), &re) {
			t.Fatalf("%v: rpc hatası değil", c.err)
		}
		if re.Code != c.code {
			t.Fatalf("%v: kod = %s", c.err, re.Code)
		}
		for _, bad := range []string{"cdp", "32000", "websocket", "1006", "deadline", "context"} {
			if strings.Contains(re.Message, bad) {
				t.Fatalf("%v: metinde teknik ayrıntı: %q", c.err, re.Message)
			}
		}
		if re.Message == "" {
			t.Fatalf("%v: boş metin", c.err)
		}
	}
}

// helper.cancel_task: görev yokken NO_TASK; helper.discovery_preview tanıtma
// kapalıyken DISCOVERY_OFF.
func TestCancelTaskAndPreviewMethods(t *testing.T) {
	m, err := helper.DefaultLucaMap()
	if err != nil {
		t.Fatal(err)
	}
	r := helper.NewRunner(helper.New(m, helper.Options{}, nil), helper.TaskClient{}, nil, func() string { return "" }, t.TempDir(), nil)
	var out bytes.Buffer
	srv := rpc.NewServer(&out)
	RegisterHelper(srv, r)
	in := strings.NewReader(`{"id":1,"method":"helper.cancel_task"}` + "\n" + `{"id":2,"method":"helper.discovery_preview","params":{"step":"home"}}` + "\n")
	if err := srv.Serve(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, `"NO_TASK"`) || !strings.Contains(got, `"DISCOVERY_OFF"`) {
		t.Fatalf("yanıtlar = %s", got)
	}
}
