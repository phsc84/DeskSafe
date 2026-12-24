package gui

import (
	"fmt"
	"strings"

	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/gui/widget"
	"github.com/phsc84/desksafe/internal/gui/win32"
)

// builder makes the controls of a list of blocks. A page with the same signature is changed in place
// by its updates, so the focus, the caret and the selection stay (AR-3a).
type builder struct {
	n       *native
	always  bool // its controls work while the page is busy: the result line
	fns     map[uint16]func(code uint16)
	next    uint16
	updates []func(view.Block)
	focus   map[string]win32.HWND // ID → control
	keys    map[win32.HWND]string
	fields  map[win32.HWND]*input
	grids   map[win32.HWND]*grid
	tiles   []*tiles
	fill    *filler
}

// filler is the part of the page that gets the room the others leave.
type filler struct{ extra int32 }

func newBuilder(n *native, first uint16) *builder {
	return &builder{n: n, next: first, fns: map[uint16]func(uint16){}, focus: map[string]win32.HWND{}, keys: map[win32.HWND]string{},
		fields: map[win32.HWND]*input{}, grids: map[win32.HWND]*grid{}}
}

// id returns a new control ID whose commands f gets.
func (b *builder) id(f func(code uint16)) uint16 {
	b.next++
	b.fns[b.next] = f
	return b.next
}

func (b *builder) command(id, code uint16) {
	if f := b.fns[id]; f != nil {
		f(code)
	}
}

func (b *builder) notify(hdr *win32.NMHdr) uintptr {
	if g := b.grids[hdr.HwndFrom]; g != nil {
		return g.notify(hdr)
	}
	return 0
}

func (b *builder) named(id string, h win32.HWND) {
	b.focus[id] = h
	b.keys[h] = id
}

// enable enables a control unless it is disabled or the page is busy.
func (b *builder) enable(h win32.HWND, disabled bool) {
	if on := !disabled && (b.always || !b.n.cur.Busy); on != win32.IsEnabled(h) {
		win32.Enable(h, on)
	}
}

// signature tells whether two pages have the same controls.
func signature(blocks []view.Block) string {
	var s strings.Builder
	item := func(it view.Item) {
		switch it := it.(type) {
		case view.Button:
			fmt.Fprintf(&s, "b%s,%t,%t;", it.ID, it.Link, it.Primary)
		case view.Label:
			fmt.Fprintf(&s, "l%s,%t,%t;", it.ID, it.Fill, it.Strong)
		case view.Space:
			s.WriteString("_;")
		case view.Field:
			fmt.Fprintf(&s, "f%s,%d;", it.ID, it.Kind)
			if it.Kind == view.Radio {
				for _, o := range it.Options {
					s.WriteString(o.Value + ",")
				}
			}
		}
	}
	var walk func(blocks []view.Block)
	walk = func(blocks []view.Block) {
		for _, b := range blocks {
			fmt.Fprintf(&s, "%T:", b)
			switch b := b.(type) {
			case view.Text:
				fmt.Fprint(&s, b.ID, b.Tone, b.Style)
			case view.Row:
				s.WriteString(b.ID)
				for _, it := range b.Items {
					item(it)
				}
			case view.Form:
				s.WriteString(b.ID)
				for _, l := range b.Lines {
					s.WriteString("|" + l.Label)
					for _, it := range l.Items {
						item(it)
					}
				}
			case view.Facts:
				s.WriteString(b.ID)
				for _, f := range b.Items {
					fmt.Fprintf(&s, "|%q%t", f.Name, f.Mono)
					for _, x := range f.Buttons {
						item(x)
					}
				}
			case view.Table:
				fmt.Fprint(&s, b.ID, len(b.Columns), b.Single)
			case view.Tiles:
				s.WriteString(b.ID)
			case view.Picture:
				fmt.Fprint(&s, b.ID, b.Height)
			case view.Cards:
				s.WriteString(b.ID)
				for _, c := range b.Cards {
					s.WriteString(c.ID + ",")
				}
			case view.Buttons:
				for _, r := range b.Rows {
					s.WriteString("|")
					for _, x := range r {
						item(x)
					}
				}
			case view.Beside:
				fmt.Fprint(&s, b.Width, "{")
				walk(b.Main)
				s.WriteString("|")
				walk(b.Side)
				s.WriteString("}")
			case view.Box:
				s.WriteString(b.ID + "{")
				walk(b.Blocks)
				s.WriteString("}")
			case view.Fold:
				fmt.Fprint(&s, b.ID, b.Open, "{")
				if b.Open {
					walk(b.Blocks)
				}
				s.WriteString("}")
			case view.Progress:
				s.WriteString(b.ID)
			}
			s.WriteString(";")
		}
	}
	walk(blocks)
	return s.String()
}

