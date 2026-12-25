package img

import (
	"bytes"
	"encoding/binary"
	"math"
)

// Resolution is how many pixels per inch a picture has on paper, 0 when the file doesn't say. Scanners write it;
// without it, a scanned page is printed in another size (IM-7e, SF-66). EXIF has it for itself.
type Resolution struct{ X, Y float64 }

const inch = 0.0254 // metres

// usable reports whether r can be written.
func (r Resolution) usable() bool {
	ok := func(v float64) bool { return v >= 1 && v <= math.MaxUint16 }
	return ok(r.X) && ok(r.Y)
}

// turned is r for a picture that was turned as orientation o says.
func (r Resolution) turned(o int) Resolution {
	if o >= 5 {
		return Resolution{r.Y, r.X}
	}
	return r
}

var jfif = []byte("JFIF\x00")

// jfifResolution reads the APP0 segment of a JPEG.
func jfifResolution(seg []byte) Resolution {
	if !bytes.HasPrefix(seg, jfif) || len(seg) < 12 {
		return Resolution{}
	}
	r := Resolution{float64(binary.BigEndian.Uint16(seg[8:])), float64(binary.BigEndian.Uint16(seg[10:]))}
	switch seg[7] {
	case 1:
		return r
	case 2: // per centimetre
		return Resolution{r.X * 2.54, r.Y * 2.54}
	}
	return Resolution{} // only how wide a pixel is
}

// jfifSegment is the opposite of jfifResolution.
func jfifSegment(r Resolution) []byte {
	b := append(bytes.Clone(jfif), 1, 2, 1) // version 1.02, per inch
	b = binary.BigEndian.AppendUint16(b, uint16(math.Round(r.X)))
	b = binary.BigEndian.AppendUint16(b, uint16(math.Round(r.Y)))
	return append(b, 0, 0) // no thumbnail
}

// pngResolution reads the chunk pHYs.
func pngResolution(data []byte) Resolution {
	if len(data) != 9 || data[8] != 1 {
		return Resolution{}
	}
	return Resolution{float64(binary.BigEndian.Uint32(data)) * inch, float64(binary.BigEndian.Uint32(data[4:])) * inch}
}

// pngResolutionChunk is the opposite of pngResolution.
func pngResolutionChunk(r Resolution) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(math.Round(r.X/inch)))
	b = binary.BigEndian.AppendUint32(b, uint32(math.Round(r.Y/inch)))
	return append(b, 1)
}

// bmpResolution reads the header of a BMP.
func bmpResolution(b []byte) Resolution {
	if len(b) < 54 || binary.LittleEndian.Uint32(b[14:]) < 40 {
		return Resolution{}
	}
	return Resolution{float64(binary.LittleEndian.Uint32(b[38:])) * inch, float64(binary.LittleEndian.Uint32(b[42:])) * inch}
}

// tiffResolution reads the first page of a TIFF.
func tiffResolution(b []byte) Resolution {
	t, err := parseTIFF(b)
	if err != nil {
		return Resolution{}
	}
	es, _, _ := t.ifd(t.ifd0())
	per := func(tag uint16) float64 {
		e, ok := find(es, tag)
		if !ok || e.typ != 5 || e.count != 1 {
			return 0
		}
		off, _ := t.u32(e.at + 8)
		n, _ := t.u32(int(off))
		d, ok := t.u32(int(off) + 4)
		if !ok || d == 0 {
			return 0
		}
		return float64(n) / float64(d)
	}
	r := Resolution{per(0x011A), per(0x011B)}
	if e, ok := find(es, 0x0128); ok { // the unit; without it, inches
		switch unit, _ := t.u16(e.at + 8); unit {
		case 1:
			return Resolution{}
		case 3:
			return Resolution{r.X * 2.54, r.Y * 2.54}
		}
	}
	return r
}
