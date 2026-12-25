package img

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/gif"
	"slices"
	"strings"
	"testing"

	"github.com/phsc84/desksafe/internal/heif"
)

// mpf is the segment that lists the pictures of a JPEG, with these attributes.
func mpf(attributes ...uint32) []byte {
	le := binary.LittleEndian
	b := []byte("II*\x00\x08\x00\x00\x00\x01\x00") // one entry
	b = le.AppendUint16(b, 0xB002)
	b = le.AppendUint16(b, 7)
	b = le.AppendUint32(b, uint32(16*len(attributes)))
	b = le.AppendUint32(b, 26)
	b = le.AppendUint32(b, 0)
	for _, a := range attributes {
		b = append(le.AppendUint32(b, a), make([]byte, 12)...)
	}
	return segment(0xE2, append([]byte("MPF\x00"), b...))
}

// TestOtherContentsNamed: more pictures and data of other programs in a file are named, so that a folder run
// keeps the original (FC-5, SF-38).
func TestOtherContentsNamed(t *testing.T) {
	jpg := func(seg []byte) []byte { return slices.Insert(encodeJPEG(t, quadrants(), Meta{}), 2, seg...) }
	png := func(chunk []byte) []byte { return slices.Insert(pngOf(t, quadrants()), 33, chunk...) }
	bmp := func(size byte, space string) []byte {
		b := make([]byte, 140)
		b[14] = size
		copy(b[70:], space)
		return b
	}
	still := encode(t, func(b *bytes.Buffer) error { return gif.Encode(b, image.NewRGBA(image.Rect(0, 0, 4, 4)), nil) })
	frame := bytes.Index(still, []byte{0x2C, 0, 0, 0, 0, 4, 0, 4, 0})
	withExtension := func(s string) []byte { return slices.Insert(slices.Clone(still), frame, []byte(s)...) }
	for name, c := range map[string]struct {
		format string
		b      []byte
		want   []string
	}{
		"JPEG with an HDR map":         {JPEG, jpg(mpf(0x20030000, 0)), []string{noOthers}},
		"3D photo":                     {JPEG, jpg(mpf(0x20030000, 0x020002)), []string{noOthers}},
		"JPEG with a preview":          {JPEG, jpg(mpf(0x20030000, 0x40010002)), nil},
		"JPEG with a list of one":      {JPEG, jpg(mpf(0x030000)), nil},
		"damaged list":                 {JPEG, jpg(segment(0xE2, []byte("MPF\x00II*\x00\xFF\xFF\x00\x00"))), nil},
		"no list":                      {JPEG, jpg(segment(0xE2, []byte("MPF"))), nil},
		"Fireworks":                    {PNG, png(pngChunk("mkBF", "layers")), []string{noOther}},
		"screenshot of a Mac":          {PNG, png(pngChunk("iDOT", "x")), nil},
		"BMP with a profile":           {BMP, bmp(124, "DEBM"), []string{noProfile}},
		"BMP with the name of one":     {BMP, bmp(124, "KNIL"), []string{noProfile}},
		"BMP in sRGB":                  {BMP, bmp(124, "BGRs"), nil},
		"BMP with an older header":     {BMP, bmp(40, "DEBM"), nil},
		"BMP that ends early":          {BMP, bmp(124, "DEBM")[:73], nil},
		"GIF":                          {GIF, still, nil},
		"GIF with a comment":           {GIF, withExtension("\x21\xFE\x02hi\x00"), []string{"GIF comment or XMP not kept"}},
		"GIF with XMP":                 {GIF, withExtension("\x21\xFF\x0BXMP DataXMP\x02<>\x00"), []string{"GIF comment or XMP not kept"}},
		"GIF with a comment behind it": {GIF, slices.Insert(slices.Clone(still), len(still)-1, []byte("\x21\xFE\x02hi\x00")...), []string{"GIF comment or XMP not kept"}},
	} {
		if got := losses(c.format, c.b); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	if got := lossesOfHEIC(nil, &heif.Image{Others: 1}); !slices.Equal(got, []string{noOthers}) {
		t.Errorf("spatial photo: %q", got)
	}
}

// TestLocationInOtherIFD: the location goes from every list of the EXIF data, not only from the first (IM-7d,
// SF-39).
func TestLocationInOtherIFD(t *testing.T) {
	be := binary.BigEndian
	latitude := []byte{0, 0, 0, 47, 0, 0, 0, 1, 0, 0, 0, 8, 0, 0, 0, 1, 0, 0, 0, 30, 0, 0, 0, 1}
	const gpsPointer, exifIFD = 8 + 2 + 2*12, 50
	const makerNote, gpsIFD = exifIFD + 2 + 2*12, exifIFD + 2 + 3*12 + 4
	inExif := exifBlock(1, 1, 1, 40)
	copy(inExif[makerNote:makerNote+12], inExif[gpsPointer:gpsPointer+12])
	be.PutUint16(inExif[8:], 2) // the first list has two entries now, and the thumbnail's where the third was
	be.PutUint32(inExif[gpsPointer:], 0)

	inThumb := exifBlock(1, 1, 1, 40)
	pointer := bytes.Clone(inThumb[gpsPointer : gpsPointer+12])
	be.PutUint16(inThumb[gpsPointer:], 0xEEEE)
	ifd1 := len(inThumb)
	be.PutUint32(inThumb[gpsPointer+12:], uint32(ifd1))
	inThumb = slices.Concat(inThumb, []byte{0, 1}, pointer, make([]byte, 4))

	for name, x := range map[string]Exif{"Exif IFD": inExif, "IFD of the thumbnail": inThumb} {
		if !bytes.Contains(x, latitude) {
			t.Fatal("no location")
		}
		out, ok := x.Patch(1, 1, true)
		if !ok || bytes.Contains(out, latitude) {
			t.Errorf("%s: the location is still there (ok %v)", name, ok)
		}
		if out, _ = x.Patch(1, 1, false); !bytes.Contains(out, latitude) {
			t.Errorf("%s: the location went without being asked for", name)
		}
	}
	x := patchXMP([]byte(`<r xmlns:geo="g" geo:lat="47.1" geo:long="9.5" drone:HomeLatitude="47" a:Longitudes="9" a:Later="1" a:flat="2"><geo:lon>9</geo:lon></r>`), true)
	if got := strings.TrimSpace(string(x)); got != `<r xmlns:geo="g" a:Later="1" a:flat="2"></r>` {
		t.Errorf("XMP: %s", got)
	}
}
