package gui

import (
	"slices"

	"github.com/phsc84/desksafe/internal/gui/view"

	"github.com/phsc84/safekit/widget"
	"github.com/phsc84/safekit/win32"
)

// Sizes in DIPs.
const (
	lineHeight = 20
	cellGap    = 8
	flowGap    = 6
	iconWidth  = 24
	fillLeast  = 120 // of a cell that fills its line in a row that wraps
)

// stack lays out controls from top to bottom in rows of cells. Text is measured at the width it gets,
// so a row grows with its text and follows the width of the window and the scale.
type stack struct {
	t     *widget.Theme
	panel *widget.Panel
	rows  []*row
	// placed is where the last place has put the cells.
	placed []win32.Rect
	// moving, when set, is called before a control moves.
	moving func()
}

// row is a line of cells at least min DIPs high, with a gap above it. One that wraps continues on the
// next line when there is no room.
type row struct {
	cells    []cell
	min, gap int32
	hidden   bool
	wraps    bool
}

// cell is a control in a row: of a width in DIPs, as wide as its text (auto), or filling what the
// others leave.
type cell struct {
	hwnd win32.HWND
	// text cells show the control's text in style; wrap lets it break into lines.
	style  widget.TextStyle
	wrap   bool
	auto   bool
	pad    int32 // added to auto
	raw    bool  // & is a character of the text
	dip    int32
	fill   bool
	weight int32
	// height of a control lower than its row, in DIPs; top puts it at the row's top instead of its middle.
	height int32
	top    bool
	// In a row that wraps: space pushes what follows to the right, stay keeps the cell on the line of the one
	// before.
	space, stay bool
	// pull moves it to the left by so many DIPs: closer to the cell before, further from the next.
	pull int32
	// size, when set, is the height in pixels the cell needs at a width.
	size func(width int32) int32
	// place, when set, places the cell instead of moving hwnd.
	place func(r win32.Rect)
}

func newStack(t *widget.Theme, p *widget.Panel) *stack { return &stack{t: t, panel: p} }

// add adds a row with gap DIPs above it.
func (s *stack) add(gap, min int32, cells ...cell) *row {
	r := &row{cells: cells, min: min, gap: gap}
	s.rows = append(s.rows, r)
	return r
}

// text is a cell of text that wraps.
func (s *stack) text(text string, style widget.TextStyle, color widget.Color) cell {
	return cell{hwnd: s.panel.Paragraph(text, style, color), style: style, wrap: true, raw: true, fill: true}
}

// para adds a paragraph.
func (s *stack) para(gap int32, text string, style widget.TextStyle, color widget.Color) *row {
	return s.add(gap, 0, s.text(text, style, color))
}

// icon is a cell with a small glyph at the first line; name is what screen readers say.
func (s *stack) icon(g widget.Glyph, color widget.Color, name string) (cell, *widget.Icon) {
	i, err := widget.NewIcon(s.t, s.panel.HWND(), s.panel.Back(), widget.TextIconSmall)
	if err != nil {
		return cell{dip: iconWidth - cellGap}, nil
	}
	s.panel.Adopt(i.HWND())
	i.Set(g, color, widget.NoCircle, name)
	return cell{hwnd: i.HWND(), dip: iconWidth - cellGap, height: lineHeight, top: true}, i
}

// show shows or hides a row.
func (s *stack) show(r *row, shown bool) {
	if r == nil || r.hidden == !shown {
		return
	}
	r.hidden = !shown
	for _, c := range r.cells {
		if c.hwnd != 0 {
			setShown(c.hwnd, shown)
		}
	}
}

// natural is the width of a cell that doesn't fill its row.
func (s *stack) natural(c cell) int32 {
	if !c.auto {
		return s.t.Scale.Px(c.dip)
	}
	text := win32.Text(c.hwnd)
	if !c.raw {
		text, _ = view.Plain(text)
	}
	w, _ := s.t.Fonts.Measure(text, c.style)
	return w + s.t.Scale.Px(c.pad)
}

// line is a part of a row that stands side by side.
type line struct {
	from, to int
	widths   []int32
	push     int   // the cell before which the free room goes, -1 for none
	free     int32 // that room
}

