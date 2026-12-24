package audiotag

import (
	"bytes"
	"encoding/binary"
	"slices"
	"strings"
)

// id3Target is what a write makes of some fields: the frames called id with these bodies.
type id3Target struct {
	key, id string
	fields  []string
	bodies  func() [][]byte
}

// encodeID3v2 writes an ID3v2.3 or 2.4 tag with m and padding bytes. prev
// is the parsed source tag (nil: none); when it has the same version, the
// frames of fields that didn't change are copied from it byte for byte (AT-11).
func encodeID3v2(m *Metadata, ver int, prev *Tag, padding int) ([]byte, error) {
	frames := encodeFrames(m, ver, prev)
	if frames.Len() == 0 && padding == 0 {
		return nil, nil
	}
	size := frames.Len() + padding
	if size > maxID3v2 {
		return nil, ErrTooLarge
	}
	out := make([]byte, 6, 10+size)
	copy(out, "ID3")
	out[3] = byte(ver)
	out = append(appendSyncsafe(out, size), frames.Bytes()...)
	return append(out, make([]byte, padding)...), nil
}

// encodeFrames is what encodeID3v2 writes between the header and the padding.
func encodeFrames(m *Metadata, ver int, prev *Tag) *bytes.Buffer {
	w := &id3Writer{ver: ver, targets: id3Targets(m, ver), done: map[string]bool{}}
	for i := range m.Pictures {
		w.pics = append(w.pics, &m.Pictures[i])
	}
	for _, fr := range m.Frames {
		if ver == 4 && onlyV23[fr.ID] || ver == 3 && onlyV24[fr.ID] || fr.Encrypted && fr.Version != ver {
			continue // encrypted: its flags and extra bytes differ between versions
		}
		w.kept = append(w.kept, fr)
	}
	// First in the order of the source tag, so that an unchanged tag stays
	// the same as a whole; then whatever is new.
	if prev != nil && prev.Version == ver {
		for _, it := range prev.frames {
			w.inPlaceOf(it, m, prev.Meta)
		}
	}
	for _, t := range w.targets {
		if slices.ContainsFunc(t.fields, func(n string) bool { return !w.done[n] }) {
			w.target(t)
		}
	}
	for _, p := range w.pics {
		w.picture(p)
	}
	for _, fr := range w.kept {
		w.keptFrame(fr)
	}
	return &w.frames
}

// id3Writer writes the frames of one tag. targets, pics and kept are what is still to be written.
type id3Writer struct {
	ver     int
	done    map[string]bool // fields whose frames were copied, in upper case
	frames  bytes.Buffer
	targets []id3Target
	pics    []*Picture
	kept    []Frame
}

// inPlaceOf writes what is now, with m, in the place of a frame of the source tag, whose metadata is old.
func (w *id3Writer) inPlaceOf(it id3Item, m, old *Metadata) {
	switch {
	case it.frame != nil:
		if i := slices.IndexFunc(w.kept, func(fr Frame) bool {
			return fr.ID == it.frame.ID && bytes.Equal(fr.Data, it.frame.Data)
		}); i >= 0 {
			w.keptFrame(w.kept[i])
			w.kept = slices.Delete(w.kept, i, i+1)
		}
	case it.pic != nil:
		if i := slices.IndexFunc(w.pics, func(p *Picture) bool { return samePicture(it.pic, p) }); i >= 0 {
			w.frame(it.id, 0, it.body)
			w.pics = slices.Delete(w.pics, i, i+1)
		}
	case slices.ContainsFunc(it.fields, func(n string) bool { return !slices.Equal(m.Get(n), old.Get(n)) }):
		w.targets = slices.DeleteFunc(w.targets, func(t id3Target) bool {
			here := slices.ContainsFunc(it.fields, func(n string) bool { return slices.Contains(t.fields, upperASCII(n)) })
			if here {
				w.target(t)
			}
			return here
		})
	default:
		w.frame(it.id, 0, it.body)
		for _, n := range it.fields {
			w.done[upperASCII(n)] = true
		}
	}
}

func (w *id3Writer) target(t id3Target) {
	for _, b := range t.bodies() {
		w.frame(t.id, 0, b)
	}
}

func (w *id3Writer) picture(p *Picture) { w.frame("APIC", 0, encodeAPIC(p, w.ver)) }

func (w *id3Writer) keptFrame(fr Frame) {
	var flags uint16
	if fr.Encrypted {
		flags = fr.Flags
	}
	w.frame(fr.ID, flags, fr.in(w.ver))
}

func (w *id3Writer) frame(id string, flags uint16, body []byte) {
	h := make([]byte, 4, 10)
	copy(h, id)
	if w.ver == 4 {
		h = appendSyncsafe(h, len(body))
	} else {
		h = binary.BigEndian.AppendUint32(h, uint32(len(body)))
	}
	w.frames.Write(binary.BigEndian.AppendUint16(h, flags))
	w.frames.Write(body)
}

// appendSyncsafe is the opposite of syncsafe.
func appendSyncsafe(b []byte, n int) []byte {
	return append(b, byte(n>>21)&0x7F, byte(n>>14)&0x7F, byte(n>>7)&0x7F, byte(n)&0x7F)
}

func samePicture(a, b *Picture) bool {
	return a.Type == b.Type && a.MIME == b.MIME && a.Description == b.Description && bytes.Equal(a.Data, b.Data)
}

