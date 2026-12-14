package img

import (
	"bytes"
	"context"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	"golang.org/x/image/tiff"
	"golang.org/x/image/webp"

	"github.com/phsc84/desksafe/internal/heif"
)

// minThumb is the smallest longer side at which a HEIC file's own thumbnail
// is used (SPEC-preview PI-3).
const minThumb = 256

// Thumbnail returns a picture upright, scaled down so that its longer side
// is at most side pixels (never up), on white where it is transparent
// (docs/SPEC-preview.md section 5). With small, a HEIC file's own thumbnail
// may be used, which is much faster than decoding the picture.
func Thumbnail(ctx context.Context, path string, side int, small bool) (*image.RGBA, error) {
	b, err := readFile(path)
	if err != nil {
		return nil, err
	}
	f := Detect(b)
	switch f {
	case "":
		return nil, ErrUnknownFormat
	case HEIC:
		im, err := heif.Parse(b)
		if err != nil {
			return nil, err
		}
		if small && im.Thumb != nil && max(im.Thumb.Width, im.Thumb.Height) >= minThumb {
			if t, err := decoder.Decode(ctx, im.Thumb); err == nil {
				return shrink(t, side), nil
			}
		}
		if int64(im.Width)*int64(im.Height) > MaxPixels {
			return nil, tooLarge(im.Width, im.Height)
		}
		p, err := decoder.Decode(ctx, im)
		if err != nil {
			return nil, err
		}
		return shrink(p, side), nil
	}

	cfg, err := decodeConfig(f, b)
	if err != nil {
		return nil, err
	}
	if int64(cfg.Width)*int64(cfg.Height) > MaxPixels { // IM-9
		return nil, tooLarge(cfg.Width, cfg.Height)
	}
	var src image.Image
	r := bytes.NewReader(b)
	switch f {
	case JPEG:
		src, err = jpeg.Decode(r)
	case PNG:
		src, err = png.Decode(r)
	case GIF:
		src, err = gif.Decode(r)
	case BMP:
		src, err = bmp.Decode(r)
	case TIFF:
		src, err = tiff.Decode(r)
	case WebP:
		src, err = webp.Decode(r)
	}
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Scaling first keeps the turning cheap: it moves few pixels.
	t := shrink(src, side)
	if o := orientationOf(f, b); o > 1 {
		n := orient(&image.NRGBA{Pix: t.Pix, Stride: t.Stride, Rect: t.Rect}, o) // opaque: same bytes
		t = &image.RGBA{Pix: n.Pix, Stride: n.Stride, Rect: n.Rect}
	}
	return t, nil
}

// shrink scales a picture onto white so that its longer side is at most
// side pixels.
func shrink(src image.Image, side int) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if long := max(w, h); long > side {
		w, h = max(1, (w*side+long/2)/long), max(1, (h*side+long/2)/long)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Rect, image.White, image.Point{}, draw.Src)
	if w == b.Dx() && h == b.Dy() {
		draw.Draw(dst, dst.Rect, src, b.Min, draw.Over)
		return dst
	}
	// Catmull-Rom straight from 12 megapixels takes over half a second.
	// Averaging blocks of pixels first, down to at least twice the size,
	// takes a few milliseconds and looks the same.
	if k := min(b.Dx()/w, b.Dy()/h) / 2; k > 1 {
		src = reduce(src, k)
	}
	draw.CatmullRom.Scale(dst, dst.Rect, src, src.Bounds(), draw.Over, nil)
	return dst
}

// reduce averages blocks of k×k pixels. What is left over at the right and
// bottom edges, less than a block, is dropped.
func reduce(src image.Image, k int) image.Image {
	b := src.Bounds()
	w, h := b.Dx()/k, b.Dy()/k
	if y, ok := src.(*image.YCbCr); ok {
		out := image.NewYCbCr(image.Rect(0, 0, w, h), image.YCbCrSubsampleRatio444)
		sx, sy := 1, 1 // chroma subsampling
		switch y.SubsampleRatio {
		case image.YCbCrSubsampleRatio420:
			sx, sy = 2, 2
		case image.YCbCrSubsampleRatio422:
			sx = 2
		case image.YCbCrSubsampleRatio440:
			sy = 2
		case image.YCbCrSubsampleRatio411:
			sx = 4
		case image.YCbCrSubsampleRatio410:
			sx, sy = 4, 2
		}
		plane := func(dst, pix []byte, stride, sx, sy int) {
			for oy := range h {
				y0, y1 := oy*k/sy, max((oy+1)*k/sy, oy*k/sy+1)
				for ox := range w {
					x0, x1 := ox*k/sx, max((ox+1)*k/sx, ox*k/sx+1)
					sum := 0
					for yy := y0; yy < y1; yy++ {
						for _, v := range pix[yy*stride+x0 : yy*stride+x1] {
							sum += int(v)
						}
					}
					n := (y1 - y0) * (x1 - x0)
					dst[oy*out.YStride+ox] = byte((sum + n/2) / n)
				}
			}
		}
		plane(out.Y, y.Y[y.YOffset(b.Min.X, b.Min.Y):], y.YStride, 1, 1)
		plane(out.Cb, y.Cb[y.COffset(b.Min.X, b.Min.Y):], y.CStride, sx, sy)
		plane(out.Cr, y.Cr[y.COffset(b.Min.X, b.Min.Y):], y.CStride, sx, sy)
		return out
	}
	var pix []byte
	var stride int
	if m, ok := src.(*image.RGBA); ok { // HEIC
		pix, stride = m.Pix[m.PixOffset(b.Min.X, b.Min.Y):], m.Stride
	} else { // premultiplied, so transparent pixels don't bleed their colour
		m := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(m, m.Rect, src, b.Min, draw.Src)
		pix, stride = m.Pix, m.Stride
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for oy := range h {
		for ox := range w {
			var sum [4]int
			for yy := oy * k; yy < (oy+1)*k; yy++ {
				row := pix[yy*stride+ox*k*4 : yy*stride+(ox+1)*k*4]
				for i := 0; i+3 < len(row); i += 4 {
					sum[0] += int(row[i])
					sum[1] += int(row[i+1])
					sum[2] += int(row[i+2])
					sum[3] += int(row[i+3])
				}
			}
			o := out.Pix[oy*out.Stride+ox*4:]
			for c := range sum {
				o[c] = byte((sum[c] + k*k/2) / (k * k))
			}
		}
	}
	return out
}
