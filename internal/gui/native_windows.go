package gui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/gui/widget"
	"github.com/phsc84/desksafe/internal/gui/win32"
)

const (
	appName                 = "DeskSafe"
	windowClass             = "DeskSafeWindow"
	windowW, windowH        = 1000, 760
	windowMinW              = 820
	windowMinH              = 600
	firstHeadID      uint16 = 500
	firstFootID      uint16 = 700
	firstSideID      uint16 = 900
	firstBodyID      uint16 = 1000
)

// Place is where the window is, in pixels of the desktop (AR-7).
type Place struct {
	X, Y, Width, Height int
	Maximized           bool
}

// Options are what Run needs.
type Options struct {
	// Source makes what the window shows; it gets the window.
	Source func(view.Front) view.Source
	Place  *Place
	// SavePlace is called when the window was moved or closed.
	SavePlace func(Place)
	// Handle is called with the window before it is shown, for dialogs of other threads.
	Handle func(uintptr)
}

// Run shows the window and returns when it is closed.
func Run(opt Options) error {
	return onThread(func() error {
		n, err := newNative(opt)
		if err != nil {
			return err
		}
		if opt.Handle != nil {
			opt.Handle(uintptr(n.w.hwnd))
		}
		n.renderNow()
		n.showFirst()
		return loop(n.preview, func() bool { n.watchFocus(); return n.ended })
	})
}

// native draws what the source says and brings back what the user does. Its fields belong to the
// window's thread.
type native struct {
	w     *window
	src   view.Source
	opt   Options
	cur   view.Screen
	ended bool
	dirty bool

	side, head, body, foot *widget.Panel
	nav                    *widget.Sidebar
	items                  []view.NavItem
	brand                  win32.HWND
	navHover               int

	headSt, bodySt, footSt, sideSt *stack
	headB, bodyB, footB, sideB     *builder
	headSig, bodySig, footSig      string

	scroll    map[string]int32   // by page
	widths    map[string][]int32 // of columns, by table, in DIPs
	lastFocus win32.HWND
	away      bool       // another window is active
	kept      win32.HWND // the control that gets the focus back then
	back      string     // the control that gets the focus back when the page isn't busy any more
	filling   bool
	scrolls   bool // the page is higher than the window
	modal     bool // a question or menu is open
	hidden    bool

	pics *pictures
	want string // the control that gets the focus with the next render
}

func newNative(opt Options) (*native, error) {
	w, err := newWindow(windowClass, appName, windowW, windowH, windowMinW, windowMinH)
	if err != nil {
		return nil, err
	}
	n := &native{w: w, opt: opt, scroll: map[string]int32{}, widths: map[string][]int32{}, navHover: -1}
	n.pics = newPictures(w.post)
	n.src = opt.Source(n)
	if err := n.panels(); err != nil {
		w.destroy()
		return nil, err
	}
	w.onLayout = n.layout
	w.onRestyle = func(bool) { n.remake() }
	w.onClose = func() { n.src.Closing() }
	w.onMessage = n.message
	w.onDestroy = func() {
		n.pics.close()
		n.src.Closed()
		n.ended = true
	}
	win32.AcceptFiles(w.hwnd)
	return n, nil
}

// remake builds everything anew, after the scale or the colors changed.
func (n *native) remake() {
	for _, p := range []*widget.Panel{n.side, n.head, n.body, n.foot} {
		p.Destroy()
	}
	n.headSig, n.bodySig, n.footSig = "", "", ""
	n.headSt, n.bodySt, n.footSt = nil, nil, nil
	if err := n.panels(); err == nil {
		n.renderNow()
	}
}

// do runs what the user has asked for and shows what has changed.
func (n *native) do(f func()) {
	n.src.Used()
	if f != nil {
		f()
	}
	n.Render()
}

// --- view.Front ---

// Post runs f on the window's thread.
func (n *native) Post(f func()) { n.w.post(f) }

// Render shows the screen soon: once for many changes, and never inside a control's own message,
// because its control may go.
func (n *native) Render() {
	if !n.dirty {
		n.dirty = true
		n.w.post(func() {
			if n.dirty && !n.ended {
				n.renderNow()
			}
		})
	}
}

