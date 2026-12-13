package easytrade

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
)

// A run's stored error is the raw failure; the API shows only the fixed
// text of its kind (rows from before the codes get the generic text).
func TestRunViewNeverShowsRawError(t *testing.T) {
	t.Parallel()
	const raw = "dial tcp 10.0.0.5:443: connection refused; <html>upstream</html>; SQLSTATE 23505"
	for _, tc := range []struct {
		err  error
		code string
	}{
		{&NetError{Host: "pro.easytradetr.com", Kind: ErrUnreachable, Cause: raw}, "unreachable"},
		{&NetError{Host: "pro.easytradetr.com", Kind: ErrTimeout, Cause: raw}, "timeout"},
		{&HTTPError{Method: "GET", Path: "/x", Status: 500, Message: raw}, "upstream"},
		{fmt.Errorf("window: %w", ErrLicense), "license"},
		{fmt.Errorf("%s: %w", raw, ErrAuth), "auth"},
		{ErrNoBranch, "no_branch"},
		{errAllFailed, "all_failed"},
		{context.DeadlineExceeded, "timeout"},
		{fmt.Errorf("%s", raw), "failed"},
	} {
		stored := errJSON(tc.err)
		if !strings.Contains(string(stored), `"code":"`+tc.code+`"`) {
			t.Errorf("%v: stored %s, want code %s", tc.err, stored, tc.code)
		}
		v := runView(db.SyncRun{Error: stored})
		if v.Error != runErrorText(tc.code) {
			t.Errorf("%v: view %q", tc.err, v.Error)
		}
		for _, leak := range []string{"10.0.0.5", "html", "SQLSTATE", "dial"} {
			if strings.Contains(v.Error, leak) {
				t.Errorf("%v: view leaks %q", tc.err, leak)
			}
		}
	}
	if v := runView(db.SyncRun{Error: []byte(`{"message":"` + raw + `"}`)}); v.Error != runErrorText("") {
		t.Errorf("legacy row: %q", v.Error)
	}
	if v := runView(db.SyncRun{}); v.Error != "" {
		t.Errorf("no error: %q", v.Error)
	}
}
