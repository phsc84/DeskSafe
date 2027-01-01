package gui

import (
	"fmt"
	"slices"

	"github.com/phsc84/desksafe/internal/gui/view"

	"github.com/phsc84/safekit/widget"
	"github.com/phsc84/safekit/win32"
)

// control finds a control of the page or the result line.
func (n *native) control(id string) win32.HWND {
	for _, b := range []*builder{n.bodyB, n.footB, n.headB} {
		if b != nil && id != "" && b.focus[id] != 0 {
			return b.focus[id]
		}
	}
	return 0
}

// navWidth is the width of the sidebar in DIPs: the longest name of a tool fits (UI-2).
const navWidth = 176

// panels creates the parts of the window, empty.
func (n *native) panels() error {
	pal := n.w.theme.Palette
	for _, p := range []struct {
		to   **widget.Panel
		back widget.Color
	}{{&n.side, pal.SurfaceAlt}, {&n.head, pal.Surface}, {&n.body, pal.Surface}, {&n.foot, pal.SurfaceAlt}} {
		q, err := widget.NewPanel(n.w.theme, n.w.hwnd, 0, widget.PanelStyle{Back: p.back})
		if err != nil {
			return err
		}
		win32.SetStyle(q.HWND(), win32.Style(q.HWND())|win32.WS_CLIPSIBLINGS)
		*p.to = q
	}
	n.brand = n.side.Label(appName, widget.TextTitle, pal.Text)
	n.items = n.src.Nav()
	var items []widget.SidebarItem
	for _, v := range n.items {
		items = append(items, widget.SidebarItem{Glyph: widget.Glyph{Code: v.Glyph, Fallback: "▪"}, Text: v.Text, Heading: v.ID == ""})
	}
	nav, err := widget.NewSidebar(n.w.theme, n.side.HWND(), 0, widget.SidebarLayout{Row: 26, Glyph: 8, Text: 4}, items)
	if err != nil {
		return err
	}
	n.nav = nav
	n.side.Adopt(nav.HWND())
	nav.OnSelect = func(i int) { n.do(n.items[i].Do) }
	nav.OnHover = func(i int) {
		if i != n.navHover {
			n.navHover = i
			n.side.PopTip()
		}
	}
	n.side.TipFunc(nav.HWND(), func() string {
		if n.navHover < 0 {
			return ""
		}
		return n.items[n.navHover].Tip
	})
	n.sideSt = n.newStack(n.side)
	n.sideB = newBuilder(n, firstSideID)
	n.sideB.always = true
	for _, bt := range n.src.Foot() {
		if bt.Do == nil {
			n.sideSt.add(2, 16, cell{hwnd: n.side.Label(bt.Text, widget.TextCaption, pal.TextSecondary), dip: navWidth - 28})
			continue
		}
		c, _ := n.sideB.button(n.side, bt)
		n.sideSt.add(0, lineHeight, c)
	}
	n.side.OnCommand = n.sideB.command
	n.body.OnScroll = n.placeBody
	return nil
}

// hold keeps the page as it is in front of the user until the end of renderNow, before something on it is made
// anew or moves (UI-15).
func (n *native) hold() {
	if n.rendering && n.cover == nil {
		n.cover = widget.NewCover(n.w.hwnd)
	}
}

// newStack is a stack on a panel of the window: when a render moves its controls, the page is covered.
func (n *native) newStack(p *widget.Panel) *stack {
	st := newStack(n.w.theme, p)
	st.moving = n.hold
	return st
}

