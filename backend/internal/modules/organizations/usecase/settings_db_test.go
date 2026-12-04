package usecase_test

import (
	"context"
	"encoding/json"
	"reflect"
	"sync"
	"testing"

	orgmodel "github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/organizations/model"
)

// Two people save different office settings at the same time: both stay.
// Replacing the whole object put back whatever the other had changed.
func TestMergeSettingsKeepsOtherKeys(t *testing.T) {
	e := newRoleEnv(t)
	ctx := context.Background()
	org := e.d.Organization(t)
	_, id, _ := e.uuids(t, org, e.d.User(t))

	patch := func(body string, merge bool) map[string]any {
		t.Helper()
		out, err := e.svc.PatchOrganization(ctx, id, orgmodel.PatchOrganizationInput{Settings: []byte(body), MergeSettings: merge})
		if err != nil {
			t.Error(err)
			return nil
		}
		var got map[string]any
		if err := json.Unmarshal(out.Settings, &got); err != nil {
			t.Error(err)
		}
		return got
	}
	want := func(got, want map[string]any) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("settings = %v, want %v", got, want)
		}
	}

	want(patch(`{"a":true,"list":["x"]}`, false), map[string]any{"a": true, "list": []any{"x"}})
	want(patch(`{"a":false}`, true), map[string]any{"a": false, "list": []any{"x"}})
	want(patch(`{"list":[],"b":{"in":null}}`, true), map[string]any{"a": false, "list": []any{}, "b": map[string]any{"in": nil}})
	want(patch(`{"list":null,"never":null}`, true), map[string]any{"a": false, "b": map[string]any{"in": nil}})
	want(patch(`{"a":null,"b":null}`, true), map[string]any{})
	want(patch(`{"z":1}`, false), map[string]any{"z": float64(1)})

	// A name change alone leaves the settings.
	name := "Yeni ad"
	out, err := e.svc.PatchOrganization(ctx, id, orgmodel.PatchOrganizationInput{Name: &name})
	if err != nil || out.Name != name || string(out.Settings) != `{"z": 1}` {
		t.Fatalf("rename: %s %s %v", out.Name, out.Settings, err)
	}

	var wg sync.WaitGroup
	for _, body := range []string{`{"k1":1}`, `{"k2":1}`, `{"k3":1}`, `{"k4":1}`, `{"k5":1}`, `{"k6":1}`} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			patch(body, true)
		}()
	}
	wg.Wait()
	if got := patch(`{}`, true); len(got) != 7 {
		t.Fatalf("lost a concurrent change: %v", got)
	}
}
