package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

// Undo in the review queue: accept / correct / reject are undone and the
// suggestion waits again; the applied value goes back; auto acceptances and
// pending suggestions cannot be reopened; a newer pending suggestion for the
// same target wins.
func TestReopenPutsDecisionBackInQueue(t *testing.T) {
	svc, st, ap := setup()
	ctx := context.Background()
	pendingCount := func() int {
		rows, _, _ := st.List(ctx, Filter{OrganizationID: 1, Status: "pending"})
		return len(rows)
	}

	s, err := svc.Submit(ctx, sub, input("0.80", "760.01"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Reopen(ctx, sub, s.UUID, 5, "geri al"); !errors.Is(err, ErrState) {
		t.Fatalf("reopen pending: %v", err)
	}
	if _, err := svc.Accept(ctx, sub, s.UUID, 5, ""); err != nil || ap.values[10] != "760.01" {
		t.Fatalf("accept: %v %s", err, ap.values[10])
	}
	if _, err := svc.Reopen(ctx, sub, s.UUID, 5, " "); !errors.Is(err, ErrInvalid) {
		t.Fatalf("reopen without reason: %v", err)
	}
	r, err := svc.Reopen(ctx, sub, s.UUID, 5, "geri al")
	if err != nil || r.Status != StatusPending || ap.values[10] != "770.01" || r.DecidedBy != nil || r.DecidedAt != nil ||
		r.RuleCandidate || len(r.AppliedValue) != 0 {
		t.Fatalf("reopen accepted: %+v %v value %s", r, err, ap.values[10])
	}
	if pendingCount() != 1 {
		t.Fatalf("queue after reopen = %d", pendingCount())
	}
	_, log, _ := st.Get(ctx, sub, s.UUID)
	if len(log) != 2 || log[1].Action != ActionRevert || log[1].Reason != "geri al" {
		t.Fatalf("log = %+v", log)
	}

	// Corrected → reopened → the original value; rejected → reopened.
	if _, err := svc.Correct(ctx, sub, s.UUID, 5, json.RawMessage(`"770.99"`), "düzelt"); err != nil || ap.values[10] != "770.99" {
		t.Fatalf("correct: %v %s", err, ap.values[10])
	}
	if r, err := svc.Reopen(ctx, sub, s.UUID, 5, "geri al"); err != nil || r.Status != StatusPending || ap.values[10] != "770.01" {
		t.Fatalf("reopen corrected: %+v %v %s", r, err, ap.values[10])
	}
	if _, err := svc.Reject(ctx, sub, s.UUID, 5, "yanlış"); err != nil {
		t.Fatal(err)
	}
	if r, err := svc.Reopen(ctx, sub, s.UUID, 5, "geri al"); err != nil || r.Status != StatusPending || ap.values[10] != "770.01" {
		t.Fatalf("reopen rejected: %+v %v", r, err)
	}

	// A newer suggestion for the same field is pending: the old one stays closed.
	if _, err := svc.Reject(ctx, sub, s.UUID, 5, "yanlış"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Submit(ctx, sub, input("0.70", "761.01")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Reopen(ctx, sub, s.UUID, 5, "geri al"); !errors.Is(err, ErrState) {
		t.Fatalf("reopen under a newer pending: %v", err)
	}
	if pendingCount() != 1 {
		t.Fatalf("queue = %d", pendingCount())
	}

	// Auto acceptances are undone with Revert, not reopened.
	id := int64(11)
	in := input("0.99", "760.02")
	in.TargetID = &id
	auto, err := svc.Submit(ctx, sub, in)
	if err != nil || auto.Status != StatusAutoAccepted {
		t.Fatalf("auto: %+v %v", auto, err)
	}
	if _, err := svc.Reopen(ctx, sub, auto.UUID, 5, "geri al"); !errors.Is(err, ErrState) {
		t.Fatalf("reopen auto: %v", err)
	}
}
