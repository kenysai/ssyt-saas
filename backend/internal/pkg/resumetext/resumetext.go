// Package resumetext turns an uploaded resume file into text for the AI steps: it recognises what the file
// really is (sniff.go), reads PDF, DOCX, DOC and plain text (with a garbage check and rims' minimal clean),
// renders PDF pages to pictures for a vision model, and names the limits of an upload (limits.go).
//
// PDF text comes from two engines, poppler's pdftotext when it is installed (the backend image has it) and the
// pure-Go ledongthuc/pdf reader otherwise or as a second opinion, because neither alone is enough: on the
// golden samples in testdata the Go reader returns Kangxi-radical text for some PDFs and plain noise for
// others, where pdftotext is right. A .doc is converted with antiword. Both tools are untrusted-input parsers:
// they run as separate processes under a deadline, a memory and CPU limit, and an output cap.
package resumetext

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/ledongthuc/pdf"
)

var (
	// ErrUnsupportedFormat: no extractor for this kind or extension.
	ErrUnsupportedFormat = errors.New("unsupported resume file format")
	// ErrUnreadable: the file holds no usable text: a scan or a picture inside a PDF, fonts that cannot be
	// mapped to characters, an empty or damaged file. A vision model may still be able to read it.
	ErrUnreadable = errors.New("resume has no readable text")
	// ErrDocConversion: a .doc could not be converted (no converter installed, a damaged, encrypted or
	// pre-Word-97 file). The user's way out is saving it as DOCX or PDF.
	ErrDocConversion = errors.New("cannot convert .doc file")
	// ErrRenderUnavailable: no pdftoppm, so PDF pages cannot be rendered.
	ErrRenderUnavailable = errors.New("pdf renderer not available")
)

// Extractor reads resume files. The tool paths are looked up once; an empty path means that tool is not
// installed and its feature degrades (PDF falls back to the Go reader, .doc is refused, no page rendering).
type Extractor struct {
	Pdftotext string
	Antiword  string
	Pdftoppm  string
	// Timeout bounds each tool run and the Go PDF reader (default ToolTimeout).
	Timeout time.Duration

	sem chan struct{} // bounds the processes running at once
}

// NewExtractor finds the tools on PATH.
func NewExtractor() *Extractor {
	e := &Extractor{Timeout: ToolTimeout, sem: make(chan struct{}, 4)}
	e.Pdftotext, _ = exec.LookPath("pdftotext")
	e.Antiword, _ = exec.LookPath("antiword")
	e.Pdftoppm, _ = exec.LookPath("pdftoppm")
	return e
}

var (
	defaultOnce sync.Once
	defaultExt  *Extractor
)

// Default is the shared extractor.
func Default() *Extractor {
	defaultOnce.Do(func() { defaultExt = NewExtractor() })
	return defaultExt
}

// Extract reads text out of a file by extension (with the leading dot, any case) using the default extractor.
// Prefer Detect/Sniff and Extractor.Extract, which go by content.
func Extract(ext string, data []byte) (string, error) {
	var k Kind
	switch strings.ToLower(ext) {
	case ".pdf":
		k = KindPDF
	case ".docx":
		k = KindDOCX
	case ".doc":
		k = KindDOC
	case ".txt":
		k = KindTXT
	default:
		return "", fmt.Errorf("%w: %s", ErrUnsupportedFormat, ext)
	}
	return Default().Extract(context.Background(), k, data)
}

// Extract returns the cleaned text of a file of the given kind: normalised, minimally cleaned (NormalizeText,
// MinimalClean) and capped. A text under MinTextRunes is returned as it is (the caller says "too short" or
// tries a vision model); ErrUnreadable means there was nothing usable at all. Pictures have no text: use the
// vision path for them.
func (e *Extractor) Extract(ctx context.Context, kind Kind, data []byte) (string, error) {
	switch kind {
	case KindPDF:
		return e.extractPDF(ctx, data)
	case KindDOCX:
		text, err := extractDocx(data)
		if err != nil {
			return "", err
		}
		return finish(text)
	case KindDOC:
		return e.extractDoc(ctx, data)
	case KindTXT:
		return finish(decodeText(data))
	}
	return "", fmt.Errorf("%w: %s", ErrUnsupportedFormat, kind)
}

// finish tidies a text and turns "nothing" into ErrUnreadable.
func finish(text string) (string, error) {
	text = Tidy(text)
	if text == "" {
		return "", ErrUnreadable
	}
	return text, nil
}

func (e *Extractor) timeout() time.Duration {
	if e.Timeout > 0 {
		return e.Timeout
	}
	return ToolTimeout
}

