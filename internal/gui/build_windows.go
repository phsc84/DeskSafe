package gui

import (
	"github.com/phsc84/desksafe/internal/gui/view"

	"github.com/phsc84/safekit/widget"
	"github.com/phsc84/safekit/win32"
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
		case view.Drop:
			b.drop(st, gap, bl)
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

// helpSize is the width and height of a Help button in DIPs.
const helpSize = 16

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
	case v.Help:
		pal := b.n.w.theme.Palette
		c = cell{dip: helpSize, height: helpSize, top: true, stay: true, pull: cellGap}
		c.hwnd = p.BadgeButton(v.Text, id, func() (fore, back widget.Color) { return pal.AccentText, pal.SurfaceAlt })
		b.n.hints[c.hwnd] = func() []view.Fact { return now.Hint }
	case v.Link:
		c.hwnd, c.pad, c.height = p.AccessLinkButton(v.Text, id), 2*widget.LinkPadding+2, lineHeight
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
			c.stay = stay || it.Help
			cells = append(cells, c)
			sets = append(sets, func(v view.Item) { set(v.(view.Button)) })
		case view.Field:
			cs, set := b.field(st.panel, it)
			cs[0].stay = stay || it.Stay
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
	cut := b.cutNote(st, 0, v.Items)
	b.updates = append(b.updates, func(bl view.Block) {
		set(bl.(view.Row).Items)
		cut()
	})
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
		cut  func()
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
		cut := b.cutNote(st, wide, l.Items)
		note := st.panel.Paragraph("", widget.TextSmall, pal.TextSecondary)
		nr := st.add(2, 0, cell{dip: wide}, cell{hwnd: note, style: widget.TextSmall, wrap: true, raw: true, fill: true})
		showNote := func(l view.Line) {
			setText(note, l.Note)
			st.panel.SetColor(note, toneColor(pal, l.Tone, l.Tone == view.None))
			st.show(nr, l.Note != "")
		}
		showNote(l)
		all = append(all, parts{set, cut, showNote})
	}
	b.updates = append(b.updates, func(bl view.Block) {
		for i, l := range bl.(view.Form).Lines {
			all[i].set(l.Items)
			all[i].cut()
			all[i].note(l)
		}
	})
}

// columns adds a cell that has the parts in columns of wide DIPs, as many as fit, each filled from the top.
func (b *builder) columns(st *stack, gap int32, parts []*stack, wide int32) {
	px := b.n.w.theme.Scale.Px
	const between, under = 24, 4
	// each calls f with every part and its place, and returns the height of all.
	each := func(width int32, f func(p *stack, x, y, w int32)) int32 {
		n := max(min((width+px(between))/px(wide+between), int32(len(parts))), 1)
		w := width
		if n > 1 {
			w = px(wide)
		}
		per := (int32(len(parts)) + n - 1) / n
		high, y := int32(0), int32(0)
		for i, p := range parts {
			if int32(i)%per == 0 {
				y = 0
			} else {
				y += px(under)
			}
			f(p, int32(i)/per*px(wide+between), y, w)
			y += p.height(w)
			high = max(high, y)
		}
		return high
	}
	st.add(gap, 0, cell{fill: true, size: func(w int32) int32 { return each(w, func(*stack, int32, int32, int32) {}) },
		place: func(r win32.Rect) {
			each(r.Width(), func(p *stack, x, y, w int32) { p.place(r.Left+x, r.Top+y, w) })
		}})
}

const factName = 124

func (b *builder) facts(st *stack, gap int32, v view.Facts) {
	first := gap
	t := b.n.w.theme
	pal := t.Palette
	var sets []func(view.Fact)
	var parts []*stack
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
		if v.Wide > 0 {
			parts = append(parts, newStack(t, st.panel))
			parts[i].add(0, lineHeight, cells...)
		} else {
			st.add(gap, lineHeight, cells...)
		}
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
	if v.Wide > 0 {
		b.columns(st, first, parts, int32(v.Wide))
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
