package heif

import "encoding/binary"

// A minimal HEIF writer for the tests: builds files the way the iPhone
// does (grid of hvc1 tiles, irot, colr, Exif and XMP items) from Annex B
// tiles, without depending on outside tools.

type muxProp struct {
	box       []byte
	essential bool
}

type muxItem struct {
	id          uint32
	typ         string
	contentType string
	data        []byte
	props       []int // 1-based indexes into muxFile.props; negative = essential
}

type muxFile struct {
	brand   string
	primary uint32
	items   []*muxItem
	props   []muxProp
	refs    []muxRef
	idat    bool // store item data in idat instead of mdat
	iloc    int  // iloc version (0..2)
}

type muxRef struct {
	typ  string
	from uint32
	to   []uint32
}

func mkbox(typ string, parts ...[]byte) []byte {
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

func full(v uint8, flags uint32) []byte {
	return binary.BigEndian.AppendUint32(nil, uint32(v)<<24|flags)
}

func u16(v uint16) []byte { return binary.BigEndian.AppendUint16(nil, v) }
func u32(v uint32) []byte { return binary.BigEndian.AppendUint32(nil, v) }

// nals splits an Annex B stream.
func nals(b []byte) [][]byte {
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

// hevcItem turns an Annex B tile into an hvcC property and item data.
func hevcItem(annexB []byte) (hvcC, data []byte) {
	arrays := map[byte][][]byte{}
	for _, n := range nals(annexB) {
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
	return mkbox("hvcC", c), data
}

func ispe(w, h int) []byte { return mkbox("ispe", full(0, 0), u32(uint32(w)), u32(uint32(h))) }

func nclx(prim, tr, mat uint16, fullRange bool) []byte {
	f := byte(0)
	if fullRange {
		f = 0x80
	}
	return mkbox("colr", []byte("nclx"), u16(prim), u16(tr), u16(mat), []byte{f})
}

func gridData(rows, cols, w, h int) []byte {
	return append([]byte{0, 0, byte(rows - 1), byte(cols - 1)}, append(u16(uint16(w)), u16(uint16(h))...)...)
}

// exifItem wraps a TIFF block the way HEIF stores it.
func exifItem(tiff []byte) []byte { return append(u32(0), tiff...) }

func (m *muxFile) addProp(b []byte) int {
	m.props = append(m.props, muxProp{box: b})
	return len(m.props)
}

func (m *muxFile) bytes() []byte {
	brand := m.brand
	if brand == "" {
		brand = "heic"
	}
	ftyp := mkbox("ftyp", []byte(brand), u32(0), []byte("mif1"), []byte(brand))

	build := func(base uint32) []byte {
		var iinf []byte
		for _, it := range m.items {
			infe := append(full(2, 0), u16(uint16(it.id))...)
			infe = append(infe, u16(0)...)
			infe = append(infe, it.typ...)
			infe = append(infe, 0)
			if it.contentType != "" {
				infe = append(infe, it.contentType...)
				infe = append(infe, 0)
			}
			iinf = append(iinf, mkbox("infe", infe)...)
		}
		iinfBox := mkbox("iinf", full(0, 0), u16(uint16(len(m.items))), iinf)

		v := uint8(m.iloc)
		iloc := full(v, 0)
		iloc = append(iloc, 0x44, 0x00) // 4-byte offsets and lengths, no base, no index
		if v < 2 {
			iloc = append(iloc, u16(uint16(len(m.items)))...)
		} else {
			iloc = append(iloc, u32(uint32(len(m.items)))...)
		}
		var payload []byte
		for _, it := range m.items {
			if v < 2 {
				iloc = append(iloc, u16(uint16(it.id))...)
			} else {
				iloc = append(iloc, u32(it.id)...)
			}
			method := uint16(0)
			off := base + uint32(len(payload))
			if m.idat {
				method, off = 1, uint32(len(payload))
			}
			if v >= 1 {
				iloc = append(iloc, u16(method)...)
			}
			iloc = append(iloc, u16(0)...) // data reference
			iloc = append(iloc, u16(1)...)
			iloc = append(iloc, u32(off)...)
			iloc = append(iloc, u32(uint32(len(it.data)))...)
			payload = append(payload, it.data...)
		}

		var iref []byte
		for _, r := range m.refs {
			x := append(u16(uint16(r.from)), u16(uint16(len(r.to)))...)
			for _, t := range r.to {
				x = append(x, u16(uint16(t))...)
			}
			iref = append(iref, mkbox(r.typ, x)...)
		}

		var ipco []byte
		for _, p := range m.props {
			ipco = append(ipco, p.box...)
		}
		ipma := append(full(0, 0), u32(uint32(len(m.items)))...)
		for _, it := range m.items {
			ipma = append(ipma, u16(uint16(it.id))...)
			ipma = append(ipma, byte(len(it.props)))
			for _, p := range it.props {
				x := byte(p)
				if p < 0 {
					x = byte(-p) | 0x80
				}
				ipma = append(ipma, x)
			}
		}

		parts := [][]byte{
			full(0, 0),
			mkbox("hdlr", full(0, 0), u32(0), []byte("pict"), make([]byte, 12), []byte{0}),
			mkbox("pitm", full(0, 0), u16(uint16(m.primary))),
			iinfBox,
			mkbox("iloc", iloc),
		}
		if len(iref) > 0 {
			parts = append(parts, mkbox("iref", full(0, 0), iref))
		}
		parts = append(parts, mkbox("iprp", mkbox("ipco", ipco), mkbox("ipma", ipma)))
		if m.idat {
			parts = append(parts, mkbox("idat", payload))
		}
		meta := mkbox("meta", parts...)
		if !m.idat {
			meta = append(meta, mkbox("mdat", payload)...)
		}
		return meta
	}

	first := build(0)
	// Offsets don't change the size, so the second pass is exact. The
	// mdat payload starts after ftyp, meta and the mdat header.
	metaLen := len(first) - (8 + payloadLen(m))
	if m.idat {
		metaLen = len(first)
	}
	return append(ftyp, build(uint32(len(ftyp)+metaLen+8))...)
}

func payloadLen(m *muxFile) int {
	n := 0
	for _, it := range m.items {
		n += len(it.data)
	}
	return n
}

// photo builds an iPhone-like file: a rows×cols grid of the same tile,
// cropped to w×h, with optional extra primary properties.
func photo(tile []byte, rows, cols, w, h int, extra ...[]byte) *muxFile {
	m := &muxFile{primary: 1}
	hvcC, data := hevcItem(tile)
	pH := m.addProp(hvcC)
	pS := m.addProp(ispe(512, 512))
	gridProps := []int{m.addProp(ispe(w, h))}
	for _, e := range extra {
		gridProps = append(gridProps, -m.addProp(e))
	}
	m.items = append(m.items, &muxItem{id: 1, typ: "grid", data: gridData(rows, cols, w, h), props: gridProps})
	var ids []uint32
	for i := 0; i < rows*cols; i++ {
		id := uint32(10 + i)
		ids = append(ids, id)
		m.items = append(m.items, &muxItem{id: id, typ: "hvc1", data: data, props: []int{-pH, pS}})
	}
	m.refs = append(m.refs, muxRef{typ: "dimg", from: 1, to: ids})
	return m
}
