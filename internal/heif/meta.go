package heif

import "slices"

// item is one entry of iinf with its location and properties.
type item struct {
	id          uint32
	typ         string
	contentType string
	method      uint16 // iloc construction method: 0 file, 1 idat
	baseOffset  uint64
	hidden      bool        // not to be shown by itself
	extents     [][2]uint64 // offset, length
	props       []prop
}

type prop struct {
	b         box
	essential bool
}

type file struct {
	data    []byte
	primary uint32
	items   map[uint32]*item
	order   []uint32
	refs    map[string]map[uint32][]uint32 // type -> from -> to
	idat    []byte
}

func (f *file) readMeta(meta box) error {
	r := &reader{b: meta.data, box: "meta"}
	r.fullBox()
	if r.err != nil {
		return r.err
	}
	children, err := boxes(r.rest(), meta.off+4)
	if err != nil {
		return err
	}
	var iprp *box
	for i, c := range children {
		switch c.typ {
		case "hdlr":
			r := &reader{b: c.data, box: "hdlr"}
			r.fullBox()
			r.u32()
			if h := r.fourcc(); r.err == nil && h != "pict" {
				return unsupported("handler %q", h)
			}
		case "pitm":
			r := &reader{b: c.data, box: "pitm"}
			if v, _ := r.fullBox(); v == 0 {
				f.primary = uint32(r.u16())
			} else {
				f.primary = r.u32()
			}
			if r.err != nil {
				return r.err
			}
		case "iinf":
			if err := f.readIinf(c); err != nil {
				return err
			}
		case "iloc":
			if err := f.readIloc(c); err != nil {
				return err
			}
		case "iref":
			if err := f.readIref(c); err != nil {
				return err
			}
		case "iprp":
			iprp = &children[i]
		case "idat":
			f.idat = c.data
		}
	}
	if iprp != nil {
		if err := f.readIprp(*iprp); err != nil {
			return err
		}
	}
	return nil
}

func (f *file) readIinf(b box) error {
	r := &reader{b: b.data, box: "iinf"}
	if v, _ := r.fullBox(); v == 0 {
		r.u16()
	} else {
		r.u32()
	}
	if r.err != nil {
		return r.err
	}
	entries, err := boxes(r.rest(), b.off)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.typ != "infe" {
			continue
		}
		r := &reader{b: e.data, box: "infe"}
		v, flags := r.fullBox()
		if v < 2 {
			return unsupported("item info version %d", v)
		}
		it := &item{hidden: flags&1 != 0}
		if v == 2 {
			it.id = uint32(r.u16())
		} else {
			it.id = r.u32()
		}
		r.u16() // protection index
		it.typ = r.fourcc()
		r.cstring() // name
		if it.typ == "mime" {
			it.contentType = r.cstring()
		}
		if r.err != nil {
			return r.err
		}
		if !slices.Contains(f.order, it.id) {
			f.order = append(f.order, it.id)
		}
		if at := f.items[it.id]; at != nil { // iloc came first, as many programs write it (SF-80)
			it.method, it.baseOffset, it.extents = at.method, at.baseOffset, at.extents
		}
		f.items[it.id] = it
	}
	return nil
}

func (f *file) readIloc(b box) error {
	r := &reader{b: b.data, box: "iloc"}
	v, _ := r.fullBox()
	if v > 2 {
		return unsupported("iloc version %d", v)
	}
	sizes := r.u8()
	offSize, lenSize := int(sizes>>4), int(sizes&15)
	sizes = r.u8()
	baseSize, idxSize := int(sizes>>4), 0
	if v >= 1 {
		idxSize = int(sizes & 15)
	}
	var count uint32
	if v < 2 {
		count = uint32(r.u16())
	} else {
		count = r.u32()
	}
	for i := uint32(0); i < count && r.err == nil; i++ {
		var id uint32
		if v < 2 {
			id = uint32(r.u16())
		} else {
			id = r.u32()
		}
		var method uint16
		if v >= 1 {
			method = r.u16() & 15
		}
		r.u16() // data reference index
		base := r.uN(baseSize)
		n := int(r.u16())
		extents := make([][2]uint64, 0, min(n, 64))
		for j := 0; j < n && r.err == nil; j++ {
			if v >= 1 && idxSize > 0 {
				r.uN(idxSize)
			}
			off := r.uN(offSize)
			ln := r.uN(lenSize)
			extents = append(extents, [2]uint64{off, ln})
		}
		if r.err != nil {
			break
		}
		it, ok := f.items[id]
		if !ok { // iloc before iinf: keep it for later
			it = &item{id: id}
			f.items[id] = it
		}
		it.method, it.baseOffset, it.extents = method, base, extents
	}
	return r.err
}

