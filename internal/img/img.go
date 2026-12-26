// Package img reads, transforms and writes pictures for the image tools
// (docs/SPEC-images.md): HEIC from the iPhone (internal/heif), WebP, JPEG,
// PNG, GIF, BMP and TIFF in; JPEG and PNG out, with orientation applied
// and metadata carried over.
package img

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
	"golang.org/x/image/webp"

	"github.com/phsc84/desksafe/internal/heif"
	"github.com/phsc84/desksafe/third_party/libde265"
)

const (
	// MaxPixels refuses larger pictures before decoding (IM-9).
	MaxPixels = 100_000_000
	// maxFile is the largest file read into memory.
	maxFile = 512 << 20
)

// Format names as shown on the page.
const (
	HEIC = "HEIC"
	JPEG = "JPEG"
	PNG  = "PNG"
	WebP = "WebP"
	GIF  = "GIF"
	BMP  = "BMP"
	TIFF = "TIFF"
)

// decoder decodes HEVC tiles; shared by every HEIC file (IPERF-3).
var decoder = heif.NewDecoder(libde265.Wasm)

// Detect names the format from the first bytes (IM-1); "" if unknown.
func Detect(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return JPEG
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return PNG
	case bytes.HasPrefix(b, []byte("GIF8")):
		return GIF
	case bytes.HasPrefix(b, []byte("BM")):
		return BMP
	case bytes.HasPrefix(b, []byte("II*\x00")), bytes.HasPrefix(b, []byte("MM\x00*")):
		return TIFF
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return WebP
	case heif.IsHEIF(b):
		return HEIC
	}
	return ""
}

// Info is what the list shows before processing (IU-2).
type Info struct {
	Format        string
	Width, Height int // as displayed, after orientation
}

// ErrUnknownFormat says that the file is not a picture DeskSafe reads.
var ErrUnknownFormat = errors.New("Not a supported picture (HEIC, WebP, JPEG, PNG, GIF, BMP, TIFF)")

func tooLarge(w, h int) error {
	return fmt.Errorf("Too large: %d MP, limit %d MP", (int64(w)*int64(h)+500_000)/1_000_000, MaxPixels/1_000_000)
}

func readFile(path string) ([]byte, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if fi.Size() > maxFile {
		return nil, fmt.Errorf("file too large: %d MB", fi.Size()>>20)
	}
	return os.ReadFile(path)
}

// Inspect reads format and size without decoding pixels.
func Inspect(path string) (Info, error) {
	b, err := readFile(path)
	if err != nil {
		return Info{}, err
	}
	f := Detect(b)
	switch f {
	case "":
		return Info{}, ErrUnknownFormat
	case HEIC:
		im, err := heif.Parse(b)
		if err != nil {
			return Info{Format: f}, err
		}
		w, h := im.DisplaySize()
		return Info{Format: f, Width: w, Height: h}, nil
	}
	cfg, err := decodeConfig(f, b)
	if err != nil {
		return Info{Format: f}, err
	}
	w, h := cfg.Width, cfg.Height
	if o := orientationOf(f, b); o >= 5 {
		w, h = h, w
	}
	return Info{Format: f, Width: w, Height: h}, nil
}

func decodeConfig(f string, b []byte) (image.Config, error) {
	r := bytes.NewReader(b)
	switch f {
	case JPEG:
		return jpeg.DecodeConfig(r)
	case PNG:
		return png.DecodeConfig(r)
	case GIF:
		return gif.DecodeConfig(r)
	case BMP:
		return bmp.DecodeConfig(r)
	case TIFF:
		if tiffReversed(b) {
			return image.Config{}, errReversed
		}
		return tiff.DecodeConfig(r)
	case WebP:
		return webp.DecodeConfig(r)
	}
	return image.Config{}, ErrUnknownFormat
}

// decode reads the pixels of any format but HEIC; of an animated GIF, those of the first frame.
func decode(f string, b []byte) (image.Image, error) {
	r := bytes.NewReader(b)
	switch f {
	case JPEG:
		return jpeg.Decode(r)
	case PNG:
		return png.Decode(r)
	case GIF:
		return firstFrame(b)
	case BMP:
		im, err := bmp.Decode(r)
		if n, ok := im.(*image.NRGBA); ok {
			showUnused(n)
		}
		return im, err
	case TIFF:
		return tiff.Decode(r)
	case WebP:
		return decodeWebP(b)
	}
	return nil, ErrUnknownFormat
}

// firstFrame decodes the first frame of a GIF at its place. It can be smaller than the picture, which is
// transparent around it; the decoder returns the frame alone (SF-59).
func firstFrame(b []byte) (image.Image, error) {
	cfg, err := gif.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	frame, err := gif.Decode(bytes.NewReader(b))
	whole := image.Rect(0, 0, cfg.Width, cfg.Height)
	if err != nil || frame.Bounds() == whole {
		return frame, err
	}
	out := image.NewNRGBA(whole)
	draw.Draw(out, frame.Bounds(), frame, frame.Bounds().Min, draw.Src)
	return out, nil
}

