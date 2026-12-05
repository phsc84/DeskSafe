package pdf

import (
	"image"
	"image/color"
)

// downscale shrinks img so its longest side is at most maxDim, using an
// area-average (box) filter. No dependencies. Returns img unchanged if it is
// already small enough or maxDim <= 0. Supports *image.Gray and *image.YCbCr
// (what image/jpeg produces for Gray/RGB JPEGs).
func downscale(img image.Image, maxDim int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if maxDim <= 0 || (w <= maxDim && h <= maxDim) {
		return img
	}
	nw, nh := maxDim, max(h*maxDim/w, 1)
	if h > w {
		nw, nh = max(w*maxDim/h, 1), maxDim
	}

	switch src := img.(type) {
	case *image.Gray:
		dst := image.NewGray(image.Rect(0, 0, nw, nh))
		boxFilter(w, h, nw, nh, 1,
			func(x, y int, acc []uint32) {
				acc[0] += uint32(src.Pix[src.PixOffset(b.Min.X+x, b.Min.Y+y)])
			},
			func(x, y int, px []uint32) {
				dst.Pix[dst.PixOffset(x, y)] = uint8(px[0])
			})
		return dst

	case *image.YCbCr:
		dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
		boxFilter(w, h, nw, nh, 3,
			func(x, y int, acc []uint32) {
				X, Y := b.Min.X+x, b.Min.Y+y
				r, g, bl := color.YCbCrToRGB(src.Y[src.YOffset(X, Y)], src.Cb[src.COffset(X, Y)], src.Cr[src.COffset(X, Y)])
				acc[0] += uint32(r)
				acc[1] += uint32(g)
				acc[2] += uint32(bl)
			},
			func(x, y int, px []uint32) {
				i := dst.PixOffset(x, y)
				dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = uint8(px[0]), uint8(px[1]), uint8(px[2]), 0xff
			})
		return dst
	}
	return img
}

// boxFilter averages each destination pixel over its source rectangle.
func boxFilter(w, h, nw, nh, ch int, read func(x, y int, acc []uint32), write func(x, y int, px []uint32)) {
	acc := make([]uint32, ch)
	for dy := range nh {
		y0 := dy * h / nh
		y1 := max((dy+1)*h/nh, y0+1)
		for dx := range nw {
			x0 := dx * w / nw
			x1 := max((dx+1)*w/nw, x0+1)
			clear(acc)
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					read(x, y, acc)
				}
			}
			n := uint32((y1 - y0) * (x1 - x0))
			for c := range acc {
				acc[c] = (acc[c] + n/2) / n
			}
			write(dx, dy, acc)
		}
	}
}
