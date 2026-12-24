package heif

import (
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"strings"

	"github.com/tetratelabs/wazero/api"

	"github.com/phsc84/desksafe/internal/wasmrt"
)

// abiVersion is the libde265 shim interface this package speaks
// (wazero-libde265 shim/de265_shim.h).
const abiVersion = 3

const (
	frameSize = 76 // ds_frame: 19 x int32
	dsOK      = 0
)

var shimErrors = map[uint32]string{
	1: "out of memory", 2: "malformed tile data", 3: "HEVC decoding error",
	4: "no picture in the tile", 5: "tile too large",
}

// Decoder decodes HEVC tiles with libde265 compiled to WebAssembly.
type Decoder struct {
	mod *wasmrt.Module
}

// NewDecoder prepares a decoder for the libde265 module; it is compiled on
// first use (IPERF-3). The module runs uninterruptible (3× faster); Decode
// checks the context between tiles (IM-14).
func NewDecoder(wasm []byte) *Decoder {
	return &Decoder{mod: wasmrt.New("libde265", wasm, wasmrt.Options{MemoryLimit: 64 << 20, Uninterruptible: true})}
}

// Decode decodes the image to 8-bit RGB with the transforms applied
// (IM-4, IM-4b, IM-5). The ICC profile is not applied; it travels with the
// pixels (IM-6). What of a damaged picture can be decoded is returned, and
// im.Damaged is set (SF-56).
func (d *Decoder) Decode(ctx context.Context, im *Image) (*image.RGBA, error) {
	mod, err := d.mod.Instantiate(ctx)
	if err != nil {
		return nil, err
	}
	defer mod.Close(context.Background()) //nolint:errcheck
	s := &shim{mod: mod, ctx: ctx}
	if v, err := s.call("ds_abi_version"); err != nil || v != abiVersion {
		return nil, fmt.Errorf("libde265 module speaks ABI %d, want %d (%v)", v, abiVersion, err)
	}

	canvas := image.NewRGBA(image.Rect(0, 0, im.Width, im.Height))
	for i, t := range im.Tiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		fr, err := s.decode(t.Data)
		if err != nil {
			return nil, fmt.Errorf("tile %d: %w", i+1, err)
		}
		if fr.chroma != 1 {
			return nil, unsupported("chroma format %d (only 4:2:0)", fr.chroma)
		}
		if fr.w[0] < im.TileW || fr.h[0] < im.TileH {
			return nil, invalid("tile %d decodes to %dx%d, expected %dx%d", i+1, fr.w[0], fr.h[0], im.TileW, im.TileH)
		}
		im.Damaged = im.Damaged || fr.damaged
		x0, y0 := (i%im.Cols)*im.TileW, (i/im.Cols)*im.TileH
		toRGB(canvas, x0, y0, im.TileW, im.TileH, fr, colourFor(im.NCLX, fr))
	}
	return transform(canvas, im.Transforms), nil
}

// shim calls the module's exported functions.
type shim struct {
	mod api.Module
	ctx context.Context
}

func (s *shim) call(name string, args ...uint64) (uint32, error) {
	f := s.mod.ExportedFunction(name)
	if f == nil {
		return 0, fmt.Errorf("libde265 module has no %s", name)
	}
	r, err := f.Call(s.ctx, args...)
	if err != nil {
		if ctxErr := s.ctx.Err(); ctxErr != nil {
			return 0, ctxErr
		}
		// A trap: keep its first line, not wazero's stack trace.
		msg, _, _ := strings.Cut(err.Error(), "\n")
		return 0, fmt.Errorf("%w: %s: %s", ErrDecoder, name, msg)
	}
	if len(r) == 0 {
		return 0, nil
	}
	return uint32(r[0]), nil
}

// frame is a decoded tile, copied out of the module.
type frame struct {
	w, h, stride       [3]int
	bits, chroma       int
	fullRange, matrix  int
	primaries, transfr int
	planes             [3][]byte
	damaged            bool // a part of the picture is wrong or missing
}

