// Package xlsxsafe opens uploaded .xlsx workbooks with decompression limits.
//
// An .xlsx file is a zip. excelize's defaults allow 16 GB of unzipped
// content per workbook (parts other than worksheets are read into memory,
// large worksheets are unzipped to temporary files), so a few megabytes of
// highly compressed upload could exhaust the server's memory or disk. Every
// workbook that comes from outside (bank statements, imports, account
// plans) is opened through Open, which refuses a workbook whose unzipped
// size is over MaxUnzipped.
package xlsxsafe

import (
	"bytes"

	"github.com/xuri/excelize/v2"
)

// Limits. A real statement or import workbook is a few to some tens of
// megabytes unzipped; MaxUnzipped leaves wide room for that.
const (
	// MaxUnzipped caps the total unzipped size of one workbook.
	MaxUnzipped int64 = 256 << 20
	// MaxInMemoryPart: worksheets larger than this are unzipped to a
	// temporary file (still within MaxUnzipped) instead of memory.
	MaxInMemoryPart int64 = 64 << 20
)

// Open opens data as a workbook within the default limits.
func Open(data []byte) (*excelize.File, error) {
	return open(data, MaxUnzipped, MaxInMemoryPart)
}

func open(data []byte, maxUnzipped, maxPart int64) (*excelize.File, error) {
	return excelize.OpenReader(bytes.NewReader(data), excelize.Options{
		UnzipSizeLimit:    maxUnzipped,
		UnzipXMLSizeLimit: maxPart,
	})
}
