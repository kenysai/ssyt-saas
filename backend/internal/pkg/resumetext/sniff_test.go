package resumetext

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
)

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestSniffByContent(t *testing.T) {
	var jpg bytes.Buffer
	if err := jpeg.Encode(&jpg, image.NewGray(image.Rect(0, 0, 8, 8)), nil); err != nil {
		t.Fatal(err)
	}
	webp := append([]byte("RIFF\x24\x00\x00\x00WEBPVP8 "), make([]byte, 24)...)
	gbk, _ := simplifiedchinese.GB18030.NewEncoder().String("姓名：测试候选人\n手机：13800000000\n求职意向：后端工程师\n")
	utf16, _ := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewEncoder().String("姓名：测试候选人\n手机：13800000000\n")
	oleOther := append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, make([]byte, 2048)...) // an .xls: no WordDocument

	cases := []struct {
		name string
		data []byte
		want Kind
		err  error
	}{
		{"pdf", golden(t, "chrome-two-column.pdf"), KindPDF, nil},
		{"pdf with junk before the header", append([]byte("\r\n\r\n  junk "), golden(t, "chrome-two-column.pdf")...), KindPDF, nil},
		{"docx", golden(t, "resume-single-column.docx"), KindDOCX, nil},
		{"doc", golden(t, "resume-single-column.doc"), KindDOC, nil},
		{"ole without a Word document", oleOther, "", ErrUnknownType},
		{"png", pngBytes(t, 4, 4), KindPNG, nil},
		{"jpeg", jpg.Bytes(), KindJPEG, nil},
		{"webp", webp, KindWEBP, nil},
		{"utf-8 text", []byte("姓名：测试候选人\n手机：13800000000\n"), KindTXT, nil},
		{"utf-8 text with a BOM", append([]byte{0xEF, 0xBB, 0xBF}, "姓名：测试\n"...), KindTXT, nil},
		{"gb18030 text", []byte(gbk), KindTXT, nil},
		{"utf-16 text", []byte(utf16), KindTXT, nil},
		{"ascii text", []byte("Name: Test Candidate\nPhone: 13800000000\n"), KindTXT, nil},
		{"windows executable", append([]byte("MZ\x90\x00\x03\x00\x00\x00"), make([]byte, 600)...), "", ErrUnknownType},
		{"elf executable", append([]byte("\x7fELF\x02\x01\x01\x00"), make([]byte, 600)...), "", ErrUnknownType},
		{"binary with NULs", append([]byte("hello\x00world"), make([]byte, 100)...), "", ErrUnknownType},
		{"shell script (plain text as far as sniffing goes)", []byte("#!/bin/sh\necho hi\n"), KindTXT, nil},
		{"empty", nil, "", ErrUnknownType},
		{"rtf", []byte(`{\rtf1\ansi\deff0 {\fonttbl {\f0 Arial;}} Hello}`), KindTXT, nil}, // plain text as far as sniffing goes
		{"png too wide", pngBytes(t, MaxImageSide+1, 1), "", ErrImageTooLarge},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := Sniff(bytes.NewReader(c.data), int64(len(c.data)))
			if got != c.want || !errors.Is(err, c.err) && !(c.err == nil && err == nil) {
				t.Errorf("Sniff = %q, %v; want %q, %v", got, err, c.want, c.err)
			}
		})
	}
}

func TestSniffRejectsZipsThatAreNotWordDocuments(t *testing.T) {
	zipOf := func(names ...string) []byte {
		zb := newZip(&bytes.Buffer{})
		for _, n := range names {
			zb.add(n, []byte("x"))
		}
		return zb.close()
	}
	if k, err := Sniff(bytes.NewReader(zipOf("xl/workbook.xml")), 1000); err == nil {
		t.Errorf("an .xlsx was accepted as %q", k)
	}
	data := zipOf("[Content_Types].xml", "word/document.xml")
	if k, err := Sniff(bytes.NewReader(data), int64(len(data))); err != nil || k != KindDOCX {
		t.Errorf("Sniff = %q, %v; want docx", k, err)
	}
	// a truncated zip has no central directory
	if _, err := Sniff(bytes.NewReader(data[:len(data)/2]), int64(len(data)/2)); err == nil {
		t.Error("a truncated zip was accepted")
	}
}

func TestOversizedImagesAreRefused(t *testing.T) {
	big := append(pngBytes(t, 4, 4), make([]byte, MaxImageBytes)...) // valid header, over the byte cap
	if _, err := Sniff(bytes.NewReader(big), int64(len(big))); !errors.Is(err, ErrImageTooLarge) {
		t.Errorf("err = %v, want ErrImageTooLarge", err)
	}
}

func TestDetectUsesTheContentAndOnlyChecksTheExtensionIsSupported(t *testing.T) {
	exe := append([]byte("MZ\x90\x00"), make([]byte, 600)...)
	if _, err := DetectBytes("resume.pdf", exe); !errors.Is(err, ErrUnknownType) {
		t.Errorf("an executable named .pdf: err = %v, want ErrUnknownType", err)
	}
	docx := golden(t, "resume-single-column.docx")
	if k, err := DetectBytes("resume.doc", docx); err != nil || k != KindDOCX {
		t.Errorf("a docx saved as .doc: %q, %v; the content decides", k, err)
	}
	if _, err := DetectBytes("resume.exe", docx); !errors.Is(err, ErrBadExtension) {
		t.Errorf("err = %v, want ErrBadExtension", err)
	}
	for name, ok := range map[string]bool{"a.PDF": true, "a.DocX": true, "a.jpeg": true, "a.webp": true, "a": false, "a.pdf.exe": false, "a.rtf": false, "a.zip": false} {
		if got := ExtensionAllowed(name); got != ok {
			t.Errorf("ExtensionAllowed(%q) = %v", name, got)
		}
	}
}

func TestKindHelpers(t *testing.T) {
	if !KindPNG.IsImage() || KindPDF.IsImage() || KindJPEG.MIME() != "image/jpeg" || KindDOC.MIME() != "" {
		t.Error("kind helpers")
	}
}
