package recruit

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand"
	"strings"
	"testing"
)

func pngBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func dataURL(raw []byte) string { return signaturePrefix + base64.StdEncoding.EncodeToString(raw) }

// a transparent pad with a diagonal stroke
func stroke(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < h; i++ {
		img.Set(i*w/h, i, color.NRGBA{0, 0, 0, 255})
	}
	return img
}

func TestNormalizeSignatureAcceptsADrawing(t *testing.T) {
	in := dataURL(pngBytes(t, stroke(300, 100)))
	out, err := normalizeSignature(in)
	if err != nil || !strings.HasPrefix(out, signaturePrefix) {
		t.Fatalf("%v %.30s", err, out)
	}
	// what comes out is a PNG with the same pixels
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(out, signaturePrefix))
	got, err := png.Decode(bytes.NewReader(raw))
	if err != nil || got.Bounds().Dx() != 300 || got.Bounds().Dy() != 100 {
		t.Fatalf("decode: %v", err)
	}
	if _, _, _, a := got.At(0, 0).RGBA(); a == 0 {
		t.Fatal("the stroke is gone")
	}
}

func TestNormalizeSignatureStripsWhatIsNotPixels(t *testing.T) {
	raw := pngBytes(t, stroke(120, 60))
	trailing := append(append([]byte{}, raw...), []byte("<?php evil() ?> trailing bytes after IEND")...)
	out, err := normalizeSignature(dataURL(trailing))
	if err != nil {
		t.Fatal(err)
	}
	stored, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(out, signaturePrefix))
	if bytes.Contains(stored, []byte("evil")) || bytes.Contains(stored, []byte("trailing")) {
		t.Fatal("bytes after the image were kept")
	}
	// an extra text chunk goes too: a well-formed tEXt chunk right after the PNG signature
	body := []byte("tEXtComment\x00hidden payload")
	chunk := make([]byte, 0, len(body)+8)
	chunk = binary.BigEndian.AppendUint32(chunk, uint32(len(body)-4))
	chunk = append(chunk, body...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(body))
	withText := append(append(append([]byte{}, raw[:8]...), chunk...), raw[8:]...)
	if !bytes.Contains(withText, []byte("hidden payload")) {
		t.Fatal("the test chunk is missing")
	}
	if _, err := png.Decode(bytes.NewReader(withText)); err != nil {
		t.Fatalf("the test chunk is malformed: %v", err)
	}
	out, err = normalizeSignature(dataURL(withText))
	if err != nil {
		t.Fatal(err)
	}
	stored, _ = base64.StdEncoding.DecodeString(strings.TrimPrefix(out, signaturePrefix))
	if bytes.Contains(stored, []byte("tEXt")) || bytes.Contains(stored, []byte("hidden payload")) {
		t.Fatal("a text chunk was kept")
	}
}

func TestNormalizeSignatureRefusals(t *testing.T) {
	jpg := new(bytes.Buffer)
	if err := jpeg.Encode(jpg, stroke(50, 50), nil); err != nil {
		t.Fatal(err)
	}
	white := image.NewNRGBA(image.Rect(0, 0, 100, 40))
	for i := range white.Pix {
		white.Pix[i] = 255
	}
	// transparent pixels that carry different colours still count as one (nothing visible)
	ghost := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	ghost.Set(3, 3, color.NRGBA{200, 10, 10, 0})
	// a huge canvas that compresses to almost nothing: a decompression bomb. Encoded at the best level so it stays
	// under the size limit and reaches the dimension check (the default level of Go 1.27 makes it over 400 KB).
	var bombPNG bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&bombPNG, image.NewGray(image.Rect(0, 0, 8000, 8000))); err != nil {
		t.Fatal(err)
	}
	if bombPNG.Len() > maxSignatureBytes {
		t.Fatalf("the bomb fixture is %d bytes, over the size limit: it would not reach the dimension check", bombPNG.Len())
	}
	// one past the limits of the pad
	wide := stroke(maxSignatureWidth+1, 10)
	tall := stroke(10, maxSignatureHeight+1)

	cases := []struct {
		name string
		in   string
		want error
	}{
		{"empty", "", ErrOfferSignatureInvalid},
		{"a jpeg as a data URL", "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpg.Bytes()), ErrOfferSignatureInvalid},
		{"jpeg bytes under a png prefix", dataURL(jpg.Bytes()), ErrOfferSignatureInvalid},
		{"not base64", signaturePrefix + "!!!not base64!!!", ErrOfferSignatureInvalid},
		{"base64 of text", dataURL([]byte("hello")), ErrOfferSignatureInvalid},
		{"a truncated png", dataURL(pngBytes(t, stroke(100, 50))[:40]), ErrOfferSignatureInvalid},
		{"fully transparent", dataURL(pngBytes(t, image.NewNRGBA(image.Rect(0, 0, 100, 40)))), ErrOfferSignatureInvalid},
		{"transparent with hidden colours", dataURL(pngBytes(t, ghost)), ErrOfferSignatureInvalid},
		{"one colour all over", dataURL(pngBytes(t, white)), ErrOfferSignatureInvalid},
		{"a decompression bomb", dataURL(bombPNG.Bytes()), ErrOfferSignatureInvalid},
		{"too wide", dataURL(pngBytes(t, wide)), ErrOfferSignatureInvalid},
		{"too tall", dataURL(pngBytes(t, tall)), ErrOfferSignatureInvalid},
	}
	for _, c := range cases {
		if _, err := normalizeSignature(c.in); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, err, c.want)
		}
	}

	// noise does not compress: bigger than 200 KB as a PNG
	noise := image.NewNRGBA(image.Rect(0, 0, 400, 400))
	rng := rand.New(rand.NewSource(1))
	for i := range noise.Pix {
		noise.Pix[i] = uint8(rng.Intn(256))
	}
	_, err := normalizeSignature(dataURL(pngBytes(t, noise)))
	var de *detailedError
	if !errors.Is(err, ErrOfferSignatureTooLarge) || !errors.As(err, &de) || de.Details["max_kb"] != 200 {
		t.Errorf("a big png: %v", err)
	}

	// the limits themselves are fine
	if _, err := normalizeSignature(dataURL(pngBytes(t, stroke(maxSignatureWidth, maxSignatureHeight)))); err != nil {
		t.Errorf("2000x1000: %v", err)
	}
}
