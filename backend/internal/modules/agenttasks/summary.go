package agenttasks

// The plain outcome of a bulk export, one row per document kind: what the
// period had, what went to Luca and what Luca did with it. The panel shows
// it at the top of a transfer so the office does not have to read files and
// error rows to learn what was and was not transferred.

// KindSummary is one document kind of a transfer.
type KindSummary struct {
	Kind string `json:"kind"`
	// Found: documents of the period (0 when the task has no count).
	Found int `json:"found"`
	// LeftOut: documents that did not go into a file (already exported,
	// no account code …); the report rows say why.
	LeftOut int `json:"left_out"`
	// Sent: vouchers in the files uploaded to Luca.
	Sent int `json:"sent"`
	// Cut: vouchers Luca took. Failed: vouchers Luca refused. Unknown:
	// uploaded, but the result was not read or waits for the office's
	// check. Waiting: in a file that is not uploaded yet.
	Cut     int `json:"cut"`
	Failed  int `json:"failed"`
	Unknown int `json:"unknown"`
	Waiting int `json:"waiting"`
}

// SummarizeKinds builds the summary of a task's files and server report, in the
// order the kinds first appear (counts, then files).
func SummarizeKinds(files []FileView, rep *ServerReport) []KindSummary {
	out := []KindSummary{}
	at := map[string]int{}
	row := func(kind string) *KindSummary {
		i, ok := at[kind]
		if !ok {
			i = len(out)
			at[kind] = i
			out = append(out, KindSummary{Kind: kind})
		}
		return &out[i]
	}
	if rep != nil {
		for _, c := range rep.Counts {
			r := row(c.Kind)
			r.Found += c.Total
			if left := c.Total - c.Going; left > 0 {
				r.LeftOut += left
			}
		}
	}
	for _, f := range files {
		r := row(f.Kind)
		n := int(f.Entries)
		if f.Status == FilePending {
			r.Waiting += n
			continue
		}
		r.Sent += n
		refused := 0
		for _, e := range f.EntryResults {
			if e.Status == "failed" {
				refused++
			}
		}
		cut := 0
		switch {
		case f.Status == FileOK || f.Status == FileManual:
			cut, refused = n, 0
		case f.ImportedCount != nil:
			cut = int(*f.ImportedCount)
		case f.Status == FileFailed && refused == 0:
			refused = n
		}
		if cut > n {
			cut = n
		}
		if refused > n-cut {
			refused = n - cut
		}
		r.Cut += cut
		r.Failed += refused
		r.Unknown += n - cut - refused
	}
	return out
}
