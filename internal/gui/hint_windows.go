package gui

import (
	"time"

	"github.com/phsc84/desksafe/internal/gui/view"

	"github.com/phsc84/safekit/widget"
	"github.com/phsc84/safekit/win32"
)

const hintAfter = 400 * time.Millisecond

// hint is a small panel with names and values in columns, below a control while the mouse rests on it. A
// tooltip of Windows has no columns and goes after some seconds.
type hint struct {
	over  win32.HWND // the control the mouse is on
	panel *widget.Panel
}

// point follows the mouse: m is a message of any control.
func (n *native) point(m *win32.Msg) {
	switch facts := n.hints[m.Hwnd]; {
	case m.Message == win32.WM_MOUSEMOVE && facts != nil:
		if n.hint.over != m.Hwnd {
			n.rest(m.Hwnd, facts)
		}
	case m.Message != win32.WM_MOUSELEAVE || m.Hwnd == n.hint.over:
		n.hideHint()
	}
}

// rest is called when the mouse comes to h.
func (n *native) rest(h win32.HWND, facts func() []view.Fact) {
	n.hideHint()
	n.hint.over = h
	time.AfterFunc(hintAfter, func() {
		n.w.post(func() {
			if l := facts(); n.hint.over == h && n.hint.panel == nil && len(l) > 0 {
				n.showHint(h, l)
			}
		})
	})
}

func (n *native) hideHint() {
	p := n.hint.panel
	n.hint = hint{}
	if p != nil {
		p.Destroy()
	}
}

func (n *native) showHint(h win32.HWND, facts []view.Fact) {
	t := n.w.theme
	pal, px := t.Palette, t.Scale.Px
	p, err := widget.NewPanel(t, n.w.hwnd, 0, widget.PanelStyle{Back: pal.Surface, Outer: pal.Surface, Card: true})
	if err != nil {
		return
	}
	n.hint.panel = p
	names, texts := int32(0), int32(0)
	for _, f := range facts {
		a, _ := t.Fonts.Measure(f.Name, widget.TextBody)
		b, _ := t.Fonts.Measure(f.Text, widget.TextBody)
		names, texts = max(names, a), max(texts, b)
	}
	const between = 20
	st := newStack(t, p)
	for i, f := range facts {
		name := cell{hwnd: p.Label(f.Name, widget.TextBody, pal.TextSecondary), dip: t.Scale.Dip(names) + between - cellGap, height: lineHeight - 2}
		st.add(int32(min(i, 1)*4), lineHeight, name, cell{hwnd: p.Label(f.Text, widget.TextBody, pal.Text), fill: true, height: lineHeight - 2})
	}
	pad := px(12)
	inner := names + px(between) + texts + px(4)
	wide, high := inner+2*pad, st.height(inner)+2*pad
	at, room := win32.WindowRect(h), win32.ClientRect(n.w.hwnd)
	c := win32.ScreenToClient(n.w.hwnd, win32.Point{X: at.Left, Y: at.Bottom})
	x, y := max(min(c.X, room.Right-wide-px(8)), 0), c.Y+px(4)
	win32.SetStyle(p.HWND(), win32.Style(p.HWND())|win32.WS_CLIPSIBLINGS)
	win32.SetWindowPos(p.HWND(), win32.Rect{Left: x, Top: y, Right: x + wide, Bottom: y + high})
	st.place(pad, pad, inner)
	win32.BringToTop(p.HWND())
	win32.RedrawAll(p.HWND())
}
