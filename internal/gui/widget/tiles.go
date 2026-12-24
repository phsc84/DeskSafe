//go:build windows

package widget

import (
	"slices"

	"github.com/phsc84/desksafe/internal/gui/win32"
)

// Tile is what TileView shows of an entry.
type Tile struct {
	W, H                int
	Rotate              int
	Caption, Sub, Badge string
	Good, Bad           bool
	Name                string // for screen readers
	Error               string
}

// TileView shows pictures side by side with multiple selection, by mouse and keyboard, and lets the user
// drag them to another place (SPEC-preview section 7).
type TileView struct {
	theme *Theme
	hwnd  win32.HWND
	st    tileState
	size  int32 // DIPs
	empty string
	name  string
	y     int32 // scrolled, in pixels

	Tile     func(i int) Tile
	Picture  func(i int) *Bitmap // nil while it isn't there
	OnSelect func([]int)
	OnOpen   func(i int)
	OnMove   func(to int)
	OnSeen   func()      // other tiles are in sight
	OnHover  func(i int) // the mouse is over another tile

	pressed bool // on a selected tile: the selection stays until the button is released, it may be dragged
	from    win32.Point
	drag    bool
	target  int
	hover   int
	focused bool
}

const (
	tileGap     = 8
	tilePad     = 6
	tileCaption = 36 // two lines
	tileTimer   = 1
)

// NewTileView creates the control on parent.
func NewTileView(t *Theme, parent win32.HWND, id uintptr, name, empty string) (*TileView, error) {
	v := &TileView{theme: t, st: tileState{caret: -1, anchor: -1, cols: 1}, size: 160, hover: -1, target: -1, name: name, empty: empty}
	h, err := create(v, classTiles, parent, win32.WS_TABSTOP|win32.WS_VSCROLL, 0, id)
	if err != nil {
		return nil, err
	}
	v.hwnd = h
	return v, nil
}

// HWND returns its window.
func (v *TileView) HWND() win32.HWND { return v.hwnd }

// Set shows n tiles of size DIPs with sel selected.
func (v *TileView) Set(n int, size int32, sel []int, empty string) {
	jump := !slices.Equal(sel, v.st.selected()) && len(sel) > 0
	v.empty = empty
	v.st.n, v.size = n, size
	v.st.sel = map[int]bool{}
	for _, i := range sel {
		v.st.sel[i] = true
	}
	if v.st.caret = min(v.st.caret, n-1); len(sel) > 0 && !v.st.sel[v.st.caret] {
		v.st.caret, v.st.anchor = sel[0], sel[0]
	}
	v.st.anchor = min(v.st.anchor, n-1)
	v.arrange()
	if jump {
		v.reveal(sel[len(sel)-1])
		v.reveal(sel[0])
	}
	v.announce()
}

// Refresh paints it anew, after a picture came.
func (v *TileView) Refresh() { win32.Invalidate(v.hwnd) }

// Visible returns the tiles in sight.
func (v *TileView) Visible() (from, to int) {
	r := win32.ClientRect(v.hwnd)
	_, h := v.tileSize()
	if r.Height() <= 0 || h <= 0 {
		return 0, 0
	}
	first := max(v.y-v.gap(), 0) / (h + v.gap())
	last := (v.y + r.Height()) / (h + v.gap())
	return min(int(first)*v.st.cols, v.st.n), min((int(last)+1)*v.st.cols, v.st.n)
}

func (v *TileView) gap() int32 { return v.theme.Scale.Px(tileGap) }

// tileSize is the size of a tile in pixels: the rows fill the width.
func (v *TileView) tileSize() (w, h int32) {
	sc := v.theme.Scale
	width := win32.ClientRect(v.hwnd).Width() - v.gap()
	w = max(width/int32(v.st.cols)-v.gap(), 1)
	return w, sc.Px(v.size) + sc.Px(tileCaption) + 3*sc.Px(tilePad)
}

func (v *TileView) arrange() {
	sc, r := v.theme.Scale, win32.ClientRect(v.hwnd)
	least := sc.Px(v.size) + 2*sc.Px(tilePad) + v.gap()
	v.st.cols = max(int((r.Width()-v.gap())/least), 1)
	v.scrollTo(v.y)
}

