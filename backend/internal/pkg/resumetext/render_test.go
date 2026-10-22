package resumetext

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/jpeg"
	"strconv"
	"testing"
)

func TestRenderScannedPDFWithPdftoppm(t *testing.T) {
	e := NewExtractor()
	needTool(t, e.Pdftoppm, "pdftoppm")
	pages, err := e.RenderPDFPages(context.Background(), golden(t, "scanned-image-only.pdf"), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 {
		t.Fatalf("pages = %d, want 1", len(pages))
	}
	checkPage(t, pages[0])
}

func checkPage(t *testing.T, p Page) {
	t.Helper()
	if p.MIME != "image/jpeg" || !bytes.HasPrefix(p.Data, []byte{0xFF, 0xD8}) {
		t.Fatalf("not a JPEG: %q", p.MIME)
	}
	if len(p.Data) > MaxVisionImageBytes {
		t.Errorf("page is %d bytes, over the cap", len(p.Data))
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(p.Data))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width > VisionImageSide || cfg.Height > VisionImageSide || max(cfg.Width, cfg.Height) < VisionImageSide-2 {
		t.Errorf("page is %dx%d, want the longer side at %d", cfg.Width, cfg.Height, VisionImageSide)
	}
}

func TestRenderCapsThePageCount(t *testing.T) {
	e := NewExtractor()
	needTool(t, e.Pdftoppm, "pdftoppm")
	data := golden(t, "cjk-predefined-cmap-8pages.pdf")
	ctx := context.Background()
	if pages, err := e.RenderPDFPages(ctx, data, 2); err != nil || len(pages) != 2 {
		t.Errorf("asked for 2: got %d, %v", len(pages), err)
	}
	pages, err := e.RenderPDFPages(ctx, data, 0)
	if err != nil || len(pages) != MaxVisionPages {
		t.Errorf("default cap: got %d, %v, want %d", len(pages), err, MaxVisionPages)
	}
	if pages, err = e.RenderPDFPages(ctx, data, 99); err != nil || len(pages) != MaxVisionPages {
		t.Errorf("a request above the cap: got %d, %v, want %d", len(pages), err, MaxVisionPages)
	}
}

func TestRenderFailures(t *testing.T) {
	ctx := context.Background()
	data := golden(t, "scanned-image-only.pdf")
	if _, err := (&Extractor{}).RenderPDFPages(ctx, data, 1); !errors.Is(err, ErrRenderUnavailable) {
		t.Errorf("no tool: err = %v", err)
	}
	// a tool that renders nothing, one that crashes, one that writes something that is not a JPEG or is too big
	for name, script := range map[string]string{
		"nothing":      "cat >/dev/null",
		"crash":        "cat >/dev/null; exit 1",
		"not a jpeg":   "cat >/dev/null; echo hello > page-1.jpg",
		"over the cap": "cat >/dev/null; printf '\\377\\330' > page-1.jpg; head -c " + strconv.Itoa(MaxVisionImageBytes+10) + " /dev/zero >> page-1.jpg",
	} {
		e := &Extractor{Pdftoppm: fakeTool(t, script)}
		if _, err := e.RenderPDFPages(ctx, data, 1); !errors.Is(err, ErrUnreadable) {
			t.Errorf("%s: err = %v, want ErrUnreadable", name, err)
		}
	}
}

func TestRenderCleansUpItsTempDir(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	e := &Extractor{Pdftoppm: fakeTool(t, "cat >/dev/null; printf '\\377\\330\\377' > page-1.jpg")}
	if pages, err := e.RenderPDFPages(context.Background(), []byte("%PDF-"), 1); err != nil || len(pages) != 1 {
		t.Fatalf("%d pages, %v", len(pages), err)
	}
	if left := globCount(t, tmp+"/resume-*"); left != 0 {
		t.Errorf("%d temporary directories left behind", left)
	}
	// ... and on failure too
	e = &Extractor{Pdftoppm: fakeTool(t, "exit 1")}
	_, _ = e.RenderPDFPages(context.Background(), []byte("%PDF-"), 1)
	if left := globCount(t, tmp+"/resume-*"); left != 0 {
		t.Errorf("%d temporary directories left behind after a failure", left)
	}
}
