package resumetext

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// Page is one rendered page of a PDF, a JPEG.
type Page struct {
	MIME string
	Data []byte
}

// RenderPDFPages renders the first maxPages pages (at most MaxVisionPages) of a PDF to JPEG pictures whose
// longer side is VisionImageSide pixels, for a vision model to read. Rendering is by pdftoppm in a private
// temporary directory that is removed before the call returns; ErrRenderUnavailable when it is not installed,
// ErrUnreadable when nothing could be rendered. The bytes of every picture are capped (MaxVisionImageBytes).
func (e *Extractor) RenderPDFPages(ctx context.Context, data []byte, maxPages int) ([]Page, error) {
	if e.Pdftoppm == "" {
		return nil, ErrRenderUnavailable
	}
	if maxPages <= 0 || maxPages > MaxVisionPages {
		maxPages = MaxVisionPages
	}
	dir, err := tempDir()
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	args := []string{"-jpeg", "-jpegopt", "quality=80", "-scale-to", fmt.Sprint(VisionImageSide),
		"-f", "1", "-l", fmt.Sprint(maxPages), "-", "page"}
	if _, err := e.runIn(ctx, dir, e.Pdftoppm, args, data); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %v", ErrUnreadable, err)
	}
	files, err := filepath.Glob(filepath.Join(dir, "page-*.jpg"))
	if err != nil || len(files) == 0 {
		return nil, ErrUnreadable
	}
	sort.Strings(files) // pdftoppm zero-pads the page number to the width of the page count, so names sort in page order
	var pages []Page
	for _, f := range files {
		if len(pages) == maxPages {
			break
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		if len(b) > MaxVisionImageBytes || !bytes.HasPrefix(b, []byte{0xFF, 0xD8}) {
			return nil, fmt.Errorf("%w: rendered page is not usable", ErrUnreadable)
		}
		pages = append(pages, Page{MIME: "image/jpeg", Data: b})
	}
	return pages, nil
}