func (v *TileView) total() int32 {
	_, h := v.tileSize()
	rows := int32((v.st.n + v.st.cols - 1) / v.st.cols)
	return rows*(h+v.gap()) + v.gap()
}

func (v *TileView) scrollTo(y int32) {
	view := win32.ClientRect(v.hwnd).Height()
	v.y = max(min(y, v.total()-view), 0)
	win32.SetVScroll(v.hwnd, v.total(), view, v.y)
	win32.Invalidate(v.hwnd)
	if v.OnSeen != nil {
		v.OnSeen()
	}
}

// rect is tile i on the control.
func (v *TileView) rect(i int) win32.Rect {
	w, h := v.tileSize()
	x := v.gap() + int32(i%v.st.cols)*(w+v.gap())
	y := v.gap() + int32(i/v.st.cols)*(h+v.gap()) - v.y
	return win32.Rect{Left: x, Top: y, Right: x + w, Bottom: y + h}
}

func (v *TileView) reveal(i int) {
	if i < 0 || i >= v.st.n {
		return
	}
	r, view := v.rect(i), win32.ClientRect(v.hwnd).Height()
	switch {
	case r.Top < v.gap():
		v.scrollTo(v.y + r.Top - v.gap())
	case r.Bottom+v.gap() > view:
		v.scrollTo(v.y + r.Bottom + v.gap() - view)
	}
}

// At returns the tile at pt, or -1.
func (v *TileView) At(pt win32.Point) int {
	from, to := v.Visible()
	for i := from; i < to; i++ {
		if r := v.rect(i); pt.X >= r.Left && pt.X < r.Right && pt.Y >= r.Top && pt.Y < r.Bottom {
			return i
		}
	}
	return -1
}

func (v *TileView) announce() {
	name := v.name
	switch {
	case v.st.n == 0:
		name += ". " + v.empty
	case v.st.caret >= 0 && v.Tile != nil:
		name += ": " + v.Tile(v.st.caret).Name
		if v.st.sel[v.st.caret] {
			name += ", selected"
		}
	}
	win32.SetAccessibleName(v.hwnd, name)
}

func (v *TileView) apply(s tileState, reveal bool) {
	changed := !slices.Equal(s.selected(), v.st.selected())
	v.st = s
	if reveal {
		v.reveal(s.caret)
	}
	v.announce()
	win32.Invalidate(v.hwnd)
	if changed && v.OnSelect != nil {
		v.OnSelect(s.selected())
	}
}

const tileText = win32.DT_SINGLELINE | win32.DT_NOPREFIX | win32.DT_END_ELLIPSIS

func (v *TileView) paint(hdc uintptr, r win32.Rect) {
	pal, sc := v.theme.Palette, v.theme.Scale
	fill(hdc, r, pal.Surface)
	if v.st.n == 0 {
		in := win32.Rect{Left: r.Left + sc.Px(20), Top: r.Top + sc.Px(40), Right: r.Right - sc.Px(20), Bottom: r.Bottom}
		text(hdc, v.theme, v.empty, in, TextBody, pal.TextSecondary, win32.DT_CENTER|win32.DT_WORDBREAK|win32.DT_NOPREFIX)
	}
	from, to := v.Visible()
	for i := from; i < to; i++ {
		v.paintTile(hdc, i)
	}
	if v.drag && v.target >= 0 && v.st.n > 0 { // where a drop goes: before the target, or after the last tile of a row
		at := min(v.target, v.st.n-1)
		t := v.rect(at)
		x := t.Left - v.gap()/2
		if v.target == v.st.n || v.target > 0 && v.target%v.st.cols == 0 && win32.ScreenToClient(v.hwnd, win32.CursorPos()).Y < t.Top {
			t = v.rect(v.target - 1)
			x = t.Right + v.gap()/2
		}
		w := max(sc.Px(3), 2)
		fill(hdc, win32.Rect{Left: x - w/2, Top: t.Top, Right: x - w/2 + w, Bottom: t.Bottom}, pal.Accent)
	}
	edge(hdc, r, pal.Lines, 1)
	if v.focused && v.st.caret < 0 {
		edge(hdc, r, pal.Text, max(sc.Px(2), 1))
	}
}

