// Package heiftest writes small HEIF files for tests: grids of hvc1 tiles
// with the properties and metadata items iPhones use. It is only imported
// by tests.
package heiftest

import "encoding/binary"

type Prop struct {
	Box       []byte
	Essential bool
}

type Item struct {
	ID          uint32
	Typ         string
	ContentType string
	Data        []byte
	Props       []int // 1-based indexes into File.props; negative = essential
}

type File struct {
	Brand   string
	Primary uint32
	Items   []*Item
	Props   []Prop
	Refs    []Ref
	Idat    bool // store item data in idat instead of mdat
	Iloc    int  // iloc version (0..2)
}

type Ref struct {
	Typ  string
	From uint32
	To   []uint32
}

func Box(typ string, parts ...[]byte) []byte {
	n := 8
	for _, p := range parts {
		n += len(p)
	}
	b := binary.BigEndian.AppendUint32(nil, uint32(n))
	b = append(b, typ...)
	for _, p := range parts {
		b = append(b, p...)
	}
	return b
}

func FullBox(v uint8, flags uint32) []byte {
	return binary.BigEndian.AppendUint32(nil, uint32(v)<<24|flags)
}

func u16(v uint16) []byte { return binary.BigEndian.AppendUint16(nil, v) }
func u32(v uint32) []byte { return binary.BigEndian.AppendUint32(nil, v) }

// nals splits an Annex B stream.
func nalUnits(b []byte) [][]byte {
	var out [][]byte
	start := -1
	for i := 0; i+3 <= len(b); i++ {
		if b[i] == 0 && b[i+1] == 0 && b[i+2] == 1 {
			if start >= 0 {
				end := i
				for end > start && b[end-1] == 0 {
					end--
				}
				out = append(out, b[start:end])
			}
			start = i + 3
			i += 2
		}
	}
	if start >= 0 {
		out = append(out, b[start:])
	}
	return out
}

// HEVCItem turns an Annex B tile into an hvcC property and item data.
func HEVCItem(annexB []byte) (hvcC, data []byte) {
	arrays := map[byte][][]byte{}
	for _, n := range nalUnits(annexB) {
		t := n[0] >> 1 & 0x3f
		if t >= 32 && t <= 34 {
			arrays[t] = append(arrays[t], n)
			continue
		}
		data = append(data, u32(uint32(len(n)))...)
		data = append(data, n...)
	}
	c := make([]byte, 21)
	c[0] = 1
	c = append(c, 0xFC|3, byte(len(arrays)))
	for t := byte(32); t <= 34; t++ {
		if len(arrays[t]) == 0 {
			continue
		}
		c = append(c, 0x80|t)
		c = append(c, u16(uint16(len(arrays[t])))...)
		for _, n := range arrays[t] {
			c = append(c, u16(uint16(len(n)))...)
			c = append(c, n...)
		}
	}
	return Box("hvcC", c), data
}

func Ispe(w, h int) []byte { return Box("ispe", FullBox(0, 0), u32(uint32(w)), u32(uint32(h))) }

func Nclx(prim, tr, mat uint16, fullRange bool) []byte {
	f := byte(0)
	if fullRange {
		f = 0x80
	}
	return Box("colr", []byte("nclx"), u16(prim), u16(tr), u16(mat), []byte{f})
}

func GridData(rows, cols, w, h int) []byte {
	return append([]byte{0, 0, byte(rows - 1), byte(cols - 1)}, append(u16(uint16(w)), u16(uint16(h))...)...)
}

// ExifItem wraps a TIFF block the way HEIF stores it.
func ExifItem(tiff []byte) []byte { return append(u32(0), tiff...) }

func (m *File) AddProp(b []byte) int {
	m.Props = append(m.Props, Prop{Box: b})
	return len(m.Props)
}

