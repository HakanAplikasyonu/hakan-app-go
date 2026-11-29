package agenttasks

import (
	"testing"
)

// The desktop adds where each screen was read from (window, frame depth,
// title); the strict decoder accepts it, masks the text and clamps counters.
// A report without it (older desktops) stays valid.
func TestCleanScreenReportSource(t *testing.T) {
	raw := []byte(`{"format":"hakan.luca-screens/1","site":"luca","map_version":"placeholder-4","created_at":"2026-11-29T10:00:00Z",
"screens":[{"step":"accounts","captured_at":"2026-11-29T10:00:00Z","url_path":"luca.test/paket","frames":[],"elements":[],"labels":[],"truncated":false,
"source":{"url_path":"luca.test/paket?x=1","title":"Hesap Planı 1234567890","window":true,"pages":2,"visible":true,"focused":false,
"picked_by":"bogus","frame_depth":2,"unreadable_frames":-3,"separate_frames":5000}},
{"step":"home","captured_at":"2026-11-29T10:00:00Z","url_path":"luca.test/","frames":[],"elements":[],"labels":[],"truncated":false}]}`)
	rep, err := CleanScreenReport(raw)
	if err != nil {
		t.Fatal(err)
	}
	src := rep.Screens[0].Source
	if src == nil || !src.Window || src.Pages != 2 || src.FrameDepth != 2 || !src.Visible {
		t.Fatalf("source: %+v", src)
	}
	if src.PickedBy != "" || src.Unreadable != 0 || src.Separate != 1000 {
		t.Fatalf("source not cleaned: %+v", src)
	}
	if src.Title == "Hesap Planı 1234567890" {
		t.Fatalf("source title not masked: %q", src.Title)
	}
	if rep.Screens[1].Source != nil {
		t.Fatal("a screen without source must stay without source")
	}

	if _, err := CleanScreenReport([]byte(`{"format":"hakan.luca-screens/1","map_version":"x","created_at":"2026-11-29T10:00:00Z",
"screens":[{"step":"home","captured_at":"2026-11-29T10:00:00Z","url_path":"a","frames":[],"elements":[],"labels":[],"truncated":false,
"source":{"window":false,"pages":1,"visible":true,"focused":true,"frame_depth":0,"unreadable_frames":0,"separate_frames":0,"secret":"x"}}]}`)); err == nil {
		t.Fatal("unknown source fields must be refused")
	}
}

// Desktop beta.10 adds element labels, selector candidates, a stable-id
// flag, grid summaries and the active menu path; the strict decoder accepts
// them and masks the text (a cell value or VKN that slipped in is masked).
func TestCleanScreenReportLabelsGridsMenu(t *testing.T) {
	raw := []byte(`{"format":"hakan.luca-screens/1","site":"luca","map_version":"x","created_at":"2026-11-29T10:00:00Z",
"screens":[{"step":"import","captured_at":"2026-11-29T10:00:00Z","url_path":"auygs.luca.com.tr/Luca/jqMain.do","frames":[],"labels":[],"truncated":false,
"menu_path":["Muhasebe","Fiş İşlemleri 1234567890"],
"grids":[{"frame":"0.0","selector":"#jqxgrid","rows":500,"sample_rows":9,"columns":["Hesap Kodu","Tutar 1.234,56"]}],
"elements":[{"frame":"0","tag":"input","unique":true,"label":"Vergi No 1234567890","selector_candidates":["input[name=\"fisTipi\"]","//button[normalize-space(.)=\"Listele\"]"],"stable_id":false}]}]}`)
	rep, err := CleanScreenReport(raw)
	if err != nil {
		t.Fatal(err)
	}
	sc := rep.Screens[0]
	if len(sc.MenuPath) != 2 || sc.MenuPath[0] != "Muhasebe" || sc.MenuPath[1] == "Fiş İşlemleri 1234567890" {
		t.Fatalf("menu path: %+v", sc.MenuPath)
	}
	g := sc.Grids[0]
	if g.Rows != 500 || g.SampleRows != 3 || g.Columns[0] != "Hesap Kodu" || g.Columns[1] == "Tutar 1.234,56" {
		t.Fatalf("grid: %+v", g)
	}
	e := sc.Elements[0]
	if e.Label == "Vergi No 1234567890" || len(e.SelectorCandidates) != 2 || e.StableID {
		t.Fatalf("element: %+v", e)
	}

	if _, err := CleanScreenReport([]byte(`{"format":"hakan.luca-screens/1","map_version":"x","created_at":"2026-11-29T10:00:00Z",
"screens":[{"step":"home","captured_at":"2026-11-29T10:00:00Z","url_path":"a","frames":[],"elements":[],"labels":[],"truncated":false,
"grids":[{"frame":"0","rows":1,"sample_rows":1,"cells":["120.01"]}]}]}`)); err == nil {
		t.Fatal("unknown grid fields (cell contents) must be refused")
	}
}
