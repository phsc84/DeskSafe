//go:build windows

package widget

import "github.com/phsc84/desksafe/internal/gui/win32"

// PictureView shows one picture, or a text in its place.
type PictureView struct {
	theme *Theme
	hwnd  win32.HWND
	bmp   *Bitmap
	deg   int
	text  string
}

// NewPictureView creates the control on parent.
func NewPictureView(t *Theme, parent win32.HWND) (*PictureView, error) {
	v := &PictureView{theme: t}
	h, err := create(v, classPicture, parent, 0, 0, 0)
	if err != nil {
		return nil, err
	}
	v.hwnd = h
	return v, nil
}

// HWND returns its window.
func (v *PictureView) HWND() win32.HWND { return v.hwnd }

// Set shows bmp turned by deg, or text if it is nil. The Bitmap stays the caller's.
func (v *PictureView) Set(bmp *Bitmap, deg int, text, name string) {
	v.bmp, v.deg, v.text = bmp, deg, text
	if text != "" {
		name += ": " + text
	}
	win32.SetAccessibleName(v.hwnd, name)
	win32.Invalidate(v.hwnd)
}

func (v *PictureView) paint(hdc uintptr, r win32.Rect) {
	pal, sc := v.theme.Palette, v.theme.Scale
	fill(hdc, r, pal.SurfaceAlt)
	edge(hdc, r, pal.Lines, 1)
	p := sc.Px(4)
	in := win32.Rect{Left: r.Left + p, Top: r.Top + p, Right: r.Right - p, Bottom: r.Bottom - p}
	if v.bmp.Shown() {
		w, h := v.bmp.Size(v.deg)
		v.bmp.Draw(hdc, Fit(in, w, h), v.deg)
		return
	}
	in.Top += max((in.Height()-v.theme.Fonts.MeasureWrapped(v.text, TextBody, in.Width()))/2, 0)
	text(hdc, v.theme, v.text, in, TextBody, pal.TextSecondary, win32.DT_CENTER|win32.DT_WORDBREAK|win32.DT_NOPREFIX)
}

func (v *PictureView) message(win32.HWND, uint32, uintptr, uintptr) (uintptr, bool) { return 0, false }