func (n *native) renderNow() {
	n.dirty, n.rendering = false, true
	defer func() {
		n.cover.Lift()
		n.cover, n.rendering = nil, false
	}()
	had := n.focused()
	old := n.cur
	n.cur = n.src.Screen()
	c := n.cur
	fresh := old.Key != c.Key
	if fresh && old.Key != "" {
		n.scroll[old.Key] = n.body.ScrollOffset()
	}
	if c.Busy && !old.Busy && had != 0 {
		n.back = ""
		if n.bodyB != nil {
			n.back = n.bodyB.keys[had]
		}
	}
	n.filling = true
	setText(n.w.hwnd, caption(c))
	if i := slices.IndexFunc(n.items, func(v view.NavItem) bool { return v.ID == c.Nav && v.ID != "" }); i >= 0 {
		n.nav.Select(i)
	}
	n.renderHead(c)
	n.renderFoot(c)
	n.renderBody(c, fresh)
	n.filling = false
	want := n.control(n.want)
	if want == 0 && old.Busy && !c.Busy {
		n.giveBack()
	}
	if want != 0 && win32.IsEnabled(want) {
		n.setFocus(want)
	}
	n.keepFocus(had)
	n.layout()
	if fresh {
		n.body.ScrollTo(n.scroll[c.Key])
	}
	if want != 0 {
		n.bringIntoView(want)
		if f := n.fieldOf(want); f != nil && isText(f.v.Kind) {
			win32.SetSelection(want, 0, -1)
		}
	}
	n.want = ""
}

// caption is the text of the title bar.
func caption(c view.Screen) string {
	s := c.Caption
	if s == "" {
		s = c.Title
	}
	if s != appName {
		s += " – " + appName
	}
	return s
}

// giveBack returns the focus, after a job, to the control that had it before, unless the user moved it.
func (n *native) giveBack() {
	now := n.focused()
	if h := n.control(n.back); h != 0 && win32.IsEnabled(h) && (now == n.w.hwnd || !win32.IsWindow(now) || win32.Parent(now) == n.foot.HWND()) {
		n.setFocus(h)
	}
	n.back = ""
}

// keepFocus puts the focus on the window when its control is gone or can't be used now: the keys of the
// window keep working. had is what had it before.
func (n *native) keepFocus(had win32.HWND) {
	h := n.focused()
	if h == 0 {
		if had != 0 && !n.away {
			n.setFocus(n.w.hwnd)
		}
		return
	}
	if h != n.w.hwnd && (!win32.IsWindow(h) || !win32.IsEnabled(h)) {
		n.setFocus(n.w.hwnd)
	}
}

func (n *native) renderHead(c view.Screen) {
	pal := n.w.theme.Palette
	sig := fmt.Sprintf("%q %q", c.Title, c.Desc)
	for _, cr := range c.Crumbs {
		sig += "|" + cr.Text
	}
	if sig == n.headSig {
		return
	}
	n.hold()
	n.headSig = sig
	n.head.Clear()
	st := n.newStack(n.head)
	b := newBuilder(n, firstHeadID)
	b.always = true
	n.headSt, n.headB = st, b
	n.head.OnCommand = b.command
	if len(c.Crumbs) > 0 {
		var cells []cell
		for i, cr := range c.Crumbs {
			l, _ := b.button(n.head, view.Button{ID: fmt.Sprintf("crumb%d", i), Text: cr.Text, Link: true, Do: cr.Do})
			cells = append(cells, l, cell{hwnd: n.head.Label("›", widget.TextBody, pal.TextSecondary), dip: 8, height: lineHeight - 2})
		}
		cells = append(cells, cell{hwnd: n.head.Label(c.Title, widget.TextBody, pal.TextSecondary), fill: true, height: lineHeight - 2})
		st.add(0, lineHeight, cells...)
	}
	st.para(2, c.Title, widget.TextHero, pal.Text)
	if c.Desc != "" {
		st.para(2, c.Desc, widget.TextBody, pal.TextSecondary)
	}
	win32.RedrawAll(n.head.HWND())
}

