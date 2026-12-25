package audiotag

import (
	"bytes"
	"encoding/binary"
	"slices"
	"strings"
	"unicode/utf8"
)

// APE item flags.
const (
	apeHasHeader = 1 << 31
	apeIsHeader  = 1 << 29
	apeBinary    = 1 << 1
	apeTypeMask  = 3 << 1
)

// readAPEEndingAt reads an APEv1/v2 tag whose footer ends at end (AT-1).
func readAPEEndingAt(rd *reader, start, end int64) (*Tag, error) {
	if end-start < 32 {
		return nil, nil
	}
	f := rd.peek(end-32, 32)
	if len(f) < 32 || string(f[:8]) != "APETAGEX" {
		return nil, nil
	}
	ver := binary.LittleEndian.Uint32(f[8:])
	size := int64(binary.LittleEndian.Uint32(f[12:])) // items + footer
	count := int(binary.LittleEndian.Uint32(f[16:]))
	flags := binary.LittleEndian.Uint32(f[20:])
	if ver != 1000 && ver != 2000 || flags&apeIsHeader != 0 {
		return nil, nil
	}
	if size < 32 || size > maxAPE {
		return nil, damaged("APE tag size")
	}
	if size > end-start {
		return nil, damaged("APE tag is longer than the file")
	}
	total := size
	// Not every footer that says there is a header has one, nor the other way round. What is there counts: else
	// the end of the audio would go with the tag, or the header would stay in it (SF-33).
	if ver == 2000 && total+32 <= end-start && isAPEHeader(rd.peek(end-total-32, 32)) {
		total += 32
	}
	pos := end - total
	items, err := rd.read(end-size, size-32)
	if err != nil {
		return nil, err
	}
	t := &Tag{Kind: APE, Version: int(ver / 1000), Offset: pos, Size: total, Meta: &Metadata{}}
	if err := parseAPEItems(t, items, count); err != nil {
		return nil, err
	}
	return t, nil
}

func isAPEHeader(b []byte) bool {
	return len(b) == 32 && string(b[:8]) == "APETAGEX" && binary.LittleEndian.Uint32(b[20:])&apeIsHeader != 0
}

// apeItem is one item of a parsed tag, for a write that copies what didn't
// change (AT-11): a text item with the fields it gave, a picture, or neither.
type apeItem struct {
	APEItem
	fields []string
	pic    *Picture
}

func parseAPEItems(t *Tag, b []byte, count int) error {
	m := t.Meta
	for i := 0; i < count && len(b) > 0; i++ {
		if len(b) < 9 {
			return damaged("APE item")
		}
		n := int(binary.LittleEndian.Uint32(b))
		fl := binary.LittleEndian.Uint32(b[4:])
		k := bytes.IndexByte(b[8:], 0)
		if k < 1 || n < 0 || n > len(b)-9-k {
			return damaged("APE item")
		}
		key := string(b[8 : 8+k])
		value := b[9+k : 9+k+n]
		b = b[9+k+n:]
		raw := apeItem{APEItem: APEItem{Key: key, Flags: fl, Value: value}}
		if fl&apeTypeMask == apeBinary {
			if p, ok := apePicture(key, value); ok {
				m.Pictures = append(m.Pictures, p)
				raw.pic = &p
				t.items = append(t.items, raw)
				continue
			}
		}
		if fl&apeTypeMask != 0 {
			m.Items = append(m.Items, raw.APEItem)
			t.items = append(t.items, raw)
			continue
		}
		var values []string
		for v := range bytes.SplitSeq(value, []byte{0}) {
			s := string(v)
			if t.Version == 1 && !utf8.Valid(v) {
				s = decodeCP1252(v)
			}
			values = append(values, s)
		}
		upper := upperASCII(key)
		switch upper {
		case "TRACK", "DISC":
			nf, tf := FieldTrack, FieldTotalTracks
			if upper == "DISC" {
				nf, tf = FieldDisc, FieldTotalDiscs
			}
			if len(values) > 1 {
				t.warnf("%s in the APE tag has several values; only the first is used", key)
			}
			n, tot := splitPair(values[0])
			if n != "" {
				m.add(nf, n)
			}
			if tot != "" {
				m.add(tf, tot)
			}
			raw.fields = []string{nf, tf}
		default:
			name := key
			if f, ok := apeKeys[upper]; ok {
				name = f
			}
			m.add(name, values...)
			raw.fields = []string{name}
		}
		t.items = append(t.items, raw)
	}
	if len(bytes.Trim(b, "\x00")) > 0 { // a write would leave it out
		return damaged("APE tag with more items than it says")
	}
	return nil
}

