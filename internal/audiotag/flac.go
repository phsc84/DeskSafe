package audiotag

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf8"
)

const maxBlock = 1<<24 - 1 // FLAC metadata block length (24 bits)

// readFLAC reads the metadata blocks after the fLaC marker at pos (AT-3).
// end is where the trailing tags (not allowed in FLAC) start.
func readFLAC(rd *reader, f *File, pos, end int64) error {
	off := pos + 4
	meta := &Metadata{}
	vorbis := 0
	var tagStart, tagSize int64 = -1, 0
	for first := true; ; first = false {
		h := rd.peek(off, 4)
		if len(h) < 4 || off+4 > end {
			return damaged("FLAC metadata ends early")
		}
		last := h[0]&0x80 != 0
		typ := h[0] & 0x7F
		n := int64(h[1])<<16 | int64(h[2])<<8 | int64(h[3])
		if typ == 127 || off+4+n > end {
			return damaged("FLAC metadata block")
		}
		if first && (typ != BlockStreamInfo || n != 34) {
			return damaged("FLAC file without STREAMINFO")
		}
		b := Block{Type: typ, Offset: off, Length: int(n)}
		if typ != BlockPadding {
			data, err := rd.read(off+4, n)
			if err != nil {
				return err
			}
			b.Data = data
		}
		switch typ {
		case BlockVorbis:
			vorbis++
			if err := parseVorbis(f, meta, b.Data); err != nil {
				return err
			}
		case BlockPicture:
			p, err := parseFLACPicture(b.Data)
			if err != nil {
				return err
			}
			meta.Pictures = append(meta.Pictures, p)
		}
		if typ == BlockVorbis || typ == BlockPicture {
			if tagStart < 0 {
				tagStart = off
			}
			tagSize += 4 + n
		}
		f.Blocks = append(f.Blocks, b)
		off += 4 + n
		if last {
			break
		}
	}
	if vorbis > 1 {
		f.warn("duplicate tags: %d Vorbis comment blocks", vorbis)
	}
	f.AudioStart, f.AudioEnd = off, end
	if tagStart >= 0 {
		t := &Tag{Kind: Vorbis, Offset: tagStart, Size: tagSize, Meta: meta}
		i := 0
		for i < len(f.Tags) && f.Tags[i].Offset < pos {
			i++
		}
		f.Tags = append(f.Tags[:i], append([]*Tag{t}, f.Tags[i:]...)...)
	}
	return nil
}

// parseVorbis adds the comments of one VORBIS_COMMENT block to m.
func parseVorbis(f *File, m *Metadata, b []byte) error {
	next := func() ([]byte, error) {
		if len(b) < 4 {
			return nil, damaged("Vorbis comment")
		}
		n := binary.LittleEndian.Uint32(b)
		if int64(n) > int64(len(b)-4) {
			return nil, damaged("Vorbis comment")
		}
		s := b[4 : 4+n]
		b = b[4+n:]
		return s, nil
	}
	vendor, err := next()
	if err != nil {
		return err
	}
	if m.Vendor == "" {
		m.Vendor = string(vendor)
	}
	if len(b) < 4 {
		return damaged("Vorbis comment")
	}
	count := binary.LittleEndian.Uint32(b)
	b = b[4:]
	if int64(count) > int64(len(b)/4) {
		return damaged("Vorbis comment count")
	}
	for range count {
		e, err := next()
		if err != nil {
			return err
		}
		name, value, ok := bytes.Cut(e, []byte("="))
		if !ok || len(name) == 0 {
			f.warn("Vorbis comment without a name was ignored")
			continue
		}
		if !utf8.Valid(value) {
			f.warn("invalid UTF-8 in Vorbis comment %s", name)
		}
		m.add(string(name), string(value))
	}
	return nil
}