// Ask shows a question.
func (n *native) Ask(q view.Question, answer func(int)) {
	n.w.post(func() {
		const first = 100
		d := win32.TaskDialog{Title: appName, Instruction: q.Title, Content: q.Text, Default: int32(first + q.Default)}
		if q.Warning {
			d.Icon = win32.TD_WARNING_ICON
		}
		if q.Default < 0 {
			d.Default = win32.IDCANCEL
		}
		for i, text := range q.Buttons {
			if i < len(q.Notes) && q.Notes[i] != "" {
				text += "\n" + q.Notes[i]
				d.CommandLinks = true
			}
			d.Buttons = append(d.Buttons, win32.TaskButton{ID: int32(first + i), Text: text})
		}
		if q.Cancel != "" {
			d.Buttons = append(d.Buttons, win32.TaskButton{ID: win32.IDCANCEL, Text: q.Cancel})
		}
		n.modal = true
		b, _, err := d.Show(n.w.hwnd)
		n.modal = false
		if n.ended {
			return
		}
		i := int(b) - first
		if err != nil || i < 0 || i >= len(q.Buttons) {
			i = -1
		}
		n.do(func() { answer(i) })
	})
}

// Menu shows a menu below the button id.
func (n *native) Menu(id string, entries []string, chosen func(int)) {
	n.w.post(func() {
		h := n.control(id)
		if h == 0 {
			return
		}
		var items []win32.MenuItem
		for i, e := range entries {
			items = append(items, win32.MenuItem{ID: uint16(i + 1), Text: e})
		}
		r := win32.WindowRect(h)
		n.modal = true
		i := win32.ShowMenu(n.w.hwnd, win32.Point{X: r.Left, Y: r.Bottom}, items)
		n.modal = false
		if i > 0 && !n.ended {
			n.do(func() { chosen(int(i) - 1) })
		}
	})
}

// Focus gives the control id the focus with the next Render.
func (n *native) Focus(id string) { n.want = id }

// Secret returns what is typed in a Secret field and empties it.
func (n *native) Secret(id string) []byte {
	h := n.control(id)
	if h == 0 {
		return nil
	}
	b, err := win32.ReadSecret(h)
	win32.OverwriteText(h)
	win32.SetText(h, "")
	if err != nil {
		return nil
	}
	return b
}

// Copy puts text on the clipboard.
func (n *native) Copy(text string, secret bool) bool {
	if secret {
		_, err := win32.CopySecret(n.w.hwnd, []byte(text))
		return err == nil
	}
	return win32.CopyText(n.w.hwnd, text) == nil
}

// Close closes the window.
func (n *native) Close() {
	n.w.post(func() {
		if !n.ended {
			n.savePlace()
			n.w.destroy()
		}
	})
}

// control finds a control of the page or the result line.
func (n *native) control(id string) win32.HWND {
	for _, b := range []*builder{n.bodyB, n.footB, n.headB} {
		if b != nil && id != "" && b.focus[id] != 0 {
			return b.focus[id]
		}
	}
	return 0
}

// --- drawing ---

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
	nav, err := widget.NewSidebar(n.w.theme, n.side.HWND(), 0, items)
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
	n.sideSt = newStack(n.w.theme, n.side)
	n.sideB = newBuilder(n, firstSideID)
	n.sideB.always = true
	for _, bt := range n.src.Foot() {
		if bt.Do == nil {
			n.sideSt.add(2, 16, cell{hwnd: n.side.Label(bt.Text, widget.TextCaption, pal.TextSecondary), dip: widget.SidebarWidth - 28})
			continue
		}
		c, _ := n.sideB.button(n.side, bt)
		n.sideSt.add(0, lineHeight, c)
	}
	n.side.OnCommand = n.sideB.command
	n.body.OnScroll = n.placeBody
	return nil
}

