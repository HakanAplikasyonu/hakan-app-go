package helper

// Kodun HAKAN'da sorulması ve gizli çalışma. Sahte Luca, uydurma değerler.

import (
	"errors"
	"strings"
	"testing"
)

// Kod penceresiz yazılır: yanlışsa yeni resim gelir, doğruysa giriş sürer ve
// Luca açılır. Parola bir kez yazılır.
func TestGirisKoduHakandaYazilir(t *testing.T) {
	fl := newFakeLuca(t)
	fl.wantLogin, fl.codePage, fl.sso, fl.wantCode = "s1", true, true, "a7k2"
	events := make(chan Event, 64)
	h := newTestHelper(t, fl, events)
	h.Map.Session.Login.Captcha = ""
	r, _ := newTestRunner(t, h, &fakeAPI{}, events)
	if err := h.SetCredentials(Credentials{User: "ali", Password: "s1"}); err != nil {
		t.Fatal(err)
	}
	ctx := testCtx(t)
	if _, err := h.LoginCode(ctx); !errors.Is(err, ErrNoCode) {
		t.Fatalf("pencere kapalıyken kod yok: %v", err)
	}
	if err := r.ReopenLuca(ctx); err != nil {
		t.Fatal(err)
	}
	bekle(t, h, "kod istenmeli", func(s State) bool { return s.Waiting == "login_code" })
	ask, err := h.LoginCode(ctx)
	if err != nil || ask.Kind != "picture" || !strings.HasPrefix(ask.Image, "data:image/png;base64,") {
		t.Fatalf("%.80v %v", ask, err)
	}
	for _, bad := range []string{"", "  ", "a b", "<script>", strings.Repeat("a", 17)} {
		if _, err := h.AnswerLoginCode(ctx, ask.ID, bad); !errors.Is(err, ErrCodeInvalid) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	next, err := h.NewLoginCode(ctx)
	if err != nil || next.ID == ask.ID {
		t.Fatalf("yeni resim gelmeli: %v", err)
	}
	// Eski resme yazılan kod Luca'ya gitmez.
	if _, err := h.AnswerLoginCode(ctx, ask.ID, "a7k2"); !errors.Is(err, ErrCodeStale) {
		t.Fatal(err)
	}
	res, err := h.AnswerLoginCode(ctx, next.ID, "yanlis")
	if err != nil || res.Result != CodeWrong || res.Next == nil || res.Next.ID == next.ID {
		t.Fatalf("%v %v", res.Result, err)
	}
	if res, err = h.AnswerLoginCode(ctx, res.Next.ID, "a7k2"); err != nil || res.Result != CodeAccepted {
		t.Fatalf("%v %v", res.Result, err)
	}
	bekle(t, h, "oturum görülmeli", func(s State) bool { return s.SignedIn && s.Waiting == "" })
	fl.mu.Lock()
	defer fl.mu.Unlock()
	if len(fl.passwords) != 1 || strings.Join(fl.twoFactorCodes, ",") != "yanlis,a7k2" {
		t.Fatalf("parola %d kez, kodlar %v", len(fl.passwords), fl.twoFactorCodes)
	}
}