func parseFLACPicture(b []byte) (Picture, error) {
	var p Picture
	bad := damaged("FLAC picture")
	u32 := func() (uint32, bool) {
		if len(b) < 4 {
			return 0, false
		}
		v := binary.BigEndian.Uint32(b)
		b = b[4:]
		return v, true
	}
	str := func() ([]byte, bool) {
		n, ok := u32()
		if !ok || int64(n) > int64(len(b)) {
			return nil, false
		}
		s := b[:n]
		b = b[n:]
		return s, true
	}
	typ, ok1 := u32()
	mime, ok2 := str()
	desc, ok3 := str()
	w, ok4 := u32()
	h, ok5 := u32()
	d, ok6 := u32()
	c, ok7 := u32()
	data, ok8 := str()
	if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6 && ok7 && ok8) || typ > 255 {
		return p, bad
	}
	return Picture{Type: uint8(typ), MIME: string(mime), Description: string(desc), Data: data,
		Width: w, Height: h, Depth: d, Colors: c}, nil
}

// encodeVorbis writes a VORBIS_COMMENT block body.
func encodeVorbis(m *Metadata) []byte {
	var b bytes.Buffer
	u32 := func(n int) {
		var x [4]byte
		binary.LittleEndian.PutUint32(x[:], uint32(n))
		b.Write(x[:])
	}
	u32(len(m.Vendor))
	b.WriteString(m.Vendor)
	n := 0
	for _, f := range m.Fields {
		n += len(f.Values)
	}
	u32(n)
	for _, f := range m.Fields {
		name := vorbisName(f.Name)
		for _, v := range f.Values {
			u32(len(name) + 1 + len(v))
			b.WriteString(name)
			b.WriteByte('=')
			b.WriteString(v)
		}
	}
	return b.Bytes()
}

// vorbisName makes a field name valid for a Vorbis comment: printable
// ASCII without '='.
func vorbisName(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7D || r == '=' {
			return '_'
		}
		return r
	}, s)
}

func encodeFLACPicture(p *Picture) []byte {
	var b bytes.Buffer
	u32 := func(n uint32) {
		var x [4]byte
		binary.BigEndian.PutUint32(x[:], n)
		b.Write(x[:])
	}
	u32(uint32(p.Type))
	u32(uint32(len(p.MIME)))
	b.WriteString(p.MIME)
	u32(uint32(len(p.Description)))
	b.WriteString(p.Description)
	u32(p.Width)
	u32(p.Height)
	u32(p.Depth)
	u32(p.Colors)
	u32(uint32(len(p.Data)))
	b.Write(p.Data)
	return b.Bytes()
}

// flacHashOrder is the order in which kept blocks enter the audio hash
// and are written (AT-6, AT-10); APPLICATION after CUESHEET.
var flacHashOrder = []uint8{BlockStreamInfo, BlockSeekTable, BlockCueSheet, BlockApplication}

// encodeFLACHead writes fLaC and the metadata blocks of f with m and the
// given padding (AT-10).
func encodeFLACHead(f *File, m *Metadata, padding int) ([]byte, error) {
	type blk struct {
		typ  uint8
		data []byte
	}
	var blocks []blk
	kept := func(t uint8) {
		for _, b := range f.Blocks {
			if b.Type == t {
				blocks = append(blocks, blk{t, b.Data})
			}
		}
	}
	kept(BlockStreamInfo)
	kept(BlockSeekTable)
	if len(m.Fields) > 0 || m.Vendor != "" {
		blocks = append(blocks, blk{BlockVorbis, encodeVorbis(m)})
	}
	kept(BlockCueSheet)
	kept(BlockApplication)
	for i := range m.Pictures {
		blocks = append(blocks, blk{BlockPicture, encodeFLACPicture(&m.Pictures[i])})
	}
	if padding > 0 {
		blocks = append(blocks, blk{BlockPadding, make([]byte, min(padding, maxBlock))})
	}
	out := []byte("fLaC")
	for i, b := range blocks {
		if len(b.data) > maxBlock {
			return nil, fmt.Errorf("%w: a FLAC metadata block can hold at most 16 MB", ErrTooLarge)
		}
		h := b.typ
		if i == len(blocks)-1 {
			h |= 0x80
		}
		n := len(b.data)
		out = append(out, h, byte(n>>16), byte(n>>8), byte(n))
		out = append(out, b.data...)
	}
	return out, nil
}