// update gives the controls the values of blocks, which have the same signature.
func (b *builder) update(blocks []view.Block) {
	i := 0
	view.Walk(blocks, func(bl view.Block) {
		if i < len(b.updates) {
			b.updates[i](bl)
		}
		i++
	})
}

const blockGap = 10

// blocks adds the controls of the blocks to st. Every block adds exactly one update, in the order of
// view.Walk.
func (b *builder) blocks(st *stack, list []view.Block) {
	for i, bl := range list {
		gap := int32(blockGap)
		if i == 0 {
			gap = 0
		}
		switch bl := bl.(type) {
		case view.Text:
			b.text(st, gap, bl)
		case view.Row:
			b.row(st, gap, bl)
		case view.Form:
			b.form(st, gap, bl)
		case view.Facts:
			b.facts(st, gap, bl)
		case view.Table:
			b.table(st, gap, bl)
		case view.Tiles:
			b.tile(st, gap, bl)
		case view.Picture:
			b.picture(st, gap, bl)
		case view.Cards:
			b.cards(st, gap, bl)
		case view.Beside:
			b.beside(st, gap, bl)
		case view.Buttons:
			b.buttons(st, gap, bl)
		case view.Box:
			b.box(st, gap, bl)
		case view.Fold:
			b.fold(st, gap, bl)
		case view.Progress:
			b.progress(st, gap, bl)
		}
	}
}

func textStyle(s view.Style) widget.TextStyle {
	return map[view.Style]widget.TextStyle{view.Small: widget.TextSmall, view.Strong: widget.TextStrong, view.Title: widget.TextTitle, view.Mono: widget.TextMono}[s]
}

// toneGlyph is the sign of a tone with the word screen readers say.
func toneGlyph(p widget.Palette, t view.Tone) (widget.Glyph, widget.Color, string) {
	switch t {
	case view.OK:
		return widget.GlyphCheck, p.Success, "Done"
	case view.Warning:
		return widget.GlyphWarning, p.Warning, "Warning"
	case view.Problem:
		return widget.GlyphError, p.Error, "Problem"
	}
	return widget.GlyphInfo, p.AccentText, "Note"
}

func setText(h win32.HWND, text string) {
	if win32.Text(h) != text {
		win32.SetText(h, text)
	}
}

func (b *builder) text(st *stack, gap int32, v view.Text) {
	pal := b.n.w.theme.Palette
	c := st.text(v.Text, textStyle(v.Style), toneColor(pal, view.None, v.Quiet))
	var r *row
	if v.Tone == view.None {
		r = st.add(gap, 0, c)
	} else {
		g, color, name := toneGlyph(pal, v.Tone)
		i, _ := st.icon(g, color, name)
		r = st.add(gap, lineHeight, i, c)
	}
	st.show(r, v.Text != "")
	b.updates = append(b.updates, func(bl view.Block) {
		text := bl.(view.Text).Text
		setText(c.hwnd, text)
		st.show(r, text != "")
	})
}

