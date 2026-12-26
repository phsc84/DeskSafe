package gui

import (
	"github.com/phsc84/desksafe/internal/gui/view"

	"github.com/phsc84/safekit/widget"
	"github.com/phsc84/safekit/win32"
)

// Sizes of a drop area in DIPs: its height, its dots and the distance from one dot to the next.
const (
	dropHeight = 140
	dotSize    = 2
	dotStep    = 6
)

// drop makes an area with a dotted border and its texts in the middle (DND-1a).
func (b *builder) drop(st *stack, gap int32, v view.Drop) {
	t := b.n.w.theme
	b.updates = append(b.updates, func(view.Block) {})
	p, err := widget.NewPanel(t, st.panel.HWND(), 0, widget.PanelStyle{Back: st.panel.Back()})
	if err != nil {
		return
	}
	st.panel.Adopt(p.HWND())
	dotted(t, p.HWND())
	in := newStack(t, p)
	for _, c := range []cell{in.text(v.Text, widget.TextStrong, t.Palette.Text), in.text(v.Note, widget.TextBody, t.Palette.TextSecondary)} {
		win32.SetStyle(c.hwnd, win32.Style(c.hwnd)|win32.SS_CENTER)
		in.add(4, 0, c)
	}
	pad := t.Scale.Px(widget.CardPadding)
	st.add(gap, 0, cell{hwnd: p.HWND(), fill: true, size: func(w int32) int32 {
		return max(t.Scale.Px(dropHeight), in.height(w-2*pad)+2*pad)
	}, place: func(r win32.Rect) {
		win32.SetWindowPos(p.HWND(), r)
		w := r.Width() - 2*pad
		in.place(pad, (r.Height()-in.height(w))/2, w)
	}})
}

// dotted draws a dotted border over what the panel h paints itself.
func dotted(t *widget.Theme, h win32.HWND) {
	draw := func(hdc uintptr) {
		for _, r := range dots(win32.ClientRect(h), t.Scale.Px(dotSize), t.Scale.Px(dotStep)) {
			widget.FillRect(hdc, r, t.Palette.TextSecondary)
		}
	}
	win32.Subclass(h, func(h win32.HWND, msg uint32, wparam, _ uintptr, def func() uintptr) uintptr {
		res := def()
		switch msg {
		case win32.WM_PAINT:
			hdc := win32.GetDC(h)
			draw(hdc)
			win32.ReleaseDC(h, hdc)
		case win32.WM_PRINTCLIENT:
			draw(wparam)
		case win32.WM_SIZE: // the border follows the size
			win32.Invalidate(h)
		}
		return res
	})
}

// dots are the dots along the edges of r, about step apart, with one in every corner.
func dots(r win32.Rect, size, step int32) []win32.Rect {
	w, h := r.Width()-size, r.Height()-size
	if w <= 0 || h <= 0 {
		return nil
	}
	var out []win32.Rect
	dot := func(x, y int32) {
		x, y = r.Left+x, r.Top+y
		out = append(out, win32.Rect{Left: x, Top: y, Right: x + size, Bottom: y + size})
	}
	n := max(w/step, 1)
	for i := range n + 1 {
		dot(w*i/n, 0)
		dot(w*i/n, h)
	}
	n = max(h/step, 1)
	for i := int32(1); i < n; i++ {
		dot(0, h*i/n)
		dot(w, h*i/n)
	}
	return out
}
