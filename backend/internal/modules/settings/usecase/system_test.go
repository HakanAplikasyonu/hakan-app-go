package usecase

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/config"
)

// A failed check shows a fixed text, never the driver error (host, port).
func TestSystemServiceHidesCheckErrors(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1, DialTimeout: time.Second})
	defer func() { _ = rdb.Close() }()
	svc := NewSystemService(config.Config{}, nil, rdb, nil, nil)
	h := svc.GetInfo(context.Background()).Services.Redis
	if h.Status != "down" || h.Message != ServiceDownMessage || strings.Contains(h.Message, "127.0.0.1") {
		t.Fatalf("redis health %+v", h)
	}
}

func TestSystemService_GetInfo(t *testing.T) {
	cfg := config.Config{
		App: config.AppConfig{
			Name: "app-test",
			Env:  "test",
		},
		Log: config.LogConfig{
			Level: "info",
		},
	}

	svc := NewSystemService(cfg, nil, nil, nil, nil)
	info := svc.GetInfo(context.Background())

	if info.Environment.AppName != "app-test" {
		t.Errorf("expected app_name 'app-test', got %s", info.Environment.AppName)
	}
	if info.Runtime.GoVersion == "" {
		t.Errorf("expected GoVersion to be set")
	}
	if info.Runtime.NumCPU <= 0 {
		t.Errorf("expected NumCPU > 0")
	}
	if info.Services.Database.Status != "disabled" {
		t.Errorf("expected Database.Status 'disabled' without db, got %s", info.Services.Database.Status)
	}
}
