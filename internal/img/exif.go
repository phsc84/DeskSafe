package img

import (
	"encoding/binary"
	"errors"
)

// Exif is a TIFF structure as found in JPEG APP1 (after "Exif\0\0"), HEIC
// Exif items, PNG eXIf and WebP EXIF. It is patched in place, never
// rebuilt, so offsets inside maker notes stay valid (IM-7a).
type Exif []byte

const (
	tagMake        = 0x010F
	tagOrientation = 0x0112
	tagExifIFD     = 0x8769
	tagGPSIFD      = 0x8825
	tagMakerNote   = 0x927C
	tagPixelX      = 0xA002
	tagPixelY      = 0xA003
)

var errExif = errors.New("malformed EXIF")

type tiffHdr struct {
	b  []byte
	bo binary.ByteOrder
}

func parseTIFF(b []byte) (*tiffHdr, error) {
	if len(b) < 8 {
		return nil, errExif
	}
	t := &tiffHdr{b: b}
	switch string(b[:4]) {
	case "II*\x00":
		t.bo = binary.LittleEndian
	case "MM\x00*":
		t.bo = binary.BigEndian
	default:
		return nil, errExif
	}
	return t, nil
}

func (t *tiffHdr) u16(off int) (uint16, bool) {
	if off < 0 || off+2 > len(t.b) {
		return 0, false
	}
	return t.bo.Uint16(t.b[off:]), true
}

func (t *tiffHdr) u32(off int) (uint32, bool) {
	if off < 0 || off+4 > len(t.b) {
		return 0, false
	}
	return t.bo.Uint32(t.b[off:]), true
}

// entry is one IFD entry; at is the offset of the 12-byte entry.
type entry struct {
	tag, typ uint16
	count    uint32
	at       int
}

// ifd lists the entries of the IFD at off and the offset of its
// next-IFD field.
func (t *tiffHdr) ifd(off int) ([]entry, int, bool) {
	n, ok := t.u16(off)
	if !ok || off+2+int(n)*12+4 > len(t.b) {
		return nil, 0, false
	}
	es := make([]entry, n)
	for i := range es {
		at := off + 2 + i*12
		es[i] = entry{tag: t.bo.Uint16(t.b[at:]), typ: t.bo.Uint16(t.b[at+2:]), count: t.bo.Uint32(t.b[at+4:]), at: at}
	}
	return es, off + 2 + int(n)*12, true
}

func (t *tiffHdr) ifd0() int {
	off, _ := t.u32(4)
	return int(off)
}

func find(es []entry, tag uint16) (entry, bool) {
	for _, e := range es {
		if e.tag == tag {
			return e, true
		}
	}
	return entry{}, false
}

// setInline writes a SHORT or LONG value into an entry's value field.
func (t *tiffHdr) setInline(e entry, v uint32) {
	switch {
	case e.typ == 3 && e.count == 1: // SHORT
		t.bo.PutUint16(t.b[e.at+8:], uint16(v))
		t.bo.PutUint16(t.b[e.at+10:], 0)
	case e.typ == 4 && e.count == 1: // LONG
		t.bo.PutUint32(t.b[e.at+8:], v)
	}
}

// Orientation returns the EXIF orientation (1 to 8); 1 when absent or
// invalid.
func (x Exif) Orientation() int {
	t, err := parseTIFF(x)
	if err != nil {
		return 1
	}
	es, _, ok := t.ifd(t.ifd0())
	if !ok {
		return 1
	}
	e, ok := find(es, tagOrientation)
	if !ok || e.typ != 3 {
		return 1
	}
	v, _ := t.u16(e.at + 8)
	if v < 1 || v > 8 {
		return 1
	}
	return int(v)
}