// extractPDF runs the engines in order (pdftotext, then the Go reader) and takes the first usable result; when
// none is, the best of what there is: some short text over noise, and ErrUnreadable if all is noise or empty.
func (e *Extractor) extractPDF(ctx context.Context, data []byte) (string, error) {
	var best string
	bestQ := qGarbage
	consider := func(text string) bool {
		text = Tidy(text)
		q := classify(text)
		if q < bestQ || (q == bestQ && q != qGarbage && RuneLen(text) > RuneLen(best)) {
			best, bestQ = text, q
		}
		return q == qUsable
	}
	if e.Pdftotext != "" {
		out, err := e.run(ctx, e.Pdftotext, []string{"-enc", "UTF-8", "-nopgbrk", "-l", fmt.Sprint(MaxPDFPages), "-q", "-", "-"}, data)
		if err == nil && consider(string(out)) {
			return best, nil
		}
	}
	if text, err := e.goPDFText(ctx, data); err == nil && consider(text) {
		return best, nil
	}
	if bestQ == qGarbage {
		return "", ErrUnreadable
	}
	return best, nil
}

// goPDFText reads a PDF with ledongthuc/pdf, which panics on some damaged files and can run for long on
// others: it runs in its own goroutine under the deadline (a timed-out run is abandoned, not stopped).
func (e *Extractor) goPDFText(ctx context.Context, data []byte) (string, error) {
	type result struct {
		text string
		err  error
	}
	done := make(chan result, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- result{err: fmt.Errorf("pdf reader panic: %v", r)}
			}
		}()
		r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			done <- result{err: fmt.Errorf("open pdf: %w", err)}
			return
		}
		var buf bytes.Buffer
		fonts := make(map[string]*pdf.Font)
		pages := min(r.NumPage(), MaxPDFPages)
		for i := 1; i <= pages && buf.Len() < 4<<20; i++ {
			p := r.Page(i)
			for _, name := range p.Fonts() {
				if _, ok := fonts[name]; !ok {
					f := p.Font(name)
					fonts[name] = &f
				}
			}
			text, err := p.GetPlainText(fonts)
			if err != nil {
				done <- result{err: fmt.Errorf("read pdf page: %w", err)}
				return
			}
			buf.WriteString(text)
			buf.WriteByte('\n')
		}
		done <- result{text: buf.String()}
	}()
	t := time.NewTimer(e.timeout())
	defer t.Stop()
	select {
	case r := <-done:
		return r.text, r.err
	case <-t.C:
		return "", context.DeadlineExceeded
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (e *Extractor) extractDoc(ctx context.Context, data []byte) (string, error) {
	if e.Antiword == "" {
		return "", fmt.Errorf("%w: no converter installed", ErrDocConversion)
	}
	out, err := e.run(ctx, e.Antiword, []string{"-m", "UTF-8.txt", "-w", "0", "-"}, data)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrDocConversion, err)
	}
	text := Tidy(string(out))
	if classify(text) == qGarbage {
		return "", fmt.Errorf("%w: no readable text came out", ErrDocConversion)
	}
	return text, nil
}

// maxToolOutput caps what a converter may write; more is cut (a real resume is a few KB).
const maxToolOutput = 8 << 20

// limitedBuffer keeps at most max bytes and silently drops the rest (so the tool is never blocked on a full
// pipe and the memory stays bounded).
type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if room := l.max - l.buf.Len(); room > 0 {
		l.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

// run executes a converter on stdin data and returns its stdout. The process runs without the server's
// environment, under the deadline, and (through sh, where there is one) with limits on its memory and CPU time.
func (e *Extractor) run(ctx context.Context, bin string, args []string, stdin []byte) ([]byte, error) {
	return e.runIn(ctx, "", bin, args, stdin)
}

func (e *Extractor) runIn(ctx context.Context, dir, bin string, args []string, stdin []byte) ([]byte, error) {
	if e.sem != nil {
		select {
		case e.sem <- struct{}{}:
			defer func() { <-e.sem }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	ctx, cancel := context.WithTimeout(ctx, e.timeout())
	defer cancel()

	name, full := bin, args
	if sh, err := exec.LookPath("sh"); err == nil {
		// ulimit -v: address space in KB (2 GB), -t: CPU seconds. Failing to set one (macOS) is not fatal.
		name = sh
		full = append([]string{"-c", `ulimit -v 2097152 2>/dev/null; ulimit -t 60 2>/dev/null; exec "$0" "$@"`, bin}, args...)
	}
	cmd := exec.CommandContext(ctx, name, full...)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "LANG=C.UTF-8", "HOME=/tmp"}
	cmd.Dir = dir
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	out := &limitedBuffer{max: maxToolOutput}
	cmd.Stdout = out
	cmd.Stderr = io.Discard
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%s failed: %w", bin, err)
	}
	return out.buf.Bytes(), nil
}

// ToolsAvailable reports which converters were found, for the startup log.
func (e *Extractor) ToolsAvailable() (pdftotext, antiword, pdftoppm bool) {
	return e.Pdftotext != "", e.Antiword != "", e.Pdftoppm != ""
}

// tempDir makes a private working directory for a tool; the caller removes it.
func tempDir() (string, error) { return os.MkdirTemp("", "resume-") }
