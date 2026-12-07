package agenttasks

// Live Luca map check. While helpermaps/luca.json is a placeholder the
// helper takes no Luca task; the day the office's screen recording arrives
// the developer fills the map and sets placeholder=false. LucaLiveMapProblems
// lists what such a map still lacks, so a half-filled map cannot go live:
//
//   - home: the page header selector (company.header) that carries the
//     firm's tax id and the working period ("Şu an … döneminde
//     çalışıyorsunuz! … Vergi No: …", header.go on the desktop);
//   - company: the selected firm's tax id and a way to pick the firm (a
//     select box, or switch_url + row + row_vkn + row_open);
//   - import: how to open it, the file field, the "Yükle" button and the
//     Fiş Kes step (after_upload): complete, or wholly a placeholder. With
//     a placeholder step the helper uploads the file and never presses Fiş
//     Kes; the accountant finishes it in Luca (#1031). Each wait of the
//     step has its own element: the mark that was already on the screen
//     proves nothing about the upload or the window;
//   - result: the result area with the success count (element or pattern)
//     and the failures (error rows or pattern), or, without a result area,
//     both success_pattern and failure_pattern (the page text);
//   - fis_export: the Fiş Listesi export screen (open path, ready mark and
//     the "Fiş Yedekle-Excel" or "Fiş Dökümü" button).
//
// A placeholder selector ([data-hakan-todo=…], /hakan-todo/…) counts as
// missing. A live map must also be verified=true with checked_at set.

import (
	"encoding/json"
	"fmt"
	"strings"
)

// lucaTodoMark marks a placeholder selector or address in the map.
const lucaTodoMark = "hakan-todo"

// LucaLiveMapProblems returns the missing fields of a live (placeholder=
// false) Luca map; a placeholder map returns nil.
func LucaLiveMapProblems(content []byte) ([]string, error) {
	var m map[string]any
	if err := json.Unmarshal(content, &m); err != nil {
		return nil, fmt.Errorf("luca map: %w", err)
	}
	if ph, _ := m["placeholder"].(bool); ph {
		return nil, nil
	}
	var missing []string
	set := func(path string) bool {
		v, ok := lookupPath(m, path)
		if !ok {
			return false
		}
		switch x := v.(type) {
		case string:
			return strings.TrimSpace(x) != "" && !strings.Contains(x, lucaTodoMark)
		case []any:
			if len(x) == 0 {
				return false
			}
			b, _ := json.Marshal(x)
			return !strings.Contains(string(b), lucaTodoMark)
		case bool:
			return x
		}
		return v != nil
	}
	need := func(paths ...string) {
		for _, p := range paths {
			if !set(p) {
				missing = append(missing, p)
			}
		}
	}
	anyOf := func(paths ...string) {
		for _, p := range paths {
			if set(p) {
				return
			}
		}
		missing = append(missing, strings.Join(paths, " | "))
	}

	need("verified", "checked_at", "session.logged_in")
	// home: page header with the tax id and the period.
	need("company.header")
	// company: the selected firm's tax id and the firm choice.
	need("company.current_vkn")
	if !set("company.select") {
		need("company.switch_url", "company.row", "company.row_vkn", "company.row_open")
	}
	// import: open, file field, Yükle.
	anyOf("import.open", "import.url")
	need("import.ready", "import.file_input", "import.upload_button")
	missing = append(missing, fisKesProblems(m, set)...)
	// result: the success count and the failures. Without a result area
	// (no recording of the result screen) the page text is read with the
	// patterns, so both patterns are then required; text the patterns do
	// not understand ends as needs_check on the server
	// (ReviewLucaFileResult).
	if set("import.result") {
		anyOf("import.success_count", "import.success_pattern")
		anyOf("import.error_row", "import.failure_pattern")
	} else {
		need("import.success_pattern", "import.failure_pattern")
	}
	// fis_export: Fiş Listesi export.
	anyOf("fis_export.open", "fis_export.url")
	need("fis_export.ready")
	anyOf("fis_export.backup_button", "fis_export.print_button")
	return missing, nil
}

// lucaFisKesFields are the elements of Luca's Fiş Kes step, in the order of
// Luca's own guide: the uploaded row in the list, the list's "Fiş Kes"
// button, the window it opens, the window's own "Fiş Kes" button and the
// voucher in Fiş Listesi, the only proof that the voucher exists.
var lucaFisKesFields = []string{
	"import.after_upload.row",
	"import.after_upload.open_button",
	"import.after_upload.ready",
	"import.after_upload.button",
	"import.after_upload.verify",
}