// button makes a button and returns its cell and how to change it.
func (b *builder) button(p *widget.Panel, v view.Button) (cell, func(view.Button)) {
	now := v
	id := uintptr(b.id(func(code uint16) {
		if code == win32.BN_CLICKED && now.Do != nil {
			b.n.do(now.Do)
		}
	}))
	c := cell{auto: true, style: widget.TextBody, pad: 28, height: widget.ButtonHeight}
	switch {
	case v.Link:
		c.hwnd, c.pad, c.height = p.LinkButton(v.Text, id), 2*widget.LinkPadding+2, lineHeight
	case v.Primary:
		c.hwnd = p.PrimaryButton(v.Text, id)
	default:
		c.hwnd = p.Button(v.Text, id)
	}
	win32.SetStyle(c.hwnd, win32.Style(c.hwnd)|win32.WS_GROUP)
	b.named(v.ID, c.hwnd)
	name := ""
	set := func(v view.Button) {
		now = v
		setText(c.hwnd, v.Text)
		if v.Name != name {
			name = v.Name
			win32.SetAccessibleName(c.hwnd, name)
		}
		b.enable(c.hwnd, v.Disabled)
		p.Tip(c.hwnd, v.Tip)
	}
	set(v)
	return c, set
}

// items makes the cells of items and returns how to change them.
func (b *builder) items(st *stack, items []view.Item) ([]cell, func([]view.Item)) {
	pal := b.n.w.theme.Palette
	var cells []cell
	var sets []func(view.Item)
	label := false // the one before is a label: the next stays beside it
	for _, it := range items {
		stay := label
		label = false
		switch it := it.(type) {
		case view.Space:
			cells = append(cells, cell{space: true})
			sets = append(sets, func(view.Item) {})
		case view.Label:
			style := widget.TextBody
			if it.Strong {
				style = widget.TextStrong
			}
			h := st.panel.AccessLabel(it.Text, style, toneColor(pal, it.Tone, it.Quiet))
			c := cell{hwnd: h, auto: !it.Fill, fill: it.Fill, pad: 2, style: style, height: lineHeight - 2}
			tone, quiet := it.Tone, it.Quiet
			set := func(v view.Item) {
				l := v.(view.Label)
				setText(h, l.Text)
				st.panel.Tip(h, l.Tip)
				if l.Tone != tone || l.Quiet != quiet {
					tone, quiet = l.Tone, l.Quiet
					st.panel.SetColor(h, toneColor(pal, tone, quiet))
				}
			}
			set(it)
			cells, sets, label = append(cells, c), append(sets, set), !it.Fill
		case view.Button:
			c, set := b.button(st.panel, it)
			c.stay = stay
			cells = append(cells, c)
			sets = append(sets, func(v view.Item) { set(v.(view.Button)) })
		case view.Field:
			cs, set := b.field(st.panel, it)
			cs[0].stay = stay
			cells = append(cells, cs...)
			sets = append(sets, func(v view.Item) { set(v.(view.Field)) })
		}
	}
	return cells, func(items []view.Item) {
		for i, it := range items {
			sets[i](it)
		}
	}
}

func (b *builder) row(st *stack, gap int32, v view.Row) {
	cells, set := b.items(st, v.Items)
	st.add(gap, lineHeight, cells...).wraps = true
	b.updates = append(b.updates, func(bl view.Block) { set(bl.(view.Row).Items) })
}

const formLabel = 96

// form adds lines with a label in front and room for a note below each.
func (b *builder) form(st *stack, gap int32, v view.Form) {
	pal, t := b.n.w.theme.Palette, b.n.w.theme
	wide := int32(v.Label)
	if wide == 0 {
		wide = formLabel
	}
	type parts struct {
		set  func([]view.Item)
		note func(view.Line)
	}
	var all []parts
	for i, l := range v.Lines {
		label := cell{hwnd: st.panel.AccessLabel(l.Label, widget.TextBody, pal.TextSecondary), dip: wide, height: lineHeight - 2}
		in := newStack(t, st.panel)
		cells, set := b.items(in, l.Items)
		in.add(0, widget.EditHeight, cells...).wraps = true
		if i > 0 {
			gap = 6
		}
		st.add(gap, widget.EditHeight, label, cell{fill: true, size: in.height, place: func(r win32.Rect) { in.place(r.Left, r.Top, r.Width()) }})
		note := st.panel.Paragraph("", widget.TextSmall, pal.TextSecondary)
		nr := st.add(2, 0, cell{dip: wide}, cell{hwnd: note, style: widget.TextSmall, wrap: true, raw: true, fill: true})
		showNote := func(l view.Line) {
			setText(note, l.Note)
			st.panel.SetColor(note, toneColor(pal, l.Tone, l.Tone == view.None))
			st.show(nr, l.Note != "")
		}
		showNote(l)
		all = append(all, parts{set, showNote})
	}
	b.updates = append(b.updates, func(bl view.Block) {
		for i, l := range bl.(view.Form).Lines {
			all[i].set(l.Items)
			all[i].note(l)
		}
	})
}

