package img

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"golang.org/x/image/bmp"
)

// tiffHead is the start of a TIFF whose first page has a resolution in the given unit (0: none is named).
func tiffHead(x, y [2]uint32, unit uint16) []byte {
	le := binary.LittleEndian
	n := uint16(2)
	if unit > 0 {
		n = 3
	}
	b := []byte("II*\x00\x08\x00\x00\x00")
	b = le.AppendUint16(b, n)
	values := uint32(8 + 2 + 12*int(n) + 4)
	entry := func(tag, typ uint16, value uint32) {
		b = le.AppendUint32(le.AppendUint32(le.AppendUint16(le.AppendUint16(b, tag), typ), 1), value)
	}
	entry(0x011A, 5, values)
	entry(0x011B, 5, values+8)
	if unit > 0 {
		entry(0x0128, 3, uint32(unit))
	}
	b = le.AppendUint32(b, 0)
	for _, v := range []uint32{x[0], x[1], y[0], y[1]} {
		b = le.AppendUint32(b, v)
	}
	return b
}

func TestReadResolution(t *testing.T) {
	bmpOf := func(x, y uint32) []byte {
		b := encode(t, func(b *bytes.Buffer) error { return bmp.Encode(b, quadrants()) })
		binary.LittleEndian.PutUint32(b[38:], x)
		binary.LittleEndian.PutUint32(b[42:], y)
		return b
	}
	seg := func(unit byte, x, y byte) []byte { return append([]byte("JFIF\x00\x01\x02"), unit, 0, x, 0, y, 0, 0) }
	small := bmpOf(11811, 5906)
	binary.LittleEndian.PutUint32(small[14:], 12)
	for name, c := range map[string]struct{ got, want Resolution }{
		"JPEG, inch":        {jfifResolution(seg(1, 200, 100)), Resolution{200, 100}},
		"JPEG, cm":          {jfifResolution(seg(2, 100, 50)), Resolution{254, 127}},
		"JPEG, shape":       {jfifResolution(seg(0, 1, 1)), Resolution{}},
		"JPEG, cut":         {jfifResolution(seg(1, 200, 100)[:11]), Resolution{}},
		"JPEG, extension":   {jfifResolution([]byte("JFXX\x00\x10\x00\x01\x00\xC8\x00\xC8")), Resolution{}},
		"PNG":               {pngResolution([]byte{0, 0, 0x2E, 0x23, 0, 0, 0x17, 0x12, 1}), Resolution{300, 150}},
		"PNG, shape":        {pngResolution([]byte{0, 0, 0, 1, 0, 0, 0, 1, 0}), Resolution{}},
		"PNG, cut":          {pngResolution([]byte{0, 0, 0, 1, 0, 0, 0, 1}), Resolution{}},
		"BMP":               {bmpResolution(bmpOf(11811, 5906)), Resolution{300, 150}},
		"BMP, small header": {bmpResolution(small), Resolution{}},
		"BMP, cut":          {bmpResolution(small[:53]), Resolution{}},
		"TIFF":              {tiffResolution(tiffHead([2]uint32{300, 1}, [2]uint32{1500, 10}, 2)), Resolution{300, 150}},
		"TIFF, no unit":     {tiffResolution(tiffHead([2]uint32{300, 1}, [2]uint32{150, 1}, 0)), Resolution{300, 150}},
		"TIFF, cm":          {tiffResolution(tiffHead([2]uint32{100, 1}, [2]uint32{50, 1}, 3)), Resolution{254, 127}},
		"TIFF, shape":       {tiffResolution(tiffHead([2]uint32{1, 1}, [2]uint32{1, 1}, 1)), Resolution{}},
		"TIFF, by zero":     {tiffResolution(tiffHead([2]uint32{300, 0}, [2]uint32{300, 1}, 2)), Resolution{0, 300}},
		"TIFF, cut":         {tiffResolution(tiffHead([2]uint32{300, 1}, [2]uint32{300, 1}, 2)[:60]), Resolution{300, 0}},
		"no TIFF":           {tiffResolution([]byte("hello")), Resolution{}},
	} {
		if math.Abs(c.got.X-c.want.X) > 0.02 || math.Abs(c.got.Y-c.want.Y) > 0.02 {
			t.Errorf("%s: %v, want %v", name, c.got, c.want)
		}
	}
	for r, want := range map[Resolution]bool{{1, 1}: true, {65535, 65535}: true, {0.9, 300}: false, {300, 0.9}: false, {65536, 300}: false, {300, 65536}: false} {
		if r.usable() != want {
			t.Errorf("%v: %v", r, !want)
		}
	}
}

// TestResolutionKept: a scanned page has the same size on paper after every tool, also when it was turned (SF-66).
func TestResolutionKept(t *testing.T) {
	scan := Meta{Resolution: Resolution{300, 150}}
	turned := Meta{Resolution: Resolution{300, 150}, Exif: exifBlock(6, 32, 48, 0)}
	dir := t.TempDir()
	for name, c := range map[string]struct {
		file []byte
		want Resolution
	}{
		"JPEG":         {encodeJPEG(t, quadrants(), scan), Resolution{300, 150}},
		"PNG":          {pngWithMeta(pngOf(t, quadrants()), scan), Resolution{300, 150}},
		"turned":       {encodeJPEG(t, stored(quadrants(), 6), turned), Resolution{150, 300}},
		"says nothing": {pngOf(t, quadrants()), Resolution{}},
	} {
		p, err := Load(t.Context(), writeFile(t, dir, "scan", c.file))
		if err != nil {
			t.Fatal(name, err)
		}
		for _, o := range []Options{{Tool: Convert, Format: "png"}, {Tool: Convert, Format: "jpeg", Quality: 90}, {Tool: Resize, Percent: 50}, {Tool: Compress, Level: "light"}} {
			out, err := Process(p, o)
			if err != nil {
				t.Fatal(name, err)
			}
			m := pngMeta(out.Data)
			if out.Ext == ".jpg" {
				m = jpegMeta(out.Data)
			}
			if r := m.Resolution; math.Abs(r.X-c.want.X) > 0.02 || math.Abs(r.Y-c.want.Y) > 0.02 {
				t.Errorf("%s, %s %s: %v, want %v", name, o.Tool, o.Format, r, c.want)
			}
		}
	}
}
