package accountingexport

// Sheet is an export file's worksheet as data: the Excel view of the Luca
// önizleme shows it cell by cell, and the driver writes its xlsx from the
// same value, so what the screen shows is what the file holds.

// Cell kinds.
const (
	CellText   = "text"
	CellNumber = "number"
	CellDate   = "date"
)

// Cell is one written cell. A nil *Cell is an empty cell.
type Cell struct {
	Kind string `json:"kind"`
	// Value: the text; a number as a decimal string ("1234.5"); a date as
	// YYYY-MM-DD.
	Value string `json:"value"`
	// Format: the Excel number format of a number or date cell ("0.00",
	// "dd.mm.yyyy").
	Format string `json:"format,omitempty"`
}

// SheetColumn is one column of the sheet, in file order.
type SheetColumn struct {
	Key    string `json:"key"`
	Header string `json:"header"`
}

// SheetRow is one data row: one line of one voucher.
type SheetRow struct {
	// EntryID is the source entry (the journal draft uuid); EntryNo the
	// voucher number as written (a split voucher's pieces are "12-1" …).
	EntryID string
	EntryNo string
	// LineNo is the line's number in its draft (Line.LineNo).
	LineNo int32
	Cells  []*Cell
}

// Sheet is one file's worksheet.
type Sheet struct {
	File      string
	Name      string
	HeaderRow int
	Columns   []SheetColumn
	Rows      []SheetRow
	// Entries is the number of vouchers in the file.
	Entries int
}

// SheetDriver is a driver whose files can be shown as data.
type SheetDriver interface {
	Driver
	// Layout is an empty sheet: name, header row and columns.
	Layout() Sheet
	// Sheets are the files Export would write for the batch, without the
	// validation: a batch with blockers still shows (an unbalanced voucher
	// stays whole). Export writes nothing for such a batch.
	Sheets(b Batch) []Sheet
	// WriteSheet writes one sheet as the driver's file.
	WriteSheet(s Sheet) ([]byte, error)
}
