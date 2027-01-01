package gui

import (
	"github.com/phsc84/desksafe/internal/gui/view"

	"github.com/phsc84/safekit/widget"
	"github.com/phsc84/safekit/win32"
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
	widths    map[string][]int32 // of columns, by page and table, in DIPs
	lastFocus win32.HWND
	away      bool       // another window is active
	kept      win32.HWND // the control that gets the focus back then
	back      string     // the control that gets the focus back when the page isn't busy any more
	filling   bool
	cut       map[string]bool // text fields that had no room for all of the input, by page and ID (UI-10c)
	scrolls   bool            // the page is higher than the window
	modal     bool            // a question or menu is open
	hidden    bool
	rendering bool          // renderNow runs: what changes the page covers it first
	cover     *widget.Cover // the page as it was, until the new one is complete

	pics  *pictures
	hint  hint
	hints map[win32.HWND]func() []view.Fact // of the controls that have one
	want  string                            // the control that gets the focus with the next render
}

func newNative(opt Options) (*native, error) {
	w, err := newWindow(windowClass, appName, windowW, windowH, windowMinW, windowMinH)
	if err != nil {
		return nil, err
	}
	n := &native{w: w, opt: opt, scroll: map[string]int32{}, widths: map[string][]int32{}, cut: map[string]bool{}, navHover: -1, hints: map[win32.HWND]func() []view.Fact{}}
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
	n.hideHint()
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

func (n *native) preview(m *win32.Msg) bool {
	if win32.TopWindow(m.Hwnd) != n.w.hwnd {
		return false
	}
	switch m.Message {
	case win32.WM_MOUSEMOVE, win32.WM_MOUSELEAVE:
		n.point(m)
	case win32.WM_KEYDOWN, win32.WM_SYSKEYDOWN:
		n.hideHint()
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
		n.hideHint()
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
