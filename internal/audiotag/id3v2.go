package audiotag

import (
	"bytes"
	"encoding/binary"
	"slices"
)

// id3Item is one frame of a parsed ID3v2 tag, so that a write can carry it
// over byte for byte, in its place, when nothing of it has changed (AT-11):
// one that gave values to fields, a picture, or a kept frame.
type id3Item struct {
	id     string
	body   []byte
	fields []string
	pic    *Picture
	frame  *Frame
}

// gave reports whether a frame called id is among items and gave a value to the field name.
func gave(items []id3Item, id, name string) bool {
	return slices.ContainsFunc(items, func(it id3Item) bool { return it.id == id && slices.Contains(it.fields, name) })
}

func syncsafe(b []byte) int64 {
	return int64(b[0]&0x7F)<<21 | int64(b[1]&0x7F)<<14 | int64(b[2]&0x7F)<<7 | int64(b[3]&0x7F)
}

func isSyncsafe(b []byte) bool { return b[0]|b[1]|b[2]|b[3] < 0x80 }

// deunsync undoes unsynchronisation: every 0xFF 0x00 becomes 0xFF (AT-2). Some programs set its flag without
// doing it. Then b has what unsynchronisation removes, 0xFF with a byte from 0xE0 on, as at the start of every
// JPEG, and stays as it is: the 0xFF 0x00 in it belong to the picture (SF-32).
func deunsync(b []byte) []byte {
	if !bytes.Contains(b, []byte{0xFF, 0}) {
		return b
	}
	for i := 1; i < len(b); i++ {
		if b[i-1] == 0xFF && b[i] >= 0xE0 {
			return b
		}
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		out = append(out, b[i])
		if b[i] == 0xFF && i+1 < len(b) && b[i+1] == 0 {
			i++
		}
	}
	return out
}

func validFrameID(id []byte) bool {
	for _, c := range id {
		if !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return len(id) > 0
}

// readID3v2At reads an ID3v2 tag starting at pos, or returns nil if there
// is none.
func readID3v2At(rd *reader, pos int64) (*Tag, error) {
	h := rd.peek(pos, 10)
	if len(h) < 10 || string(h[:3]) != "ID3" || h[3] == 0xFF || h[4] == 0xFF || !isSyncsafe(h[6:10]) {
		return nil, nil
	}
	ver := int(h[3])
	if ver < 2 || ver > 4 {
		return nil, damaged("ID3v2.%d is not a known version", ver)
	}
	flags := h[5]
	size := syncsafe(h[6:10])
	total := 10 + size
	if ver == 4 && flags&0x10 != 0 && string(rd.peek(pos+total, 3)) == "3DI" { // else what follows is audio (SF-33)
		total += 10
	}
	body, err := rd.read(pos+10, size)
	if err != nil {
		return nil, err
	}
	t := &Tag{Kind: ID3v2, Version: ver, Offset: pos, Size: total, Meta: &Metadata{}}
	if ver == 2 && flags&0x40 != 0 {
		// v2.2 compression was never defined: nothing can be read, and a
		// write would remove what is there.
		return nil, damaged("compressed ID3v2.2 tag")
	}
	if ver < 4 && flags&0x80 != 0 {
		body = deunsync(body)
	}
	off, err := framesStart(body, ver, flags)
	if err != nil {
		return nil, err
	}
	end, err := parseFrames(t, body, off, flags&0x80 != 0)
	if err != nil {
		return nil, err
	}
	t.Padding = int64(len(body) - end)
	return t, nil
}

// framesStart returns where the frames begin in body: behind the extended header, if there is one.
func framesStart(body []byte, ver int, flags byte) (int, error) {
	if ver < 3 || flags&0x40 == 0 || len(body) < 4 {
		return 0, nil
	}
	off := int(syncsafe(body))
	if ver == 3 {
		off = 4 + int(binary.BigEndian.Uint32(body))
	}
	if off < 0 || off > len(body) {
		return 0, damaged("ID3v2 extended header")
	}
	return off, nil
}

// id3v2FooterEndingAt reads an ID3v2.4 tag with footer that ends at end.
func id3v2FooterEndingAt(rd *reader, start, end int64) (*Tag, error) {
	if end-start < 20 {
		return nil, nil
	}
	f := rd.peek(end-10, 10)
	if len(f) < 10 || string(f[:3]) != "3DI" || f[3] != 4 || !isSyncsafe(f[6:10]) {
		return nil, nil
	}
	pos := end - 20 - syncsafe(f[6:10])
	if pos < start {
		return nil, damaged("ID3v2 footer")
	}
	t, err := readID3v2At(rd, pos)
	if err != nil {
		return nil, err
	}
	if t == nil || t.Offset+t.Size != end {
		return nil, damaged("ID3v2 footer")
	}
	return t, nil
}

// frameSize is the size of the frame at the start of b, without its header.
func frameSize(b []byte, ver int) int {
	if ver == 2 {
		return int(b[3])<<16 | int(b[4])<<8 | int(b[5])
	}
	plain := int(binary.BigEndian.Uint32(b[4:]))
	if ver == 3 || !isSyncsafe(b[4:8]) {
		return plain
	}
	// iTunes and others wrote v2.4 with plain sizes: take the one
	// after which the next frame or the padding starts.
	ss := int(syncsafe(b[4:]))
	fits := func(n int) bool { return n <= len(b)-10 && startsFrame(b[10+n:]) }
	if ss != plain && !fits(ss) && fits(plain) {
		return plain
	}
	return ss
}

// startsFrame reports whether b, behind a frame of v2.4, begins with another one or is padding. A zero alone
// says nothing: pictures and texts in UTF-16 are full of them (SF-31).
func startsFrame(b []byte) bool {
	if onlyZeros(b) {
		return true
	}
	return len(b) >= 10 && validFrameID(b[:4]) &&
		min(int64(binary.BigEndian.Uint32(b[4:])), syncsafe(b[4:])) <= int64(len(b)-10)
}

func onlyZeros(b []byte) bool {
	return !slices.ContainsFunc(b, func(c byte) bool { return c != 0 })
}

// parseFrames decodes the frames of body from off and returns where they
// end (the rest is padding).
func parseFrames(t *Tag, body []byte, off int, tagUnsync bool) (int, error) {
	ver := t.Version
	d := &frameDecoder{t: t}
	hlen := 10
	if ver == 2 {
		hlen = 6
	}
	idLen := 4
	if ver == 2 {
		idLen = 3
	}
	for off+hlen <= len(body) {
		id := body[off : off+idLen]
		if !validFrameID(id) {
			if !onlyZeros(body[off:]) { // no padding
				if hasMPEG(body[off:]) { // and what goes then would be music (SF-44)
					return 0, damaged("the ID3v2 tag says it is larger than it is")
				}
				t.warnf("damaged ID3v2 frame after %d bytes; the rest was ignored and goes when the file is written", off)
			}
			break
		}
		n := frameSize(body[off:], ver)
		if n < 0 || n > len(body)-off-hlen {
			return 0, damaged("ID3v2 frame %s is longer than its tag", id)
		}
		var fl uint16
		if ver > 2 {
			fl = binary.BigEndian.Uint16(body[off+8:])
		}
		if ver == 4 && tagUnsync { // it holds for every frame, and a frame that is kept has to say so itself
			fl |= 0x02
		}
		data := body[off+hlen : off+hlen+n]
		off += hlen + n
		if err := d.decodeFrame(string(id), fl, data, tagUnsync); err != nil {
			return 0, err
		}
	}
	return off, nil
}
