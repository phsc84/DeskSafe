package gui

import (
	"strings"

	"github.com/phsc84/desksafe/internal/gui/win32"
)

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
	if ofList(h, k) {
		return false
	}
	if name := keyName(k, ctrl, alt, shift); name != "" && !(ofText[name] && n.typing()) && n.run(name) {
		return true
	}
	g, f := n.gridOf(h), n.fieldOf(h)
	switch {
	case alt:
		return false
	case ctrl && k == 'A' && g != nil:
		g.all()
	case k == win32.VK_ESCAPE:
		// Esc never closes the window; the dialog manager must not see it.
	case k == win32.VK_RETURN && !ctrl && !shift:
		return n.enter(h, g, f)
	case (k == win32.VK_PRIOR || k == win32.VK_NEXT) && g == nil && f == nil && win32.Style(h)&win32.WS_VSCROLL == 0:
		n.turnPage(k == win32.VK_PRIOR)
	default:
		return false
	}
	return true
}

// ofList: the key is for the list of the combo box with the focus.
func ofList(h win32.HWND, k uintptr) bool {
	return strings.EqualFold(win32.Class(h), "ComboBox") &&
		(win32.SendMessage(h, win32.CB_GETDROPPED, 0, 0) != 0 || k == win32.VK_UP || k == win32.VK_DOWN)
}

// keyName is what the pages call a key, "Ctrl+Shift+Z"; "" for one that they don't use.
func keyName(k uintptr, ctrl, alt, shift bool) string {
	name := keyNames[k]
	if name == "" && (k >= '0' && k <= '9' || k >= 'A' && k <= 'Z') {
		name = string(rune(k))
	}
	if name == "" {
		return ""
	}
	if shift {
		name = "Shift+" + name
	}
	if alt {
		name = "Alt+" + name
	}
	if ctrl {
		name = "Ctrl+" + name
	}
	return name
}

// enter is the Enter key in a list or a field.
func (n *native) enter(h win32.HWND, g *grid, f *input) bool {
	switch {
	case g != nil:
		g.open(win32.ListFocused(h))
	case f != nil && f.v.Enter != nil:
		n.do(f.v.Enter)
	default:
		return false
	}
	return true
}

// turnPage scrolls by what is in sight, less a little.
func (n *native) turnPage(up bool) {
	room := win32.ClientRect(n.body.HWND()).Height() * 9 / 10
	if up {
		room = -room
	}
	n.body.ScrollTo(n.body.ScrollOffset() + room)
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