// edge draws a line of width w inside r.
func edge(hdc uintptr, r win32.Rect, c Color, w int32) {
	fill(hdc, win32.Rect{Left: r.Left, Top: r.Top, Right: r.Right, Bottom: r.Top + w}, c)
	fill(hdc, win32.Rect{Left: r.Left, Top: r.Bottom - w, Right: r.Right, Bottom: r.Bottom}, c)
	fill(hdc, win32.Rect{Left: r.Left, Top: r.Top, Right: r.Left + w, Bottom: r.Bottom}, c)
	fill(hdc, win32.Rect{Left: r.Right - w, Top: r.Top, Right: r.Right, Bottom: r.Bottom}, c)
}

func (v *TileView) paintTile(hdc uintptr, i int) {
	pal, sc := v.theme.Palette, v.theme.Scale
	t, r := v.Tile(i), v.rect(i)
	back, fore, second := pal.Surface, pal.Text, pal.TextSecondary
	line := back
	switch {
	case v.st.sel[i]:
		back, line = pal.Selection, pal.Accent
		if back == pal.Accent { // high contrast
			fore, second = pal.OnAccent, pal.OnAccent
		}
	case i == v.hover:
		back, line = pal.SurfaceAlt, pal.SurfaceAlt
	}
	shape := win32.Rect{Left: r.Left, Top: r.Top, Right: r.Right - 1, Bottom: r.Bottom - 1}
	if v.focused && i == v.st.caret {
		roundRect(hdc, shape, sc.Px(ControlRadius*2), back, pal.Text)
		shape = win32.Rect{Left: shape.Left + 1, Top: shape.Top + 1, Right: shape.Right - 1, Bottom: shape.Bottom - 1}
		line = pal.Text
	}
	roundRect(hdc, shape, sc.Px(ControlRadius*2), back, line)

	pad, side := sc.Px(tilePad), sc.Px(v.size)
	frame := win32.Rect{Left: r.Left + (r.Width()-side)/2, Top: r.Top + pad}
	frame.Right, frame.Bottom = frame.Left+side, frame.Top+side
	w, h := int32(t.W), int32(t.H)
	var bmp *Bitmap
	if v.Picture != nil && t.Error == "" {
		bmp = v.Picture(i)
	}
	if bmp != nil && bmp.w > 0 {
		w, h = bmp.w, bmp.h
	}
	if w <= 0 || h <= 0 {
		w, h = 3, 4
	}
	if t.Rotate%180 != 0 {
		w, h = h, w
	}
	at := Fit(frame, w, h)
	if bmp != nil && bmp.w > 0 {
		bmp.Draw(hdc, at, t.Rotate)
		edge(hdc, at, pal.Lines, 1)
	} else {
		fill(hdc, at, pal.SurfaceAlt)
		edge(hdc, at, pal.Lines, 1)
		if t.Error != "" || bmp != nil {
			text(hdc, v.theme, "No preview", at, TextCaption, pal.TextSecondary, win32.DT_CENTER|win32.DT_VCENTER|win32.DT_SINGLELINE|win32.DT_NOPREFIX)
		}
	}

	// The caption: a sign, the name and the badge in the middle of the first line, the rest below.
	lh := sc.Px(tileCaption) / 2
	row := win32.Rect{Left: r.Left + pad, Top: frame.Bottom + pad, Right: r.Right - pad, Bottom: frame.Bottom + pad + lh}
	mark, mc := "", pal.Success
	switch {
	case t.Good:
		mark = v.theme.Fonts.GlyphText(GlyphCheck)
	case t.Bad:
		mark, mc = v.theme.Fonts.GlyphText(GlyphError), pal.Error
	}
	mw := int32(0)
	if mark != "" {
		mw = sc.Px(20)
	}
	nw, _ := v.theme.Fonts.Measure(t.Caption, TextSmall)
	bw := int32(0)
	if t.Badge != "" {
		bw, _ = v.theme.Fonts.Measure(t.Badge, TextCaption)
		bw += sc.Px(6)
	}
	nw = max(min(nw+1, row.Width()-mw-bw), 0)
	x := row.Left + max((row.Width()-mw-nw-bw)/2, 0)
	if mark != "" {
		style := TextIconSmall
		if !v.theme.Fonts.Glyphs {
			style = TextSmall
		}
		if v.st.sel[i] && fore == pal.OnAccent {
			mc = fore
		}
		text(hdc, v.theme, mark, win32.Rect{Left: x, Top: row.Top, Right: x + sc.Px(16), Bottom: row.Bottom}, style, mc, win32.DT_CENTER|win32.DT_VCENTER|win32.DT_SINGLELINE|win32.DT_NOPREFIX)
	}
	text(hdc, v.theme, t.Caption, win32.Rect{Left: x + mw, Top: row.Top, Right: x + mw + nw, Bottom: row.Bottom}, TextSmall, fore, tileText|win32.DT_VCENTER)
	if t.Badge != "" {
		c := pal.AccentText
		if fore == pal.OnAccent {
			c = fore
		}
		text(hdc, v.theme, t.Badge, win32.Rect{Left: x + mw + nw + sc.Px(6), Top: row.Top, Right: row.Right, Bottom: row.Bottom}, TextCaption, c, tileText|win32.DT_VCENTER)
	}
	row.Top, row.Bottom = row.Bottom, row.Bottom+lh
	text(hdc, v.theme, t.Sub, row, TextCaption, second, tileText|win32.DT_VCENTER|win32.DT_CENTER)
}

