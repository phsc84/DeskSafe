package img

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"slices"
	"testing"
)

func pngChunk(typ, data string) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	b = append(append(b, typ...), data...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[4:]))
}

func deflate(s string) string {
	var b bytes.Buffer
	w := zlib.NewWriter(&b)
	w.Write([]byte(s)) //nolint:errcheck
	w.Close()
	return b.String()
}

// TestUnkept: metadata that no output gets is named, so that a folder run keeps the original (FC-5, SF-6).
func TestUnkept(t *testing.T) {
	still := pngOf(t, quadrants())
	with := func(chunks ...[]byte) []byte {
		return slices.Insert(slices.Clone(still), 33, slices.Concat(chunks...)...)
	}
	soi, scan := []byte{0xFF, 0xD8}, []byte{0xFF, 0xDA, 0, 2}
	xmp := func(data string) []byte { return pngChunk("iTXt", "XML:com.adobe.xmp\x00"+data) }
	for name, c := range map[string]struct {
		format string
		b      []byte
		want   []string
		xmp    string
	}{
		"nothing":           {PNG, still, nil, ""},
		"the program":       {PNG, with(pngChunk("tEXt", "Software\x00Paint")), nil, ""},
		"texts":             {PNG, with(pngChunk("tEXt", "Title\x00x"), pngChunk("zTXt", "Author\x00\x00y"), pngChunk("iTXt", "z\x00")), []string{"PNG text not kept"}, ""},
		"XMP":               {PNG, with(xmp("\x00\x00en\x00key\x00<x/>")), nil, "<x/>"},
		"compressed XMP":    {PNG, with(xmp("\x01\x00\x00\x00" + deflate("<y/>"))), nil, "<y/>"},
		"damaged XMP":       {PNG, with(xmp("\x01\x00\x00\x00no")), []string{"damaged XMP, not kept"}, ""},
		"short XMP":         {PNG, with(xmp("\x01")), []string{"damaged XMP, not kept"}, ""},
		"JPEG":              {JPEG, slices.Concat(soi, segment(0xE1, append(slices.Clone(exifHeader), "e"...)), segment(0xED, []byte("Photoshop 3.0\x008BIM\x03\xED")), scan), nil, ""},
		"JPEG for printing": {JPEG, slices.Concat(soi, segment(0xC2, []byte{8, 0, 9, 0, 9, 4}), scan), []string{"print colours (CMYK) are now RGB and may look different"}, ""},
		"JPEG in colour":    {JPEG, slices.Concat(soi, segment(0xC0, []byte{8, 0, 9, 0, 9, 3}), scan), nil, ""},
		"JPEG with all": {JPEG, slices.Concat(soi, segment(0xFE, []byte("hello")), segment(0xED, []byte("Photoshop 3.0\x008BIM\x04\x04")),
			segment(0xE1, []byte("http://ns.adobe.com/xmp/extension/\x00...")), scan), []string{"JPEG comment not kept", "IPTC data not kept", "extended XMP not kept"}, ""},
	} {
		if got := losses(c.format, c.b); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		if m := pngMeta(c.b); string(m.XMP) != c.xmp {
			t.Errorf("%s: XMP %q", name, m.XMP)
		}
	}
	if _, ok := inflate([]byte(deflate(string(make([]byte, 16<<20+1))))); ok {
		t.Error("more than 16 MB")
	}
	if b, ok := inflate([]byte(deflate(string(make([]byte, 16<<20))))); !ok || len(b) != 16<<20 {
		t.Error("16 MB")
	}
}
