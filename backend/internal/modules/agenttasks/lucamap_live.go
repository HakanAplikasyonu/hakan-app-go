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
//   - import: how to open it, the file field and the "Yükle" button (and
//     the Fiş Kes window's ready + button when after_upload is used);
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
	if _, ok := lookupPath(m, "import.after_upload"); ok {
		need("import.after_upload.ready", "import.after_upload.button")
	}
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

// LucaAccountsReadable reports whether a Luca map can read the account
// plan list: accounts.row and accounts.code are real selectors (not
// placeholders). Without them a cari task would see an empty plan.
func LucaAccountsReadable(content []byte) bool {
	var m map[string]any
	if err := json.Unmarshal(content, &m); err != nil {
		return false
	}
	for _, p := range []string{"accounts.row", "accounts.code"} {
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