const (
	vkA = 'A'
)

func (v *TileView) message(hwnd win32.HWND, msg uint32, wparam, lparam uintptr) (uintptr, bool) {
	ctrl, shift := win32.KeyDown(win32.VK_CONTROL), win32.KeyDown(win32.VK_SHIFT)
	line, page := v.theme.Scale.Px(wheelStep), win32.ClientRect(hwnd).Height()*9/10
	switch msg {
	case win32.WM_GETDLGCODE:
		if m := win32.MsgParam(lparam); m != nil && m.Message == win32.WM_KEYDOWN && m.WParam == win32.VK_RETURN {
			return win32.DLGC_WANTMESSAGE, true
		}
		return win32.DLGC_WANTARROWS, true
	case win32.WM_SIZE:
		if v.hwnd != 0 {
			v.arrange()
		}
		return 0, true
	case win32.WM_KEYDOWN:
		moves := map[uintptr]tileMove{win32.VK_LEFT: moveLeft, win32.VK_RIGHT: moveRight, win32.VK_UP: moveUp, win32.VK_DOWN: moveDown,
			win32.VK_PRIOR: movePageUp, win32.VK_NEXT: movePageDown, win32.VK_HOME: moveHome, win32.VK_END: moveEnd}
		switch m, ok := moves[wparam]; {
		case ok:
			v.apply(v.st.move(m, ctrl, shift), true)
		case wparam == vkA && ctrl:
			s := v.st
			s.sel = map[int]bool{}
			for i := range s.n {
				s.sel[i] = true
			}
			v.apply(s, false)
		case wparam == win32.VK_SPACE && ctrl:
			v.apply(v.st.pick(max(v.st.caret, 0), false, true), true)
		case wparam == win32.VK_SPACE || wparam == win32.VK_RETURN:
			if v.st.caret >= 0 && v.OnOpen != nil {
				v.OnOpen(v.st.caret)
			}
		case wparam == win32.VK_ESCAPE && v.drag:
			v.endDrag(false)
		default:
			return 0, false
		}
		return 0, true
	case win32.WM_MOUSEWHEEL:
		v.scrollTo(v.y - int32(int16(win32.HiWord(wparam)))*line/win32.WHEEL_DELTA)
		return 0, true
	case win32.WM_VSCROLL:
		y := v.y
		switch win32.LoWord(wparam) {
		case win32.SB_LINEUP:
			y -= line
		case win32.SB_LINEDOWN:
			y += line
		case win32.SB_PAGEUP:
			y -= page
		case win32.SB_PAGEDOWN:
			y += page
		case win32.SB_THUMBTRACK:
			y = win32.VScrollTrack(hwnd)
		}
		v.scrollTo(y)
		return 0, true
	case win32.WM_LBUTTONDOWN:
		win32.SetFocus(hwnd)
		v.from = win32.PointParam(lparam)
		i := v.At(v.from)
		if i < 0 {
			return 0, true
		}
		v.pressed = true
		if !v.st.sel[i] || ctrl || shift {
			v.apply(v.st.pick(i, shift, ctrl), false)
			v.pressed = !ctrl && !shift
		}
		win32.SetCapture(hwnd)
		return 0, true
	case win32.WM_LBUTTONDBLCLK:
		if i := v.At(win32.PointParam(lparam)); i >= 0 && v.OnOpen != nil {
			v.OnOpen(i)
		}
		return 0, true
	case win32.WM_MOUSEMOVE:
		at := win32.PointParam(lparam)
		if far := v.theme.Scale.Px(5); v.pressed && !v.drag && v.OnMove != nil && (abs(at.X-v.from.X) > far || abs(at.Y-v.from.Y) > far) {
			v.drag = true
			win32.SetTimer(hwnd, tileTimer, 50)
		}
		if v.drag {
			v.aim(at)
			return 0, true
		}
		if i := v.At(at); i != v.hover {
			if v.hover < 0 {
				win32.TrackMouseLeave(hwnd)
			}
			v.hover = i
			if v.OnHover != nil {
				v.OnHover(i)
			}
			win32.Invalidate(hwnd)
		}
		return 0, true
	case win32.WM_TIMER: // near the edge a drag scrolls
		at, r, near := win32.ScreenToClient(hwnd, win32.CursorPos()), win32.ClientRect(hwnd), v.theme.Scale.Px(40)
		switch {
		case !v.drag:
		case at.Y < near:
			v.scrollTo(v.y - near/3)
			v.aim(at)
		case at.Y > r.Bottom-near:
			v.scrollTo(v.y + near/3)
			v.aim(at)
		}
		return 0, true
	case win32.WM_LBUTTONUP:
		if v.drag {
			v.endDrag(true)
			return 0, true
		}
		if i := v.At(win32.PointParam(lparam)); v.pressed && i >= 0 {
			v.apply(v.st.pick(i, false, false), false)
		}
		v.pressed = false
		win32.ReleaseCapture()
		return 0, true
	case win32.WM_CAPTURECHANGED:
		v.stopDrag()
		return 0, true
	case win32.WM_MOUSELEAVE:
		v.hover = -1
		if v.OnHover != nil {
			v.OnHover(-1)
		}
		win32.Invalidate(hwnd)
		return 0, true
	case win32.WM_SETFOCUS, win32.WM_KILLFOCUS:
		if v.focused = msg == win32.WM_SETFOCUS; v.focused && v.st.caret < 0 && v.st.n > 0 {
			v.st.caret = 0
		}
		v.announce()
		win32.Invalidate(hwnd)
		return 0, true
	}
	return 0, false
}

func (v *TileView) aim(at win32.Point) {
	if to := dropIndex(v.st.n, func(i int) box { r := v.rect(i); return box{r.Left, r.Top, r.Right, r.Bottom} }, at.X, at.Y); to != v.target {
		v.target = to
	}
	win32.Invalidate(v.hwnd)
}

func (v *TileView) stopDrag() {
	if v.drag {
		win32.KillTimer(v.hwnd, tileTimer)
		win32.Invalidate(v.hwnd)
	}
	v.drag, v.pressed, v.target = false, false, -1
}

func (v *TileView) endDrag(drop bool) {
	to := v.target
	v.stopDrag()
	win32.ReleaseCapture()
	if drop && to >= 0 && v.OnMove != nil {
		v.OnMove(to)
	}
}

func abs(n int32) int32 {
	if n < 0 {
		return -n
	}
	return n
}