// apePicture decodes "Cover Art (…)" items: a file name, NUL, the data.
func apePicture(key string, v []byte) (Picture, bool) {
	kind, ok := strings.CutPrefix(upperASCII(key), "COVER ART (")
	if !ok {
		return Picture{}, false
	}
	i := bytes.IndexByte(v, 0)
	if i < 0 {
		return Picture{}, false
	}
	p := Picture{Type: PictureOther, Data: v[i+1:], MIME: sniffMIME(v[i+1:], "image/jpeg")}
	switch strings.TrimSuffix(kind, ")") {
	case "FRONT":
		p.Type = PictureFront
	case "BACK":
		p.Type = PictureBack
	}
	return p, true
}

// encodeAPE writes an APEv2 tag with header and footer from m (AT-10). Items
// that still are what they are in prev (nil: none) are copied from it, in its
// order (AT-11). Of the pictures that prev doesn't have, only the front cover
// (or the first one) is written.
func encodeAPE(m *Metadata, prev *Tag) []byte {
	w := &apeWriter{m: m, done: map[string]bool{}, pics: slices.Clone(m.Pictures), others: slices.Clone(m.Items)}
	if prev != nil && prev.Version == 2 {
		for _, it := range prev.items {
			w.inPlaceOf(it, prev.Meta)
		}
	}
	for _, f := range m.Fields {
		w.field(f.Name)
	}
	if p := frontCover(w.pics); p != nil {
		w.picture(p)
	}
	for _, it := range w.others {
		w.item(it.Key, it.Flags&^(apeHasHeader|apeIsHeader), it.Value)
	}
	head := func(flags uint32) []byte {
		b := make([]byte, 32)
		copy(b, "APETAGEX")
		binary.LittleEndian.PutUint32(b[8:], 2000)
		binary.LittleEndian.PutUint32(b[12:], uint32(w.items.Len()+32))
		binary.LittleEndian.PutUint32(b[16:], uint32(w.count))
		binary.LittleEndian.PutUint32(b[20:], flags)
		return b
	}
	out := head(apeHasHeader | apeIsHeader)
	out = append(out, w.items.Bytes()...)
	return append(out, head(apeHasHeader)...)
}

// apeWriter writes the items of one tag. pics and others are what is still to be written.
type apeWriter struct {
	m      *Metadata
	items  bytes.Buffer
	count  int
	done   map[string]bool // fields and picture keys written, in upper case
	pics   []Picture
	others []APEItem
}

func (w *apeWriter) item(key string, flags uint32, value []byte) {
	var h [8]byte
	binary.LittleEndian.PutUint32(h[:], uint32(len(value)))
	binary.LittleEndian.PutUint32(h[4:], flags)
	w.items.Write(h[:])
	w.items.WriteString(key)
	w.items.WriteByte(0)
	w.items.Write(value)
	w.count++
}