func (s *shim) decode(in []byte) (*frame, error) {
	mem := s.mod.Memory()
	ptr, err := s.call("ds_alloc", uint64(len(in)+frameSize))
	if err != nil || ptr == 0 {
		return nil, fmt.Errorf("allocating %d bytes in the module failed: %v", len(in)+frameSize, err)
	}
	defer s.call("ds_free", uint64(ptr)) //nolint:errcheck
	fp := ptr + uint32(len(in))
	if !mem.Write(ptr, in) {
		return nil, fmt.Errorf("writing the tile into the module failed")
	}
	rc, err := s.call("ds_decode", uint64(ptr), uint64(len(in)), uint64(fp))
	if err != nil {
		return nil, err
	}
	raw, ok := mem.Read(fp, frameSize)
	if !ok {
		return nil, fmt.Errorf("reading the frame failed")
	}
	v := func(i int) int { return int(int32(binary.LittleEndian.Uint32(raw[i*4:]))) }
	if rc != dsOK {
		msg := shimErrors[rc]
		if msg == "" {
			msg = fmt.Sprintf("error %d", rc)
		}
		if rc == 3 {
			msg = fmt.Sprintf("%s %d", msg, v(14))
		}
		return nil, invalid("%s", msg)
	}
	defer s.call("ds_frame_free", uint64(fp)) //nolint:errcheck
	fr := &frame{bits: v(9), chroma: v(10), damaged: v(14) != 0, fullRange: v(15), matrix: v(16), primaries: v(17), transfr: v(18)}
	planes := 3
	if fr.chroma == 0 {
		planes = 1
	}
	for c := 0; c < planes; c++ {
		fr.w[c], fr.h[c], fr.stride[c] = v(c), v(3+c), v(6+c)
		b, ok := mem.Read(uint32(v(11+c)), uint32(fr.stride[c]*fr.h[c]))
		if !ok {
			return nil, fmt.Errorf("plane %d outside the module's memory", c)
		}
		fr.planes[c] = append([]byte(nil), b...)
	}
	if fr.bits < 8 || fr.bits > 16 {
		return nil, unsupported("%d bits per sample", fr.bits)
	}
	return fr, nil
}

// colour is how YCbCr becomes RGB.
type colour struct {
	kr, kb    float64
	fullRange bool
}

// colourFor picks matrix and range (IM-4b): the file's nclx box, else the
// stream's VUI, else BT.601 full range.
func colourFor(nclx *Colour, fr *frame) colour {
	matrix, full := 2, true // unspecified
	switch {
	case nclx != nil:
		matrix, full = int(nclx.Matrix), nclx.FullRange
	case fr.matrix != 2 || fr.primaries != 2 || fr.transfr != 2 || fr.fullRange != 0:
		// The stream has a colour description (libde265 reports 2, 2, 2, 0
		// when there is none).
		matrix, full = fr.matrix, fr.fullRange != 0
	}
	c := colour{fullRange: full}
	switch matrix {
	case 1: // BT.709
		c.kr, c.kb = 0.2126, 0.0722
	case 9, 10: // BT.2020
		c.kr, c.kb = 0.2627, 0.0593
	default: // 5, 6: BT.601; unspecified and others: BT.601 too
		c.kr, c.kb = 0.299, 0.114
	}
	return c
}