// showUnused makes a picture opaque that would be invisible as a whole: many programs write zeros where a BMP
// can have transparency and mean nothing by it. Browsers do the same (SF-57).
func showUnused(n *image.NRGBA) {
	for i := 3; i < len(n.Pix); i += 4 {
		if n.Pix[i] != 0 {
			return
		}
	}
	for i := 3; i < len(n.Pix); i += 4 {
		n.Pix[i] = 0xFF
	}
}

// orientationOf is the EXIF orientation of every format but HEIC (IM-5). WebP and PNG have one, too, when a
// program converted a photo without turning it, and browsers follow it (SF-26).
func orientationOf(f string, b []byte) int {
	switch f {
	case JPEG:
		return jpegMeta(b).Exif.Orientation()
	case PNG:
		return pngMeta(b).Exif.Orientation()
	case WebP:
		return webpMeta(b).Exif.Orientation()
	case TIFF:
		return Exif(b).Orientation()
	}
	return 1
}

// Picture is a decoded picture, upright, with its metadata.
type Picture struct {
	Image  *image.NRGBA
	Format string
	Meta   Meta
	Opaque bool
	// Losses names what the file has but the picture doesn't, so an output
	// can't have it either (SPEC-folders FC-5).
	Losses []string
}

// Load decodes a picture and applies its orientation (IM-5). Metadata is
// read as IM-7 lists it; GIF, BMP and TIFF carry none over but the
// resolution, and TIFF its colour profile.
func Load(ctx context.Context, path string) (*Picture, error) {
	b, err := readFile(path)
	if err != nil {
		return nil, err
	}
	f := Detect(b)
	if f == "" {
		return nil, ErrUnknownFormat
	}
	p := &Picture{Format: f}

	if f == HEIC {
		im, err := heif.Parse(b)
		if err != nil {
			return nil, err
		}
		if int64(im.Width)*int64(im.Height) > MaxPixels {
			return nil, tooLarge(im.Width, im.Height)
		}
		rgba, err := decoder.Decode(ctx, im)
		if err != nil {
			return nil, err
		}
		p.Image = &image.NRGBA{Pix: rgba.Pix, Stride: rgba.Stride, Rect: rgba.Rect} // opaque: same bytes
		p.Opaque = true
		p.Meta = Meta{ICC: im.ICC, Exif: im.Exif, XMP: im.XMP}
		p.Losses = lossesOfHEIC(b, im)
		return p, nil
	}

	cfg, err := decodeConfig(f, b)
	if err != nil {
		return nil, err
	}
	p.Losses = losses(f, b)
	if int64(cfg.Width)*int64(cfg.Height) > MaxPixels { // IM-9, before decoding
		return nil, tooLarge(cfg.Width, cfg.Height)
	}
	switch f {
	case JPEG:
		p.Meta = jpegMeta(b)
	case PNG:
		p.Meta = pngMeta(b)
	case WebP:
		p.Meta = webpMeta(b)
	case BMP:
		p.Meta.Resolution = bmpResolution(b)
	case TIFF:
		p.Meta = Meta{ICC: tiffProfile(b), Resolution: tiffResolution(b)}
	}
	p.Meta.Resolution = p.Meta.Resolution.turned(orientationOf(f, b))
	src, err := decode(f, b)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.Image = toNRGBA(src)
	p.Opaque = isOpaque(src)
	p.Image = orient(p.Image, orientationOf(f, b))
	return p, nil
}

func toNRGBA(src image.Image) *image.NRGBA {
	if n, ok := src.(*image.NRGBA); ok && n.Rect.Min == (image.Point{}) {
		return n
	}
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Rect, src, b.Min, draw.Src)
	return dst
}

func isOpaque(src image.Image) bool {
	if o, ok := src.(interface{ Opaque() bool }); ok {
		return o.Opaque()
	}
	return false
}

// orient turns an image upright according to an EXIF orientation (IM-5).
func orient(src *image.NRGBA, o int) *image.NRGBA {
	if o <= 1 || o > 8 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch o {
			case 2: // mirrored horizontally
				dx, dy = w-1-x, y
			case 3: // rotated 180°
				dx, dy = w-1-x, h-1-y
			case 4: // mirrored vertically
				dx, dy = x, h-1-y
			case 5: // transposed
				dx, dy = y, x
			case 6: // needs 90° clockwise
				dx, dy = h-1-y, x
			case 7: // transversed
				dx, dy = h-1-y, w-1-x
			case 8: // needs 90° anticlockwise
				dx, dy = y, w-1-x
			}
			copy(dst.Pix[dy*dst.Stride+dx*4:dy*dst.Stride+dx*4+4], src.Pix[y*src.Stride+x*4:])
		}
	}
	return dst
}

// flatten puts a picture with transparency onto white (IM-8).
func flatten(src *image.NRGBA) *image.NRGBA {
	dst := image.NewNRGBA(src.Rect)
	draw.Draw(dst, dst.Rect, image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(dst, dst.Rect, src, image.Point{}, draw.Over)
	return dst
}
