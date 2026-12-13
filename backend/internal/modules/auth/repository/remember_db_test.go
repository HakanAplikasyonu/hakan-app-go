package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/auth/model"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/auth/repository"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/auth/usecase"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/jwt"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/testdb"
)

// "Beni hatırla" (#1167): the remember flag is stored with the refresh token
// and every rotation of the session keeps it and its longer lifetime.
func TestRefreshRotationKeepsRememberDB(t *testing.T) {
	d := testdb.Open(t)
	ctx := context.Background()
	repo := repository.NewPostgres(d.Pool, db.New(d.Pool))
	tokens, err := jwt.NewManager("test-secret-key-32-bytes-minimum!", 15*time.Minute, 168*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	tokens.SetRefreshRememberTTL(720 * time.Hour)
	uc := usecase.New(repo, tokens)

	for _, remember := range []bool{true, false} {
		userID := d.User(t)
		user, err := repo.FindUserByID(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		first, err := uc.IssueSessionForUser(ctx, user.UUID, model.SessionMeta{Remember: remember}, "passkey")
		if err != nil {
			t.Fatalf("issue (remember=%v): %v", remember, err)
		}
		rotated, err := uc.Refresh(ctx, first.RefreshToken, model.SessionMeta{})
		if err != nil {
			t.Fatalf("refresh (remember=%v): %v", remember, err)
		}
		again, err := uc.Refresh(ctx, rotated.RefreshToken, model.SessionMeta{})
		if err != nil {
			t.Fatalf("second refresh (remember=%v): %v", remember, err)
		}

		want := 168 * time.Hour
		if remember {
			want = 720 * time.Hour
		}
		for i, tok := range []model.Tokens{first, rotated, again} {
			if left := time.Until(tok.RefreshExpiresAt); left < want-time.Hour || left > want+time.Minute {
				t.Fatalf("remember=%v token %d: refresh lifetime %v, want about %v", remember, i, left, want)
			}
		}

		rows, err := d.Pool.Query(ctx, `SELECT remember, expires_at FROM refresh_tokens WHERE user_id = $1`, userID)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for rows.Next() {
			var got bool
			var exp time.Time
			if err := rows.Scan(&got, &exp); err != nil {
				t.Fatal(err)
			}
			if got != remember {
				t.Fatalf("stored remember = %v, want %v", got, remember)
			}
			n++
		}
		rows.Close()
		if n != 3 {
			t.Fatalf("remember=%v: %d refresh rows, want 3", remember, n)
		}
	}
}
