package agenttasks

import (
	"strings"
	"testing"
)

func TestDisplayOf(t *testing.T) {
	n := int32(2)
	imported, manual := "imported", "manual"
	cases := []struct {
		t      Task
		status string
		reason string
	}{
		{Task{Status: StatusQueued, Approved: true}, DisplayWaitingHelper, "Yardımcının"},
		{Task{Status: StatusClaimed}, DisplayPreparing, "hazırlanıyor"},
		{Task{Status: StatusWaitingUser}, DisplayWaitingHelper, "Luca girişi"},
		{Task{Status: StatusRunning, Progress: &Progress{Step: 2, Steps: 4, Message: "Z raporları"}}, DisplayUploading, "adım 2/4: Z raporları"},
		{Task{Status: StatusDone, ErrorCode: "NOTHING_TO_EXPORT"}, DisplayDone, "Aktarılacak belge yoktu"},
		{Task{Status: StatusDone, Files: []FileView{{Status: FileOK, Entries: 5}, {Status: FileFailed, Entries: 9, ImportedCount: &n}}}, DisplayDone, "7 fiş"},
		{Task{Status: StatusPartial}, DisplayNeedsCheck, "Tekrar dene"},
		{Task{Status: StatusNeedsCheck}, DisplayNeedsCheck, "onaylayın"},
		{Task{Status: StatusNeedsCheck, Resolution: &imported}, DisplayDone, "onaylandı"},
		{Task{Status: StatusFailed, Resolution: &manual}, DisplayDone, "Elle"},
		{Task{Status: StatusFailed, ErrorCode: CodeHelperDidNotTake, ErrorMessage: "Yardımcı görevi almadı"}, DisplayFailed, "almadı"},
		{Task{Status: StatusCancelled}, DisplayFailed, "İptal"},
	}
	for _, c := range cases {
		st, why := displayOf(c.t)
		if st != c.status || !strings.Contains(why, c.reason) {
			t.Errorf("displayOf(%s) = %s %q, want %s ~%q", c.t.Status, st, why, c.status, c.reason)
		}
	}
}
