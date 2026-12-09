package journals

// Excel görünümü of the Luca önizleme: the period's open vouchers exactly
// as the Luca driver writes its fiş Excel (same columns, cells, files),
// every row tied to its draft line and the checks of the preview. The file
// downloaded from the view is the driver's own file of the same sheet.
// Only reads: nothing is sent to Luca and no export batch is recorded.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/accountingexport"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/database/db"
	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/platform/engagementctx"
)

// SheetMaxRows is the most rows one answer holds (a period has far fewer).
const SheetMaxRows = 20000

// MaxLineDescription bounds a line description typed in the Excel view.
const MaxLineDescription = 500

// Columns of the Luca fiş Excel a draft line's value may change in: the
// account code, and the line description (Detay Açıklama).
var sheetEditable = map[string]bool{"account": true, "description": true, "description_source": true}

// SheetFilter selects the Excel view.
type SheetFilter struct {
	Period string
	// Kind: one of PreviewKinds; "" = all.
	Kind   string
	Limit  int32
	Offset int32
}

// SheetFile is one file the driver writes.
type SheetFile struct {
	Name    string `json:"name"`
	Rows    int    `json:"rows"`
	Entries int    `json:"entries"`
}

// SheetRow is one written row and the draft line it comes from.
type SheetRow struct {
	// File: index into SheetView.Files; Row: the row number in that file.
	File     int       `json:"file"`
	Row      int       `json:"row"`
	Draft    uuid.UUID `json:"draft"`
	EntryNo  string    `json:"entry_no"`
	LineNo   int32     `json:"line_no"`
	Status   string    `json:"status"`
	Editable bool      `json:"editable"`
	// Cells: one per column, null = empty cell.
	Cells []*accountingexport.Cell `json:"cells"`
	// Account and Description are the line's own values (what an edit
	// changes; the written Detay Açıklama may add the ETTN).
	Account     string `json:"account"`
	Description string `json:"description"`
	// Issues: the voucher's checks for this row (the line's own and the
	// voucher-wide ones).
	Issues []PreviewIssue `json:"issues"`
}

// SheetView is the Excel view of a period.
type SheetView struct {
	Period           string                         `json:"period"`
	Driver           string                         `json:"driver"`
	TemplateVersion  string                         `json:"template_version"`
	TemplateVerified bool                           `json:"template_verified"`
	Sheet            string                         `json:"sheet"`
	HeaderRow        int                            `json:"header_row"`
	Columns          []accountingexport.SheetColumn `json:"columns"`
	// EditableColumns: keys of the columns a draft line's cell may change in.
	EditableColumns []string    `json:"editable_columns"`
	Files           []SheetFile `json:"files"`
	Rows            []SheetRow  `json:"rows"`
	Total           int         `json:"total"`
	Limit           int32       `json:"limit"`
	Offset          int32       `json:"offset"`
	// Entries: the period's open vouchers in the files; LeftOut: open
	// vouchers the driver leaves out (invoice vouchers when invoices reach
	// Luca directly).
	Entries   int  `json:"entries"`
	LeftOut   int  `json:"left_out"`
	HasPlan   bool `json:"has_plan"`
	Truncated bool `json:"truncated,omitempty"`
}

// sheetDriver opens the Luca driver with the default template (the one the
// export uses).
func sheetDriver() (accountingexport.SheetDriver, error) {
	drv, err := accountingexport.Open(lucaDriver, accountingexport.Config{})
	if err != nil {
		return nil, err
	}
	sd, ok := drv.(accountingexport.SheetDriver)
	if !ok {
		return nil, fmt.Errorf("journals: driver %s has no sheets", lucaDriver)
	}
	return sd, nil
}

// sheets works out the files of the period's open vouchers (draft and
// approved; exported ones already went) and the preview behind them.
func (s *Service) sheets(ctx context.Context, scope engagementctx.Scope, period, kind string) (accountingexport.SheetDriver, []accountingexport.Sheet, previewData, Preview, int, error) {
	sd, err := sheetDriver()
	if err != nil {
		return nil, nil, previewData{}, Preview{}, 0, err
	}
	d, err := s.loadPreview(ctx, scope, period)
	if err != nil {
		return nil, nil, previewData{}, Preview{}, 0, err
	}
	pv := assemblePreview(d, PreviewFilter{Period: period, Kind: kind, Limit: previewMaxDrafts})
	settings, _, err := s.batchSettings(ctx, scope, false)
	if err != nil {
		return nil, nil, previewData{}, Preview{}, 0, err
	}
	batch := accountingexport.Batch{Period: period, Settings: settings}
	for i, r := range d.drafts {
		if r.Status == "exported" || (kind != "" && previewKind(r.DocumentType.String, r.Origin) != kind) {
			continue
		}
		batch.Entries = append(batch.Entries, d.entries[i])
	}
	selected, _ := accountingexport.SelectEntries(batch)
	return sd, sd.Sheets(batch), d, pv, len(batch.Entries) - len(selected), nil
}

