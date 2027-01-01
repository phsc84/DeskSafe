package gui

import (
	"github.com/phsc84/desksafe/internal/gui/view"

	"github.com/phsc84/safekit/widget"
	"github.com/phsc84/safekit/win32"
)

func (b *builder) picture(st *stack, gap int32, v view.Picture) {
	p, err := widget.NewPictureView(b.n.w.theme, st.panel.HWND())
	if err != nil {
		b.updates = append(b.updates, func(view.Block) {})
		return
	}
	st.panel.Adopt(p.HWND())
	var show func(view.Picture)
	show = func(v view.Picture) {
		if !win32.IsWindow(p.HWND()) {
			return
		}
		bmp, text := b.n.pics.get(v.Key), ""
		switch {
		case v.Text != "" || v.Key == "":
			bmp, text = nil, v.Text
		case bmp == nil:
			if text = "Loading…"; v.First != "" && b.n.pics.get(v.First).Shown() {
				bmp, text = b.n.pics.get(v.First), ""
			}
			b.n.pics.want([]wanted{{key: v.Key, load: v.Load, ready: func() { show(v) }}}, 1)
		case !bmp.Shown():
			text = "No preview"
		}
		p.Set(bmp, v.Rotate, text, v.Name)
	}
	show(v)
	if v.Height > 0 {
		st.add(gap, 0, cell{hwnd: p.HWND(), fill: true, height: int32(v.Height)})
	} else {
		b.filling(st, gap, p.HWND(), func(int32) int32 { return b.n.w.theme.Scale.Px(200) }, nil)
	}
	b.updates = append(b.updates, func(bl view.Block) { show(bl.(view.Picture)) })
}

// A card is as wide in every window, so that it keeps its size while the window gets wider (DB-1, SF-137).
// Three fit into the window as it opens, and every description fits into two lines.
const (
	cardWidth = 248
	cardGap   = 10
)

func (b *builder) cards(st *stack, gap int32, v view.Cards) {
	sc := b.n.w.theme.Scale
	do := make([]func(), len(v.Cards))
	var hs []win32.HWND
	for i, c := range v.Cards {
		do[i] = c.Do
		h := st.panel.CardButton(widget.Glyph{Code: c.Glyph, Fallback: "▪"}, c.Title, c.Desc, uintptr(b.id(func(code uint16) {
			if code == win32.BN_CLICKED {
				b.n.do(do[i])
			}
		})))
		if i == 0 { // the arrow keys go from card to card of the group
			win32.SetStyle(h, win32.Style(h)|win32.WS_GROUP)
		}
		b.named(c.ID, h)
		b.enable(h, false)
		hs = append(hs, h)
	}
	layout := func(w int32) (cols int, each, high int32) {
		g := sc.Px(cardGap)
		each = min(sc.Px(cardWidth), w)
		return max(int((w+g)/(each+g)), 1), each, sc.Px(widget.CardHeight)
	}
	st.add(gap, 0, cell{fill: true, size: func(w int32) int32 {
		cols, _, high := layout(w)
		rows := int32((len(hs) + cols - 1) / cols)
		return rows*high + max(rows-1, 0)*sc.Px(cardGap)
	}, place: func(r win32.Rect) {
		cols, each, high := layout(r.Width())
		for i, h := range hs {
			x := r.Left + int32(i%cols)*(each+sc.Px(cardGap))
			y := r.Top + int32(i/cols)*(high+sc.Px(cardGap))
			win32.SetWindowPos(h, win32.Rect{Left: x, Top: y, Right: x + each, Bottom: y + high})
		}
	}})
	b.updates = append(b.updates, func(bl view.Block) {
		for i, c := range bl.(view.Cards).Cards {
			do[i] = c.Do
			b.enable(hs[i], false)
		}
	})
}

// buttons adds rows of buttons that share the width.
func (b *builder) buttons(st *stack, gap int32, v view.Buttons) {
	var sets [][]func(view.Button)
	for i, r := range v.Rows {
		if i > 0 {
			gap = 6
			if len(v.Rows[i-1]) == 0 {
				gap = 16
			}
		}
		var cells []cell
		var rs []func(view.Button)
		for _, bt := range r {
			c, set := b.button(st.panel, bt)
			c.auto, c.fill = false, true
			cells, rs = append(cells, c), append(rs, set)
		}
		sets = append(sets, rs)
		if len(r) > 0 {
			st.add(gap, 0, cells...)
		}
	}
	b.updates = append(b.updates, func(bl view.Block) {
		for i, r := range bl.(view.Buttons).Rows {
			for k, bt := range r {
				sets[i][k](bt)
			}
		}
	})
}

