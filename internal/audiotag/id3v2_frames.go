package audiotag

import (
	"bytes"
	"compress/zlib"
	"io"
	"slices"
	"strings"
)

// frameDecoder turns the frames of a tag into its content. id and body are those of the current frame.
type frameDecoder struct {
	t         *Tag
	id        string
	body      []byte
	year, day string // of TYER and TDAT
}

// add gives values to a field. Some programs write a field twice, in its own frame and as TXXX, e.g. the album
// artist: when both say the same, it has the value once (SF-8).
func (d *frameDecoder) add(name string, values ...string) {
	m := d.t.Meta
	if i := m.index(name); i >= 0 && slices.Equal(m.Fields[i].Values, values) && !gave(d.t.frames, d.id, m.Fields[i].Name) {
		return
	}
	m.add(name, values...)
}

// from notes the fields that the current frame gave values to.
func (d *frameDecoder) from(names ...string) {
	for i, n := range names {
		if k := d.t.Meta.index(n); k >= 0 {
			names[i] = d.t.Meta.Fields[k].Name
		}
	}
	d.t.frames = append(d.t.frames, id3Item{id: d.id, body: d.body, fields: names})
}

// keep carries the current frame over as it is.
func (d *frameDecoder) keep(fr Frame) {
	d.t.Meta.Frames = append(d.t.Meta.Frames, fr)
	d.t.frames = append(d.t.frames, id3Item{id: fr.ID, frame: &fr})
}

// decodeFrame undoes frame flags and turns the frame into fields, a
// picture or a kept frame.
func (d *frameDecoder) decodeFrame(id string, fl uint16, data []byte, tagUnsync bool) error {
	t := d.t
	ver := t.Version
	if ver == 2 {
		v3, ok := v22Frames[id]
		if !ok {
			t.warnf("ID3v2.2 frame %s can't be converted and is dropped", id)
			return nil
		}
		id = v3
	}
	plain, encrypted, err := unpackFrame(ver, id, fl, data, tagUnsync)
	if err != nil {
		return err
	}
	if encrypted {

		d.keep(Frame{ID: id, Data: data, Version: ver, Encrypted: true, Flags: fl})
		return nil
	}
	data = plain
	d.id, d.body = id, data
	keep := func() { d.keep(Frame{ID: id, Data: data, Version: ver}) }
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
		d.add(name, values...)
		d.from(name)
	case id[0] == 'T':
		enc := data[0]
		values := decodeTextList(data[1:], enc)
		if len(values) == 0 {
			values = []string{""} // an empty field, for CL-1 to remove
		}
		if !d.textFrame(values) {
			keep()
		}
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
		d.add(name, v)
		d.from(name)
	case id == "APIC":
		p, ok := decodePicture(data, ver)
		if !ok {
			keep()
			return nil
		}
		t.Meta.Pictures = append(t.Meta.Pictures, p)
		t.frames = append(t.frames, id3Item{id: id, body: data, pic: &p})
	default:
		keep()
	}
	return nil
}

// unpackFrame undoes the flags of a frame: extra bytes, unsynchronisation and compression. What is encrypted
// can't be read.
func unpackFrame(ver int, id string, fl uint16, data []byte, tagUnsync bool) (plain []byte, encrypted bool, err error) {
	var compressed, unsync bool
	skip := 0
	extra := func(flag uint16, n int) bool {
		if fl&flag == 0 {
			return false
		}
		skip += n
		return true
	}
	switch ver {
	case 3:
		compressed, encrypted = extra(0x80, 4), extra(0x40, 1)
		extra(0x20, 1) // group
	case 4:
		compressed, encrypted = extra(0x08, 0), extra(0x04, 1)
		extra(0x40, 1) // group
		extra(0x01, 4) // length
		unsync = fl&0x02 != 0 || tagUnsync
	}
	if skip > len(data) {
		return nil, false, damaged("ID3v2 frame %s", id)
	}
	data = data[skip:]
	if unsync {
		data = deunsync(data)
	}
	if encrypted || !compressed {
		return data, encrypted, nil
	}
	zr, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, false, damaged("ID3v2 frame %s: compressed data", id)
	}
	plain, err = io.ReadAll(io.LimitReader(zr, maxID3v2+1))
	if err != nil || len(plain) > maxID3v2 {
		return nil, false, damaged("ID3v2 frame %s: compressed data", id)
	}
	return plain, false, nil
}

// textFrame maps the values of the current frame, a text frame, to fields; false if there are none for it.
func (d *frameDecoder) textFrame(values []string) bool {
	m := d.t.Meta
	switch d.id {
	case "TRCK", "TPOS":
		n, tot := splitPair(values[0])
		nf, tf := FieldTrack, FieldTotalTracks
		if d.id == "TPOS" {
			nf, tf = FieldDisc, FieldTotalDiscs
		}
		if len(values) > 1 {
			d.t.warnf("%s has several values; only the first is used", d.id)
		}
		if n != "" {
			d.add(nf, n)
		}
		if tot != "" {
			d.add(tf, tot)
		}
		d.from(nf, tf)
	case "TCON":
		g := make([]string, 0, len(values))
		for _, v := range values {
			g = append(g, splitGenres(v)...)
		}
		d.add(FieldGenre, g...)
		d.from(FieldGenre)
	case "TDRC":
		d.add(FieldDate, values...)
		d.from(FieldDate)
	case "TYER":
		y := strings.TrimSpace(values[0])
		if d.year == "" {
			d.year = y
		}
		d.add(FieldDate, dateWithDay(y, d.day))
		d.from(FieldDate)
	case "TDAT":
		if d.day == "" {
			d.day = strings.TrimSpace(values[0])
		}
		// TDAT usually follows TYER: complete the date read from it.
		if d.year != "" {
			m.Set(FieldDate, dateWithDay(d.year, strings.TrimSpace(values[0])))
		}
		d.from(FieldDate)
	case "TDOR", "TORY":
		d.add(FieldOrigDate, values...)
		d.from(FieldOrigDate)
	default:
		name, ok := textFrames[d.id]
		if !ok {
			return false
		}
		d.add(name, values...)
		d.from(name)
	}
	return true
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
		name := genreName("(" + ref + ")")
		if !ok || strings.HasPrefix(name, "(") { // no reference: brackets of the name itself (SF-65)
			break
		}
		if rest != "" && !strings.HasPrefix(rest, "(") {
			// "(17)Rock": the text refines the reference; keep the text.
			return append(out, rest)
		}
		out = append(out, name)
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
