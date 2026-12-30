package gui

import (
	"slices"
	"strings"

	"github.com/phsc84/desksafe/internal/gui/view"

	"github.com/phsc84/safekit/widget"
	"github.com/phsc84/safekit/win32"
)

// grid shows a view.Table in a list view that asks for the rows in sight only (UI-8).
type grid struct {
	n       *native
	panel   *widget.Panel
	hwnd    win32.HWND
	v       view.Table
	key     string // of its widths: tables of different pages may have the same ID
	fitted  int32
	filling bool // the grid itself changes the list
	told    bool // the change of the selection will be read
	row     int  // the cell under the mouse
	col     int
}

const usualRows = 7 // a table shows at least so many

func newGrid(n *native, p *widget.Panel, v view.Table) *grid {
	g := &grid{n: n, panel: p, v: v, key: n.cur.Key + "/" + v.ID, row: -1, col: -1}
	style := uint32(win32.WS_CHILD | win32.WS_VISIBLE | win32.WS_TABSTOP | win32.WS_GROUP | win32.WS_BORDER | win32.LVS_REPORT | win32.LVS_SHOWSELALWAYS | win32.LVS_OWNERDATA)
	if v.Single {
		style |= win32.LVS_SINGLESEL
	}
	h, err := win32.CreateWindow(0, win32.WC_LISTVIEW, "", style, 0, 0, 0, 0, p.HWND(), 0)
	if err != nil {
		return g
	}
	g.hwnd = h
	p.Adopt(h)
	win32.ListSetupPlain(h, false)
	win32.SetFont(h, n.w.theme.Fonts.Get(widget.TextBody))
	for i, c := range v.Columns {
		win32.ListInsertColumn(h, i, c.Title, n.w.theme.Scale.Px(int32(c.Width)), c.Right)
	}
	widget.StyleListHeader(n.w.theme, h, g.header)
	p.TipFunc(h, g.tip)
	return g
}

// set shows the rows of v; the columns are the same.
func (g *grid) set(v view.Table) {
	if g.hwnd == 0 {
		return
	}
	g.filling = true
	defer func() { g.filling = false }()
	header := win32.ListHeader(g.hwnd)
	for i, c := range v.Columns {
		title := c.Title
		if c.Sort && i == v.SortCol {
			title += map[bool]string{true: " ▼", false: " ▲"}[v.Desc]
		}
		if now, _ := win32.HeaderItem(header, i); now != title {
			win32.HeaderSetText(header, i, title)
		}
	}
	old := g.v.Count
	g.v = v
	if win32.ListItemCount(g.hwnd) != v.Count {
		win32.ListSetCount(g.hwnd, v.Count)
	}
	if !g.told && !slices.Equal(win32.ListSelection(g.hwnd), v.Selected) {
		win32.ListSetSelection(g.hwnd, v.Selected, v.Count)
		if n := len(v.Selected); n > 0 {
			win32.ListShow(g.hwnd, v.Selected[n-1])
			win32.ListShow(g.hwnd, v.Selected[0])
		}
	}
	if (old == 0) != (v.Count == 0) || v.Count == 0 {
		name := v.Name
		if v.Count == 0 && v.Empty != "" {
			name += ". " + v.Empty
		}
		win32.SetAccessibleName(g.hwnd, name)
	} else if win32.ListItemCount(g.hwnd) > 0 && old == v.Count {
		win32.SetAccessibleName(g.hwnd, v.Name)
	}
	win32.Invalidate(g.hwnd)
	g.fit()
}

// size is the least height the grid needs.
func (g *grid) size(int32) int32 {
	n := g.v.Rows
	if n == 0 {
		n = usualRows
	}
	sc := g.n.w.theme.Scale
	return win32.ListViewHeight(g.hwnd, n) + 2*win32.SystemMetric(win32.SM_CXBORDER, uint32(sc)) + sc.Px(2)
}

func (g *grid) place(r win32.Rect) {
	win32.SetWindowPos(g.hwnd, r)
	g.fit()
}

