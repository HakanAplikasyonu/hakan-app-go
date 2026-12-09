package journals

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// Excel görünümü: the open vouchers of the period as the Luca driver
// writes them, every row tied to its draft line with its checks; the line
// description changes only on drafts; the file is the driver's own.
func TestSheetViewAndLineDescription(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	sent := e.draft(t, oct, debit("770.01", "10"), credit("320.01", "10"))
	unbalanced := e.draft(t, oct.AddDate(0, 0, 1), debit("770.01", "50"), credit("100", "40"))
	open := e.draft(t, oct.AddDate(0, 0, 2), debit("770.02", "20"), credit("100", "20"))
	e.approve(t, sent)
	if _, err := e.svc.Export(ctx, e.scope, e.actor, ExportInput{Driver: "journal_test", Period: "2026-10"}); err != nil {
		t.Fatal(err)
	}

	v, err := e.svc.Sheet(ctx, e.scope, SheetFilter{Period: "2026-10"})
	if err != nil {
		t.Fatal(err)
	}
	if v.Driver != lucaDriver || len(v.Files) != 1 || v.Files[0].Name != "luca_fis_2026-10.xlsx" || v.Total != 4 || len(v.Rows) != 4 || v.Entries != 2 {
		t.Fatalf("sheet: files %+v total %d rows %d entries %d", v.Files, v.Total, len(v.Rows), v.Entries)
	}
	col := map[string]int{}
	for i, c := range v.Columns {
		col[c.Key] = i
	}
	first := v.Rows[0]
	if first.Draft != unbalanced.UUID || first.LineNo != 1 || first.Row != 2 || !first.Editable || first.Status != "draft" ||
		first.Account != "770.01" || first.Cells[col["account"]].Value != "770.01" {
		t.Fatalf("first row: %+v", first)
	}
	if !codesOf(first.Issues)[IssueUnbalanced] {
		t.Fatalf("unbalanced voucher's row lacks the check: %+v", first.Issues)
	}
	for _, r := range v.Rows {
		if r.Draft == sent.UUID {
			t.Fatal("an exported voucher is in the sheet")
		}
	}

	// The description of a draft line changes and shows in the sheet.
	if err := e.svc.SetLineDescription(ctx, e.scope, open.UUID, 1, "  test açıklama  "); err != nil {
		t.Fatal(err)
	}
	if v, err = e.svc.Sheet(ctx, e.scope, SheetFilter{Period: "2026-10", Limit: 1, Offset: 2}); err != nil {
		t.Fatal(err)
	}
	if len(v.Rows) != 1 || v.Total != 4 || v.Rows[0].Draft != open.UUID || v.Rows[0].Description != "test açıklama" ||
		v.Rows[0].Cells[col["description_source"]].Value != "test açıklama" {
		t.Fatalf("paged row after the edit: %+v", v.Rows)
	}
	for _, bad := range []string{"iki\nsatır", string(bytes.Repeat([]byte("a"), MaxLineDescription+1))} {
		if err := e.svc.SetLineDescription(ctx, e.scope, open.UUID, 1, bad); !errors.Is(err, ErrInvalid) {
			t.Fatalf("bad description %q: %v", bad[:3], err)
		}
	}
	if err := e.svc.SetLineDescription(ctx, e.scope, sent.UUID, 1, "x"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("exported voucher changed: %v", err)
	}
	if err := e.svc.SetLineDescription(ctx, e.scope, open.UUID, 9, "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing line: %v", err)
	}
	foreign := engagementctx.Scope{ID: e.scope.ID + 999_999, OrganizationID: e.scope.OrganizationID, TaxpayerID: e.scope.TaxpayerID}
	if err := e.svc.SetLineDescription(ctx, foreign, open.UUID, 1, "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other engagement: %v", err)
	}
	if fv, err := e.svc.Sheet(ctx, foreign, SheetFilter{Period: "2026-10"}); err != nil || len(fv.Rows) != 0 || len(fv.Files) != 0 {
		t.Fatalf("other engagement's sheet: %v %+v", err, fv.Rows)
	}

	// The download is the driver's file of the same sheet.
	name, data, err := e.svc.SheetFile(ctx, e.scope, SheetFilter{Period: "2026-10"}, "")
	if err != nil || name != "luca_fis_2026-10.xlsx" {
		t.Fatalf("file: %v %q", err, name)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	rows, err := f.GetRows(f.GetSheetList()[0])
	if err != nil || len(rows) != 5 || rows[4][col["account"]] != "100" {
		t.Fatalf("file rows: %v %v", err, rows)
	}
	if _, _, err := e.svc.SheetFile(ctx, e.scope, SheetFilter{Period: "2026-10"}, "nope.xlsx"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown file: %v", err)
	}
}
