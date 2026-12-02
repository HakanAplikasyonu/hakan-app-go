package accountingexport

import (
	"errors"
	"testing"
	"time"
)

// A second download of a period whose documents all went to Luca is
// "already exported" with the date; an empty period stays plain (#780).
func TestNothingToExport(t *testing.T) {
	base := errors.New("nothing to export")
	if err := NothingToExport(base, 0, time.Time{}); err != base {
		t.Fatalf("empty period: %v", err)
	}
	at := time.Date(2026, 11, 5, 9, 30, 0, 0, time.UTC)
	err := NothingToExport(base, 3, at)
	var done *AlreadyExportedError
	if !errors.Is(err, base) || !errors.As(err, &done) || done.Count != 3 || !done.At.Equal(at) {
		t.Fatalf("already exported: %v", err)
	}
}