// lines breaks a row into its lines at width.
func (s *stack) lines(width int32, r *row) []line {
	sc, gap := s.t.Scale, s.t.Scale.Px(cellGap)
	natural := make([]int32, len(r.cells))
	for i, c := range r.cells {
		switch {
		case c.space:
			natural[i] = -gap // it takes no room of its own
		case !c.fill:
			natural[i] = s.natural(c)
		case r.wraps:
			natural[i] = sc.Px(fillLeast)
		}
	}
	var out []line
	for from := 0; from < len(r.cells); {
		to, used := from, int32(0)
		for to < len(r.cells) {
			// What stays together goes on the line or on the next one as a whole.
			end, need := to+1, natural[to]
			for end < len(r.cells) && r.cells[end].stay {
				need += gap + natural[end]
				end++
			}
			if to > from {
				need += gap
			}
			if r.wraps && to > from && used+need > width {
				break
			}
			used += need
			to = end
		}
		l := line{from: from, to: to, widths: slices.Clone(natural[from:to]), push: -1}
		parts, fills := int32(0), int32(0)
		for i := from; i < to; i++ {
			if c := r.cells[i]; c.fill {
				parts += max(c.weight, 1)
				fills += natural[i]
			} else if c.space {
				l.push = i - from
			}
		}
		free := max(width-used, 0)
		if parts > 0 {
			for i := from; i < to; i++ {
				if c := r.cells[i]; c.fill {
					l.widths[i-from] = (free + fills) * max(c.weight, 1) / parts
				}
			}
			free = 0
		}
		for i := range l.widths { // nothing is wider than the row
			l.widths[i] = min(l.widths[i], width)
		}
		l.free = free
		out = append(out, l)
		from = to
	}
	return out
}

func (s *stack) heightOf(r *row, l line) int32 {
	sc := s.t.Scale
	h := sc.Px(r.min)
	for i, c := range r.cells[l.from:l.to] {
		h = max(h, sc.Px(c.height))
		switch {
		case c.size != nil:
			h = max(h, c.size(l.widths[i]))
		case c.wrap:
			if text := win32.Text(c.hwnd); text != "" {
				h = max(h, s.t.Fonts.MeasureWrapped(text, c.style, max(l.widths[i], sc.Px(40))))
			}
		}
	}
	return h
}

// height is the height in pixels the rows need at width.
func (s *stack) height(width int32) int32 {
	h := int32(0)
	for _, r := range s.rows {
		if r.hidden {
			continue
		}
		h += s.t.Scale.Px(r.gap)
		for i, l := range s.lines(width, r) {
			if i > 0 {
				h += s.t.Scale.Px(flowGap)
			}
			h += s.heightOf(r, l)
		}
	}
	return h
}

// place lays the rows out from (left, top) at width and returns the height. When a control has moved,
// the panel is painted anew: Windows copies the old pixels of a control that moves, and while the rows
// move one after the other they overlap, so parts of a neighbor would stay on the screen.
func (s *stack) place(left, top, width int32) int32 {
	sc, y := s.t.Scale, top
	var placed []win32.Rect
	for _, r := range s.rows {
		if r.hidden {
			continue
		}
		y += sc.Px(r.gap)
		for k, l := range s.lines(width, r) {
			if k > 0 {
				y += sc.Px(flowGap)
			}
			h, x := s.heightOf(r, l), left
			for i, c := range r.cells[l.from:l.to] {
				if c.space {
					if i == l.push {
						x += l.free
					}
					continue
				}
				cr := win32.Rect{Left: x - sc.Px(c.pull), Top: y, Right: x - sc.Px(c.pull) + l.widths[i], Bottom: y + h}
				if c.height > 0 {
					ch := sc.Px(c.height)
					if !c.top {
						cr.Top += (h - ch) / 2
					}
					cr.Bottom = cr.Top + ch
				}
				placed = append(placed, cr)
				if s.moving != nil && c.hwnd != 0 && !isAt(c.hwnd, s.panel.HWND(), cr) {
					s.moving()
				}
				switch {
				case c.place != nil:
					c.place(cr)
				case c.hwnd != 0:
					win32.SetWindowPos(c.hwnd, cr)
				}
				x += l.widths[i] + sc.Px(cellGap)
			}
			y += h
		}
	}
	if !slices.Equal(placed, s.placed) {
		s.placed = placed
		win32.InvalidateAll(s.panel.HWND())
	}
	return y - top
}

// isAt tells whether the control h is at r in its panel.
func isAt(h, panel win32.HWND, r win32.Rect) bool {
	at := win32.ClientToScreen(panel, win32.Point{})
	return win32.WindowRect(h) == win32.Rect{Left: at.X + r.Left, Top: at.Y + r.Top, Right: at.X + r.Right, Bottom: at.Y + r.Bottom}
}

// setShown shows or hides a control. A hidden one is also disabled, so the dialog manager skips it.
func setShown(h win32.HWND, shown bool) {
	win32.SetVisible(h, shown)
	win32.Enable(h, shown)
}
