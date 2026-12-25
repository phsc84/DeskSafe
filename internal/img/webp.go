package img

import (
	"bytes"
	"image"

	"golang.org/x/image/webp"
)

// decodeWebP decodes a WebP. Its lossy kind stores brightness from 16 to 235 and colour from 16 to 240 (RFC 6386,
// section 9.2; ITU-R BT.601). The decoder returns these numbers as if they were those of a JPEG, from 0 to 255, so
// black would be grey and every colour pale (SF-68).
func decodeWebP(b []byte) (image.Image, error) {
	im, err := webp.Decode(bytes.NewReader(b))
	switch im := im.(type) {
	case *image.YCbCr:
		return fromVideoRange(im, nil), err
	case *image.NYCbCrA:
		return fromVideoRange(&im.YCbCr, func(x, y int) uint8 { return im.A[im.AOffset(x, y)] }), err
	}
	return im, err
}

// fromVideoRange converts the numbers of a lossy WebP as libwebp does. alpha is nil for an opaque picture.
func fromVideoRange(src *image.YCbCr, alpha func(x, y int) uint8) *image.NRGBA {
	r := src.Rect
	dst := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := r.Min.Y; y < r.Max.Y; y++ {
		out := dst.Pix[(y-r.Min.Y)*dst.Stride:]
		for x := r.Min.X; x < r.Max.X; x++ {
			c := src.COffset(x, y)
			light, cb, cr := int(src.Y[src.YOffset(x, y)])*19077>>8, int(src.Cb[c]), int(src.Cr[c])
			i := (x - r.Min.X) * 4
			out[i] = clip(light + cr*26149>>8 - 14234)
			out[i+1] = clip(light - cb*6419>>8 - cr*13320>>8 + 8708)
			out[i+2] = clip(light + cb*33050>>8 - 17685)
			out[i+3] = 0xFF
			if alpha != nil {
				out[i+3] = alpha(x, y)
			}
		}
	}
	return dst
}

// clip makes a value with 6 binary places one of a pixel.
func clip(v int) uint8 { return uint8(min(max(v>>6, 0), 255)) }
