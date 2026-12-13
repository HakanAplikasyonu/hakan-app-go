package realtime

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/config"
	"github.com/google/uuid"
)

func TestUnsubscribe(t *testing.T) {
	var got map[string]any
	answer := `{"result":{}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "apikey test-key" || r.URL.Path != "/api" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		got = nil
		_ = json.Unmarshal(raw, &got)
		_, _ = io.WriteString(w, answer)
	}))
	defer srv.Close()
	c := NewCentrifugoClient(config.CentrifugoConfig{Enabled: true, APIURL: srv.URL, APIKey: "test-key"})

	user := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	org := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	if err := c.RevokeOrganizationAccess(context.Background(), user, org); err != nil {
		t.Fatal(err)
	}
	params, _ := got["params"].(map[string]any)
	if got["method"] != "unsubscribe" || params["user"] != user.String() || params["channel"] != "org:"+org.String() {
		t.Fatalf("request: %v", got)
	}

	// Centrifugo answers an API error with 200 and an error object.
	answer = `{"error":{"code":102,"message":"unknown channel"}}`
	if err := c.Unsubscribe(context.Background(), "u", "org:x"); err == nil {
		t.Fatal("an API error must fail")
	}
	if err := c.Unsubscribe(context.Background(), "", "org:x"); err == nil {
		t.Fatal("an empty user must fail")
	}
	var disabled *CentrifugoClient
	if err := disabled.RevokeOrganizationAccess(context.Background(), user, org); err != nil {
		t.Fatalf("disabled client: %v", err)
	}
}

func TestActiveChannels(t *testing.T) {
	var got map[string]any
	answer := `{"result":{"channels":{"agent:11111111-1111-4111-8111-111111111111":{"num_clients":1},"agent:22222222-2222-4222-8222-222222222222":{"num_clients":2}}}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "apikey test-key" || r.URL.Path != "/api" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &got)
		_, _ = io.WriteString(w, answer)
	}))
	defer srv.Close()
	c := NewCentrifugoClient(config.CentrifugoConfig{Enabled: true, APIURL: srv.URL, APIKey: "test-key"})

	channels, err := c.ActiveChannels(context.Background(), "agent:*")
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(channels)
	want := []string{"agent:11111111-1111-4111-8111-111111111111", "agent:22222222-2222-4222-8222-222222222222"}
	if !slices.Equal(channels, want) {
		t.Fatalf("channels: %v", channels)
	}
	if got["method"] != "channels" || got["params"].(map[string]any)["pattern"] != "agent:*" {
		t.Fatalf("request: %v", got)
	}

	// Centrifugo answers an API error with 200 and an error object.
	answer = `{"error":{"code":108,"message":"not available"}}`
	if _, err := c.ActiveChannels(context.Background(), "agent:*"); err == nil {
		t.Fatal("an API error must fail")
	}
	answer = `{"result":{}}`
	if channels, err := c.ActiveChannels(context.Background(), "agent:*"); err != nil || len(channels) != 0 {
		t.Fatalf("no channels: %v %v", channels, err)
	}

	var disabled *CentrifugoClient
	if _, err := disabled.ActiveChannels(context.Background(), "agent:*"); err == nil {
		t.Fatal("a disabled client must fail, not report everyone gone")
	}
}