func (m *File) Bytes() []byte {
	brand := m.Brand
	if brand == "" {
		brand = "heic"
	}
	ftyp := Box("ftyp", []byte(brand), u32(0), []byte("mif1"), []byte(brand))

	build := func(base uint32) []byte {
		var iinf []byte
		for _, it := range m.Items {
			infe := append(FullBox(2, 0), u16(uint16(it.ID))...)
			infe = append(infe, u16(0)...)
			infe = append(infe, it.Typ...)
			infe = append(infe, 0)
			if it.ContentType != "" {
				infe = append(infe, it.ContentType...)
				infe = append(infe, 0)
			}
			iinf = append(iinf, Box("infe", infe)...)
		}
		iinfBox := Box("iinf", FullBox(0, 0), u16(uint16(len(m.Items))), iinf)

		v := uint8(m.Iloc)
		iloc := FullBox(v, 0)
		iloc = append(iloc, 0x44, 0x00) // 4-byte offsets and lengths, no base, no index
		if v < 2 {
			iloc = append(iloc, u16(uint16(len(m.Items)))...)
		} else {
			iloc = append(iloc, u32(uint32(len(m.Items)))...)
		}
		var payload []byte
		for _, it := range m.Items {
			if v < 2 {
				iloc = append(iloc, u16(uint16(it.ID))...)
			} else {
				iloc = append(iloc, u32(it.ID)...)
			}
			method := uint16(0)
			off := base + uint32(len(payload))
			if m.Idat {
				method, off = 1, uint32(len(payload))
			}
			if v >= 1 {
				iloc = append(iloc, u16(method)...)
			}
			iloc = append(iloc, u16(0)...) // data reference
			iloc = append(iloc, u16(1)...)
			iloc = append(iloc, u32(off)...)
			iloc = append(iloc, u32(uint32(len(it.Data)))...)
			payload = append(payload, it.Data...)
		}

		var iref []byte
		for _, r := range m.Refs {
			x := append(u16(uint16(r.From)), u16(uint16(len(r.To)))...)
			for _, t := range r.To {
				x = append(x, u16(uint16(t))...)
			}
			iref = append(iref, Box(r.Typ, x)...)
		}

		var ipco []byte
		for _, p := range m.Props {
			ipco = append(ipco, p.Box...)
		}
		ipma := append(FullBox(0, 0), u32(uint32(len(m.Items)))...)
		for _, it := range m.Items {
			ipma = append(ipma, u16(uint16(it.ID))...)
			ipma = append(ipma, byte(len(it.Props)))
			for _, p := range it.Props {
				x := byte(p)
				if p < 0 {
					x = byte(-p) | 0x80
				}
				ipma = append(ipma, x)
			}
		}

		parts := [][]byte{
			FullBox(0, 0),
			Box("hdlr", FullBox(0, 0), u32(0), []byte("pict"), make([]byte, 12), []byte{0}),
			Box("pitm", FullBox(0, 0), u16(uint16(m.Primary))),
			iinfBox,
			Box("iloc", iloc),
		}
		if len(iref) > 0 {
			parts = append(parts, Box("iref", FullBox(0, 0), iref))
		}
		parts = append(parts, Box("iprp", Box("ipco", ipco), Box("ipma", ipma)))
		if m.Idat {
			parts = append(parts, Box("idat", payload))
		}
		meta := Box("meta", parts...)
		if !m.Idat {
			meta = append(meta, Box("mdat", payload)...)
		}
		return meta
	}

	first := build(0)
	// Offsets don't change the size, so the second pass is exact. The
	// mdat payload starts after ftyp, meta and the mdat header.
	metaLen := len(first) - (8 + payloadLen(m))
	if m.Idat {
		metaLen = len(first)
	}
	return append(ftyp, build(uint32(len(ftyp)+metaLen+8))...)
}

func payloadLen(m *File) int {
	n := 0
	for _, it := range m.Items {
		n += len(it.Data)
	}
	return n
}

// AddThumb adds a tile as the primary image's thumbnail (a thmb reference),
// shown as w×h pixels of it, with optional extra properties.
func (m *File) AddThumb(id uint32, tile []byte, w, h int, extra ...[]byte) {
	hvcC, data := HEVCItem(tile)
	props := []int{-m.AddProp(hvcC), m.AddProp(Ispe(w, h))}
	for _, e := range extra {
		props = append(props, -m.AddProp(e))
	}
	m.Items = append(m.Items, &Item{ID: id, Typ: "hvc1", Data: data, Props: props})
	m.Refs = append(m.Refs, Ref{Typ: "thmb", From: id, To: []uint32{m.Primary}})
}

// Photo builds an iPhone-like file: a rows×cols grid of the same tile,
// cropped to w×h, with optional extra primary properties.
func Photo(tile []byte, rows, cols, w, h int, extra ...[]byte) *File {
	m := &File{Primary: 1}
	hvcC, data := HEVCItem(tile)
	pH := m.AddProp(hvcC)
	pS := m.AddProp(Ispe(512, 512))
	gridProps := []int{m.AddProp(Ispe(w, h))}
	for _, e := range extra {
		gridProps = append(gridProps, -m.AddProp(e))
	}
	m.Items = append(m.Items, &Item{ID: 1, Typ: "grid", Data: GridData(rows, cols, w, h), Props: gridProps})
	var ids []uint32
	for i := 0; i < rows*cols; i++ {
		id := uint32(10 + i)
		ids = append(ids, id)
		m.Items = append(m.Items, &Item{ID: id, Typ: "hvc1", Data: data, Props: []int{-pH, pS}})
	}
	m.Refs = append(m.Refs, Ref{Typ: "dimg", From: 1, To: ids})
	return m
}
