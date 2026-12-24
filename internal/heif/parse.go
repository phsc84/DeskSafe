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
	// Others is how many more pictures the file has to show, as the one for the other eye in a spatial photo.
	Others int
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
	im.Others = f.others()
	return im, nil
}

// others counts the pictures that stand for themselves beside the primary image: no thumbnails, no depth or
// gain maps, no parts of another one, none that are marked as hidden.
func (f *file) others() int {
	part := map[uint32]bool{f.primary: true}
	for from := range f.refs["thmb"] {
		part[from] = true
	}
	for from := range f.refs["auxl"] {
		part[from] = true
	}
	for _, tos := range f.refs["dimg"] {
		for _, to := range tos {
			part[to] = true
		}
	}
	n := 0
	for id, it := range f.items {
		switch it.typ {
		case "hvc1", "hev1", "grid", "iden", "iovl", "av01", "avc1", "jpeg":
			if !it.hidden && !part[id] {
				n++
			}
		}
	}
	return n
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
