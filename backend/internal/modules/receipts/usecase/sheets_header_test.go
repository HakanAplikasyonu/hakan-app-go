package usecase

import (
	"errors"
	"testing"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/modules/receipts/sheet"
)

// A sheet without the Tarih / Toplam headers is invalid and still says why
// (sheet.ErrNoHeader), so the handler can ask for a column mapping.
func TestReadSheetKeepsNoHeader(t *testing.T) {
	_, err := readSheet("liste.csv", []byte("Gun,Tutar Bilgisi\n01.03.2026,100\n"), sheet.ZColumns)
	if !errors.Is(err, ErrInvalid) || !errors.Is(err, sheet.ErrNoHeader) {
		t.Fatalf("err = %v, want ErrInvalid and sheet.ErrNoHeader", err)
	}
	rows, err := readSheet("liste.csv", []byte("Tarih,Toplam\n01.03.2026,100\n"), sheet.ZColumns)
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows = %v, err = %v", rows, err)
	}
}
