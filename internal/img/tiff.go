package img

import "errors"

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