// Patch returns a copy with the IM-7b changes: orientation 1, pixel size
// width x height, no thumbnail (IFD1 unlinked); with stripGPS, the GPS IFD
// emptied (IM-7d). A structure it can't follow is returned with what could
// be patched; ok is false if a location may still be in it that should be gone.
func (x Exif) Patch(width, height int, stripGPS bool) (out Exif, ok bool) {
	out = Exif(append([]byte(nil), x...))
	t, err := parseTIFF(out)
	if err != nil {
		return out, !stripGPS
	}
	es, next, ok := t.ifd(t.ifd0())
	if !ok {
		return out, !stripGPS
	}
	all := es // the entries of every IFD
	if e, ok := find(es, tagOrientation); ok {
		t.setInline(e, 1)
	}
	if off, _ := t.u32(next); off != 0 {
		thumb, _, _ := t.ifd(int(off))
		all = append(all, thumb...)
	}
	t.bo.PutUint32(t.b[next:], 0) // IM-7b: thumbnail (IFD1) removed
	if e, ok := find(es, tagExifIFD); ok {
		if off, ok := t.u32(e.at + 8); ok {
			if sub, _, ok := t.ifd(int(off)); ok {
				all = append(all, sub...)
				if p, ok := find(sub, tagPixelX); ok {
					t.setInline(p, uint32(width))
				}
				if p, ok := find(sub, tagPixelY); ok {
					t.setInline(p, uint32(height))
				}
			}
		}
	}
	if stripGPS {
		unknown := x.MakerNoteUnknown()
		for _, e := range all { // some programs put the location into another IFD than the first (SF-39)
			if e.tag == tagGPSIFD && !t.empty(e) || e.tag == tagExifIFD && unknown && !t.emptyMakerNote(e) {
				return out, false
			}
		}
	}
	return out, true
}

// MakerNoteUnknown reports whether the EXIF data has a part that only the camera's maker can read and that may
// hold the place: some cameras write its name there (IM-7d, SF-27). iPhones don't.
func (x Exif) MakerNoteUnknown() bool {
	t, err := parseTIFF(x)
	if err != nil {
		return false
	}
	es, _, _ := t.ifd(t.ifd0())
	if m, ok := find(es, tagMake); ok && m.typ == 2 && m.count == 6 {
		if off, ok := t.u32(m.at + 8); ok && int64(off)+6 <= int64(len(x)) && string(x[off:off+6]) == "Apple\x00" {
			return false
		}
	}
	e, _ := find(es, tagExifIFD)
	off, _ := t.u32(e.at + 8)
	sub, _, _ := t.ifd(int(off))
	_, has := find(sub, tagMakerNote)
	return e.at > 0 && has
}

// emptyMakerNote zeroes the maker notes in the IFD that e leads to. It reports whether all of them were found.
func (t *tiffHdr) emptyMakerNote(e entry) bool {
	off, _ := t.u32(e.at + 8)
	sub, _, _ := t.ifd(int(off))
	for _, n := range sub {
		if n.tag != tagMakerNote {
			continue
		}
		if !t.zeroValue(n) {
			return false
		}
		if n.count <= 4 {
			clear(t.b[n.at+8 : n.at+12])
		}
	}
	return true
}

// empty zeroes the entries of the IFD that e leads to and their values, and leaves an IFD without entries.
// It reports whether everything was found.
func (t *tiffHdr) empty(e entry) bool {
	off, _ := t.u32(e.at + 8)
	sub, next, ok := t.ifd(int(off))
	if !ok || e.count != 1 {
		return false
	}
	for _, g := range sub {
		if !t.zeroValue(g) {
			return false
		}
		clear(t.b[g.at : g.at+12])
	}
	t.bo.PutUint16(t.b[off:], 0)
	t.bo.PutUint32(t.b[next:], 0)
	return true
}

var typeSize = map[uint16]int{1: 1, 2: 1, 3: 2, 4: 4, 5: 8, 6: 1, 7: 1, 8: 2, 9: 4, 10: 8, 11: 4, 12: 8}

// zeroValue clears an entry's value if that is stored outside the entry. It reports whether it is known
// where that is.
func (t *tiffHdr) zeroValue(e entry) bool {
	if typeSize[e.typ] == 0 {
		return false
	}
	size := typeSize[e.typ] * int(e.count)
	if size <= 4 {
		return true
	}
	off, ok := t.u32(e.at + 8)
	if !ok || int(off)+size > len(t.b) || int(off) < 8 {
		return false
	}
	clear(t.b[off : int(off)+size])
	return true
}