// lucaFisKesSelects are the window's choices; a voucher is never made with
// one of them skipped.
var lucaFisKesSelects = []string{"fis_tipi", "belge_turu"}

// fisKesProblems checks the Fiş Kes step of a live map: wholly unknown is
// allowed (the accountant finishes it), half known is not.
func fisKesProblems(m map[string]any, set func(string) bool) []string {
	if _, ok := lookupPath(m, "import.after_upload"); !ok {
		// Without the step the helper would read the upload's own message
		// as the voucher result.
		return []string{"import.after_upload"}
	}
	selects := fisKesSelects(m)
	known := len(selects) > 0
	for _, f := range lucaFisKesFields {
		known = known || set(f)
	}
	if !known {
		return nil
	}
	var out []string
	for _, f := range lucaFisKesFields {
		if !set(f) {
			out = append(out, f)
		}
	}
	for _, p := range lucaFisKesSelects {
		if !selects[p] {
			out = append(out, "import.after_upload.selects."+p)
		}
	}
	return append(out, sharedElements(m, append([]string{"import.ready", "import.upload_button"}, lucaFisKesFields[:4]...))...)
}

// fisKesSelects are the window's choices with a real selector that cannot
// be skipped.
func fisKesSelects(m map[string]any) map[string]bool {
	out := map[string]bool{}
	v, _ := lookupPath(m, "import.after_upload.selects")
	list, _ := v.([]any)
	for _, x := range list {
		s, _ := x.(map[string]any)
		sel, _ := s["selector"].(string)
		param, _ := s["param"].(string)
		optional, _ := s["optional"].(bool)
		if strings.TrimSpace(sel) != "" && !strings.Contains(sel, lucaTodoMark) && !optional {
			out[param] = true
		}
	}
	return out
}

// sharedElements reports fields that name the same element (any of their
// "A || B" alternatives): one mark cannot prove two steps.
func sharedElements(m map[string]any, paths []string) []string {
	owner := map[string]string{}
	var out []string
	for _, p := range paths {
		v, _ := lookupPath(m, p)
		s, _ := v.(string)
		for _, alt := range strings.Split(s, " || ") {
			alt = strings.Join(strings.Fields(alt), " ")
			if alt == "" || strings.Contains(alt, lucaTodoMark) {
				continue
			}
			if first, ok := owner[alt]; ok && first != p {
				out = append(out, first+" = "+p)
				continue
			}
			owner[alt] = p
		}
	}
	return out
}

// LucaFisKesReady reports whether a Luca map can make the vouchers by
// itself: a live, verified map whose whole Fiş Kes step is known. Until then
// the background auto export stays locked (#1031).
func LucaFisKesReady(content []byte) bool {
	var m map[string]any
	if err := json.Unmarshal(content, &m); err != nil {
		return false
	}
	if ph, _ := m["placeholder"].(bool); ph {
		return false
	}
	problems, err := LucaLiveMapProblems(content)
	return err == nil && len(problems) == 0 && len(fisKesSelects(m)) > 0
}

// LucaAccountsReadable reports whether a Luca map can read the account
// plan list: accounts.row, accounts.code and accounts.vkn are real selectors
// (not placeholders). Without rows a cari task would see an empty plan;
// without the tax id every counterparty would look new and be opened again
// (#1079: Luca's account plan list has rows but no tax id column).
func LucaAccountsReadable(content []byte) bool {
	var m map[string]any
	if err := json.Unmarshal(content, &m); err != nil {
		return false
	}
	for _, p := range []string{"accounts.row", "accounts.code", "accounts.vkn"} {
		v, ok := lookupPath(m, p)
		s, _ := v.(string)
		if !ok || strings.TrimSpace(s) == "" || strings.Contains(s, lucaTodoMark) {
			return false
		}
	}
	return true
}

// lookupPath reads a dotted path ("import.after_upload.ready").
func lookupPath(m map[string]any, path string) (any, bool) {
	var cur any = m
	for _, k := range strings.Split(path, ".") {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = obj[k]; !ok {
			return nil, false
		}
	}
	return cur, true
}
