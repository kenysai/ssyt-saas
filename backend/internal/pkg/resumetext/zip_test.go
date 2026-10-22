package resumetext

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"hash/crc32"
	"io"
)

// zipBuilder makes small DOCX-like archives for tests.
type zipBuilder struct {
	buf *bytes.Buffer
	zw  *zip.Writer
}

func newZip(buf *bytes.Buffer) *zipBuilder { return &zipBuilder{buf: buf, zw: zip.NewWriter(buf)} }

func (z *zipBuilder) add(name string, data []byte) {
	w, _ := z.zw.Create(name)
	_, _ = w.Write(data)
}

func (z *zipBuilder) close() []byte { _ = z.zw.Close(); return z.buf.Bytes() }

// rawLiar adds an entry whose header claims size bytes unpacked while it really holds n bytes of filler.
func (z *zipBuilder) rawLiar(name string, claimed uint64, filler byte, n int) {
	var comp bytes.Buffer
	fw, _ := flate.NewWriter(&comp, flate.BestCompression)
	chunk := bytes.Repeat([]byte{filler}, 1<<20)
	crc := crc32.NewIEEE()
	for left := n; left > 0; {
		k := min(left, len(chunk))
		_, _ = fw.Write(chunk[:k])
		_, _ = crc.Write(chunk[:k])
		left -= k
	}
	_ = fw.Close()
	hdr := &zip.FileHeader{Name: name, Method: zip.Deflate, CRC32: crc.Sum32(), CompressedSize64: uint64(comp.Len()), UncompressedSize64: claimed}
	w, _ := z.zw.CreateRaw(hdr)
	_, _ = io.Copy(w, &comp)
}
