package audiotag

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"strings"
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
		// v2.2 compression was never defined: nothing can be read.
		t.Padding = size
		return t, nil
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

// decodeFrame undoes frame flags and turns the frame into fields, a
// picture or a kept frame.
func decodeFrame(t *Tag, src *id3Source, id string, fl uint16, data []byte, tagUnsync bool) error {
	ver := t.Version
	if ver == 2 {
		v3, ok := v22Frames[id]
		if !ok {
			t.warnf("ID3v2.2 frame %s can't be converted and is dropped", id)
			return nil
		}
		id = v3
	}
	stored := data
	var compressed, encrypted bool
	switch ver {
	case 3:
		compressed, encrypted = fl&0x80 != 0, fl&0x40 != 0
		skip := 0
		if compressed {
			skip += 4
		}
		if encrypted {
			skip++
		}
		if fl&0x20 != 0 {
			skip++
		}
		if skip > len(data) {
			return damaged("ID3v2 frame %s", id)
		}
		data = data[skip:]
	case 4:
		compressed, encrypted = fl&0x08 != 0, fl&0x04 != 0
		skip := 0
		if fl&0x40 != 0 {
			skip++
		}
		if encrypted {
			skip++
		}
		if fl&0x01 != 0 {
			skip += 4
		}
		if skip > len(data) {
			return damaged("ID3v2 frame %s", id)
		}
		data = data[skip:]
		if fl&0x02 != 0 || tagUnsync {
			data = deunsync(data)
		}
	}
	if encrypted {
		fr := Frame{ID: id, Data: stored, Version: ver, Encrypted: true, Flags: fl}
		t.Meta.Frames = append(t.Meta.Frames, fr)
		src.order = append(src.order, id3Item{pic: -1, frame: &fr})
		return nil
	}
	if compressed {
		zr, err := zlib.NewReader(bytes.NewReader(data))
		if err != nil {
			return damaged("ID3v2 frame %s: compressed data", id)
		}
		d, err := io.ReadAll(io.LimitReader(zr, maxID3v2+1))
		if err != nil || len(d) > maxID3v2 {
			return damaged("ID3v2 frame %s: compressed data", id)
		}
		data = d
	}
	body := data
	m := t.Meta
	keep := func() {
		fr := Frame{ID: id, Data: body, Version: ver}
		m.Frames = append(m.Frames, fr)
		src.order = append(src.order, id3Item{pic: -1, frame: &fr})
	}
	record := func(key string, values []string) {
		e := src.entries[key]
		if e == nil {
			e = &id3Entry{}
			src.entries[key] = e
			src.order = append(src.order, id3Item{key: key, pic: -1})
		}
		e.values = append(e.values, values...)
		e.bodies = append(e.bodies, body)
	}
	if len(data) == 0 {
		keep()
		return nil
	}

	switch {
	case id == "TXXX":
		enc := data[0]
		desc, rest, _ := cutString(data[1:], enc)
		name := decodeText(desc, enc)
		values := decodeTextList(rest, enc)
		if name == "" {
			keep()
			return nil
		}
		if len(values) == 0 {
			values = []string{""} // an empty field, for CL-1 to remove
		}
		m.add(name, values...)
		record("TXXX:"+upperASCII(name), values)
	case id[0] == 'T':
		enc := data[0]
		values := decodeTextList(data[1:], enc)
		if len(values) == 0 {
			values = []string{""} // an empty field, for CL-1 to remove
		}
		return textFrame(t, src, id, values, keep, record)
	case id == "COMM" || id == "USLT":
		if len(data) < 4 {
			keep()
			return nil
		}
		enc := data[0]
		desc, rest, _ := cutString(data[4:], enc)
		if decodeText(desc, enc) != "" {
			keep() // iTunNORM, iTunSMPB, … belong to other programs
			return nil
		}
		text, _, _ := cutString(rest, enc)
		v := decodeText(text, enc)
		name := FieldComment
		if id == "USLT" {
			name = FieldLyrics
		}
		m.add(name, v)
		record(id, []string{v})
	case id == "APIC":
		p, ok := decodePicture(data, ver)
		if !ok {
			keep()
			return nil
		}
		m.Pictures = append(m.Pictures, p)
		src.order = append(src.order, id3Item{pic: len(src.pics)})
		src.pics = append(src.pics, id3Pic{pic: p, body: body})
	default:
		keep()
	}
	return nil
}

