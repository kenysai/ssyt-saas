package recruit

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"strings"
)

const (
	signaturePrefix = "data:image/png;base64,"
	// maxSignatureBytes is the size of the PNG itself (decoded), the limit the candidate is told about.
	maxSignatureBytes = 200 * 1024
	maxSignatureKB    = maxSignatureBytes / 1024
	// maxSignatureWidth and maxSignatureHeight are what the signature pad can produce; a PNG declaring more is
	// refused before its pixels are decoded (a few KB of PNG can declare gigabytes of pixels).
	maxSignatureWidth  = 2000
	maxSignatureHeight = 1000
)

// normalizeSignature checks the signature a candidate drew and returns the data URL to store. Whatever came in is
// decoded and encoded again, so the stored PNG holds the pixels and nothing else: no extra chunks, no text, no
// bytes after the end of the image. It is refused when it is not a PNG data URL (ErrOfferSignatureInvalid), when
// the PNG is larger than 200 KB (ErrOfferSignatureTooLarge), or when it is empty: nothing drawn, or one colour all
// over (ErrOfferSignatureInvalid).
func normalizeSignature(dataURL string) (string, error) {
	if !strings.HasPrefix(dataURL, signaturePrefix) {
		return "", ErrOfferSignatureInvalid
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, signaturePrefix))
	if err != nil {
		return "", ErrOfferSignatureInvalid
	}
	if len(raw) > maxSignatureBytes {
		return "", signatureTooLarge(maxSignatureKB)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxSignatureWidth || cfg.Height > maxSignatureHeight {
		return "", ErrOfferSignatureInvalid
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil || isBlank(img) {
		return "", ErrOfferSignatureInvalid
	}
	var out bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&out, img); err != nil {
		return "", ErrOfferSignatureInvalid
	}
	if out.Len() > maxSignatureBytes {
		return "", signatureTooLarge(maxSignatureKB)
	}
	return signaturePrefix + base64.StdEncoding.EncodeToString(out.Bytes()), nil
}

// isBlank reports whether every pixel of img looks the same: a pad nobody drew on (fully transparent, or one
// colour). Pixels with no opacity are all the same whatever colour they carry.
func isBlank(img image.Image) bool {
	b := img.Bounds()
	pixel := func(x, y int) [4]uint32 {
		r, g, bl, a := img.At(x, y).RGBA()
		if a == 0 {
			return [4]uint32{}
		}
		return [4]uint32{r, g, bl, a}
	}
	first := pixel(b.Min.X, b.Min.Y)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if pixel(x, y) != first {
				return false
			}
		}
	}
	return true
}
