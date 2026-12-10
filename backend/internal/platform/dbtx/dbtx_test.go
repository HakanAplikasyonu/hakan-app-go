package dbtx

import (
	"context"
	"testing"
)

func TestAfterCommitWithoutHooksReportsFalse(t *testing.T) {
	if AfterCommit(context.Background(), func(context.Context) {}) {
		t.Fatal("no hook list: AfterCommit must report false")
	}
}

func TestCommitHooksRunOnceInOrder(t *testing.T) {
	ctx, hooks := WithCommitHooks(context.Background())
	var got []int
	for i := 1; i <= 3; i++ {
		if !AfterCommit(ctx, func(context.Context) { got = append(got, i) }) {
			t.Fatal("AfterCommit refused with a hook list")
		}
	}
	hooks.Run(context.Background())
	hooks.Run(context.Background())
	if len(got) != 3 || got[0] != 1 || got[2] != 3 {
		t.Fatalf("hooks ran %v, want [1 2 3] once", got)
	}
	var nilHooks *CommitHooks
	nilHooks.Run(context.Background()) // must not panic
}

func TestAfterCommitBatchFlushesOncePerKey(t *testing.T) {
	type key struct{ n int }
	if AfterCommitBatch(context.Background(), key{1}, 1, func(context.Context, []int) {}) {
		t.Fatal("no hook list: AfterCommitBatch must report false")
	}
	ctx, hooks := WithCommitHooks(context.Background())
	got := map[int][][]int{}
	flush := func(k int) func(context.Context, []int) {
		return func(_ context.Context, items []int) { got[k] = append(got[k], items) }
	}
	for i := 1; i <= 3; i++ {
		AfterCommitBatch(ctx, key{1}, i, flush(1))
	}
	AfterCommitBatch(ctx, key{2}, 9, flush(2))
	hooks.Run(context.Background())
	hooks.Run(context.Background())
	if len(got[1]) != 1 || len(got[1][0]) != 3 || got[1][0][2] != 3 {
		t.Fatalf("key 1 flushed %v, want one batch [1 2 3]", got[1])
	}
	if len(got[2]) != 1 || got[2][0][0] != 9 {
		t.Fatalf("key 2 flushed %v, want one batch [9]", got[2])
	}
}