func (n *native) renderNow() {
	n.dirty = false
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
	caption := c.Caption
	if caption == "" {
		caption = c.Title
	}
	if caption != appName {
		caption += " – " + appName
	}
	setText(n.w.hwnd, caption)
	if i := slices.IndexFunc(n.items, func(v view.NavItem) bool { return v.ID == c.Nav && v.ID != "" }); i >= 0 {
		n.nav.Select(i)
	}
	n.renderHead(c)
	n.renderFoot(c)
	n.renderBody(c, fresh)
	n.filling = false
	want := n.control(n.want)
	if want == 0 && old.Busy && !c.Busy {
		if h := n.control(n.back); h != 0 && win32.IsEnabled(h) && (n.focused() == n.w.hwnd || !win32.IsWindow(n.focused()) || win32.Parent(n.focused()) == n.foot.HWND()) {
			n.setFocus(h)
		}
		n.back = ""
	}
	if want != 0 && win32.IsEnabled(want) {
		n.setFocus(want)
	}
	if h := n.focused(); h != n.w.hwnd && h != 0 && (!win32.IsWindow(h) || !win32.IsEnabled(h)) || had != 0 && h == 0 && !n.away {
		n.setFocus(n.w.hwnd) // its control is gone or can't be used now: the keys of the window keep working
	}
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

func (n *native) renderHead(c view.Screen) {
	pal := n.w.theme.Palette
	sig := fmt.Sprintf("%q %q", c.Title, c.Desc)
	for _, cr := range c.Crumbs {
		sig += "|" + cr.Text
	}
	if sig == n.headSig {
		return
	}
	n.headSig = sig
	n.head.Clear()
	st := newStack(n.w.theme, n.head)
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

// renderFoot shows the result line (UI-5).
func (n *native) renderFoot(c view.Screen) {
	pal := n.w.theme.Palette
	f := c.Foot
	sig := ""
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
	n.footSig, n.footSt, n.footB = sig, nil, nil
	n.foot.Clear()
	if f == nil {
		return
	}
	st := newStack(n.w.theme, n.foot)
	b := newBuilder(n, firstFootID)
	b.always = true
	n.footSt, n.footB = st, b
	n.foot.OnCommand = b.command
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
	cells = append(cells, t)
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
	st.add(0, lineHeight, cells...)
	win32.RedrawAll(n.foot.HWND())
}

func (n *native) renderBody(c view.Screen, fresh bool) {
	sig := c.Key + signature(c.Blocks)
	if sig == n.bodySig && n.bodyB != nil {
		n.bodyB.update(c.Blocks)
		return
	}
	n.bodySig = sig
	had, from, to, inBody := "", 0, 0, false
	tops := map[string][2]int{}
	if n.bodyB != nil && !fresh {
		h := n.focused()
		if had, inBody = n.bodyB.keys[h]; inBody && n.bodyB.fields[h] != nil && isText(n.bodyB.fields[h].v.Kind) {
			from, to = win32.Selection(h)
		}
		for _, g := range n.bodyB.grids {
			top, page := win32.ListTop(g.hwnd)
			tops[g.v.ID] = [2]int{top, page}
		}
	}
	win32.SendMessage(n.body.HWND(), win32.WM_SETREDRAW, 0, 0)
	n.body.Clear()
	n.pics.want(nil, 0)
	n.bodySt = newStack(n.w.theme, n.body)
	n.bodyB = newBuilder(n, firstBodyID)
	n.body.OnCommand, n.body.OnNotify = n.bodyB.command, n.bodyB.notify
	n.bodyB.blocks(n.bodySt, c.Blocks)
	win32.SendMessage(n.body.HWND(), win32.WM_SETREDRAW, 1, 0)
	for _, g := range n.bodyB.grids {
		if t, ok := tops[g.v.ID]; ok && t[0] > 0 && g.v.Count > 0 {
			win32.ListShow(g.hwnd, min(t[0]+max(t[1]-1, 0), g.v.Count-1))
			win32.ListShow(g.hwnd, min(t[0], g.v.Count-1))
		}
	}
	switch h := n.bodyB.focus[had]; {
	case h != 0 && inBody && win32.IsEnabled(h):
		n.setFocus(h)
		if f := n.bodyB.fields[h]; f != nil && isText(f.v.Kind) {
			win32.SetSelection(h, from, to)
		}
	case inBody || fresh && n.focused() != n.nav.HWND():
		n.focusPage()
	}
	win32.RedrawAll(n.body.HWND())
}

func (n *native) layout() {
	if n.headSt == nil || win32.IsMinimized(n.w.hwnd) {
		return
	}
	sc := n.w.theme.Scale
	area := widget.NewArea(sc, win32.ClientRect(n.w.hwnd))
	side := area.Left(widget.SidebarWidth)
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
	if n.footSt != nil {
		in := sc.Px(8)
		fh := n.footSt.height(width) + 2*in
		win32.SetWindowPos(n.foot.HWND(), area.BottomPx(fh))
		n.footSt.place(padX, in, width)
	}
	win32.SetVisible(n.foot.HWND(), n.footSt != nil)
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

// --- the window itself ---

func (n *native) message(msg uint32, wparam, lparam uintptr) (uintptr, bool) {
	switch msg {
	case win32.WM_ACTIVATE:
		if wparam&0xffff == 0 {
			if !n.away {
				n.kept, n.away = win32.Focus(), true
			}
			return 0, true
		}
		if wparam>>16 != 0 { // still minimized
			return 0, true
		}
		if n.away {
			n.away = false
			if !win32.IsWindow(n.kept) || !win32.IsEnabled(n.kept) {
				n.kept = n.w.hwnd
			}
			win32.SetFocus(n.kept)
			return 0, true
		}
	case win32.WM_COMMAND:
		return 0, true // Esc and Enter of the dialog manager do nothing here
	case win32.DM_GETDEFID:
		return 0, true
	case win32.WM_DROPFILES:
		if paths := win32.DroppedFiles(wparam); len(paths) > 0 && n.cur.Drop != nil && !n.modal && win32.IsEnabled(n.w.hwnd) {
			win32.SetForeground(n.w.hwnd)
			n.do(func() { n.cur.Drop(paths) })
		}
		return 0, true
	case win32.WM_SIZE:
		if hidden := win32.IsMinimized(n.w.hwnd); hidden != n.hidden {
			n.hidden = hidden
			n.src.Hidden(hidden)
		}
	case win32.WM_EXITSIZEMOVE:
		n.savePlace()
	case win32.WM_ENDSESSION:
		if wparam != 0 {
			n.savePlace()
			n.src.Closed()
		}
	}
	return 0, false
}

func (n *native) savePlace() {
	r, large := win32.NormalPlace(n.w.hwnd)
	if r.Width() > 0 && n.opt.SavePlace != nil {
		n.opt.SavePlace(Place{X: int(r.Left), Y: int(r.Top), Width: int(r.Width()), Height: int(r.Height()), Maximized: large})
	}
}

// showFirst puts the window where it was, if that place is still on a screen.
func (n *native) showFirst() {
	cmd := int32(win32.SW_SHOWNORMAL)
	if p := n.opt.Place; p != nil && p.Width >= 200 && p.Height >= 150 && p.Width < 20000 && p.Height < 20000 {
		r := win32.Rect{Left: int32(p.X), Top: int32(p.Y), Right: int32(p.X + p.Width), Bottom: int32(p.Y + p.Height)}
		if _, _, ok := win32.MonitorOf(win32.Rect{Left: r.Left + 40, Top: r.Top + 5, Right: r.Right - 40, Bottom: r.Top + 30}); ok {
			win32.SetWindowPos(n.w.hwnd, r)
			if p.Maximized {
				cmd = win32.SW_SHOWMAXIMIZED
			}
		}
	}
	win32.ShowWindow(n.w.hwnd, cmd)
	win32.SetForeground(n.w.hwnd)
	n.focusPage()
}

// --- keys, focus and the mouse ---

// focused is the control with the focus, or the one that gets it back when the window is active again.
func (n *native) focused() win32.HWND {
	if n.away {
		return n.kept
	}
	return win32.Focus()
}

// setFocus never takes the focus from another program.
func (n *native) setFocus(h win32.HWND) {
	if n.away {
		n.kept = h
		return
	}
	win32.SetFocus(h)
}

// focusPage puts the focus where the page wants it, else on the window, so that its keys work.
func (n *native) focusPage() {
	if h := n.control(n.cur.Focus); h != 0 && win32.IsEnabled(h) {
		n.setFocus(h)
		return
	}
	if !win32.IsMinimized(n.w.hwnd) {
		n.setFocus(n.w.hwnd)
	}
}

func (n *native) preview(m *win32.Msg) bool {
	if win32.TopWindow(m.Hwnd) != n.w.hwnd {
		return false
	}
	switch m.Message {
	case win32.WM_KEYDOWN, win32.WM_SYSKEYDOWN:
		n.src.Used()
		return n.key(m)
	case win32.WM_CHAR:
		if m.WParam == '/' && !n.typing() {
			return n.run("/")
		}
	case win32.WM_XBUTTONUP:
		if win32.HiWord(m.WParam) == win32.XBUTTON1 {
			return n.run("Back")
		}
	case win32.WM_LBUTTONDOWN, win32.WM_RBUTTONDOWN:
		n.src.Used()
	case win32.WM_MOUSEWHEEL:
		n.src.Used()
		return n.wheel(m)
	}
	return false
}

// run runs a shortcut of the page.
func (n *native) run(key string) bool {
	f := n.cur.Keys[key]
	if f != nil {
		n.do(f)
	}
	return f != nil
}

// typing: the focus is in a text field.
func (n *native) typing() bool {
	h := win32.Focus()
	return strings.EqualFold(win32.Class(h), "Edit") && win32.Style(h)&win32.ES_READONLY == 0
}

var keyNames = map[uintptr]string{win32.VK_DELETE: "Del", win32.VK_UP: "Up", win32.VK_DOWN: "Down", win32.VK_LEFT: "Left", win32.VK_RIGHT: "Right",
	win32.VK_ESCAPE: "Esc", win32.VK_F5: "F5"}

// ofText are the keys that a text field uses itself.
var ofText = map[string]bool{"Del": true, "Up": true, "Down": true, "Left": true, "Right": true, "Ctrl+Z": true, "Ctrl+Y": true, "Ctrl+Shift+Z": true,
	"Ctrl+A": true, "Ctrl+C": true, "Ctrl+X": true, "Ctrl+V": true}

func (n *native) key(m *win32.Msg) bool {
	ctrl, alt, shift := win32.KeyDown(win32.VK_CONTROL), m.Message == win32.WM_SYSKEYDOWN || win32.KeyDown(win32.VK_MENU), win32.KeyDown(win32.VK_SHIFT)
	h, k := win32.Focus(), m.WParam
	if class := win32.Class(h); strings.EqualFold(class, "ComboBox") && (win32.SendMessage(h, win32.CB_GETDROPPED, 0, 0) != 0 || k == win32.VK_UP || k == win32.VK_DOWN) {
		return false // they are for the list
	}
	name := keyNames[k]
	if name == "" && (k >= '0' && k <= '9' || k >= 'A' && k <= 'Z') {
		name = string(rune(k))
	}
	if name != "" {
		if shift {
			name = "Shift+" + name
		}
		if alt {
			name = "Alt+" + name
		}
		if ctrl {
			name = "Ctrl+" + name
		}
		if !(ofText[name] && n.typing()) && n.run(name) {
			return true
		}
	}
	g, f := n.gridOf(h), n.fieldOf(h)
	switch {
	case alt:
		return false
	case ctrl && k == 'A' && g != nil:
		g.all()
	case k == win32.VK_ESCAPE:
		// Esc never closes the window; the dialog manager must not see it.
	case k == win32.VK_RETURN && !ctrl && !shift && g != nil:
		g.open(win32.ListFocused(h))
	case k == win32.VK_RETURN && !ctrl && !shift && f != nil && f.v.Enter != nil:
		n.do(f.v.Enter)
	case (k == win32.VK_PRIOR || k == win32.VK_NEXT) && g == nil && f == nil && win32.Style(h)&win32.WS_VSCROLL == 0:
		room := win32.ClientRect(n.body.HWND()).Height() * 9 / 10
		if k == win32.VK_PRIOR {
			room = -room
		}
		n.body.ScrollTo(n.body.ScrollOffset() + room)
	default:
		return false
	}
	return true
}

func (n *native) gridOf(h win32.HWND) *grid {
	if n.bodyB == nil {
		return nil
	}
	return n.bodyB.grids[h]
}

func (n *native) fieldOf(h win32.HWND) *input {
	if n.bodyB == nil {
		return nil
	}
	return n.bodyB.fields[h]
}

// wheel scrolls the page, except over something that scrolls itself.
func (n *native) wheel(m *win32.Msg) bool {
	h := m.Hwnd
	if strings.EqualFold(win32.Class(h), "ComboBox") {
		if win32.SendMessage(h, win32.CB_GETDROPPED, 0, 0) != 0 {
			return false
		}
	} else if win32.Style(h)&win32.WS_VSCROLL != 0 && h != n.body.HWND() {
		return false
	}
	win32.SendMessage(n.body.HWND(), win32.WM_MOUSEWHEEL, m.WParam, m.LParam)
	return true
}

// watchFocus scrolls the control that got the focus with the keyboard into view.
func (n *native) watchFocus() {
	if n.ended {
		return
	}
	h := win32.Focus()
	if h == n.lastFocus {
		return
	}
	n.lastFocus = h
	if n.bodyB != nil && n.bodyB.keys[h] != "" && !win32.KeyDown(win32.VK_LBUTTON) {
		n.bringIntoView(h)
	}
}

func (n *native) bringIntoView(h win32.HWND) {
	if n.bodyB == nil || n.bodyB.keys[h] == "" {
		return
	}
	r, v := win32.WindowRect(h), win32.WindowRect(n.body.HWND())
	gap := n.w.theme.Scale.Px(cellGap)
	switch {
	case r.Top-gap < v.Top:
		n.body.ScrollTo(n.body.ScrollOffset() + r.Top - gap - v.Top)
	case r.Bottom+gap > v.Bottom:
		n.body.ScrollTo(n.body.ScrollOffset() + min(r.Bottom+gap-v.Bottom, r.Top-gap-v.Top))
	}
}