// toRGB converts the visible part of one decoded tile into dst at x0, y0,
// with bilinear chroma upsampling (4:2:0, chroma co-sited horizontally and
// centred vertically, HEVC's default) and 10-bit reduced to 8 (IM-4).
func toRGB(dst *image.RGBA, x0, y0, tw, th int, fr *frame, c colour) {
	maxV := float64(int(1)<<fr.bits - 1)
	shift := float64(int(1) << (fr.bits - 8))
	var yOff, yScale, cOff, cScale float64
	if c.fullRange {
		yOff, yScale = 0, 1/maxV
		cOff, cScale = float64(int(1)<<(fr.bits-1)), 1/maxV
	} else {
		yOff, yScale = 16*shift, 1/(219*shift)
		cOff, cScale = 128*shift, 1/(224*shift)
	}
	kg := 1 - c.kr - c.kb
	crR := 2 * (1 - c.kr)
	cbB := 2 * (1 - c.kb)
	cbG := cbB * c.kb / kg
	crG := crR * c.kr / kg

	cw, ch := fr.w[1], fr.h[1]
	w := min(tw, dst.Rect.Dx()-x0)
	h := min(th, dst.Rect.Dy()-y0)

	// Planes as int32 rows, so 8 and 10 bit share one loop.
	row := func(p, y int, buf []int32) []int32 {
		src := fr.planes[p][y*fr.stride[p]:]
		n := fr.w[p]
		if fr.bits > 8 {
			for i := 0; i < n; i++ {
				buf[i] = int32(binary.LittleEndian.Uint16(src[i*2:]))
			}
		} else {
			for i := 0; i < n; i++ {
				buf[i] = int32(src[i])
			}
		}
		return buf[:n]
	}
	yRow := make([]int32, fr.w[0])
	var cb0, cb1, cr0, cr1 = make([]int32, cw), make([]int32, cw), make([]int32, cw), make([]int32, cw)
	// Chroma at full width, 8 times its value: bilinear with chroma
	// co-sited horizontally (weights 1/2) and centred vertically (weights
	// 3/4 and 1/4), HEVC's default for 4:2:0.
	cbUp, crUp := make([]int32, w), make([]int32, w)
	up := func(dst, r0, r1 []int32, w0, w1 int32) {
		for x := range dst {
			a, b := x/2, min(x/2+1, cw-1)
			if x&1 == 0 {
				dst[x] = 2 * (w0*r0[a] + w1*r1[a])
			} else {
				dst[x] = w0*(r0[a]+r0[b]) + w1*(r1[a]+r1[b])
			}
		}
	}
	cScale8 := cScale / 8
	for y := 0; y < h; y++ {
		// cy = y/2 - 1/4: even rows mix rows k-1 and k as 1:3, odd rows
		// k and k+1 as 3:1.
		k := y / 2
		var r0, r1 int
		var w0, w1 int32
		if y&1 == 0 {
			r0, r1, w0, w1 = clampInt(k-1, 0, ch-1), clampInt(k, 0, ch-1), 1, 3
		} else {
			r0, r1, w0, w1 = clampInt(k, 0, ch-1), clampInt(k+1, 0, ch-1), 3, 1
		}
		up(cbUp, row(1, r0, cb0), row(1, r1, cb1), w0, w1)
		up(crUp, row(2, r0, cr0), row(2, r1, cr1), w0, w1)
		ys := row(0, y, yRow)
		out := dst.Pix[(y0+y)*dst.Stride+x0*4:]
		for x := 0; x < w; x++ {
			yy := (float64(ys[x]) - yOff) * yScale
			cb := (float64(cbUp[x]) - 8*cOff) * cScale8
			cr := (float64(crUp[x]) - 8*cOff) * cScale8
			o := out[x*4 : x*4+4 : x*4+4]
			o[0] = to8(yy + crR*cr)
			o[1] = to8(yy - cbG*cb - crG*cr)
			o[2] = to8(yy + cbB*cb)
			o[3] = 255
		}
	}
}

func to8(v float64) uint8 {
	v = v*255 + 0.5
	switch {
	case v <= 0:
		return 0
	case v >= 255:
		return 255
	}
	return uint8(v)
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// transform applies irot and imir in file order (IM-5).
func transform(src *image.RGBA, ts []Transform) *image.RGBA {
	for _, t := range ts {
		if t.Mirror >= 0 {
			src = mirror(src, t.Mirror)
		}
		for i := 0; i < t.Rotate; i++ {
			src = rotateCCW(src)
		}
	}
	return src
}

func mirror(src *image.RGBA, axis int) *image.RGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sx, sy := w-1-x, y // vertical axis: left and right swap
			if axis == 1 {
				sx, sy = x, h-1-y // horizontal axis: top and bottom swap
			}
			copy(dst.Pix[y*dst.Stride+x*4:y*dst.Stride+x*4+4], src.Pix[sy*src.Stride+sx*4:])
		}
	}
	return dst
}

// rotateCCW turns the image a quarter turn anticlockwise.
func rotateCCW(src *image.RGBA) *image.RGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, h, w))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			// (x, y) moves to (y, w-1-x)
			d := (w-1-x)*dst.Stride + y*4
			copy(dst.Pix[d:d+4], src.Pix[y*src.Stride+x*4:])
		}
	}
	return dst
}