// fit shares the width among the columns that grow, unless the user has set widths.
func (g *grid) fit() {
	width := win32.ClientRect(g.hwnd).Width()
	if width <= 0 || width == g.fitted {
		return
	}
	g.fitted = width
	sc := g.n.w.theme.Scale
	own := g.n.widths[g.key]
	total, parts := int32(0), 0
	for _, c := range g.v.Columns {
		total += sc.Px(int32(c.Width))
		parts += c.Grow
	}
	free := max(width-total, 0)
	for i, c := range g.v.Columns {
		w := sc.Px(int32(c.Width))
		if len(own) == len(g.v.Columns) {
			w = sc.Px(own[i])
		} else if c.Grow > 0 {
			w += free * int32(c.Grow) / int32(parts)
		}
		win32.ListSetColumnWidth(g.hwnd, i, w)
	}
}

// header gets what the user does with the column titles.
func (g *grid) header(code uint32) {
	switch code {
	case win32.HDN_ENDTRACK, win32.HDN_DIVIDERDBLCLICK:
		g.n.w.post(func() { // the list takes the width over after this
			if !win32.IsWindow(g.hwnd) {
				return
			}
			var w []int32
			for i := range g.v.Columns {
				w = append(w, g.n.w.theme.Scale.Dip(win32.ListColumnWidth(g.hwnd, i)))
			}
			g.n.widths[g.key] = w
		})
	case 0:
		const reset = 1
		if win32.ShowMenu(g.n.w.hwnd, win32.CursorPos(), []win32.MenuItem{{ID: reset, Text: "Reset column widths"}}) == reset {
			delete(g.n.widths, g.key)
			g.fitted = 0
			g.fit()
		}
	}
}

func (g *grid) notify(hdr *win32.NMHdr) uintptr {
	switch hdr.Code {
	case win32.LVN_GETDISPINFO:
		d := win32.ListDispInfoOf(hdr)
		if row, col, ok := d.Cell(); ok {
			d.SetText(g.cell(row, col).Text)
		}
	case win32.LVN_ODFINDITEM:
		return ^uintptr(0) // no search by typing
	case win32.NM_CUSTOMDRAW:
		return g.draw(win32.ListDrawOf(hdr))
	case win32.LVN_ITEMCHANGED, win32.LVN_ODSTATECHANGED:
		if !g.filling && !g.told { // one click can bring many of these: read the selection once, after them
			g.told = true
			g.n.w.post(g.selected)
		}
	case win32.LVN_COLUMNCLICK:
		if i := int(win32.ListChangeOf(hdr).SubItem); i >= 0 && i < len(g.v.Columns) && g.v.Columns[i].Sort && g.v.Sort != nil && !g.n.cur.Busy {
			g.n.do(func() { g.v.Sort(i) })
		}
	case win32.NM_DBLCLK:
		g.open(int(win32.ListChangeOf(hdr).Item))
	case win32.LVN_HOTTRACK:
		c := win32.ListChangeOf(hdr)
		if row, col := int(c.Item), int(c.SubItem); row != g.row || col != g.col {
			g.row, g.col = row, col
			g.panel.PopTip()
		}
	}
	return 0
}

// selected tells the page what is selected now, if that has changed.
func (g *grid) selected() {
	g.told = false
	if !win32.IsWindow(g.hwnd) || g.v.Select == nil {
		return
	}
	if sel := win32.ListSelection(g.hwnd); !slices.Equal(sel, g.v.Selected) {
		g.n.do(func() { g.v.Select(sel) })
	}
}

// all is Ctrl+A.
func (g *grid) all() {
	if g.v.Single || g.v.Count == 0 {
		return
	}
	sel := make([]int, g.v.Count)
	for i := range sel {
		sel[i] = i
	}
	win32.ListSetSelection(g.hwnd, sel, len(sel))
}

// open is a double click or Enter.
func (g *grid) open(i int) {
	if i >= 0 && i < g.v.Count && g.v.Open != nil && !g.n.cur.Busy {
		g.n.do(func() { g.v.Open(i) })
	}
}

func (g *grid) rec(i int) view.Rec {
	if i < 0 || i >= g.v.Count {
		return view.Rec{}
	}
	return g.v.Row(i)
}

func (g *grid) cell(row, col int) view.Cell {
	r := g.rec(row)
	if col < 0 || col >= len(r.Cells) {
		return view.Cell{}
	}
	return r.Cells[col]
}

