package img

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/gif"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestMoreDataNamed: data that cameras and programs add, in parts of their own or behind the picture, is named,
// so that a folder run keeps the original; the small marks of phones aren't (FC-5, SF-46).
func TestMoreDataNamed(t *testing.T) {
	data := func(n int) []byte { return bytes.Repeat([]byte("data"), n/4) }
	photo := encodeJPEG(t, quadrants(), Meta{})
	jpg := func(segs ...[]byte) []byte { return slices.Insert(slices.Clone(photo), 2, slices.Concat(segs...)...) }
	still := encode(t, func(b *bytes.Buffer) error { return gif.Encode(b, image.NewRGBA(image.Rect(0, 0, 4, 4)), nil) })
	png := pngOf(t, quadrants())
	webp, err := os.ReadFile(filepath.Join("testdata", "photo.webp"))
	if err != nil {
		t.Fatal(err)
	}
	chunk := func(typ string, n int) []byte {
		return slices.Concat([]byte(typ), binary.LittleEndian.AppendUint32(nil, uint32(n)), data(n))
	}
	// A list with a smaller version of 40,000 bytes.
	list := mpf(0x20030000, 0x40010002)
	binary.LittleEndian.PutUint32(list[len(list)-12:], 40_000)
	scan := []byte{0xFF, 0xDA, 0, 2, 1, 2, 0xFF, 0, 0xFF, 0xD0, 0xFF, 0xFF}
	scans := slices.Concat([]byte{0xFF, 0xD8}, scan, segment(0xC4, []byte("table")), scan)
	big := segment(0xE4, data(60_000))

	for name, c := range map[string]struct {
		format string
		b      []byte
		want   string
	}{
		"JPEG":                          {JPEG, photo, ""},
		"thermal":                       {JPEG, jpg(segment(0xE1, []byte("FLIR\x00\x01\x00\x00..."))), noOther},
		"where it comes from":           {JPEG, jpg(segment(0xEB, []byte("JP\x00\x01\x00\x00\x00\x01jumb"))), noOther},
		"measurements of a phone":       {JPEG, jpg(big, segment(0xE5, []byte("x")), segment(0xEE, []byte("Adobe"))), ""},
		"temperatures of a drone":       {JPEG, jpg(big, big), noOther},
		"settings of Photoshop":         {JPEG, jpg(segment(0xED, []byte("Photoshop 3.0\x008BIM\x04\x0C...8BIM"))), ""},
		"path of Photoshop":             {JPEG, jpg(segment(0xED, []byte("Photoshop 3.0\x008BIM\x04\x0C...8BIM\x07\xD0..."))), "path of Photoshop not kept"},
		"behind a JPEG":                 {JPEG, append(slices.Clone(photo), data(5000)...), noOther},
		"a mark behind a JPEG":          {JPEG, append(slices.Clone(photo), data(4000)...), ""},
		"filled up":                     {JPEG, append(slices.Clone(photo), make([]byte, 100_000)...), ""},
		"smaller version":               {JPEG, slices.Concat(jpg(list), data(40_000)), ""},
		"more than the smaller version": {JPEG, slices.Concat(jpg(list), data(120_000)), noOther},
		"several scans":                 {JPEG, slices.Concat(scans, []byte{0xFF, 0xD9}, data(5000)), noOther},
		"no end":                        {JPEG, slices.Concat(scans, bytes.Repeat([]byte{1}, 5000)), ""},
		"damaged":                       {JPEG, slices.Concat(scans, []byte{0xFF, 0xC4, 0, 0}, data(5000)), ""},
		"behind a PNG":                  {PNG, append(slices.Clone(png), data(5000)...), noOther},
		"a mark behind a PNG":           {PNG, append(slices.Clone(png), data(4000)...), ""},
		"PNG that ends early":           {PNG, append(slices.Clone(png[:len(png)-12]), data(5000)...), ""},
		"behind a GIF":                  {GIF, append(slices.Clone(still), data(5000)...), noOther},
		"a mark behind a GIF":           {GIF, append(slices.Clone(still), data(4000)...), ""},
		"WebP":                          {WebP, webp, ""},
		"behind a WebP":                 {WebP, append(slices.Clone(webp), data(5000)...), noOther},
		"own part of a WebP":            {WebP, append(slices.Clone(webp), chunk("OWN ", 5000)...), noOther},
		"small part of a WebP":          {WebP, append(slices.Clone(webp), chunk("OWN ", 4000)...), ""},
	} {
		var want []string
		if c.want != "" {
			want = []string{c.want}
		}
		if got := losses(c.format, c.b); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

// TestSegmentsUpToTheEnd: those between the scans are seen, too.
func TestSegmentsUpToTheEnd(t *testing.T) {
	scan := []byte{0xFF, 0xDA, 0, 2, 7, 0xFF, 0, 0xFF, 0xD7, 9}
	b := slices.Concat([]byte{0xFF, 0xD8}, segment(0xFE, []byte("a")), scan, segment(0xFE, []byte("b")), scan, []byte{0xFF, 0xD9, 1, 2, 3})
	var got []string
	if end := jpegSegments(b, func(_ byte, data []byte) { got = append(got, string(data)) }); end != len(b)-3 || !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("end %d of %d, %q", end, len(b), got)
	}
}