const sideWidth = 172

func (b *builder) beside(st *stack, gap int32, v view.Beside) {
	t := b.n.w.theme
	b.updates = append(b.updates, func(view.Block) {})
	main, side := b.n.newStack(st.panel), b.n.newStack(st.panel)
	had := b.fill
	b.blocks(main, v.Main)
	fill := b.fill
	if had != nil {
		fill = nil // it is somewhere else
	}
	b.blocks(side, v.Side)
	wide := int32(v.Width)
	if wide == 0 {
		wide = sideWidth
	}
	widths := func(w int32) (mw, sw int32) {
		sw = min(t.Scale.Px(wide), w/2)
		return w - sw - t.Scale.Px(widget.CardGap), sw
	}
	st.add(gap, 0, cell{fill: true, size: func(w int32) int32 {
		mw, sw := widths(w)
		m, s := main.height(mw), side.height(sw)
		if fill != nil && m < s { // the table is as high as what stands beside it
			fill.extra += s - m
			m = s
		}
		return max(m, s)
	}, place: func(r win32.Rect) {
		mw, sw := widths(r.Width())
		main.place(r.Left, r.Top, mw)
		side.place(r.Right-sw, r.Top, sw)
	}})
}

// box makes a panel with a border.
func (b *builder) box(st *stack, gap int32, v view.Box) {
	b.updates = append(b.updates, func(view.Block) {})
	t := b.n.w.theme
	p, err := widget.NewPanel(t, st.panel.HWND(), 0, widget.PanelStyle{Back: t.Palette.Surface, Outer: st.panel.Back(), Card: true})
	if err != nil {
		b.blocks(st, v.Blocks)
		return
	}
	st.panel.Adopt(p.HWND())
	p.OnCommand, p.OnNotify = b.command, b.notify
	in := b.n.newStack(p)
	pad := t.Scale.Px(widget.CardPadding)
	st.add(gap, 0, cell{hwnd: p.HWND(), fill: true, size: func(w int32) int32 { return in.height(w-2*pad) + 2*pad },
		place: func(r win32.Rect) {
			win32.SetWindowPos(p.HWND(), r)
			in.place(pad, pad, r.Width()-2*pad)
		}})
	b.blocks(in, v.Blocks)
}

func (b *builder) fold(st *stack, gap int32, v view.Fold) {
	e, err := widget.NewExpander(b.n.w.theme, st.panel.HWND(), st.panel.Back(), uintptr(b.id(nil)))
	if err != nil {
		b.updates = append(b.updates, func(view.Block) {})
		return
	}
	st.panel.Adopt(e.HWND())
	now := v
	e.Set(v.Title, v.Open)
	e.OnToggle = func(bool) {
		if now.Toggle != nil {
			b.n.do(now.Toggle)
		}
	}
	b.named(v.ID, e.HWND())
	st.add(gap, 26, cell{hwnd: e.HWND(), fill: true, height: 26})
	b.updates = append(b.updates, func(bl view.Block) {
		v := bl.(view.Fold)
		if v.Title != now.Title || e.Open() != v.Open {
			e.Set(v.Title, v.Open)
		}
		now = v
	})
	if v.Open {
		b.blocks(st, v.Blocks)
	}
}

func (b *builder) progress(st *stack, gap int32, v view.Progress) {
	c, set := b.bar(st.panel, v.Name)
	c.fill, c.dip, c.height = true, 0, 8
	set(v.Value)
	st.add(gap, 0, c)
	b.updates = append(b.updates, func(bl view.Block) { set(bl.(view.Progress).Value) })
}

// bar makes a progress bar and returns its cell and what sets its value, less than 0 while it isn't known.
func (b *builder) bar(p *widget.Panel, name string) (cell, func(float64)) {
	h := p.Progress(name)
	marquee := false
	return cell{hwnd: h, dip: 120, height: 8}, func(v float64) {
		if on := v < 0; on != marquee {
			marquee = on
			style := win32.Style(h) &^ win32.PBS_MARQUEE
			if on {
				style |= win32.PBS_MARQUEE
			}
			win32.SetStyle(h, style)
			win32.SendMessage(h, win32.PBM_SETMARQUEE, map[bool]uintptr{true: 1}[on], 0)
		}
		if v >= 0 {
			win32.SendMessage(h, win32.PBM_SETPOS, uintptr(max(0, min(1000, v*1000))), 0)
		}
	}
}
