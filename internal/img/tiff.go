package img

import (
	"bytes"
	"errors"
)

// errReversed is a TIFF whose bits are in the opposite order.
var errReversed = errors.New("TIFF variant not supported (bits in reversed order)")

// tiffReversed reports whether a TIFF says that the first pixel of a byte is its lowest bit (FillOrder 2), as some
// fax programs write it. The decoder knows that only for fax compression; with any other, every eight pixels
// would be the wrong way round, without an error (SF-82).
func tiffReversed(b []byte) bool {
	t, err := parseTIFF(b)
	if err != nil {
		return false
	}
	const tagCompression, tagFillOrder = 0x0103, 0x010A
	es, _, _ := t.ifd(t.ifd0())
	value := func(tag uint16) uint16 {
		e, ok := find(es, tag)
		if !ok {
			return 0
		}
		v, _ := t.u16(e.at + 8)
		return v
	}
	if fax := value(tagCompression); fax == 3 || fax == 4 {
		return false
	}
	return value(tagFillOrder) == 2
}

// tiffProfile returns the colour profile of a TIFF. Without it, the picture of a scanner or of Photoshop would have
// other colours in the new file (SF-86).
func tiffProfile(b []byte) []byte {
	t, err := parseTIFF(b)
	if err != nil {
		return nil
	}
	es, _, _ := t.ifd(t.ifd0())
	e, ok := find(es, 0x8773)
	off, _ := t.u32(e.at + 8)
	if end := int64(off) + int64(e.count); ok && e.count > 4 && end <= int64(len(b)) {
		return bytes.Clone(b[off:end])
	}
	return nil
}
