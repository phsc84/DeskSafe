// Package heif reads HEIC photos from the iPhone (docs/SPEC-images.md
// IM-4a): the HEIF container is parsed here, in Go; the HEVC tiles are
// decoded by libde265 compiled to WebAssembly (decode.go). libheif is not
// used. Anything outside what iPhones write is refused with ErrUnsupported.
package heif

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
)

// ErrUnsupported is a valid HEIF file with a structure DeskSafe doesn't
// read (IM-4a).
var ErrUnsupported = errors.New("HEIC variant not supported (iPhone photos only)")

// ErrInvalid is a file that isn't a well-formed HEIF file (IM-4c).
var ErrInvalid = errors.New("not a valid HEIC file")

// ErrDecoder is a trap or another failure inside the libde265 module: a
// crash in the C code, kept inside the WASM sandbox (TP-8).
var ErrDecoder = errors.New("HEIC decoder failed (libde265 error)")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

func unsupported(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrUnsupported, fmt.Sprintf(format, a...))
}

// maxTiles limits the grid (IM-4a). Box nesting needs no limit of its own
// (IM-4c): the parser only descends the fixed levels meta, iprp and ipco.
const maxTiles = 256

// Colour is an nclx colour description (ISO/IEC 23091-2 code points).
type Colour struct {
	Primaries, Transfer, Matrix uint16
	FullRange                   bool
}

// Transform is one display transform of the primary image, applied in the
// order the file lists them.
type Transform struct {
	Rotate int // quarter turns anticlockwise (irot), 0 to 3
	Mirror int // -1: none; 0: about a vertical axis (left-right); 1: about a horizontal axis (top-bottom)
}

// Tile is one HEVC-coded picture: its parameter sets and its data, as
// NAL units with 4-byte big-endian length prefixes (what the libde265 shim
// takes).
type Tile struct {
	Data []byte
}

// Image is the primary image of a HEIC file, ready to decode.
type Image struct {
	Width, Height int // coded size, after the grid cut, before transforms
	Rows, Cols    int // 1 x 1 for a single coded image
	TileW, TileH  int
	Tiles         []Tile // row by row
	Transforms    []Transform
	BitDepth      int
	ICC           []byte  // ICC profile (colr prof/rICC), copied unchanged (IM-6)
	NCLX          *Colour // colr nclx, if present
	Exif          []byte  // TIFF structure ("II*\0" or "MM\0*"), without the "Exif\0\0" prefix
	XMP           []byte
	// Thumb is the file's own small version of the image (an item with a
	// thmb reference to it), if there is one DeskSafe can decode. It has no
	// metadata. Only previews use it (SPEC-preview PI-3).
	Thumb *Image
}

// DisplaySize is the size after the transforms.
func (im *Image) DisplaySize() (w, h int) {
	w, h = im.Width, im.Height
	for _, t := range im.Transforms {
		if t.Rotate%2 == 1 {
			w, h = h, w
		}
	}
	return w, h
}

// IsHEIF reports whether b starts like an HEIF file with an HEIC brand.
func IsHEIF(b []byte) bool {
	if len(b) < 12 || string(b[4:8]) != "ftyp" {
		return false
	}
	// Sizes 0 (to the end of the file) and 1 (a 64-bit size follows) and
	// damaged ones below the header's 8 bytes: Parse decides, this only looks
	// at the brands that are there.
	end := len(b)
	if size := be32(b); size >= 8 && uint64(size) < uint64(end) {
		end = int(size)
	}
	return hasHEICBrand(b[8:end])
}

func hasHEICBrand(ftyp []byte) bool {
	for i := 0; i+4 <= len(ftyp); i += 4 {
		if i == 4 {
			continue // minor version
		}
		switch string(ftyp[i : i+4]) {
		case "heic", "heix":
			return true
		}
	}
	return false
}

// box is one ISO BMFF box: its type and payload.
type box struct {
	typ  string
	data []byte
	off  int // payload offset in the file, for error messages
}

// boxes splits b into boxes; every size is checked against b (IM-4c).
func boxes(b []byte, base int) ([]box, error) {
	var out []box
	for pos := 0; pos < len(b); {
		if len(b)-pos < 8 {
			return nil, invalid("truncated box header at %d", base+pos)
		}
		size := uint64(be32(b[pos:]))
		typ := string(b[pos+4 : pos+8])
		hdr := 8
		switch size {
		case 1:
			if len(b)-pos < 16 {
				return nil, invalid("truncated large box at %d", base+pos)
			}
			size, hdr = binary.BigEndian.Uint64(b[pos+8:]), 16
		case 0:
			size = uint64(len(b) - pos)
		}
		if size < uint64(hdr) || size > uint64(len(b)-pos) {
			return nil, invalid("box %q at %d has size %d", typ, base+pos, size)
		}
		out = append(out, box{typ: typ, data: b[pos+hdr : pos+int(size)], off: base + pos + hdr})
		pos += int(size)
	}
	return out, nil
}