// tip is what is cut off in the cell under the mouse, and what else there is to say about the row.
func (g *grid) tip() string {
	row, col := win32.ListCell(g.hwnd, win32.ScreenToClient(g.hwnd, win32.CursorPos()))
	if row < 0 || row >= g.v.Count || col < 0 {
		return ""
	}
	c, r := g.cell(row, col), g.rec(row)
	var out []string
	w, _ := g.n.w.theme.Fonts.Measure(c.Text, widget.TextBody)
	if w > win32.ListColumnWidth(g.hwnd, col)-g.n.w.theme.Scale.Px(12) && !strings.Contains(r.Tip, c.Text) {
		out = append(out, c.Text)
	}
	if r.Tip != "" {
		out = append(out, r.Tip)
	}
	return strings.Join(out, "\n")
}

func (g *grid) draw(cd *win32.NMLVCustomDraw) uintptr {
	t := g.n.w.theme
	switch cd.DrawStage {
	case win32.CDDS_PREPAINT:
		if g.v.Count == 0 && g.v.Empty != "" {
			return win32.CDRF_NOTIFYPOSTPAINT
		}
		return win32.CDRF_NOTIFYITEMDRAW
	case win32.CDDS_POSTPAINT:
		r := win32.ClientRect(g.hwnd)
		r.Top += win32.WindowRect(win32.ListHeader(g.hwnd)).Height() + t.Scale.Px(30)
		r.Left, r.Right = r.Left+t.Scale.Px(20), r.Right-t.Scale.Px(20)
		widget.DrawText(cd.HDC, t, g.v.Empty, r, widget.TextBody, t.Palette.TextSecondary, win32.DT_CENTER|win32.DT_WORDBREAK|win32.DT_NOPREFIX)
	case win32.CDDS_ITEMPREPAINT:
		return win32.CDRF_NOTIFYSUBITEMDRAW
	case win32.CDDS_ITEMPREPAINT | win32.CDDS_SUBITEM:
		c := g.cell(int(cd.ItemSpec), int(cd.SubItem))
		cd.ClrText = uint32(toneColor(t.Palette, c.Tone, c.Quiet))
		style := widget.TextBody
		if c.Strong {
			style = widget.TextStrong
		}
		if c.Path && c.Text != "" && !win32.HighContrastOn() {
			g.drawPath(cd, c, style)
			return win32.CDRF_SKIPDEFAULT
		}
		win32.SelectFont(cd.HDC, t.Fonts.Get(style))
		return win32.CDRF_NEWFONT
	}
	return win32.CDRF_DODEFAULT
}

// drawPath draws a path that is too long without its start, so the folder a file is in stays readable.
func (g *grid) drawPath(cd *win32.NMLVCustomDraw, c view.Cell, style widget.TextStyle) {
	t := g.n.w.theme
	r := win32.ListSubItemRect(g.hwnd, int(cd.ItemSpec), int(cd.SubItem))
	if cd.SubItem == 0 {
		r.Right = r.Left + win32.ListColumnWidth(g.hwnd, 0)
	}
	back, fore := t.Palette.Surface, toneColor(t.Palette, c.Tone, c.Quiet)
	if win32.ListIsSelected(g.hwnd, int(cd.ItemSpec)) { // as Windows draws the other cells of the row
		system := func(index int32) widget.Color { return widget.Color(win32.SysColor(index)) }
		back, fore = system(win32.COLOR_BTNFACE), system(win32.COLOR_BTNTEXT)
		if win32.Focus() == g.hwnd {
			back, fore = system(win32.COLOR_HIGHLIGHT), system(win32.COLOR_HIGHLIGHTTEXT)
		}
	}
	widget.FillRect(cd.HDC, r, back)
	r.Left, r.Right = r.Left+t.Scale.Px(6), r.Right-t.Scale.Px(6)
	fits := func(s string) bool { w, _ := t.Fonts.Measure(s, style); return w <= r.Width() }
	text := c.Text
	if !fits(text) {
		runes := []rune(c.Text)
		from, to := 0, len(runes) // the least that has to go
		for from < to {
			if mid := (from + to) / 2; fits("…" + string(runes[mid:])) {
				to = mid
			} else {
				from = mid + 1
			}
		}
		text = "…" + string(runes[from:])
	}
	widget.DrawText(cd.HDC, t, text, r, style, fore, win32.DT_SINGLELINE|win32.DT_VCENTER|win32.DT_NOPREFIX)
}

func toneColor(p widget.Palette, t view.Tone, quiet bool) widget.Color {
	switch t {
	case view.OK:
		return p.Success
	case view.Warning:
		return p.Warning
	case view.Problem:
		return p.Error
	}
	if quiet {
		return p.TextSecondary
	}
	return p.Text
}
