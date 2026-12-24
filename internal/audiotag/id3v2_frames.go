package audiotag

import (
	"bytes"
	"compress/zlib"
	"io"
	"strings"
)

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