// inPlaceOf writes what is now in the place of an item of the source tag, whose metadata is old.
func (w *apeWriter) inPlaceOf(it apeItem, old *Metadata) {
	switch {
	case it.pic != nil:
		if i := slices.IndexFunc(w.pics, func(p Picture) bool { return samePicture(&p, it.pic) }); i >= 0 {
			w.item(it.Key, it.Flags, it.Value)
			w.done[upperASCII(it.Key)] = true
			w.pics = slices.Delete(w.pics, i, i+1)
		}
	case it.fields == nil:
		if i := slices.IndexFunc(w.others, func(o APEItem) bool { return o.Key == it.Key && bytes.Equal(o.Value, it.Value) }); i >= 0 {
			w.item(it.Key, it.Flags, it.Value)
			w.others = slices.Delete(w.others, i, i+1)
		}
	case slices.ContainsFunc(it.fields, func(n string) bool { return !slices.Equal(w.m.Get(n), old.Get(n)) }):
		w.field(it.fields[0])
		if len(it.fields) > 1 {
			w.field(it.fields[1])
		}
	default:
		w.item(it.Key, it.Flags, it.Value)
		for _, n := range it.fields {
			w.done[upperASCII(n)] = true
		}
	}
}

// field writes the field called name, if it has a value and isn't written yet.
func (w *apeWriter) field(name string) {
	upper := upperASCII(name)
	i := w.m.index(name)
	if w.done[upper] || i < 0 {
		return
	}
	w.done[upper] = true
	key, value := w.m.Fields[i].Name, strings.Join(w.m.Fields[i].Values, "\x00")
	switch upper {
	case FieldTrack, FieldTotalTracks:
		w.done[FieldTrack], w.done[FieldTotalTracks] = true, true
		key, value = "Track", joinPair(w.m.First(FieldTrack), w.m.First(FieldTotalTracks))
	case FieldDisc, FieldTotalDiscs:
		w.done[FieldDisc], w.done[FieldTotalDiscs] = true, true
		key, value = "Disc", joinPair(w.m.First(FieldDisc), w.m.First(FieldTotalDiscs))
	default:
		if k, ok := apeKeyOf[upper]; ok {
			key = k
		}
	}
	w.item(key, 0, []byte(value))
}

// picture writes p unless the tag has one for its key already.
func (w *apeWriter) picture(p *Picture) {
	name := "Cover Art (Front)"
	if p.Type == PictureBack {
		name = "Cover Art (Back)"
	}
	if w.done[upperASCII(name)] {
		return
	}
	ext := ".jpg"
	if p.MIME == "image/png" {
		ext = ".png"
	}
	w.item(name, apeBinary, append([]byte("cover"+ext+"\x00"), p.Data...))
}

// frontCover returns the front cover, or the first picture, or nil.
func frontCover(pics []Picture) *Picture {
	for i := range pics {
		if pics[i].Type == PictureFront {
			return &pics[i]
		}
	}
	if len(pics) > 0 {
		return &pics[0]
	}
	return nil
}

// lyrics3EndingAt detects a Lyrics3 v1 or v2 tag ending at end (AT-1). It is
// kept as it is or removed, never changed.
func lyrics3EndingAt(rd *reader, start, end int64) *Tag {
	version, pos := lyrics3Start(rd, start, end)
	if version == 0 {
		return nil
	}
	raw := rd.peek(pos, end-pos)
	return &Tag{Kind: Lyrics3, Version: version, Offset: pos, Size: end - pos, raw: raw}
}

// lyrics3Start returns the version of the Lyrics3 tag that ends at end, 0 for none, and where it begins.
func lyrics3Start(rd *reader, start, end int64) (version int, pos int64) {
	if end-start < 20 {
		return 0, 0
	}
	tail := rd.peek(end-15, 15)
	if len(tail) < 15 {
		return 0, 0
	}
	if string(tail[6:]) == "LYRICS200" && isDigits(string(tail[:6])) {
		n := int64(0)
		for _, c := range tail[:6] {
			n = n*10 + int64(c-'0')
		}
		pos := end - 15 - n
		if pos >= start && string(rd.peek(pos, 11)) == "LYRICSBEGIN" {
			return 2, pos
		}
		return 0, 0
	}
	if string(tail[6:]) == "LYRICSEND" {
		from := max(start, end-9-5100)
		b := rd.peek(from, end-from)
		if i := bytes.LastIndex(b, []byte("LYRICSBEGIN")); i >= 0 {
			return 1, from + int64(i)
		}
	}
	return 0, 0
}
