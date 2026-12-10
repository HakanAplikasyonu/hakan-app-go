// Command deneme-veri writes the "deneme veri paketi" (issues #1160, #1145):
// one month of invented invoices, expense receipts, Z reports and a bank
// statement for ONE test taxpayer, in the formats HAKAN's importers take,
// plus a README.txt (Turkish) that says which file goes to which page and
// what Luca must show afterwards. See internal/demo/deneme.
//
// It touches no database or server; it only writes files.
//
// Usage (backend/):
//
//	go run ./cmd/deneme-veri -out ./deneme-paketi -vkn <VKN> -unvan "<UNVAN>" [-ay 2026-11] [-seed 1]
//
// -vkn and -unvan are the test company's own (the one the office also opens
// in Luca). They are never stored in the repository.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/HakanAplikasyonu/hakan-app-go/backend/internal/demo/deneme"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "deneme-veri:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("deneme-veri", flag.ContinueOnError)
	out := fs.String("out", "", "output folder (required; created if missing, existing files are not overwritten)")
	vkn := fs.String("vkn", "", "test taxpayer's VKN (required)")
	unvan := fs.String("unvan", "", "test taxpayer's unvan (required)")
	ay := fs.String("ay", "2026-11", "month, YYYY-MM")
	seed := fs.Int64("seed", 1, "seed: the same seed writes the same files")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *out == "" {
		return errors.New("-out is required")
	}
	month, err := time.Parse("2006-01", *ay)
	if err != nil {
		return fmt.Errorf("-ay must be YYYY-MM: %w", err)
	}
	p, err := deneme.Generate(deneme.Options{VKN: *vkn, Unvan: *unvan, Month: month, Seed: *seed})
	if err != nil {
		return err
	}
	// Never overwrite: a second run goes to a new folder.
	for _, f := range p.Files {
		if _, err := os.Stat(filepath.Join(*out, f.Name)); err == nil {
			return fmt.Errorf("%s already exists; choose an empty -out folder", filepath.Join(*out, f.Name))
		}
	}
	for _, f := range p.Files {
		path := filepath.Join(*out, f.Name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(path, f.Data, 0o600); err != nil {
			return err
		}
	}
	fmt.Printf("%d dosya yazıldı: %s (önce README.txt'yi okuyun)\n", len(p.Files), *out)
	return nil
}
