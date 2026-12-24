package img

import (
	"bytes"
	"encoding/binary"
	"image"
	"os"
	"strings"
	"testing"
)

// TestTurnedPNG: a PNG can say how it is to be turned, too, as after a conversion of a photo with other programs
// (IM-5, SF-26).
func TestTurnedPNG(t *testing.T) {
	for o := 1; o <= 8; o++ {
		b := pngWithMeta(pngOf(t, stored(quadrants(), o)), Meta{Exif: exifBlock(o, 16, 12, 10)})
		path := writeFile(t, t.TempDir(), "a.png", b)
		p, err := Load(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(p.Image.Pix, toNRGBA(quadrants()).Pix) {
			t.Errorf("orientation %d isn't applied", o)
		}
		info, err := Inspect(path)
		if want := quadrants().Rect.Size(); err != nil || (image.Point{X: info.Width, Y: info.Height}) != want {
			t.Errorf("orientation %d: %+v, %v", o, info, err)
		}
	}
}

// TestLargeXMPIsNamed: XMP that doesn't fit into a JPEG is named in the row (IM-7c, IU-3, SF-28).
func TestLargeXMPIsNamed(t *testing.T) {
	p := &Picture{Image: quadrants(), Format: PNG, Opaque: true, Meta: Meta{XMP: []byte("<x>" + strings.Repeat("y", maxSegment) + "</x>")}}
	out, err := Process(p, Options{Tool: Compress, Level: "light"})
	if err != nil || !strings.Contains(out.Note, "XMP too large, not kept") {
		t.Errorf("%+v, %v", out.Note, err)
	}
}

// TestMakerNoteWithLocation: some cameras write the place into their own data, too (IM-7d, SF-27).
func TestMakerNoteWithLocation(t *testing.T) {
	x := exifBlock(1, 16, 12, 100)
	note := []byte("ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	if !bytes.Contains(x, note) {
		t.Fatal("no maker note")
	}
	if out, ok := x.Patch(16, 12, true); !ok || bytes.Contains(out, note) {
		t.Errorf("the maker note is still there, %v", ok)
	}
	if out, _ := x.Patch(16, 12, false); !bytes.Contains(out, note) {
		t.Error("it is gone although the location is to stay")
	}
}

// TestTurnedWebP: the same for WebP.
func TestTurnedWebP(t *testing.T) {
	b, err := os.ReadFile("testdata/photo.webp")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := Load(t.Context(), "testdata/photo.webp")
	if err != nil {
		t.Fatal(err)
	}
	w, h := plain.Image.Rect.Dx(), plain.Image.Rect.Dy()
	// An extended file: its header, the picture as it was, the metadata.
	chunk := func(typ string, data []byte) []byte {
		c := binary.LittleEndian.AppendUint32([]byte(typ), uint32(len(data)))
		return append(append(c, data...), make([]byte, len(data)%2)...)
	}
	x := []byte{8, 0, 0, 0, byte(w - 1), byte((w - 1) >> 8), 0, byte(h - 1), byte((h - 1) >> 8), 0}
	body := bytes.Join([][]byte{[]byte("WEBP"), chunk("VP8X", x), b[12:], chunk("EXIF", exifBlock(6, w, h, 10))}, nil)
	path := writeFile(t, t.TempDir(), "a.webp", append(binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(body))), body...))
	p, err := Load(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(p.Image.Pix, orient(plain.Image, 6).Pix) {
		t.Error("it isn't turned")
	}
}

// TestMakerNoteOfApple: the one of an iPhone has no place and stays, and nothing is said of it.
func TestMakerNoteOfApple(t *testing.T) {
	const note = "Apple iOS and the rest"
	for make, stays := range map[string]bool{"Apple\x00": true, "Canon\x00": false} {
		// IFD0 with the maker and the Exif IFD, that with the maker note, then both values.
		be, x := binary.BigEndian, []byte("MM\x00*\x00\x00\x00\x08")
		entry := func(tag, typ uint16, count, value int) {
			x = be.AppendUint16(be.AppendUint16(x, tag), typ)
			x = be.AppendUint32(be.AppendUint32(x, uint32(count)), uint32(value))
		}
		x = be.AppendUint16(x, 2)
		entry(tagMake, 2, 6, 56)
		entry(tagExifIFD, 4, 1, 38)
		x = append(x, 0, 0, 0, 0)
		x = be.AppendUint16(x, 1)
		entry(tagMakerNote, 7, len(note), 62)
		x = append(append(append(x, 0, 0, 0, 0), make...), note...)
		p := &Picture{Image: quadrants(), Format: JPEG, Opaque: true, Meta: Meta{Exif: x}}
		out, err := Process(p, Options{Tool: Convert, Format: "jpeg", Quality: 90, StripGPS: true})
		if err != nil {
			t.Fatal(err)
		}
		if has := bytes.Contains(out.Data, []byte(note)); has != stays || strings.Contains(out.Note, "camera's own data") == stays {
			t.Errorf("%q: note there %v, row %q", make, has, out.Note)
		}
	}
}