// reader reads big-endian fields and remembers the first error.
type reader struct {
	b   []byte
	pos int
	err error
	box string
}

func (r *reader) need(n int) bool {
	if r.err != nil {
		return false
	}
	if n < 0 || len(r.b)-r.pos < n {
		r.err = invalid("box %q is too short", r.box)
		return false
	}
	return true
}

func (r *reader) u8() uint8 {
	if !r.need(1) {
		return 0
	}
	r.pos++
	return r.b[r.pos-1]
}

func (r *reader) u16() uint16 {
	if !r.need(2) {
		return 0
	}
	r.pos += 2
	return binary.BigEndian.Uint16(r.b[r.pos-2:])
}

func (r *reader) u32() uint32 {
	if !r.need(4) {
		return 0
	}
	r.pos += 4
	return binary.BigEndian.Uint32(r.b[r.pos-4:])
}

func (r *reader) uN(n int) uint64 {
	switch n {
	case 0:
		return 0
	case 4:
		return uint64(r.u32())
	case 8:
		if !r.need(8) {
			return 0
		}
		r.pos += 8
		return binary.BigEndian.Uint64(r.b[r.pos-8:])
	}
	r.err = invalid("box %q has a field size of %d bytes", r.box, n)
	return 0
}

func (r *reader) fourcc() string {
	if !r.need(4) {
		return ""
	}
	r.pos += 4
	return string(r.b[r.pos-4 : r.pos])
}

func (r *reader) cstring() string {
	if r.err != nil {
		return ""
	}
	i := bytes.IndexByte(r.b[r.pos:], 0)
	if i < 0 {
		s := string(r.b[r.pos:])
		r.pos = len(r.b)
		return s
	}
	s := string(r.b[r.pos : r.pos+i])
	r.pos += i + 1
	return s
}

func (r *reader) bytes(n int) []byte {
	if !r.need(n) {
		return nil
	}
	r.pos += n
	return r.b[r.pos-n : r.pos]
}

func (r *reader) rest() []byte {
	if r.err != nil {
		return nil
	}
	b := r.b[r.pos:]
	r.pos = len(r.b)
	return b
}

// fullBox reads version and flags.
func (r *reader) fullBox() (version uint8, flags uint32) {
	v := r.u32()
	return uint8(v >> 24), v & 0xffffff
}

func be32(b []byte) uint32 { return binary.BigEndian.Uint32(b) }

