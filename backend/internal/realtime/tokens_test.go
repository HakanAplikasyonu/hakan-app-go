package realtime_test

import (
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/config"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/realtime"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestConnectionTokenShape(t *testing.T) {
	t.Parallel()
	issuer, err := realtime.NewTokenIssuer(config.CentrifugoConfig{
		Enabled: true, TokenHMAC: "unit-test-hmac-secret", TokenTTL: time.Hour,
		WSURL: "ws://127.0.0.1:8000/connection/websocket",
	})
	if err != nil || issuer == nil {
		t.Fatalf("issuer: %v", err)
	}
	uid := uuid.New().String()
	token, exp, err := issuer.ConnectionToken(uid)
	if err != nil {
		t.Fatal(err)
	}
	if token == "" || exp.IsZero() {
		t.Fatal("empty token")
	}
	if issuer.WSURL() == "" {
		t.Fatal("empty ws url")
	}
	parsed, err := jwt.Parse(token, func(token *jwt.Token) (any, error) {
		return []byte("unit-test-hmac-secret"), nil
	})
	if err != nil || !parsed.Valid {
		t.Fatalf("parse: %v", err)
	}
	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		t.Fatal("claims type")
	}
	if claims["sub"] != uid {
		t.Fatalf("sub = %v want %s", claims["sub"], uid)
	}
}

func TestDisabledIssuer(t *testing.T) {
	t.Parallel()
	issuer, err := realtime.NewTokenIssuer(config.CentrifugoConfig{Enabled: false})
	if err != nil {
		t.Fatal(err)
	}
	if issuer != nil {
		t.Fatal("expected nil issuer when disabled")
	}
}

func TestAnonymousTokens(t *testing.T) {
	t.Parallel()
	issuer, err := realtime.NewTokenIssuer(config.CentrifugoConfig{Enabled: true, TokenHMAC: "unit-test-hmac-secret"})
	if err != nil {
		t.Fatal(err)
	}
	exp := time.Now().Add(2 * time.Minute)
	conn, err := issuer.AnonymousConnectionToken(exp)
	if err != nil {
		t.Fatal(err)
	}
	sub, err := issuer.AnonymousSubscriptionToken(realtime.QRLoginChannel("abc"), exp)
	if err != nil {
		t.Fatal(err)
	}
	for name, raw := range map[string]string{"conn": conn, "sub": sub} {
		parsed, err := jwt.Parse(raw, func(*jwt.Token) (any, error) { return []byte("unit-test-hmac-secret"), nil })
		if err != nil || !parsed.Valid {
			t.Fatalf("%s parse: %v", name, err)
		}
		claims, _ := parsed.Claims.(jwt.MapClaims)
		if claims["sub"] != "" {
			t.Fatalf("%s sub = %v, want anonymous", name, claims["sub"])
		}
		if int64(claims["exp"].(float64)) != exp.Unix() {
			t.Fatalf("%s exp mismatch", name)
		}
		if name == "sub" && claims["channel"] != "qrlogin:abc" {
			t.Fatalf("channel = %v", claims["channel"])
		}
	}
	if _, err := issuer.AnonymousSubscriptionToken("", exp); err == nil {
		t.Fatal("empty channel must fail")
	}
}

// Subscription tokens stay short-lived even with a long connection TTL, so a
// refresh (which re-checks the channel permission) happens within minutes.
func TestSubscriptionTokenIsShortLived(t *testing.T) {
	t.Parallel()
	issuer, err := realtime.NewTokenIssuer(config.CentrifugoConfig{
		Enabled: true, TokenHMAC: "unit-test-hmac-secret", TokenTTL: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	uid := uuid.New().String()
	before := time.Now()
	_, connExp, err := issuer.ConnectionToken(uid)
	if err != nil {
		t.Fatal(err)
	}
	if connExp.Sub(before) < 59*time.Minute {
		t.Fatalf("connection token ttl changed: %v", connExp.Sub(before))
	}
	_, subExp, err := issuer.SubscriptionToken(uid, "org:"+uuid.New().String())
	if err != nil {
		t.Fatal(err)
	}
	if d := subExp.Sub(before); d > realtime.MaxSubscriptionTTL+time.Second || d < realtime.MaxSubscriptionTTL-time.Minute {
		t.Fatalf("subscription token ttl = %v, want about %v", d, realtime.MaxSubscriptionTTL)
	}

	// A configured TTL below the cap is kept.
	short, err := realtime.NewTokenIssuer(config.CentrifugoConfig{
		Enabled: true, TokenHMAC: "unit-test-hmac-secret", TokenTTL: time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, subExp, err = short.SubscriptionToken(uid, "user:"+uid)
	if err != nil {
		t.Fatal(err)
	}
	if d := subExp.Sub(before); d > time.Minute+time.Second {
		t.Fatalf("short ttl not kept: %v", d)
	}
}
