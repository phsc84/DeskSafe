package audiotag

import (
	"bytes"
	"encoding/binary"
	"slices"
	"strings"
)

// id3Target is one frame group a write produces: the key used to find an
// unchanged group in the source tag, and the frame bodies to write if it
// changed.
type id3Target struct {
	key, id string
	values  []string
	bodies  func() [][]byte
}

// encodeID3v2 writes an ID3v2.3 or 2.4 tag with m and padding bytes. prev
// is the parsed source tag; groups whose values didn't change are copied
// from it byte for byte when it has the same version (AT-11).
func encodeID3v2(m *Metadata, ver int, prev *id3Source, padding int) ([]byte, error) {
	if prev != nil && prev.version != ver {
		prev = nil
	}
	var frames bytes.Buffer
	frame := func(id string, flags uint16, body []byte) {
		var h [10]byte
		copy(h[:], id)
		n := uint32(len(body))
		if ver == 4 {
			h[4], h[5], h[6], h[7] = byte(n>>21)&0x7F, byte(n>>14)&0x7F, byte(n>>7)&0x7F, byte(n)&0x7F
		} else {
			binary.BigEndian.PutUint32(h[4:], n)
		}
		binary.BigEndian.PutUint16(h[8:], flags)
		frames.Write(h[:])
		frames.Write(body)
	}
	targets := id3Targets(m, ver)
	var kept []Frame
	for _, fr := range m.Frames {
		if ver == 4 && onlyV23[fr.ID] || ver == 3 && onlyV24[fr.ID] || fr.Encrypted && fr.Version != ver {
			continue // encrypted: its flags and extra bytes differ between versions
		}
		kept = append(kept, fr)
	}
	doneT := make([]bool, len(targets))
	doneP := make([]bool, len(m.Pictures))
	doneF := make([]bool, len(kept))
	emitTarget := func(i int) {
		doneT[i] = true
		t := targets[i]
		if prev != nil {
			if e := prev.entries[t.key]; e != nil && slices.Equal(e.values, t.values) {
				for _, b := range e.bodies {
					frame(t.id, 0, b)
				}
				return
			}
		}
		for _, b := range t.bodies() {
			frame(t.id, 0, b)
		}
	}
	emitPic := func(i int) {
		doneP[i] = true
		p := &m.Pictures[i]
		body := encodeAPIC(p, ver)
		if prev != nil {
			for _, q := range prev.pics {
				if samePicture(&q.pic, p) {
					body = q.body
					break
				}
			}
		}
		frame("APIC", 0, body)
	}
	emitFrame := func(i int) {
		doneF[i] = true
		fr := kept[i]
		var flags uint16
		if fr.Encrypted {
			flags = fr.Flags
		}
		frame(fr.ID, flags, fr.Data)
	}
	// First in the order of the source tag, so that an unchanged tag stays
	// the same as a whole; then whatever is new.
	if prev != nil {
		for _, it := range prev.order {
			switch {
			case it.frame != nil:
				for i, fr := range kept {
					if !doneF[i] && fr.ID == it.frame.ID && bytes.Equal(fr.Data, it.frame.Data) {
						emitFrame(i)
						break
					}
				}
			case it.pic >= 0:
				for i := range m.Pictures {
					if !doneP[i] && samePicture(&prev.pics[it.pic].pic, &m.Pictures[i]) {
						emitPic(i)
						break
					}
				}
			default:
				for i, t := range targets {
					if !doneT[i] && t.key == it.key {
						emitTarget(i)
						break
					}
				}
			}
		}
	}
	for i := range targets {
		if !doneT[i] {
			emitTarget(i)
		}
	}
	for i := range m.Pictures {
		if !doneP[i] {
			emitPic(i)
		}
	}
	for i := range kept {
		if !doneF[i] {
			emitFrame(i)
		}
	}
	if frames.Len() == 0 && padding == 0 {
		return nil, nil
	}
	size := frames.Len() + padding
	if size > maxID3v2 {
		return nil, ErrTooLarge
	}
	out := make([]byte, 10, 10+size)
	copy(out, "ID3")
	out[3] = byte(ver)
	out[6], out[7], out[8], out[9] = byte(size>>21)&0x7F, byte(size>>14)&0x7F, byte(size>>7)&0x7F, byte(size)&0x7F
	out = append(out, frames.Bytes()...)
	return append(out, make([]byte, padding)...), nil
}

