//go:build windows

package widget

import (
	"image"
	"image/draw"

	"github.com/phsc84/desksafe/internal/gui/win32"

	"golang.org/x/sys/windows"
)

// Bitmap is a picture ready to be drawn, also turned. One without a size stands for a picture that
// can't be shown.
type Bitmap struct {
	w, h   int32
	turned [4]windows.Handle // by 0, 90, 180 and 270 degrees, made when needed
	img    *image.RGBA
}

// NewBitmap takes over img; nil gives a Bitmap without a size.
func NewBitmap(img image.Image) *Bitmap {
	b := &Bitmap{}
	if img == nil {
		return b
	}
	r := img.Bounds()
	rgba, ok := img.(*image.RGBA)
	if !ok || r.Min != (image.Point{}) {
		rgba = image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
		draw.Draw(rgba, rgba.Bounds(), image.White, image.Point{}, draw.Src)
		draw.Draw(rgba, rgba.Bounds(), img, r.Min, draw.Over)
	}
	b.img, b.w, b.h = rgba, int32(r.Dx()), int32(r.Dy())
	return b
}

// Shown tells whether there is a picture.
func (b *Bitmap) Shown() bool { return b != nil && b.w > 0 }

// Size returns its size turned by deg.
func (b *Bitmap) Size(deg int) (w, h int32) {
	if deg%180 != 0 {
		return b.h, b.w
	}
	return b.w, b.h
}

// Free gives the picture back.
func (b *Bitmap) Free() {
	for i, h := range b.turned {
		if h != 0 {
			win32.DeleteObject(h)
			b.turned[i] = 0
		}
	}
	b.img, b.w, b.h = nil, 0, 0
}

// Draw draws it into to, turned clockwise by deg.
func (b *Bitmap) Draw(hdc uintptr, to win32.Rect, deg int) {
	q := (deg/90%4 + 4) % 4
	if b.turned[q] == 0 && b.img != nil {
		b.turned[q], _, _ = win32.NewBitmap(turn(b.img, q))
	}
	w, h := b.Size(deg)
	if b.turned[q] != 0 {
		win32.DrawBitmap(hdc, b.turned[q], to, win32.Rect{Right: w, Bottom: h})
	}
}

// turn turns img clockwise by q quarters.
func turn(img *image.RGBA, q int) *image.RGBA {
	if q == 0 {
		return img
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	size := image.Rect(0, 0, w, h)
	if q%2 == 1 {
		size = image.Rect(0, 0, h, w)
	}
	out := image.NewRGBA(size)
	for y := range h {
		for x := range w {
			tx, ty := h-1-y, x
			switch q {
			case 2:
				tx, ty = w-1-x, h-1-y
			case 3:
				tx, ty = y, w-1-x
			}
			copy(out.Pix[ty*out.Stride+tx*4:], img.Pix[y*img.Stride+x*4:y*img.Stride+x*4+4])
		}
	}
	return out
}

// Fit returns the largest place with the proportions w to h in the middle of r.
func Fit(r win32.Rect, w, h int32) win32.Rect {
	if w <= 0 || h <= 0 || r.Width() <= 0 || r.Height() <= 0 {
		return win32.Rect{Left: r.Left, Top: r.Top, Right: r.Left, Bottom: r.Top}
	}
	fw, fh := r.Width(), int32(int64(r.Width())*int64(h)/int64(w))
	if fh > r.Height() {
		fw, fh = int32(int64(r.Height())*int64(w)/int64(h)), r.Height()
	}
	fw, fh = max(fw, 1), max(fh, 1)
	x, y := r.Left+(r.Width()-fw)/2, r.Top+(r.Height()-fh)/2
	return win32.Rect{Left: x, Top: y, Right: x + fw, Bottom: y + fh}
}