// textFrame maps a text frame's values to fields.
func textFrame(t *Tag, src *id3Source, id string, values []string, keep func(), record func(string, []string)) error {
	m := t.Meta
	switch id {
	case "TRCK", "TPOS":
		n, tot := splitPair(values[0])
		nf, tf := FieldTrack, FieldTotalTracks
		if id == "TPOS" {
			nf, tf = FieldDisc, FieldTotalDiscs
		}
		if n != "" {
			m.add(nf, n)
		}
		if tot != "" {
			m.add(tf, tot)
		}
		record(id, []string{joinPair(n, tot)})
	case "TCON":
		g := make([]string, 0, len(values))
		for _, v := range values {
			g = append(g, splitGenres(v)...)
		}
		m.add(FieldGenre, g...)
		record(id, g)
	case "TDRC":
		m.add(FieldDate, values...)
		record(id, values)
	case "TYER":
		y := strings.TrimSpace(values[0])
		if d := src.entries["TDAT"]; d != nil && len(d.values) > 0 {
			y = dateWithDay(y, d.values[0])
		}
		m.add(FieldDate, y)
		record(id, []string{strings.TrimSpace(values[0])})
	case "TDAT":
		v := strings.TrimSpace(values[0])
		record(id, []string{v})
		// TDAT usually follows TYER: complete the date read from it.
		if y := src.entries["TYER"]; y != nil && len(y.values) > 0 {
			m.Set(FieldDate, dateWithDay(y.values[0], v))
		}
	case "TDOR", "TORY":
		m.add(FieldOrigDate, values...)
		record(id, values)
	default:
		name, ok := textFrames[id]
		if !ok {
			keep()
			return nil
		}
		m.add(name, values...)
		record(id, values)
	}
	return nil
}

// splitGenres turns one TCON value into genre names: "(17)(18)" or
// "(17)Rock" (v2.3 style) and plain names (AT-8).
func splitGenres(v string) []string {
	if !strings.HasPrefix(v, "(") || strings.HasPrefix(v, "((") {
		return []string{genreName(v)}
	}
	var out []string
	for strings.HasPrefix(v, "(") {
		ref, rest, ok := strings.Cut(v[1:], ")")
		if !ok {
			break
		}
		if rest != "" && !strings.HasPrefix(rest, "(") {
			// "(17)Rock": the text refines the reference; keep the text.
			return append(out, rest)
		}
		out = append(out, genreName("("+ref+")"))
		v = rest
	}
	if v != "" {
		out = append(out, v)
	}
	return out
}

// dateWithDay combines TYER and TDAT (DDMM) into YYYY-MM-DD.
func dateWithDay(year, ddmm string) string {
	if len(year) == 4 && isDigits(year) && len(ddmm) == 4 && isDigits(ddmm) && ddmm != "0000" {
		return year + "-" + ddmm[2:] + "-" + ddmm[:2]
	}
	return year
}

// decodePicture decodes an APIC body (v2.3/2.4) or a v2.2 PIC body.
func decodePicture(data []byte, ver int) (Picture, bool) {
	enc := data[0]
	var p Picture
	rest := data[1:]
	if ver == 2 {
		if len(rest) < 4 {
			return p, false
		}
		switch strings.ToUpper(string(rest[:3])) {
		case "JPG":
			p.MIME = "image/jpeg"
		case "PNG":
			p.MIME = "image/png"
		default:
			p.MIME = "image/" + strings.ToLower(string(rest[:3]))
		}
		rest = rest[3:]
	} else {
		mime, r, ok := cutString(rest, encLatin1)
		if !ok {
			return p, false
		}
		p.MIME, rest = string(mime), r
	}
	if len(rest) < 1 {
		return p, false
	}
	p.Type = rest[0]
	desc, r, ok := cutString(rest[1:], enc)
	if !ok {
		return p, false
	}
	p.Description = decodeText(desc, enc)
	p.Data = r
	if p.MIME == "" || strings.EqualFold(p.MIME, "image/jpg") {
		p.MIME = sniffMIME(p.Data, p.MIME)
	}
	return p, true
}

// sniffMIME names JPEG and PNG data; otherwise it returns def.
func sniffMIME(b []byte, def string) string {
	switch {
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg"
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	}
	return def
}