const factName = 124

func (b *builder) facts(st *stack, gap int32, v view.Facts) {
	t := b.n.w.theme
	pal := t.Palette
	var sets []func(view.Fact)
	for i, f := range v.Items {
		style := widget.TextBody
		if f.Mono {
			style = widget.TextMono
		}
		name := cell{hwnd: st.panel.Paragraph(f.Name, widget.TextBody, pal.TextSecondary), dip: factName, style: widget.TextBody, wrap: true, raw: true, top: true}
		h := st.panel.Quote(f.Text, style, toneColor(pal, f.Tone, false))
		win32.SetAccessibleName(h, f.Name)
		text := cell{hwnd: h, fill: true, size: func(w int32) int32 {
			_, line := t.Fonts.Measure("Ag", style)
			return win32.EditLines(h, max(w, t.Scale.Px(40)))*line + t.Scale.Px(1)
		}}
		cells := []cell{name, text}
		var bs []func(view.Button)
		for _, bt := range f.Buttons {
			c, set := b.button(st.panel, bt)
			c.top = true
			cells, bs = append(cells, c), append(bs, set)
		}
		if i > 0 {
			gap = 4
		}
		st.add(gap, lineHeight, cells...)
		tone := f.Tone
		sets = append(sets, func(f view.Fact) {
			setText(h, f.Text)
			if f.Tone != tone {
				tone = f.Tone
				st.panel.SetColor(h, toneColor(pal, tone, false))
			}
			for i, set := range bs {
				set(f.Buttons[i])
			}
		})
	}
	b.updates = append(b.updates, func(bl view.Block) {
		for i, f := range bl.(view.Facts).Items {
			sets[i](f)
		}
	})
}

// filling adds the control h to st: the first of them on a page gets the room that is left.
func (b *builder) filling(st *stack, gap int32, h win32.HWND, size func(int32) int32, place func(win32.Rect)) {
	f := &filler{}
	if b.fill == nil {
		b.fill = f
	}
	st.add(gap, 0, cell{hwnd: h, fill: true, place: place, size: func(w int32) int32 { return size(w) + f.extra }})
}

func (b *builder) table(st *stack, gap int32, v view.Table) {
	g := newGrid(b.n, st.panel, v)
	b.grids[g.hwnd] = g
	b.named(v.ID, g.hwnd)
	set := func(v view.Table) {
		g.set(v)
		b.enable(g.hwnd, false)
	}
	set(v)
	b.filling(st, gap, g.hwnd, g.size, g.place)
	b.updates = append(b.updates, func(bl view.Block) { set(bl.(view.Table)) })
}

func (b *builder) tile(st *stack, gap int32, v view.Tiles) {
	g := newTiles(b, st.panel, v)
	if g == nil {
		b.updates = append(b.updates, func(view.Block) {})
		return
	}
	b.tiles = append(b.tiles, g)
	b.named(v.ID, g.ctl.HWND())
	g.set(v)
	b.filling(st, gap, g.ctl.HWND(), g.size, nil)
	b.updates = append(b.updates, func(bl view.Block) { g.set(bl.(view.Tiles)) })
}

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

const (
	cardWidth = 220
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
		cols = max(int((w+g)/(sc.Px(cardWidth)+g)), 1)
		return cols, (w - g*int32(cols-1)) / int32(cols), sc.Px(widget.CardHeight)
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
	main, side := newStack(t, st.panel), newStack(t, st.panel)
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
	in := newStack(t, p)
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
