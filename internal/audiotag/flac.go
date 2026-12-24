package audiotag

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

const maxBlock = 1<<24 - 1 // FLAC metadata block length (24 bits)

// readFLAC reads the metadata blocks after the fLaC marker at pos (AT-3).
// end is where the trailing tags (not allowed in FLAC) start.
func readFLAC(rd *reader, f *File, pos, end int64) error {
	t := &Tag{Kind: Vorbis, Offset: -1, Meta: &Metadata{}}
	vorbis := 0
	off := pos + 4
	for last := false; !last; {
		b, isLast, err := readBlock(rd, off, end)
		if err != nil {
			return err
		}
		if len(f.Blocks) == 0 && (b.Type != BlockStreamInfo || b.Length != 34) {
			return damaged("FLAC file without STREAMINFO")
		}
		switch b.Type {
		case BlockVorbis:
			vorbis++
			err = parseVorbis(f, t.Meta, b.Data)
		case BlockPicture:
			var p Picture
			p, err = parseFLACPicture(b.Data)
			t.Meta.Pictures = append(t.Meta.Pictures, p)
		}
		if err != nil {
			return err
		}
		size := 4 + int64(b.Length)
		if b.Type == BlockVorbis || b.Type == BlockPicture {
			if t.Offset < 0 {
				t.Offset = off
			}
			t.Size += size
		}
		f.Blocks = append(f.Blocks, b)
		off += size
		last = isLast
	}
	if vorbis > 1 {
		f.warn("duplicate tags: %d Vorbis comment blocks", vorbis)
	}
	f.AudioStart, f.AudioEnd = off, end
	if t.Offset >= 0 {
		i := 0 // behind the tags in front of the marker
		for i < len(f.Tags) && f.Tags[i].Offset < pos {
			i++
		}
		f.Tags = slices.Insert(f.Tags, i, t)
	}
	return nil
}

// readBlock reads the metadata block at off, without the data of padding. last: no other one follows.
func readBlock(rd *reader, off, end int64) (b Block, last bool, err error) {
	h := rd.peek(off, 4)
	if len(h) < 4 || off+4 > end {
		return b, false, damaged("FLAC metadata ends early")
	}
	n := int64(h[1])<<16 | int64(h[2])<<8 | int64(h[3])
	b = Block{Type: h[0] & 0x7F, Offset: off, Length: int(n)}
	if b.Type == 127 || off+4+n > end {
		return b, false, damaged("FLAC metadata block")
	}
	if b.Type != BlockPadding {
		b.Data, err = rd.read(off+4, n)
	}
	return b, h[0]&0x80 != 0, err
}

// parseVorbis adds the comments of one VORBIS_COMMENT block to all. A field that another block has with the
// same values gets them once (SF-36).
func parseVorbis(f *File, all *Metadata, b []byte) error {
	m := &Metadata{}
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
	if all.Vendor == "" {
		all.Vendor = string(vendor)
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
			f.warn("Vorbis comment without a name was ignored and goes when the file is written")
			continue
		}
		if !utf8.Valid(value) {
			f.warn("invalid UTF-8 in Vorbis comment %s", name)
		}
		m.add(string(name), string(value))
	}
	for _, fl := range m.Fields {
		if !slices.Equal(all.Get(fl.Name), fl.Values) {
			all.add(fl.Name, fl.Values...)
		}
	}
	if rest := bytes.Trim(b, "\x00"); len(rest) > 0 && !bytes.Equal(rest, []byte{1}) { // 1: the end, as in Ogg files
		return damaged("Vorbis comment block with more than it says") // a write would leave it out (SF-34)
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
	if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6 && ok7 && ok8) || typ > 255 || !onlyZeros(b) { // SF-34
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

// keptBlocks are the blocks that a write copies, in the order in which they
// enter the audio hash and are written (AT-6, AT-10): APPLICATION after
// CUESHEET, and at the end those of a type that isn't known (SF-23).
func (f *File) keptBlocks() []Block {
	var out []Block
	for _, t := range []uint8{BlockStreamInfo, BlockSeekTable, BlockCueSheet, BlockApplication} {
		for _, b := range f.Blocks {
			if b.Type == t {
				out = append(out, b)
			}
		}
	}
	for _, b := range f.Blocks {
		if b.Type > BlockPicture {
			out = append(out, b)
		}
	}
	return out
}

// encodeFLACHead writes fLaC and the metadata blocks of f with m and the
// given padding (AT-10).
func encodeFLACHead(f *File, m *Metadata, padding int) ([]byte, error) {
	type blk struct {
		typ  uint8
		data []byte
	}
	var blocks []blk
	kept := f.keptBlocks()
	first := 0 // of those behind the comments
	for first < len(kept) && (kept[first].Type == BlockStreamInfo || kept[first].Type == BlockSeekTable) {
		blocks = append(blocks, blk{kept[first].Type, kept[first].Data})
		first++
	}
	if len(m.Fields) > 0 || m.Vendor != "" {
		blocks = append(blocks, blk{BlockVorbis, encodeVorbis(m)})
	}
	for _, b := range kept[first:] {
		blocks = append(blocks, blk{b.Type, b.Data})
	}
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