func (f *file) readIref(b box) error {
	r := &reader{b: b.data, box: "iref"}
	v, _ := r.fullBox()
	if r.err != nil {
		return r.err
	}
	refs, err := boxes(r.rest(), b.off+4)
	if err != nil {
		return err
	}
	for _, ref := range refs {
		r := &reader{b: ref.data, box: "iref/" + ref.typ}
		id := func() uint32 {
			if v == 0 {
				return uint32(r.u16())
			}
			return r.u32()
		}
		from := id()
		n := int(r.u16())
		to := make([]uint32, 0, min(n, maxTiles))
		for i := 0; i < n && r.err == nil; i++ {
			to = append(to, id())
		}
		if r.err != nil {
			return r.err
		}
		if f.refs[ref.typ] == nil {
			f.refs[ref.typ] = map[uint32][]uint32{}
		}
		f.refs[ref.typ][from] = append(f.refs[ref.typ][from], to...)
	}
	return nil
}

func (f *file) readIprp(b box) error {
	children, err := boxes(b.data, b.off)
	if err != nil {
		return err
	}
	var props []box
	for _, c := range children {
		if c.typ == "ipco" {
			if props, err = boxes(c.data, c.off); err != nil {
				return err
			}
		}
	}
	for _, c := range children {
		if c.typ != "ipma" {
			continue
		}
		r := &reader{b: c.data, box: "ipma"}
		v, flags := r.fullBox()
		count := r.u32()
		for i := uint32(0); i < count && r.err == nil; i++ {
			var id uint32
			if v < 1 {
				id = uint32(r.u16())
			} else {
				id = r.u32()
			}
			n := int(r.u8())
			it := f.items[id]
			for j := 0; j < n && r.err == nil; j++ {
				var idx int
				var essential bool
				if flags&1 != 0 {
					x := r.u16()
					essential, idx = x&0x8000 != 0, int(x&0x7fff)
				} else {
					x := r.u8()
					essential, idx = x&0x80 != 0, int(x&0x7f)
				}
				if idx == 0 || it == nil {
					continue
				}
				if idx > len(props) {
					return invalid("property index %d out of range", idx)
				}
				it.props = append(it.props, prop{b: props[idx-1], essential: essential})
			}
		}
		if r.err != nil {
			return r.err
		}
	}
	return nil
}

// itemData returns an item's bytes from the file or idat; every extent is
// checked against the data it points into (IM-4c).
func (f *file) itemData(it *item) ([]byte, error) {
	src := f.data
	if it.method == 1 {
		src = f.idat
	} else if it.method != 0 {
		return nil, unsupported("item %d: construction method %d", it.id, it.method)
	}
	if len(it.extents) == 0 {
		return nil, invalid("item %d has no location", it.id)
	}
	var out []byte
	for _, e := range it.extents {
		off := it.baseOffset + e[0]
		if off < it.baseOffset || off > uint64(len(src)) {
			return nil, invalid("item %d: offset %d outside the file", it.id, off)
		}
		ln := e[1]
		if ln == 0 && len(it.extents) == 1 {
			ln = uint64(len(src)) - off
		}
		if ln > uint64(len(src))-off {
			return nil, invalid("item %d: extent of %d bytes at %d outside the file", it.id, ln, off)
		}
		if len(it.extents) == 1 {
			return src[off : off+ln], nil
		}
		out = append(out, src[off:off+ln]...)
	}
	return out, nil
}

func (it *item) prop(typ string) (box, bool) {
	for _, p := range it.props {
		if p.b.typ == typ {
			return p.b, true
		}
	}
	return box{}, false
}
