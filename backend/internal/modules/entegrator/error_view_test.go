package entegrator

import (
	"strings"
	"testing"
)

// The stored error is the raw failure (integrator body, transport or
// database text); the office view carries only the fixed text of its kind.
func TestErrorViewNeverShowsRawText(t *testing.T) {
	t.Parallel()
	const raw = "<soap:Fault>user ofis not allowed from 10.0.0.5; ERROR: relation x (SQLSTATE 42P01)</soap:Fault>"
	for _, tc := range []struct {
		stored     string
		ipFiltered bool
		kind, code string
	}{
		{`{"kind":"auth","code":"E-401","message":"` + raw + `"}`, false, "auth", "E-401"},
		{`{"kind":"permission","message":"` + raw + `"}`, true, "permission", ""},
		{`{"message":"` + raw + `"}`, false, "", ""},
		{`{"error":"` + raw + `"}`, false, "", ""},
		{`{"kind":"transport","code":"` + raw + `","message":"x"}`, false, "transport", ""},
	} {
		v := errorView([]byte(tc.stored), tc.ipFiltered)
		if v == nil {
			t.Fatalf("%s: no view", tc.stored)
		}
		if v.Message != FailureText(tc.kind, tc.ipFiltered) || v.Kind != tc.kind || v.Code != tc.code {
			t.Errorf("%s: view %+v", tc.stored, v)
		}
		for _, leak := range []string{"soap", "10.0.0.5", "SQLSTATE", "ofis"} {
			if strings.Contains(v.Message+v.Code, leak) {
				t.Errorf("%s: view leaks %q: %+v", tc.stored, leak, v)
			}
		}
	}
	if errorView([]byte(`{}`), false) != nil || errorView([]byte(`not json`), false) != nil {
		t.Error("an empty or unreadable error must give no view")
	}
}
