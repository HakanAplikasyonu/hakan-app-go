package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/google/uuid"
)

type revokeCall struct{ user, org uuid.UUID }

type fakeRevoker struct {
	calls []revokeCall
	err   error
}

func (f *fakeRevoker) RevokeOrganizationAccess(_ context.Context, userUUID, orgUUID uuid.UUID) error {
	f.calls = append(f.calls, revokeCall{userUUID, orgUUID})
	return f.err
}

// A removed member loses the live office channel subscription at once;
// a refused removal leaves it alone.
func TestRemoveMemberRevokesRealtimeSubscription(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	f := newFakeRepo(now)
	org := f.addOrg("acme", "active", now.Add(-time.Hour), nil)
	ownerUUID, memberUUID := uuid.New(), uuid.New()
	f.users[10] = db.User{ID: 10, Uuid: ownerUUID, Email: "owner@example.test", Status: "active"}
	f.users[11] = db.User{ID: 11, Uuid: memberUUID, Email: "member@example.test", Status: "active"}
	f.addMembership(org.ID, 10, "owner")
	f.addMembership(org.ID, 11, "member")
	svc := New(f, nil)
	rv := &fakeRevoker{}
	svc.SetRealtimeRevoker(rv)

	// The last owner cannot be removed: nothing is revoked.
	if err := svc.RemoveMember(context.Background(), org.Uuid, ownerUUID, "owner"); !errors.Is(err, ErrLastOrganizationOwner) {
		t.Fatalf("remove last owner err = %v", err)
	}
	if len(rv.calls) != 0 {
		t.Fatalf("refused removal revoked: %v", rv.calls)
	}

	// A realtime failure does not undo or fail the removal.
	rv.err = errors.New("centrifugo down")
	if err := svc.RemoveMember(context.Background(), org.Uuid, memberUUID, "owner"); err != nil {
		t.Fatalf("remove member: %v", err)
	}
	if len(rv.calls) != 1 || rv.calls[0] != (revokeCall{memberUUID, org.Uuid}) {
		t.Fatalf("revoke calls = %v", rv.calls)
	}
	if _, ok := f.memberships[org.ID][11]; ok {
		t.Fatal("membership still present")
	}
}
