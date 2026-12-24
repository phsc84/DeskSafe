package audiotag

import (
	"bytes"
	"encoding/binary"
)

// id3Entry records what one key of a parsed ID3v2 tag decoded to and the
// frame bodies it came from, so that a write can carry unchanged frames
// over byte for byte (AT-11).
type id3Entry struct {
	values []string
	bodies [][]byte
}

// id3Pic is a parsed picture with its frame body.
type id3Pic struct {
	pic  Picture
	body []byte
}

// id3Item is one frame of the source tag in file order: a field group by key,
// a picture by index, or a kept frame.
type id3Item struct {
	key   string
	pic   int
	frame *Frame
}

// id3Source is the parse state of an ID3v2 tag that a writer can reuse.
type id3Source struct {
	version int
	entries map[string]*id3Entry
	pics    []id3Pic
	order   []id3Item // the frames in file order, so that a rewrite keeps it
}

func syncsafe(b []byte) int64 {
	return int64(b[0]&0x7F)<<21 | int64(b[1]&0x7F)<<14 | int64(b[2]&0x7F)<<7 | int64(b[3]&0x7F)
}

func isSyncsafe(b []byte) bool { return b[0]|b[1]|b[2]|b[3] < 0x80 }

// deunsync undoes unsynchronisation: every 0xFF 0x00 becomes 0xFF (AT-2).
func deunsync(b []byte) []byte {
	if !bytes.Contains(b, []byte{0xFF, 0}) {
		return b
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
	if ver == 4 && flags&0x10 != 0 {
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
	src := &id3Source{version: ver, entries: map[string]*id3Entry{}}
	end, err := parseFrames(t, src, body, off, flags&0x80 != 0)
	if err != nil {
		return nil, err
	}
	t.Padding = int64(len(body) - end)
	t.id3 = src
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

// parseFrames decodes the frames of body from off and returns where they
// end (the rest is padding).
func parseFrames(t *Tag, src *id3Source, body []byte, off int, tagUnsync bool) (int, error) {
	ver := t.Version
	hlen := 10
	if ver == 2 {
		hlen = 6
	}
	idLen := 4
	if ver == 2 {
		idLen = 3
	}
	frameSize := func(p int) int {
		if ver == 2 {
			b := body[p+3 : p+6]
			return int(b[0])<<16 | int(b[1])<<8 | int(b[2])
		}
		b := body[p+4 : p+8]
		plain := int(binary.BigEndian.Uint32(b))
		if ver == 3 || !isSyncsafe(b) {
			return plain
		}
		ss := int(syncsafe(b))
		if ss == plain {
			return ss
		}
		// iTunes and others wrote v2.4 with plain sizes: take the one
		// after which the next frame or the padding starts.
		fits := func(n int) bool {
			q := p + hlen + n
			return q == len(body) || q+hlen <= len(body) && (body[q] == 0 || validFrameID(body[q:q+4]))
		}
		if !fits(ss) && fits(plain) {
			return plain
		}
		return ss
	}
	for off+hlen <= len(body) {
		if body[off] == 0 {
			break
		}
		id := body[off : off+idLen]
		if !validFrameID(id) {
			t.warnf("damaged ID3v2 frame after %d bytes; the rest was ignored", off)
			break
		}
		n := frameSize(off)
		if n < 0 || n > len(body)-off-hlen {
			return 0, damaged("ID3v2 frame %s is longer than its tag", id)
		}
		var fl uint16
		if ver > 2 {
			fl = binary.BigEndian.Uint16(body[off+8:])
		}
		data := body[off+hlen : off+hlen+n]
		off += hlen + n
		if err := decodeFrame(t, src, string(id), fl, data, tagUnsync); err != nil {
			return 0, err
		}
	}
	return off, nil
}
