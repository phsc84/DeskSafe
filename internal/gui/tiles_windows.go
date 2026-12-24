package gui

import (
	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/gui/widget"
	"github.com/phsc84/desksafe/internal/gui/win32"
)

// tiles shows view.Tiles.
type tiles struct {
	n    *native
	ctl  *widget.TileView
	v    view.Tiles
	over int
}

// ahead is how many tiles out of sight are loaded, too.
const ahead = 60

func newTiles(b *builder, p *widget.Panel, v view.Tiles) *tiles {
	g := &tiles{n: b.n, v: v, over: -1}
	ctl, err := widget.NewTileView(b.n.w.theme, p.HWND(), uintptr(b.id(nil)), v.Name, v.Empty)
	if err != nil {
		return nil
	}
	g.ctl = ctl
	p.Adopt(ctl.HWND())
	ctl.Tile = func(i int) widget.Tile {
		t := g.v.Tile(i)
		return widget.Tile{W: t.W, H: t.H, Rotate: t.Rotate, Caption: t.Caption, Sub: t.Sub, Badge: t.Badge,
			Good: t.Mark == view.OK, Bad: t.Mark == view.Problem, Name: t.Name, Error: t.Error}
	}
	ctl.Picture = func(i int) *widget.Bitmap { return g.n.pics.get(g.v.Tile(i).Key) }
	ctl.OnSelect = func(sel []int) {
		g.v.Selected = sel
		if g.v.Select != nil {
			g.n.do(func() { g.v.Select(sel) })
		}
	}
	ctl.OnOpen = func(i int) {
		if g.v.Open != nil && i < g.v.Count {
			g.n.do(func() { g.v.Open(i) })
		}
	}
	ctl.OnSeen = g.load
	ctl.OnHover = func(i int) {
		g.over = i
		p.PopTip()
	}
	p.TipFunc(ctl.HWND(), func() string {
		if g.over < 0 || g.over >= g.v.Count {
			return ""
		}
		t := g.v.Tile(g.over)
		if t.Tip == "" {
			return t.Name
		}
		return t.Tip
	})
	return g
}

func (g *tiles) set(v view.Tiles) {
	g.v = v
	g.ctl.OnMove = nil
	if v.Move != nil && !g.n.cur.Busy {
		g.ctl.OnMove = func(to int) { g.n.do(func() { g.v.Move(to) }) }
	}
	g.ctl.Set(v.Count, int32(v.Size), v.Selected, v.Empty)
	g.load()
}

// load asks for the pictures: tiles in sight, then the ones after them, then the ones before.
func (g *tiles) load() {
	if g.v.Load == nil || !win32.IsWindow(g.ctl.HWND()) {
		return
	}
	from, to := g.ctl.Visible()
	var list []wanted
	urgent := 0
	add := func(i int) {
		t := g.v.Tile(i)
		if t.Key == "" || t.Error != "" {
			return
		}
		list = append(list, wanted{key: t.Key, ready: g.ctl.Refresh, load: g.v.Load(i)})
	}
	for i := from; i < to; i++ {
		add(i)
	}
	urgent = len(list)
	for i := to; i < min(to+ahead, g.v.Count); i++ {
		add(i)
	}
	for i := from - 1; i >= max(from-ahead/2, 0); i-- {
		add(i)
	}
	g.n.pics.want(list, urgent)
}

func (g *tiles) size(int32) int32 { return g.n.w.theme.Scale.Px(int32(g.v.Size) + 90) }
