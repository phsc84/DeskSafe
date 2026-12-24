//go:build windows

package widget

import "github.com/phsc84/desksafe/internal/gui/win32"

// CardHeight is the height of a CardButton in DIPs.
const CardHeight = 74

// CardButton creates a large button with a glyph, a title and a description below it (DB-2). It is a
// native button, so the keyboard and screen readers know it.
func (p *Panel) CardButton(g Glyph, title, desc string, id uintptr) win32.HWND {
	h := p.add(child{style: TextStrong, styled: true}, "BUTTON", title, win32.WS_TABSTOP|win32.BS_PUSHBUTTON, id)
	win32.SetAccessibleName(h, title+". "+desc)
	paintWith(h, func(hdc uintptr, r win32.Rect) {
		pal, sc := p.theme.Palette, p.theme.Scale
		fill(hdc, r, p.style.Back)
		face, line := pal.Surface, pal.Lines
		if win32.IsHot(h) {
			face, line = pal.SurfaceAlt, pal.AccentText
		}
		shape := win32.Rect{Left: r.Left, Top: r.Top, Right: r.Right - 1, Bottom: r.Bottom - 1}
		if focusShown(h) {
			line = pal.Text
		}
		roundRect(hdc, shape, sc.Px(CardRadius*2), face, line)
		if focusShown(h) {
			in := win32.Rect{Left: shape.Left + 1, Top: shape.Top + 1, Right: shape.Right - 1, Bottom: shape.Bottom - 1}
			roundRect(hdc, in, sc.Px(CardRadius*2)-2, face, line)
		}
		pad := sc.Px(CardPadding)
		icon := win32.Rect{Left: r.Left + pad, Top: r.Top + pad, Right: r.Left + pad + sc.Px(20), Bottom: r.Top + pad + sc.Px(20)}
		style := TextIconSmall
		if !p.theme.Fonts.Glyphs {
			style = TextBody
		}
		text(hdc, p.theme, p.theme.Fonts.GlyphText(g), icon, style, pal.AccentText, win32.DT_CENTER|win32.DT_VCENTER|win32.DT_SINGLELINE|win32.DT_NOPREFIX)
		name := win32.Rect{Left: icon.Right + sc.Px(8), Top: icon.Top, Right: r.Right - pad, Bottom: icon.Bottom}
		text(hdc, p.theme, title, name, TextStrong, pal.Text, win32.DT_VCENTER|win32.DT_SINGLELINE|win32.DT_NOPREFIX|win32.DT_END_ELLIPSIS)
		about := win32.Rect{Left: name.Left, Top: name.Bottom + sc.Px(2), Right: name.Right, Bottom: r.Bottom - sc.Px(4)}
		text(hdc, p.theme, desc, about, TextSmall, pal.TextSecondary, win32.DT_WORDBREAK|win32.DT_NOPREFIX|win32.DT_END_ELLIPSIS)
	})
	return h
}
