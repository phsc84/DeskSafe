package audiotag

import (
	"bytes"
	"encoding/binary"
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
	total := size
	if ver == 2000 && flags&apeHasHeader != 0 {
		total += 32
	}
	pos := end - total
	if pos < start {
		return nil, damaged("APE tag is longer than the file")
	}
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
		if fl&apeTypeMask == apeBinary {
			if p, ok := apePicture(key, value); ok {
				m.Pictures = append(m.Pictures, p)
				continue
			}
		}
		if fl&apeTypeMask != 0 {
			m.Items = append(m.Items, APEItem{Key: key, Flags: fl, Value: value})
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
			n, tot := splitPair(values[0])
			if n != "" {
				m.add(nf, n)
			}
			if tot != "" {
				m.add(tf, tot)
			}
		default:
			name := key
			if f, ok := apeKeys[upper]; ok {
				name = f
			}
			m.add(name, values...)
		}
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

// encodeAPE writes an APEv2 tag with header and footer from m (AT-10).
// Only the front cover (or the first picture) is written.
func encodeAPE(m *Metadata) []byte {
	var items bytes.Buffer
	count := 0
	item := func(key string, flags uint32, value []byte) {
		var h [8]byte
		binary.LittleEndian.PutUint32(h[:], uint32(len(value)))
		binary.LittleEndian.PutUint32(h[4:], flags)
		items.Write(h[:])
		items.WriteString(key)
		items.WriteByte(0)
		items.Write(value)
		count++
	}
	done := map[string]bool{}
	for _, f := range m.Fields {
		upper := upperASCII(f.Name)
		switch upper {
		case FieldTrack, FieldTotalTracks, FieldDisc, FieldTotalDiscs:
			key, nf, tf := "Track", FieldTrack, FieldTotalTracks
			if upper == FieldDisc || upper == FieldTotalDiscs {
				key, nf, tf = "Disc", FieldDisc, FieldTotalDiscs
			}
			if !done[key] {
				done[key] = true
				item(key, 0, []byte(joinPair(m.First(nf), m.First(tf))))
			}
			continue
		}
		key := f.Name
		if k, ok := apeKeyOf[upper]; ok {
			key = k
		}
		item(key, 0, []byte(strings.Join(f.Values, "\x00")))
	}
	if p := frontCover(m.Pictures); p != nil {
		name := "Cover Art (Front)"
		if p.Type == PictureBack {
			name = "Cover Art (Back)"
		}
		ext := ".jpg"
		if p.MIME == "image/png" {
			ext = ".png"
		}
		item(name, apeBinary, append([]byte("cover"+ext+"\x00"), p.Data...))
	}
	for _, it := range m.Items {
		item(it.Key, it.Flags&^(apeHasHeader|apeIsHeader), it.Value)
	}
	head := func(flags uint32) []byte {
		b := make([]byte, 32)
		copy(b, "APETAGEX")
		binary.LittleEndian.PutUint32(b[8:], 2000)
		binary.LittleEndian.PutUint32(b[12:], uint32(items.Len()+32))
		binary.LittleEndian.PutUint32(b[16:], uint32(count))
		binary.LittleEndian.PutUint32(b[20:], flags)
		return b
	}
	out := head(apeHasHeader | apeIsHeader)
	out = append(out, items.Bytes()...)
	return append(out, head(apeHasHeader)...)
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

// lyrics3EndingAt detects a Lyrics3 v1 or v2 tag ending at end (AT-1); it
// is only detected, so that it can be removed.
func lyrics3EndingAt(rd *reader, start, end int64) *Tag {
	if end-start < 20 {
		return nil
	}
	tail := rd.peek(end-15, 15)
	if len(tail) < 15 {
		return nil
	}
	if string(tail[6:]) == "LYRICS200" && isDigits(string(tail[:6])) {
		n := int64(0)
		for _, c := range tail[:6] {
			n = n*10 + int64(c-'0')
		}
		pos := end - 15 - n
		if pos >= start && string(rd.peek(pos, 11)) == "LYRICSBEGIN" {
			return &Tag{Kind: Lyrics3, Version: 2, Offset: pos, Size: end - pos}
		}
		return nil
	}
	if string(tail[6:]) == "LYRICSEND" {
		from := max(start, end-9-5100)
		b := rd.peek(from, end-from)
		if i := bytes.LastIndex(b, []byte("LYRICSBEGIN")); i >= 0 {
			return &Tag{Kind: Lyrics3, Version: 1, Offset: from + int64(i), Size: end - from - int64(i)}
		}
	}
	return nil
}
