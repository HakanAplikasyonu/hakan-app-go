package statement

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// pageReader returns one table per page in turn.
type pageReader struct {
	pages [][][]string
	n     int
	media []string
}

func (p *pageReader) ReadTable(_ context.Context, in PhotoRequest) ([][]string, error) {
	p.media = append(p.media, in.MediaType)
	t := p.pages[p.n]
	p.n++
	return t, nil
}

// fakePdftoppm installs a script that writes two page images and records
// its arguments (the page and DPI limits).
func fakePdftoppm(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script")
	}
	dir := t.TempDir()
	args := filepath.Join(dir, "args")
	script := "#!/bin/sh\necho \"$@\" > " + args + "\nfor last; do :; done\nprintf 'png1' > \"$last-1.png\"\nprintf 'png2' > \"$last-2.png\"\n"
	bin := filepath.Join(dir, "pdftoppm")
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	old := pdftoppm
	pdftoppm = bin
	t.Cleanup(func() { pdftoppm = old })
	return args
}

// #780 madde 5: taranmış PDF ekstre sayfa sayfa görsele çevrilir, sayfalar
// birleşir ve bakiye zinciri tutarsa okunur.
func TestReadScannedStatement(t *testing.T) {
	args := fakePdftoppm(t)
	hdr := []string{"Tarih", "Açıklama", "Tutar", "Bakiye"}
	pr := &pageReader{pages: [][][]string{
		{hdr, {"01.10.2026", "EFT GELEN ORNEK TIC", "1.000,00", "11.000,00"}},
		{hdr, {"02.10.2026", "KIRA ODEMESI", "-2.500,00", "8.500,00"}},
	}}
	im := (&Importer{}).WithPhotoReader(pr)
	sts, err := im.readScanned(context.Background(), Request{Data: []byte("%PDF-1.4 scanned")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(sts) != 1 || len(sts[0].Lines) != 2 || pr.n != 2 || pr.media[0] != "image/png" {
		t.Fatalf("statement %+v, pages read %d %v", sts, pr.n, pr.media)
	}
	b, _ := os.ReadFile(args)
	if a := string(b); !strings.Contains(a, "-r 150") || !strings.Contains(a, "-f 1 -l 5") {
		t.Fatalf("pdftoppm limits: %s", a)
	}

	// The second page breaks the chain: nothing is imported.
	pr.n = 0
	pr.pages[1] = [][]string{hdr, {"02.10.2026", "KIRA ODEMESI", "-2.300,00", "8.500,00"}}
	if _, err := im.readScanned(context.Background(), Request{Data: []byte("%PDF")}, nil); !errors.Is(err, ErrPDFBalance) {
		t.Fatalf("balance: %v", err)
	}
}

// Without poppler or without a reader the PDF stays unread as before.
func TestReadScannedFallsBack(t *testing.T) {
	old := pdftoppm
	pdftoppm = "hakan-no-such-pdftoppm"
	t.Cleanup(func() { pdftoppm = old })
	im := (&Importer{}).WithPhotoReader(&pageReader{})
	if _, err := im.readScanned(context.Background(), Request{Data: []byte("%PDF")}, nil); !errors.Is(err, ErrScannedPDF) {
		t.Fatalf("no binary: %v", err)
	}
	if _, err := (&Importer{}).readScanned(context.Background(), Request{Data: []byte("%PDF")}, nil); !errors.Is(err, ErrScannedPDF) {
		t.Fatalf("no reader: %v", err)
	}
	if got, _ := joinPhotoPages([][][]string{{{"h"}, {"a"}}, {{"h"}, {"b"}}}, FormatPhoto, nil); len(got) != 3 || got[2][0] != "b" {
		t.Fatalf("join %v", got)
	}
}