// item is one entry of iinf with its location and properties.
type item struct {
	id          uint32
	typ         string
	contentType string
	method      uint16 // iloc construction method: 0 file, 1 idat
	baseOffset  uint64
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

// Parse reads the primary image of a HEIC file (IM-4a). It doesn't decode
// pixels; Decode does.
func Parse(data []byte) (*Image, error) {
	top, err := boxes(data, 0)
	if err != nil {
		return nil, err
	}
	if len(top) == 0 || top[0].typ != "ftyp" {
		return nil, invalid("no ftyp box")
	}
	if !hasHEICBrand(top[0].data) {
		return nil, unsupported("brand is not heic or heix")
	}
	var meta *box
	for i := range top {
		if top[i].typ == "meta" {
			meta = &top[i]
			break
		}
	}
	if meta == nil {
		return nil, invalid("no meta box")
	}
	f := &file{data: data, items: map[uint32]*item{}, refs: map[string]map[uint32][]uint32{}}
	if err := f.readMeta(*meta); err != nil {
		return nil, err
	}
	im, err := f.primaryImage()
	if err != nil {
		return nil, err
	}
	im.Thumb = f.thumbnail(im)
	return im, nil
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
		v, _ := r.fullBox()
		if v < 2 {
			return unsupported("item info version %d", v)
		}
		it := &item{}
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
		if _, dup := f.items[it.id]; !dup {
			f.order = append(f.order, it.id)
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

func (f *file) primaryImage() (*Image, error) {
	p, ok := f.items[f.primary]
	if !ok || f.primary == 0 {
		return nil, invalid("no primary item")
	}
	im, err := f.image(p)
	if err != nil {
		return nil, err
	}
	f.metadata(p.id, im)
	return im, nil
}

// thumbnail returns the largest single coded image that is a thumbnail of
// the primary image, or nil. Problems with it don't matter: the primary
// image is used instead.
func (f *file) thumbnail(primary *Image) *Image {
	var best *Image
	for _, id := range f.order { // in file order, not in a map's
		it := f.items[id]
		if it.typ != "hvc1" || !slices.Contains(f.refs["thmb"][id], f.primary) {
			continue
		}
		im, err := f.image(it)
		if err != nil || (best != nil && im.Width*im.Height <= best.Width*best.Height) {
			continue
		}
		best = im
	}
	if best != nil && best.NCLX == nil {
		best.NCLX = primary.NCLX // the same picture: the same colours
	}
	return best
}

// image reads a coded image or a grid of them, without metadata.
func (f *file) image(p *item) (*Image, error) {
	im := &Image{}
	var tiles []*item
	switch p.typ {
	case "grid":
		data, err := f.itemData(p)
		if err != nil {
			return nil, err
		}
		r := &reader{b: data, box: "grid"}
		r.u8() // version
		flags := r.u8()
		im.Rows, im.Cols = int(r.u8())+1, int(r.u8())+1
		if flags&1 != 0 {
			im.Width, im.Height = int(r.u32()), int(r.u32())
		} else {
			im.Width, im.Height = int(r.u16()), int(r.u16())
		}
		if r.err != nil {
			return nil, r.err
		}
		if im.Rows*im.Cols > maxTiles {
			return nil, unsupported("%d tiles", im.Rows*im.Cols)
		}
		ids := f.refs["dimg"][p.id]
		if len(ids) != im.Rows*im.Cols {
			return nil, invalid("grid has %d tiles, references %d", im.Rows*im.Cols, len(ids))
		}
		for _, id := range ids {
			t, ok := f.items[id]
			if !ok {
				return nil, invalid("tile item %d missing", id)
			}
			tiles = append(tiles, t)
		}
	case "hvc1":
		tiles = []*item{p}
		im.Rows, im.Cols = 1, 1
	default:
		return nil, unsupported("primary image of type %q", p.typ)
	}

	// Properties of the primary image (IM-4a).
	for _, pr := range p.props {
		switch pr.b.typ {
		case "clap":
			return nil, unsupported("cropped image (clap)")
		case "irot":
			if len(pr.b.data) < 1 {
				return nil, invalid("empty irot")
			}
			im.Transforms = append(im.Transforms, Transform{Rotate: int(pr.b.data[0] & 3), Mirror: -1})
		case "imir":
			if len(pr.b.data) < 1 {
				return nil, invalid("empty imir")
			}
			im.Transforms = append(im.Transforms, Transform{Mirror: int(pr.b.data[0] & 1)})
		case "ispe", "hvcC", "colr", "pixi", "auxC", "lsel", "a1lx", "a1op", "rloc":
		default:
			if pr.essential {
				return nil, unsupported("essential property %q", pr.b.typ)
			}
		}
	}
	if err := f.checkAlpha(p.id); err != nil {
		return nil, err
	}

	// Colour and bit depth: the primary's, else the first tile's.
	for _, it := range []*item{p, tiles[0]} {
		for _, pr := range it.props {
			switch pr.b.typ {
			case "colr":
				if err := im.readColr(pr.b); err != nil {
					return nil, err
				}
			case "pixi":
				if im.BitDepth == 0 {
					r := &reader{b: pr.b.data, box: "pixi"}
					r.fullBox()
					if n := r.u8(); n > 0 {
						im.BitDepth = int(r.u8())
					}
				}
			}
		}
		if im.ICC != nil || im.NCLX != nil {
			break
		}
	}

	// Tiles: all HEVC, all the same size.
	for i, t := range tiles {
		if t.typ != "hvc1" {
			return nil, unsupported("tile of type %q", t.typ)
		}
		ispe, ok := t.prop("ispe")
		if !ok {
			return nil, invalid("tile %d without ispe", t.id)
		}
		r := &reader{b: ispe.data, box: "ispe"}
		r.fullBox()
		w, h := int(r.u32()), int(r.u32())
		if r.err != nil {
			return nil, r.err
		}
		if i == 0 {
			im.TileW, im.TileH = w, h
		} else if w != im.TileW || h != im.TileH {
			return nil, unsupported("tiles of different sizes")
		}
		hvcC, ok := t.prop("hvcC")
		if !ok {
			return nil, invalid("tile %d without hvcC", t.id)
		}
		data, err := f.itemData(t)
		if err != nil {
			return nil, err
		}
		tile, err := makeTile(hvcC.data, data)
		if err != nil {
			return nil, fmt.Errorf("tile %d: %w", t.id, err)
		}
		im.Tiles = append(im.Tiles, tile)
	}
	if p.typ == "hvc1" {
		im.Width, im.Height = im.TileW, im.TileH
	}
	if im.Width <= 0 || im.Height <= 0 || im.TileW <= 0 || im.TileH <= 0 {
		return nil, invalid("image size %dx%d", im.Width, im.Height)
	}
	if im.Width > im.Cols*im.TileW || im.Height > im.Rows*im.TileH {
		return nil, invalid("grid %dx%d larger than its tiles", im.Width, im.Height)
	}
	return im, nil
}

// checkAlpha refuses an alpha plane for the primary image (IM-4a); other
// auxiliary images (depth, HDR gain map) are ignored (IM-4).
func (f *file) checkAlpha(primary uint32) error {
	for from, tos := range f.refs["auxl"] {
		for _, to := range tos {
			if to != primary {
				continue
			}
			aux := f.items[from]
			if aux == nil {
				continue
			}
			if c, ok := aux.prop("auxC"); ok {
				r := &reader{b: c.data, box: "auxC"}
				r.fullBox()
				urn := r.cstring()
				if urn == "urn:mpeg:hevc:2015:auxid:1" || urn == "urn:mpeg:mpegB:cicp:systems:auxiliary:alpha" {
					return unsupported("image with transparency")
				}
			}
		}
	}
	return nil
}

func (im *Image) readColr(b box) error {
	r := &reader{b: b.data, box: "colr"}
	switch r.fourcc() {
	case "nclx":
		if im.NCLX == nil {
			c := &Colour{Primaries: r.u16(), Transfer: r.u16(), Matrix: r.u16()}
			c.FullRange = r.u8()&0x80 != 0
			if r.err != nil {
				return r.err
			}
			im.NCLX = c
		}
	case "prof", "rICC":
		if im.ICC == nil {
			im.ICC = bytes.Clone(r.rest())
		}
	}
	return r.err
}

// metadata finds the Exif and XMP items describing the primary image
// (IM-7). Errors in metadata don't stop decoding: the item is skipped.
func (f *file) metadata(primary uint32, im *Image) {
	describes := func(id uint32) bool {
		tos, ok := f.refs["cdsc"][id]
		if !ok {
			return true // no reference: assume it's the primary's
		}
		for _, to := range tos {
			if to == primary {
				return true
			}
		}
		return false
	}
	for _, id := range f.order {
		it := f.items[id]
		switch {
		case it.typ == "Exif" && im.Exif == nil && describes(id):
			data, err := f.itemData(it)
			if err != nil || len(data) < 4 {
				continue
			}
			off := uint64(be32(data)) + 4
			if off+8 > uint64(len(data)) {
				continue
			}
			tiff := data[off:]
			if !bytes.HasPrefix(tiff, []byte("II*\x00")) && !bytes.HasPrefix(tiff, []byte("MM\x00*")) {
				continue
			}
			im.Exif = bytes.Clone(tiff)
		case it.typ == "mime" && it.contentType == "application/rdf+xml" && im.XMP == nil && describes(id):
			if data, err := f.itemData(it); err == nil {
				im.XMP = bytes.Clone(data)
			}
		}
	}
}

// makeTile turns an hvcC box and length-prefixed NAL units into the shim's
// input: parameter sets first, all with 4-byte lengths.
func makeTile(hvcC, data []byte) (Tile, error) {
	r := &reader{b: hvcC, box: "hvcC"}
	r.bytes(21)
	lenSize := int(r.u8()&3) + 1
	arrays := int(r.u8())
	var out []byte
	put := func(nal []byte) {
		out = binary.BigEndian.AppendUint32(out, uint32(len(nal)))
		out = append(out, nal...)
	}
	for i := 0; i < arrays && r.err == nil; i++ {
		r.u8() // NAL unit type
		n := int(r.u16())
		for j := 0; j < n && r.err == nil; j++ {
			put(r.bytes(int(r.u16())))
		}
	}
	if r.err != nil {
		return Tile{}, r.err
	}
	if lenSize == 3 {
		return Tile{}, unsupported("NAL length size 3")
	}
	for pos := 0; pos < len(data); {
		if len(data)-pos < lenSize {
			return Tile{}, invalid("truncated NAL length")
		}
		var n int
		switch lenSize {
		case 1:
			n = int(data[pos])
		case 2:
			n = int(binary.BigEndian.Uint16(data[pos:]))
		case 4:
			n = int(binary.BigEndian.Uint32(data[pos:]))
		}
		pos += lenSize
		if n < 0 || n > len(data)-pos {
			return Tile{}, invalid("NAL of %d bytes beyond the tile data", n)
		}
		put(data[pos : pos+n])
		pos += n
	}
	return Tile{Data: out}, nil
}