// id3Targets maps m's fields to frame groups (AT-8, AT-9).
func id3Targets(m *Metadata, ver int) []id3Target {
	l := &targetList{ver: ver, done: map[string]bool{}}
	for _, f := range m.Fields {
		if len(f.Values) == 0 {
			continue
		}
		up := upperASCII(f.Name)
		l.fields = []string{up}
		switch up {
		case FieldTrack, FieldTotalTracks:
			l.fields = []string{FieldTrack, FieldTotalTracks}
			l.pair("TRCK", m.First(FieldTrack), m.First(FieldTotalTracks))
		case FieldDisc, FieldTotalDiscs:
			l.fields = []string{FieldDisc, FieldTotalDiscs}
			l.pair("TPOS", m.First(FieldDisc), m.First(FieldTotalDiscs))
		case FieldDate:
			l.date(f.Values)
		case FieldOrigDate:
			l.origDate(f.Values)
		case FieldGenre:
			l.text("TCON", l.join(f.Values))
		case FieldComment:
			l.withLanguage("COMM", f.Values)
		case FieldLyrics:
			l.withLanguage("USLT", f.Values)
		default:
			if id, ok := frameOf[up]; ok {
				l.text(id, l.join(f.Values))
			} else {
				l.custom("TXXX:"+up, f.Name, l.join(f.Values))
			}
		}
	}
	return l.out
}

// targetList collects the frame groups of one tag; of two for the same key the first counts.
type targetList struct {
	ver    int
	fields []string // the ones being added, in upper case
	out    []id3Target
	done   map[string]bool
}

func (l *targetList) add(t id3Target) {
	if !l.done[t.key] {
		l.done[t.key] = true
		t.fields = l.fields
		l.out = append(l.out, t)
	}
}

// join makes one value of several for v2.3, which can't hold more.
func (l *targetList) join(values []string) []string {
	if l.ver == 3 && len(values) > 1 {
		return []string{strings.Join(values, "; ")}
	}
	return values
}

func (l *targetList) text(id string, values []string) {
	l.add(id3Target{key: id, id: id, bodies: func() [][]byte {
		return [][]byte{encodeTextFrame(l.ver, values)}
	}})
}

// pair is a number and its total in one frame, "3/12".
func (l *targetList) pair(id, number, total string) {
	if v := joinPair(number, total); v != "" {
		l.text(id, []string{v})
	}
}

// date writes the year and, if the date is complete, the day and month: v2.3 has a frame for each.
func (l *targetList) date(values []string) {
	if l.ver == 4 {
		l.text("TDRC", values)
		return
	}
	d := strings.TrimSpace(values[0])
	l.text("TYER", []string{yearOf(d)})
	if len(d) == 10 && isDigits(d[:4]) && d[4] == '-' && d[7] == '-' && isDigits(d[5:7]) && isDigits(d[8:10]) {
		l.text("TDAT", []string{d[8:10] + d[5:7]})
	}
}

func (l *targetList) origDate(values []string) {
	if l.ver == 4 {
		l.text("TDOR", values)
		return
	}
	l.text("TORY", []string{yearOf(strings.TrimSpace(values[0]))})
}

// yearOf returns the year that a date begins with; the whole text when it doesn't.
func yearOf(date string) string {
	if len(date) >= 4 && isDigits(date[:4]) {
		return date[:4]
	}
	return date
}

// withLanguage is a comment or lyrics, one frame for each value.
func (l *targetList) withLanguage(id string, values []string) {
	l.add(id3Target{key: id, id: id, bodies: func() [][]byte {
		var bs [][]byte
		for _, v := range values {
			bs = append(bs, encodeLangFrame(l.ver, v))
		}
		return bs
	}})
}

// custom is a field without a frame of its own.
func (l *targetList) custom(key, name string, values []string) {
	l.add(id3Target{key: key, id: "TXXX", bodies: func() [][]byte {
		enc := pickEncoding(l.ver, append([]string{name}, values...)...)
		b := append([]byte{enc}, encodeText(name, enc)...)
		b = append(b, terminator(enc)...)
		return [][]byte{append(b, encodeList(values, enc)...)}
	}})
}

// encodeList encodes values separated by terminators (v2.4 multiple
// values; in v2.3 there is only one).
func encodeList(values []string, enc byte) []byte {
	var b []byte
	for i, v := range values {
		if i > 0 {
			b = append(b, terminator(enc)...)
		}
		b = append(b, encodeText(v, enc)...)
	}
	return b
}

func encodeTextFrame(ver int, values []string) []byte {
	enc := pickEncoding(ver, values...)
	return append([]byte{enc}, encodeList(values, enc)...)
}

// encodeLangFrame writes a COMM or USLT body with language "eng" and an
// empty description.
func encodeLangFrame(ver int, text string) []byte {
	enc := pickEncoding(ver, text)
	b := []byte{enc, 'e', 'n', 'g'}
	if enc == encUTF16 {
		b = append(b, 0xFF, 0xFE) // the empty description keeps its BOM
	}
	b = append(b, terminator(enc)...)
	return append(b, encodeText(text, enc)...)
}

func encodeAPIC(p *Picture, ver int) []byte {
	enc := pickEncoding(ver, p.Description)
	mime := p.MIME
	if mime == "" {
		mime = sniffMIME(p.Data, "image/jpeg")
	}
	b := []byte{enc}
	b = append(b, mime...)
	b = append(b, 0, p.Type)
	b = append(b, encodeText(p.Description, enc)...)
	b = append(b, terminator(enc)...)
	return append(b, p.Data...)
}
