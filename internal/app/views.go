package app

import (
	"context"
	"image"

	"github.com/phsc84/desksafe/internal/gui/view"
)

// views is the list of a page, as a table or as thumbnails, with its selection (SPEC-preview section 7).
type views struct {
	sel    []int
	tiles  bool   // thumbnails are offered (PD-6)
	thumbs bool   // and shown
	size   string // of the tiles
	large  int    // 1 + the tile that is shown large, 0 for none (VU-6)
}

var tileSizes = map[string]int{"s": 120, "m": 160, "l": 220}

// bar is the switch between both, nil without thumbnails (VU-1, VU-2).
func (v *views) bar() []view.Block {
	if !v.tiles {
		return nil
	}
	now := "list"
	if v.thumbs {
		now = "thumbs"
	}
	items := []view.Item{view.Label{Text: "Vie&w"},
		view.Field{ID: "view", Kind: view.Radio, Value: now, Set: func(x string) { v.thumbs = x == "thumbs" },
			Options: []view.Option{{Value: "list", Text: "List"}, {Value: "thumbs", Text: "Thumbnails"}}}}
	if v.thumbs {
		items = append(items, view.Label{Text: "Si&ze"}, view.Field{ID: "size", Kind: view.Radio, Value: v.size, Set: func(x string) { v.size = x },
			Options: []view.Option{{Value: "s", Text: "S", Tip: "Small"}, {Value: "m", Text: "M", Tip: "Medium"}, {Value: "l", Text: "L", Tip: "Large"}}})
	}
	return []view.Block{view.Row{ID: "view", Items: items}}
}

// loader makes the picture of a tile; large is for the large view.
type loader func(i int, large bool) func(ctx context.Context) (image.Image, error)

// block is the list itself.
func (v *views) block(t view.Table, tile func(i int) view.Tile, load loader, move func(to int)) view.Block {
	t.ID, t.Selected, t.Select = "list", v.sel, func(sel []int) { v.sel = sel }
	if !v.thumbs {
		return t
	}
	return view.Tiles{ID: "tiles", Name: t.Name, Count: t.Count, Tile: tile, Load: func(i int) func(context.Context) (image.Image, error) { return load(i, false) },
		Selected: t.Selected, Select: t.Select, Open: func(i int) { v.large = i + 1 }, Move: move, Size: tileSizes[v.size], Empty: t.Empty}
}

// showLarge replaces the page with one tile's picture (VU-6); it returns false when none is open.
func (v *views) showLarge(s *view.Screen, n int, tile func(i int) view.Tile, load loader) bool {
	if v.large > n {
		v.large = 0
	}
	if v.large == 0 {
		return false
	}
	i := v.large - 1
	t := tile(i)
	step := func(d int) func() {
		return func() {
			if x := i + d; x >= 0 && x < n {
				v.large, v.sel = x+1, []int{x}
			}
		}
	}
	shut := func() { v.large = 0 }
	s.Key += "-large"
	s.Title, s.Desc, s.Crumbs, s.Drop, s.Focus = join(" · ", t.Caption, t.Sub), "", nil, nil, "large-close"
	pic := view.Picture{ID: "large", Key: t.Key + "/large", Name: t.Name, First: t.Key, Rotate: t.Rotate, Load: load(i, true)}
	if t.Error != "" {
		pic = view.Picture{ID: "large", Name: t.Name, Text: "No preview: " + t.Error}
	}
	s.Blocks = []view.Block{view.Row{ID: "large-bar", Items: []view.Item{
		view.Button{ID: "large-prev", Text: "&Previous", Tip: "Left arrow", Do: step(-1), Disabled: i == 0},
		view.Button{ID: "large-next", Text: "&Next", Tip: "Right arrow", Do: step(1), Disabled: i == n-1},
		view.Label{ID: "large-pos", Text: count(i+1) + " of " + count(n), Quiet: true}, view.Space{},
		view.Button{ID: "large-close", Text: "&Close", Tip: "Esc", Do: shut}}}, pic}
	s.Keys = map[string]func(){"Esc": shut, "Left": step(-1), "Right": step(1)}
	return true
}

// moveKeys are the shortcuts for the selection. In thumbnails, Alt+Left moves it, too (VU-5).
func (v *views) moveKeys(s *view.Screen, up, down view.Button) {
	key(s, "Alt+Up", up)
	key(s, "Alt+Down", down)
	if v.thumbs {
		key(s, "Alt+Left", up)
		key(s, "Alt+Right", down)
	}
}

// proportions are the sides of a page or picture for its tile.
func proportions(w, h float64) (int, int) { return int(w + 0.5), int(h + 0.5) }
