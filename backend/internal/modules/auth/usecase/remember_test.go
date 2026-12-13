package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/auth/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/jwt"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/password"
	"github.com/google/uuid"
)

// rememberRepo records the refresh tokens issued and serves one stored
// session for rotation.
type rememberRepo struct {
	*memRepo
	saved   []model.SessionMeta
	expires []time.Time
	session model.RefreshSession
}

func (r *rememberRepo) SaveRefresh(_ context.Context, _ int64, _ string, exp time.Time, meta model.SessionMeta) (uuid.UUID, error) {
	r.saved = append(r.saved, meta)
	r.expires = append(r.expires, exp)
	return uuid.New(), nil
}

func (r *rememberRepo) GetRefreshSession(context.Context, string) (model.RefreshSession, error) {
	return r.session, nil
}

func rememberUseCase(t *testing.T) (*AuthUseCase, *rememberRepo, model.User, time.Time) {
	t.Helper()
	repo := &rememberRepo{memRepo: newMemRepo()}
	hash, err := password.Hash("Password1!")
	if err != nil {
		t.Fatal(err)
	}
	user, err := repo.CreateUser(context.Background(), model.User{
		Email: "remember@example.test", PasswordHash: hash, Status: "active",
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := jwt.NewManager("test-secret-key-32-bytes-minimum!", 15*time.Minute, 168*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	tokens.SetRefreshRememberTTL(720 * time.Hour)
	uc := New(repo, tokens)
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	uc.now = func() time.Time { return now }
	return uc, repo, user, now
}

func TestLoginRememberGetsLongerRefreshLifetime(t *testing.T) {
	uc, repo, _, now := rememberUseCase(t)
	ctx := context.Background()

	plain, err := uc.Login(ctx, "remember@example.test", "Password1!", "", model.SessionMeta{})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if want := now.Add(168 * time.Hour); !plain.RefreshExpiresAt.Equal(want) {
		t.Fatalf("not remembered: refresh expires %v, want %v", plain.RefreshExpiresAt, want)
	}
	remembered, err := uc.Login(ctx, "remember@example.test", "Password1!", "", model.SessionMeta{Remember: true})
	if err != nil {
		t.Fatalf("login remember: %v", err)
	}
	if want := now.Add(720 * time.Hour); !remembered.RefreshExpiresAt.Equal(want) {
		t.Fatalf("remembered: refresh expires %v, want %v", remembered.RefreshExpiresAt, want)
	}
	if len(repo.saved) != 2 || repo.saved[0].Remember || !repo.saved[1].Remember {
		t.Fatalf("stored remember flags = %+v", repo.saved)
	}
}

func TestRefreshRotationKeepsRememberLifetime(t *testing.T) {
	for _, remember := range []bool{true, false} {
		uc, repo, user, now := rememberUseCase(t)
		repo.session = model.RefreshSession{UserID: user.ID, SessionUUID: uuid.New(), Remember: remember}
		// The refresh request itself never carries the flag: the session's wins.
		out, err := uc.Refresh(context.Background(), "raw", model.SessionMeta{Remember: !remember})
		if err != nil {
			t.Fatalf("refresh (remember=%v): %v", remember, err)
		}
		want := now.Add(168 * time.Hour)
		if remember {
			want = now.Add(720 * time.Hour)
		}
		if !out.RefreshExpiresAt.Equal(want) {
			t.Fatalf("remember=%v: rotated token expires %v, want %v", remember, out.RefreshExpiresAt, want)
		}
		if len(repo.saved) != 1 || repo.saved[0].Remember != remember || repo.saved[0].SessionUUID != repo.session.SessionUUID {
			t.Fatalf("remember=%v: rotated token meta = %+v", remember, repo.saved)
		}
	}
}