// renderFoot shows the result line (UI-5). Without a result it is empty, but there: nothing on the page moves.
func (n *native) renderFoot(c view.Screen) {
	pal := n.w.theme.Palette
	f := c.Foot
	sig := "empty"
	if f != nil {
		sig = fmt.Sprint(f.Tone, f.Running)
		for _, bt := range f.Buttons {
			sig += "|" + bt.ID
		}
	}
	if sig == n.footSig && f != nil {
		n.footB.updates[0](view.Row{Items: []view.Item{view.Label{Text: f.Text, Tip: f.Tip}}})
		n.footB.updates[1](view.Progress{Value: f.Progress})
		for i, bt := range f.Buttons {
			n.footB.updates[2+i](view.Buttons{Rows: [][]view.Button{{bt}}})
		}
		return
	}
	if sig == n.footSig {
		return
	}
	n.hold()
	n.footSig = sig
	n.foot.Clear()
	st := n.newStack(n.foot)
	b := newBuilder(n, firstFootID)
	b.always = true
	n.footSt, n.footB = st, b
	n.foot.OnCommand = b.command
	if f == nil {
		win32.RedrawAll(n.foot.HWND())
		return
	}
	in := n.newStack(n.foot) // sign and text, centered beside the buttons, which are higher
	var cells []cell
	set := func(float64) {}
	if f.Running {
		var bar cell
		bar, set = b.bar(n.foot, "Progress")
		set(f.Progress)
		cells = append(cells, bar)
	} else {
		g, color, name := toneGlyph(pal, f.Tone)
		i, _ := st.icon(g, color, name)
		cells = append(cells, i)
	}
	t := st.text(f.Text, widget.TextBody, pal.Text)
	n.foot.Tip(t.hwnd, f.Tip)
	in.add(0, lineHeight, append(cells, t)...)
	cells = []cell{{fill: true, size: in.height, place: func(r win32.Rect) {
		in.place(r.Left, r.Top+(r.Height()-in.height(r.Width()))/2, r.Width())
	}}}
	b.updates = append(b.updates, func(bl view.Block) {
		l := bl.(view.Row).Items[0].(view.Label)
		setText(t.hwnd, l.Text)
		n.foot.Tip(t.hwnd, l.Tip)
	}, func(bl view.Block) { set(bl.(view.Progress).Value) })
	for _, bt := range f.Buttons {
		l, setButton := b.button(n.foot, bt)
		cells = append(cells, l)
		b.updates = append(b.updates, func(bl view.Block) { setButton(bl.(view.Buttons).Rows[0][0]) })
	}
	st.add(0, widget.ButtonHeight, cells...)
	win32.RedrawAll(n.foot.HWND())
}

func (n *native) renderBody(c view.Screen, fresh bool) {
	sig := c.Key + signature(c.Blocks)
	if sig == n.bodySig && n.bodyB != nil {
		n.bodyB.update(c.Blocks)
		return
	}
	n.hold()
	n.bodySig = sig
	var was place
	if n.bodyB != nil && !fresh {
		was = n.bodyB.place(n.focused())
	}
	win32.SendMessage(n.body.HWND(), win32.WM_SETREDRAW, 0, 0)
	n.hideHint()
	clear(n.hints)
	n.body.Clear()
	n.pics.want(nil, 0)
	n.bodySt = n.newStack(n.body)
	n.bodyB = newBuilder(n, firstBodyID)
	n.body.OnCommand, n.body.OnNotify = n.bodyB.command, n.bodyB.notify
	n.bodyB.blocks(n.bodySt, c.Blocks)
	win32.SendMessage(n.body.HWND(), win32.WM_SETREDRAW, 1, 0)
	for _, g := range n.bodyB.grids {
		if t, ok := was.tops[g.v.ID]; ok && t[0] > 0 && g.v.Count > 0 {
			win32.ListShow(g.hwnd, min(t[0]+max(t[1]-1, 0), g.v.Count-1))
			win32.ListShow(g.hwnd, min(t[0], g.v.Count-1))
		}
	}
	switch h := n.bodyB.focus[was.key]; {
	case h != 0 && was.inBody && win32.IsEnabled(h):
		n.setFocus(h)
		if f := n.bodyB.fields[h]; f != nil && isText(f.v.Kind) {
			win32.SetSelection(h, was.from, was.to)
		}
	case was.inBody || fresh && n.focused() != n.nav.HWND():
		n.focusPage()
	}
	win32.RedrawAll(n.body.HWND())
}

// place is where the user is on a page: it survives when the page gets new controls.
type place struct {
	key      string // of the control with the focus
	inBody   bool   // it is on the page
	from, to int    // the selection in a text field
	tops     map[string][2]int
}

