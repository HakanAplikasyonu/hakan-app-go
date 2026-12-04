// Package pdfraster turns PDF pages into PNG images with poppler's pdftoppm
// (installed in the runtime image). It runs on the server; nothing leaves it.
package pdfraster

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"time"
)

// DefaultBin is the rasterizer's name on PATH.
const DefaultBin = "pdftoppm"

// ErrNoRasterizer: pdftoppm is not installed (local development without
// poppler).
var ErrNoRasterizer = errors.New("pdfraster: pdftoppm not found")

// Options bound one run; every limit is required.
type Options struct {
	// Bin is the binary name; "" = DefaultBin.
	Bin string
	// MaxPages: only the first pages are rendered.
	MaxPages int
	DPI      int
	Timeout  time.Duration
	// MaxPageBytes: a larger page image is an error.
	MaxPageBytes int64
}

// Pages renders the first pages of a PDF as PNG images, in page order.
func Pages(ctx context.Context, data []byte, o Options) ([][]byte, error) {
	if o.Bin == "" {
		o.Bin = DefaultBin
	}
	bin, err := exec.LookPath(o.Bin)
	if err != nil {
		return nil, ErrNoRasterizer
	}
	dir, err := os.MkdirTemp("", "hakan-scan-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	in := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(in, data, 0o600); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-png", "-r", strconv.Itoa(o.DPI), //nolint:gosec // the binary is fixed by the code, the paths are ours
		"-f", "1", "-l", strconv.Itoa(o.MaxPages), in, filepath.Join(dir, "p"))
	if out, err := cmd.CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("pdftoppm: timed out after %s", o.Timeout)
		}
		if len(out) > 200 {
			out = out[:200]
		}
		return nil, fmt.Errorf("pdftoppm: %v: %s", err, out)
	}
	pages, err := filepath.Glob(filepath.Join(dir, "p-*.png"))
	if err != nil {
		return nil, err
	}
	// p-1.png … p-5.png (pdftoppm pads the number to the page count's width).
	sort.Strings(pages)
	if len(pages) > o.MaxPages {
		pages = pages[:o.MaxPages]
	}
	out := make([][]byte, 0, len(pages))
	for _, p := range pages {
		b, err := os.ReadFile(p) //nolint:gosec // a file in our own temp directory
		if err != nil {
			return nil, err
		}
		if int64(len(b)) > o.MaxPageBytes {
			return nil, fmt.Errorf("page image %s is %d bytes", filepath.Base(p), len(b))
		}
		out = append(out, b)
	}
	if len(out) == 0 {
		return nil, errors.New("pdftoppm: no page image")
	}
	return out, nil
}
