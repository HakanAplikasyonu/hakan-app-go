package accountingexport

import (
	"fmt"
	"time"
)

// AlreadyExportedError: the Luca file of a period would be empty because
// every document of it already went to Luca (#780). A second download of
// the same period ends here; the screen says when the documents went and
// offers to download them again (include_exported). Base is the module's
// own "nothing to export" error, so errors.Is on it still matches.
type AlreadyExportedError struct {
	Base  error
	Count int       // documents left out as already exported
	At    time.Time // the latest of their exports
}

func (e *AlreadyExportedError) Error() string {
	return fmt.Sprintf("%v: %d documents already exported to Luca (latest %s)", e.Base, e.Count, e.At.UTC().Format(time.RFC3339))
}

func (e *AlreadyExportedError) Unwrap() error { return e.Base }

// NothingToExport returns base, or an *AlreadyExportedError wrapping it
// when documents were left out because they already went to Luca (left >
// 0): the empty file is then "already exported", not "no documents".
func NothingToExport(base error, left int, at time.Time) error {
	if left == 0 {
		return base
	}
	return &AlreadyExportedError{Base: base, Count: left, At: at}
}
