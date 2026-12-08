package agenttasks

import (
	"reflect"
	"testing"
)

func TestSummarizeKinds(t *testing.T) {
	three := int32(3)
	files := []FileView{
		{Kind: FileBank, Entries: 27, Status: FileOK},
		{Kind: FileZ, Entries: 5, Status: FileFailed, ImportedCount: &three,
			EntryResults: []EntryResult{{Status: "failed"}, {Status: "failed"}}},
		{Kind: FileExpenses, Entries: 4, Status: FileUnknown, EntryResults: []EntryResult{{Status: "failed"}}},
		{Kind: FileExpenses, Entries: 2, Status: FilePending},
		{Kind: FileBank, Entries: 2, Status: FileFailed},
	}
	rep := &ServerReport{Counts: []KindCount{{Kind: FileBank, Total: 31, Going: 29}, {Kind: FileZ, Total: 5, Going: 5}}}
	got := SummarizeKinds(files, rep)
	want := []KindSummary{
		{Kind: FileBank, Found: 31, LeftOut: 2, Sent: 29, Cut: 27, Failed: 2},
		{Kind: FileZ, Found: 5, Sent: 5, Cut: 3, Failed: 2},
		{Kind: FileExpenses, Sent: 4, Failed: 1, Unknown: 3, Waiting: 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
	if got := SummarizeKinds(nil, nil); got == nil || len(got) != 0 {
		t.Fatalf("empty = %#v", got)
	}
}