func (b *builder) place(focus win32.HWND) place {
	p := place{tops: map[string][2]int{}}
	if p.key, p.inBody = b.keys[focus]; p.inBody && b.fields[focus] != nil && isText(b.fields[focus].v.Kind) {
		p.from, p.to = win32.Selection(focus)
	}
	for _, g := range b.grids {
		top, page := win32.ListTop(g.hwnd)
		p.tops[g.v.ID] = [2]int{top, page}
	}
	return p
}

func (n *native) layout() {
	if n.headSt == nil || win32.IsMinimized(n.w.hwnd) {
		return
	}
	sc := n.w.theme.Scale
	area := widget.NewArea(sc, win32.ClientRect(n.w.hwnd))
	side := area.Left(navWidth)
	resized := win32.WindowRect(n.side.HWND()).Height() != side.Height()
	win32.SetWindowPos(n.side.HWND(), side)
	h, pad := side.Height(), sc.Px(12)
	win32.SetWindowPos(n.brand, win32.Rect{Left: pad + sc.Px(4), Top: pad, Right: side.Width() - pad, Bottom: pad + sc.Px(28)})
	footH := n.sideSt.height(side.Width() - 2*pad)
	win32.SetWindowPos(n.nav.HWND(), win32.Rect{Top: pad + sc.Px(30), Right: side.Width(), Bottom: h - footH - sc.Px(10)})
	n.sideSt.place(pad+sc.Px(2), h-footH-sc.Px(6), side.Width()-2*pad)
	if resized {
		// As in stack.place: a control that moves takes along the pixels of the one that moved over it.
		win32.InvalidateAll(n.side.HWND())
	}

	padX, padY := sc.Px(widget.ContentPaddingX), sc.Px(widget.ContentPaddingY)
	width := area.Rest().Width() - 2*padX
	hh := n.headSt.height(width) + padY + sc.Px(8)
	win32.SetWindowPos(n.head.HWND(), area.TopPx(hh))
	n.headSt.place(padX, padY-sc.Px(4), width)
	in := sc.Px(8)
	fh := max(n.footSt.height(width), sc.Px(widget.ButtonHeight)) + 2*in // empty, it is as high as with buttons
	win32.SetWindowPos(n.foot.HWND(), area.BottomPx(fh))
	n.footSt.place(padX, in, width)
	win32.SetWindowPos(n.body.HWND(), area.Rest())
	n.layoutBody()
}

// bodyWidth is the width the page gets, beside the scroll bar if there is one.
func (n *native) bodyWidth(scrolls bool) int32 {
	sc := n.w.theme.Scale
	w := win32.WindowRect(n.body.HWND()).Width() - 2*sc.Px(widget.ContentPaddingX)
	if scrolls {
		w -= win32.SystemMetric(win32.SM_CXVSCROLL, uint32(sc)) - sc.Px(4)
	}
	return max(w, 1)
}

func (n *native) layoutBody() {
	if n.bodySt == nil {
		return
	}
	sc := n.w.theme.Scale
	room := win32.WindowRect(n.body.HWND()).Height()
	bottom := sc.Px(widget.ContentPaddingY) - sc.Px(4)
	f := n.bodyB.fill
	if f != nil {
		f.extra = 0
	}
	h := n.bodySt.height(n.bodyWidth(false)) + bottom
	for range 3 { // what stands beside the table may be higher than it at first
		if f == nil || h >= room {
			break
		}
		f.extra += room - h
		h = n.bodySt.height(n.bodyWidth(false)) + bottom
	}
	if n.scrolls = h > room; n.scrolls {
		if f != nil {
			f.extra = 0
		}
		h = n.bodySt.height(n.bodyWidth(true)) + bottom
	}
	n.body.SetScroll(h)
	n.placeBody()
}

func (n *native) placeBody() {
	if n.bodySt == nil {
		return
	}
	n.bodySt.place(n.w.theme.Scale.Px(widget.ContentPaddingX), -n.body.ScrollOffset(), n.bodyWidth(n.scrolls))
}