func samePicture(a, b *Picture) bool {
	return a.Type == b.Type && a.MIME == b.MIME && a.Description == b.Description && bytes.Equal(a.Data, b.Data)
}

// id3Targets maps m's fields to frame groups (AT-8, AT-9).
func id3Targets(m *Metadata, ver int) []id3Target {
	var out []id3Target
	done := map[string]bool{}
	join := func(values []string) []string {
		if ver == 3 && len(values) > 1 {
			return []string{strings.Join(values, "; ")}
		}
		return values
	}
	text := func(key, id string, values []string) {
		if len(values) == 0 || done[key] {
			return
		}
		done[key] = true
		out = append(out, id3Target{key: key, id: id, values: values, bodies: func() [][]byte {
			return [][]byte{encodeTextFrame(ver, values)}
		}})
	}
	for _, f := range m.Fields {
		if len(f.Values) == 0 {
			continue
		}
		up := upperASCII(f.Name)
		switch up {
		case FieldTrack, FieldTotalTracks:
			if v := joinPair(m.First(FieldTrack), m.First(FieldTotalTracks)); v != "" {
				text("TRCK", "TRCK", []string{v})
			}
		case FieldDisc, FieldTotalDiscs:
			if v := joinPair(m.First(FieldDisc), m.First(FieldTotalDiscs)); v != "" {
				text("TPOS", "TPOS", []string{v})
			}
		case FieldDate:
			if ver == 4 {
				text("TDRC", "TDRC", f.Values)
				continue
			}
			d := strings.TrimSpace(f.Values[0])
			if len(d) >= 4 && isDigits(d[:4]) {
				text("TYER", "TYER", []string{d[:4]})
				if len(d) == 10 && d[4] == '-' && d[7] == '-' && isDigits(d[5:7]) && isDigits(d[8:10]) {
					text("TDAT", "TDAT", []string{d[8:10] + d[5:7]})
				}
			} else {
				text("TYER", "TYER", []string{d})
			}
		case FieldOrigDate:
			if ver == 4 {
				text("TDOR", "TDOR", f.Values)
			} else if d := strings.TrimSpace(f.Values[0]); len(d) >= 4 && isDigits(d[:4]) {
				text("TORY", "TORY", []string{d[:4]})
			} else {
				text("TORY", "TORY", []string{d})
			}
		case FieldGenre:
			text("TCON", "TCON", join(f.Values))
		case FieldComment, FieldLyrics:
			id := "COMM"
			if up == FieldLyrics {
				id = "USLT"
			}
			if done[id] {
				continue
			}
			done[id] = true
			values := f.Values
			out = append(out, id3Target{key: id, id: id, values: values, bodies: func() [][]byte {
				var bs [][]byte
				for _, v := range values {
					bs = append(bs, encodeLangFrame(ver, v))
				}
				return bs
			}})
		default:
			if id, ok := frameOf[up]; ok {
				text(id, id, join(f.Values))
				continue
			}
			key := "TXXX:" + up
			if done[key] {
				continue
			}
			done[key] = true
			name, values := f.Name, join(f.Values)
			out = append(out, id3Target{key: key, id: "TXXX", values: values, bodies: func() [][]byte {
				enc := pickEncoding(ver, append([]string{name}, values...)...)
				b := []byte{enc}
				b = append(b, encodeText(name, enc)...)
				b = append(b, terminator(enc)...)
				return [][]byte{append(b, encodeList(values, enc)...)}
			}})
		}
	}
	return out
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