// Sheet is the Excel view: the rows the Luca driver writes for the
// period's open vouchers, with their draft lines and checks.
func (s *Service) Sheet(ctx context.Context, scope engagementctx.Scope, f SheetFilter) (SheetView, error) {
	if f.Limit <= 0 || f.Limit > SheetMaxRows {
		f.Limit = SheetMaxRows
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	sd, sheets, d, pv, leftOut, err := s.sheets(ctx, scope, f.Period, f.Kind)
	if err != nil {
		return SheetView{}, err
	}
	layout := sd.Layout()
	info := sd.Info()
	out := SheetView{
		Period: f.Period, Driver: info.Name, TemplateVersion: info.TemplateVer, TemplateVerified: info.Verified,
		Sheet: layout.Name, HeaderRow: layout.HeaderRow, Columns: layout.Columns, EditableColumns: []string{},
		Files: []SheetFile{}, Rows: []SheetRow{}, Limit: f.Limit, Offset: f.Offset, LeftOut: leftOut,
		HasPlan: d.hasPlan, Truncated: pv.Truncated,
	}
	for _, c := range layout.Columns {
		if sheetEditable[c.Key] {
			out.EditableColumns = append(out.EditableColumns, c.Key)
		}
	}
	entries := make(map[string]*PreviewEntry, len(pv.Items))
	for i := range pv.Items {
		entries[pv.Items[i].UUID.String()] = &pv.Items[i]
	}
	lines := map[string]map[int32]db.JournalDraftLine{}
	for _, r := range d.drafts {
		m := map[int32]db.JournalDraftLine{}
		for _, l := range d.lines[r.ID] {
			m[l.LineNo] = l
		}
		lines[r.Uuid.String()] = m
	}
	seen := map[string]bool{}
	n := 0
	for fi, sh := range sheets {
		out.Files = append(out.Files, SheetFile{Name: sh.File, Rows: len(sh.Rows), Entries: sh.Entries})
		for ri, row := range sh.Rows {
			if !seen[row.EntryID] {
				seen[row.EntryID] = true
				out.Entries++
			}
			n++
			if n <= int(f.Offset) || len(out.Rows) >= int(f.Limit) {
				continue
			}
			sr := SheetRow{File: fi, Row: sh.HeaderRow + 1 + ri, EntryNo: row.EntryNo, LineNo: row.LineNo,
				Cells: row.Cells, Issues: []PreviewIssue{}}
			sr.Draft, _ = uuid.Parse(row.EntryID)
			if pe := entries[row.EntryID]; pe != nil {
				sr.Status, sr.Editable = pe.Status, pe.Editable
				for _, is := range pe.Issues {
					if is.LineNo == 0 || is.LineNo == row.LineNo {
						sr.Issues = append(sr.Issues, is)
					}
				}
			}
			if l, ok := lines[row.EntryID][row.LineNo]; ok {
				sr.Account, sr.Description = l.AccountCode, l.Description
			}
			out.Rows = append(out.Rows, sr)
		}
	}
	out.Total = n
	return out, nil
}

// SheetFile is one file of the Excel view written by the driver (name ""
// = the only file). ErrNotFound when the period has no such file.
func (s *Service) SheetFile(ctx context.Context, scope engagementctx.Scope, f SheetFilter, name string) (string, []byte, error) {
	sd, sheets, _, _, _, err := s.sheets(ctx, scope, f.Period, f.Kind)
	if err != nil {
		return "", nil, err
	}
	for _, sh := range sheets {
		if sh.File == name || (name == "" && len(sheets) == 1) {
			data, err := sd.WriteSheet(sh)
			if err != nil {
				return "", nil, err
			}
			return sh.File, data, nil
		}
	}
	return "", nil, ErrNotFound
}

// SetLineDescription changes a draft line's description (the Excel view's
// Detay Açıklama). Only drafts change, like SetLineAccount.
func (s *Service) SetLineDescription(ctx context.Context, scope engagementctx.Scope, id uuid.UUID, lineNo int32, description string) error {
	description = strings.TrimSpace(description)
	if utf8.RuneCountInString(description) > MaxLineDescription {
		return fmt.Errorf("%w: description is longer than %d characters", ErrInvalid, MaxLineDescription)
	}
	if strings.IndexFunc(description, unicode.IsControl) >= 0 {
		return fmt.Errorf("%w: description must be one line of text", ErrInvalid)
	}
	row, err := s.q.GetJournalDraft(ctx, db.GetJournalDraftParams{OrganizationID: scope.OrganizationID, EngagementID: scope.ID, Uuid: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if row.Status != "draft" {
		return fmt.Errorf("%w: status is %s", ErrInvalid, row.Status)
	}
	n, err := s.q.SetJournalDraftLineDescription(ctx, db.SetJournalDraftLineDescriptionParams{
		Description: description, OrganizationID: scope.OrganizationID, EngagementID: scope.ID, DraftID: row.ID, LineNo: lineNo,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
