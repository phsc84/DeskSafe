//go:build windows

package widget

import "github.com/phsc84/desksafe/internal/gui/win32"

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
