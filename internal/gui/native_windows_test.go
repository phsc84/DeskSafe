package gui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phsc84/desksafe/internal/guard"
	"github.com/phsc84/desksafe/internal/gui/view"

	"golang.org/x/sys/windows"

	"github.com/phsc84/safekit/guitest"
	"github.com/phsc84/safekit/widget"
	"github.com/phsc84/safekit/win32"
)

// fakeSource shows made-up pages with every kind of block.
type fakeSource struct {
	f       view.Front
	at      string
	pages   map[string]func() view.Screen
	log     []string
	closing int
	hidden  bool
	value   map[string]string
	sel     []int
	busy    bool
	count   int
	drops   []string
	open    bool
	paths   bool // the new names are drawn as paths
}

func newFake(f view.Front) *fakeSource {
	s := &fakeSource{f: f, at: "cards", value: map[string]string{"level": "2", "keep": "1", "name": "scan"}, sel: []int{1}, count: 400}
	s.pages = map[string]func() view.Screen{"cards": s.cards, "list": s.list, "tiles": s.tiles, "form": s.form, "picture": s.picture}
	return s
}

func (s *fakeSource) note(f string, args ...any) func() {
	return func() { s.log = append(s.log, fmt.Sprintf(f, args...)) }
}
func (s *fakeSource) goTo(p string) func() { return func() { s.at = p } }

func (s *fakeSource) Nav() []view.NavItem {
	return []view.NavItem{{ID: "cards", Text: "Overview", Tip: "Alt+0", Glyph: 0xE80F, Do: s.goTo("cards")}, {Text: "PDF"},
		{ID: "tiles", Text: "Edit pages", Tip: "Alt+1", Glyph: 0xE7C3, Do: s.goTo("tiles")}, {ID: "form", Text: "Archive (PDF/A)", Glyph: 0xE7B8, Do: s.goTo("form")},
		{Text: "Files"}, {ID: "list", Text: "Rename", Glyph: 0xE8AC, Do: s.goTo("list")}}
}
func (s *fakeSource) Foot() []view.Button {
	return []view.Button{{Text: "Version 0.9 (test)"}, {ID: "about", Text: "Licences…", Link: true, Do: s.note("about")}}
}
func (s *fakeSource) Screen() view.Screen {
	c := s.pages[s.at]()
	c.Key, c.Nav = s.at, s.at
	c.Drop = func(p []string) { s.drops = p }
	c.Busy = s.busy
	return c
}
func (s *fakeSource) Closing()      { s.closing++; s.f.Close() }
func (s *fakeSource) Closed()       {}
func (s *fakeSource) Used()         {}
func (s *fakeSource) Hidden(h bool) { s.hidden = h }

func (s *fakeSource) cards() view.Screen {
	c := func(id, title, desc string) view.Card {
		return view.Card{ID: id, Title: title, Desc: desc, Glyph: 0xE7C3, Do: s.goTo("form")}
	}
	return view.Screen{Title: "Overview", Desc: "Drop files here or choose a tool. Everything stays on this PC.", Blocks: []view.Block{
		view.Text{Text: "PDF", Style: view.Strong},
		view.Cards{ID: "pdf", Cards: []view.Card{c("a", "Merge", "Put several PDFs and pictures into one PDF"), c("b", "Edit pages", "Move, turn, delete and extract pages"),
			c("c", "Compress", "Make a PDF smaller, without or with loss of quality"), c("d", "Archive (PDF/A)", "Convert to PDF/A for long-term storage")}},
		view.Text{Text: "Pictures", Style: view.Strong},
		view.Cards{ID: "img", Cards: []view.Card{c("e", "Convert", "Between JPEG and PNG, from HEIC"), c("f", "Resize", "To a share of the size")}},
	}}
}

func (s *fakeSource) choose(id string) func(string) { return func(v string) { s.value[id] = v } }

func (s *fakeSource) list() view.Screen {
	bs := func(id, text string, off bool) view.Button {
		return view.Button{ID: id, Text: text, Disabled: off, Do: s.note("%s", id)}
	}
	return view.Screen{Title: "Rename", Desc: "Give many files new names by rules.", Focus: "files",
		Keys: map[string]func(){"Ctrl+O": s.note("Ctrl+O"), "Del": s.note("Del"), "/": s.note("/"), "Alt+Up": s.note("Alt+Up")},
		Blocks: []view.Block{
			view.Row{ID: "top", Items: []view.Item{bs("add", "&Add files…", false), bs("folder", "Add &folder…", false), view.Space{}, view.Button{ID: "clear", Text: "Clear list", Link: true, Do: s.note("clear")}}},
			view.Beside{Main: []view.Block{view.Table{ID: "files", Name: "Files", Count: s.count, Rows: 6, Empty: "Drop files here",
				Columns: []view.Column{{Title: "Name", Width: 180, Grow: 1, Sort: true}, {Title: "New name", Width: 180, Grow: 1}, {Title: "Size", Width: 70, Right: true, Sort: true}, {Title: "Result", Width: 110}},
				Row: func(i int) view.Rec {
					return view.Rec{Cells: []view.Cell{{Text: fmt.Sprintf("IMG_%04d.jpg", i)}, {Text: fmt.Sprintf("Holiday %d.jpg", i), Strong: i%3 == 0, Path: s.paths}, {Text: "1.2 MB", Quiet: true},
						{Text: []string{"", "Name is taken", "renamed"}[i%3], Tone: []view.Tone{0, view.Problem, view.OK}[i%3]}}, Tip: `C:\Pictures\IMG.jpg`}
				},
				Selected: s.sel, Select: func(sel []int) { s.sel = sel }, Open: func(i int) { s.note("open %d", i)() }, Sort: func(c int) { s.note("sort %d", c)() }, SortCol: 0}},
				Side: []view.Block{view.Buttons{Rows: [][]view.Button{{bs("up", "Move up", len(s.sel) == 0), bs("down", "Move down", len(s.sel) == 0)}, {bs("remove", "Remove", len(s.sel) == 0)}, {}, {bs("undo", "Undo", true), bs("redo", "Redo", true)}}},
					view.Text{Text: fmt.Sprintf("%d selected", len(s.sel)), Style: view.Small, Quiet: true}}},
			view.Form{ID: "rule", Lines: []view.Line{
				{Label: "&Search for", Items: []view.Item{view.Field{ID: "name", Value: s.value["name"], Set: s.choose("name"), Enter: s.note("enter")}, view.Field{ID: "keep", Kind: view.Check, Text: "&Match case", Value: s.value["keep"], Set: s.choose("keep")}}, Note: "The expression has no end: ( is missing its ).", Tone: view.Problem},
				{Label: "Replace with", Items: []view.Item{view.Field{ID: "with", Value: s.value["with"], Set: s.choose("with")}}}}},
		},
		Foot: &view.Foot{Tone: view.OK, Text: "12 files renamed.", Buttons: []view.Button{{ID: "show", Text: "Show in Explorer", Do: s.note("show")}}},
	}
}

func picture(w, h int, c color.Color) image.Image {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(m, m.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	draw.Draw(m, image.Rect(w/8, h/8, w/2, h/6), image.NewUniform(color.Black), image.Point{}, draw.Src)
	return m
}

func (s *fakeSource) tiles() view.Screen {
	var side [][]view.Button
	for _, r := range [][]string{{"Open"}, {}, {"Move up", "Move down"}, {"To top", "To bottom"}, {"Rotate left", "Rotate right"}, {"Delete", "Reverse all"}, {}, {"Undo", "Redo"}, {"Reset"}} {
		var row []view.Button
		for _, b := range r {
			row = append(row, view.Button{ID: b, Text: b, Do: s.note("%s", b)})
		}
		side = append(side, row)
	}
	return view.Screen{Title: "Edit pages", Crumbs: []view.Crumb{{Text: "Overview", Do: s.goTo("cards")}}, Blocks: []view.Block{
		view.Beside{Main: []view.Block{view.Tiles{ID: "pages", Name: "Pages", Count: 30, Size: 120, Selected: s.sel, Select: func(sel []int) { s.sel = sel }, Move: func(to int) { s.note("move %d", to)() },
			Tile: func(i int) view.Tile {
				t := view.Tile{Key: fmt.Sprint("p", i), W: 210, H: 297, Rotate: i % 4 * 90, Caption: fmt.Sprint(i + 1), Name: fmt.Sprint("Page ", i+1)}
				if i == 2 {
					t.Key, t.Error, t.Mark = "", "This page has an error", view.Problem
				}
				return t
			},
			Load: func(i int) func(context.Context) (image.Image, error) {
				return func(context.Context) (image.Image, error) {
					return picture(210, 297, color.RGBA{250, uint8(255 - i*6), 200, 255}), nil
				}
			}}}, Side: []view.Block{view.Buttons{Rows: side}}},
		view.Row{ID: "do", Items: []view.Item{view.Button{ID: "save", Text: "&Save as…", Primary: true, Do: s.note("save")}, view.Button{ID: "extract", Text: "Save &selection as…"}, view.Space{}, view.Label{Text: "30 pages", Quiet: true}}},
	}}
}

func (s *fakeSource) picture() view.Screen {
	return view.Screen{Title: "Page 3 of 30", Keys: map[string]func(){"Esc": s.goTo("tiles")}, Blocks: []view.Block{
		view.Row{Items: []view.Item{view.Button{ID: "prev", Text: "Previous"}, view.Button{ID: "next", Text: "Next"}, view.Space{}, view.Button{ID: "close", Text: "Close", Do: s.goTo("tiles")}}},
		view.Picture{ID: "big", Key: "big3", Name: "Page 3", First: "p3", Load: func(context.Context) (image.Image, error) { return picture(900, 1200, color.White), nil }}}}
}

func (s *fakeSource) form() view.Screen {
	long := "This text is as long as a whole sentence that explains something, so that it needs more than one line in a small window, and it does so without being cut off anywhere."
	return view.Screen{Title: "Archive (PDF/A)", Desc: long, Blocks: []view.Block{
		view.Text{ID: "warn", Text: long, Tone: view.Warning},
		view.Form{ID: "opts", Lines: []view.Line{
			{Label: "Level", Items: []view.Item{view.Field{ID: "level", Kind: view.Radio, Value: s.value["level"], Set: s.choose("level"), Options: []view.Option{{Value: "1", Text: "Light", Tip: ""}, {Value: "2", Text: "Medium", Tip: ""}, {Value: "3", Text: "Strong", Tip: "Visible loss"}}}}, Note: long},
			{Label: "Format", Items: []view.Item{view.Field{ID: "format", Kind: view.Choice, Value: "png", Set: s.choose("format"), Options: []view.Option{{Value: "jpeg", Text: "JPEG", Tip: ""}, {Value: "png", Text: "PNG", Tip: ""}}}, view.Label{Text: "Quality"}, view.Field{ID: "q", Width: 60, Value: "80", Set: s.choose("q")}}},
			{Label: "Password", Items: []view.Item{view.Field{ID: "secret", Kind: view.Secret, Name: "Password"}, view.Button{ID: "unlock", Text: "Unlock", Do: func() { s.note("%s", s.f.Secret("secret"))() }}}}}},
		view.Box{ID: "box", Blocks: []view.Block{view.Text{Text: "Result", Style: view.Strong}, view.Facts{ID: "facts", Items: []view.Fact{{Name: "File", Text: `C:\Users\someone\Documents\` + strings.Repeat(`folder\`, 14) + "file.pdf", Mono: true, Buttons: []view.Button{{ID: "copy", Text: "Copy"}}}, {Name: "Size", Text: "1.2 MB"}}}}},
		view.Fold{ID: "more", Title: "More options", Open: s.open, Toggle: func() { s.open = !s.open }, Blocks: []view.Block{view.Text{Text: long, Quiet: true}, view.Progress{ID: "p", Name: "Files", Value: 0.4}}},
	}, Foot: &view.Foot{Running: true, Progress: -1, Text: "Converting file 3 of 12…", Buttons: []view.Button{{ID: "cancel", Text: "Cancel", Do: s.note("cancel")}}}}
}

func newTest(t *testing.T) (*native, *fakeSource) {
	t.Helper()
	guitest.Thread(t)
	if err := initThread(); err != nil {
		t.Fatal(err)
	}
	var s *fakeSource
	n, err := newNative(Options{Source: func(f view.Front) view.Source { s = newFake(f); return s }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if !n.ended {
			n.w.destroy()
		}
	})
	n.renderNow()
	win32.ShowWindow(n.w.hwnd, win32.SW_SHOWNOACTIVATE)
	return n, s
}

func (n *native) until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline, late := time.Now().Add(time.Minute), false // the race detector makes it many times slower
	win32.SetTimer(n.w.hwnd, 99, 20)
	defer win32.KillTimer(n.w.hwnd, 99)
	if err := loop(n.preview, func() bool {
		n.watchFocus()
		late = time.Now().After(deadline)
		return late || ok()
	}); err != nil {
		t.Fatal(err)
	}
	if late {
		t.Fatal("not reached: " + what)
	}
}

func (n *native) show(t *testing.T, s *fakeSource, page string) {
	t.Helper()
	n.do(s.goTo(page))
	n.until(t, page, func() bool { return !n.dirty && n.cur.Key == page })
}

// checkLayout: no control outside its parent, none on top of another, no text cut off without a tip.
func checkLayout(t *testing.T, n *native, where string) {
	t.Helper()
	var walk func(h win32.HWND)
	walk = func(h win32.HWND) {
		parent := win32.WindowRect(h)
		var rects []win32.Rect
		var texts []string
		for _, c := range win32.ChildWindows(h) {
			class := win32.Class(c)
			if !win32.IsWindowVisible(c) || class == "SysHeader32" || class == "Edit" && win32.Class(h) != "SafekitPanel" {
				continue
			}
			r, label := win32.WindowRect(c), class+" "+win32.Text(c)
			if r.Width() <= 0 && win32.Text(c) != "" || r.Left < parent.Left || r.Right > parent.Right {
				t.Errorf("%s: %q at %v is outside of %v", where, label, r, parent)
			}
			if h != n.body.HWND() && (r.Top < parent.Top || r.Bottom > parent.Bottom) {
				t.Errorf("%s: %q at %v is higher than its card %v", where, label, r, parent)
			}
			for i, o := range rects {
				if r.Left < o.Right && o.Left < r.Right && r.Top < o.Bottom && o.Top < r.Bottom {
					t.Errorf("%s: %q covers %q", where, label, texts[i])
				}
			}
			if r.Width() > 0 && r.Height() > 0 {
				rects, texts = append(rects, r), append(texts, label)
			}
			if style := win32.Style(c); class == "Edit" && style&win32.ES_MULTILINE != 0 && style&win32.WS_VSCROLL == 0 {
				style := widget.TextBody
				if strings.Contains(label, `\`) { // paths are in the narrower font
					style = widget.TextMono
				}
				_, line := n.w.theme.Fonts.Measure("Ag", style)
				if h := win32.EditLines(c, r.Width()) * line; h > r.Height()+1 {
					t.Errorf("%s: %q is %d high and needs %d", where, label, r.Height(), h)
				}
			}
			if class == "Button" && (win32.Style(c)&0xF == win32.BS_AUTOCHECKBOX || win32.Style(c)&0xF == win32.BS_AUTORADIOBUTTON) {
				if h := n.w.theme.Fonts.MeasureWrapped(plain(win32.Text(c)), widget.TextBody, r.Width()-n.w.theme.Scale.Px(20)); h > r.Height() {
					t.Errorf("%s: %q is cut off", where, label)
				}
			}
			if class != "SysListView32" && class != "ComboBox" {
				walk(c)
			}
		}
	}
	if !win32.IsWindowVisible(n.w.hwnd) {
		t.Fatal("nothing to check: the window is not shown")
	}
	walk(n.w.hwnd)
}

func plain(s string) string { s, _ = view.Plain(s); return s }

func TestPagesFit(t *testing.T) {
	n, s := newTest(t)
	for page := range s.pages {
		s.open = page == "form"
		n.show(t, s, page)
		checkLayout(t, n, page+" as it opens")
		if len(n.bodyB.tiles) > 0 || page == "picture" {
			n.until(t, "the pictures", func() bool { return n.pics.get("p1").Shown() || n.pics.get("big3").Shown() })
		}
		for _, dpi := range []widget.Scale{96, 144, 192} {
			n.w.setScale(dpi)
			for _, size := range [][2]int32{{1000, 760}, {820, 600}} {
				resize(t, n.w, dpi, size[0], size[1])
				n.layout()
				where := fmt.Sprint(page, "-", int(dpi)*100/96, "-", size[0])
				checkLayout(t, n, where)
				guitest.Shot(t, n.w.hwnd, where)
			}
		}
		n.w.setScale(96)
	}
}

// Changing pages gives back every window, font, brush and bitmap.
func TestHandles(t *testing.T) {
	n, s := newTest(t)
	turn := func(k int) {
		for range k {
			for _, p := range []string{"list", "tiles", "form", "cards"} {
				n.show(t, s, p)
			}
		}
	}
	turn(3)
	n.until(t, "pictures", func() bool { return n.pics.get("p1").Shown() })
	gdi, user := win32.GuiResources()
	turn(20)
	if g, u := win32.GuiResources(); g > gdi+40 || u > user+5 { // pictures are kept
		t.Errorf("after 80 page changes: GDI %d → %d, USER %d → %d", gdi, g, user, u)
	}
}

func press(h win32.HWND, vk uintptr) {
	win32.PostMessage(h, win32.WM_KEYDOWN, vk, 0) //nolint:errcheck // a test
}

func logged(s *fakeSource, what string) func() bool {
	return func() bool { return slices.Contains(s.log, what) }
}

func TestKeysAndTyping(t *testing.T) {
	n, s := newTest(t)
	n.show(t, s, "list")
	lv, f := n.bodyB.focus["files"], n.bodyB.focus["name"]
	win32.SetFocus(lv)
	if n.focused() != lv {
		t.Skip("the test window can't take the focus")
	}
	press(lv, win32.VK_DELETE)
	n.until(t, "Del in the list", logged(s, "Del"))
	s.log = nil
	win32.SetFocus(f)
	win32.SetText(f, "")
	n.until(t, "empty", func() bool { return s.value["name"] == "" && !n.dirty })
	win32.PostMessage(f, win32.WM_CHAR, 'a', 0) //nolint:errcheck // a test
	win32.PostMessage(f, win32.WM_CHAR, '/', 0) //nolint:errcheck // a test
	press(f, win32.VK_DELETE)
	press(f, win32.VK_RETURN)
	n.until(t, "Enter", logged(s, "enter"))
	if s.value["name"] != "a/" || logged(s, "Del")() || logged(s, "/")() || n.focused() != f {
		t.Errorf("value %q, log %v", s.value["name"], s.log)
	}
	// The page is built anew: caret and focus stay.
	win32.SetSelection(f, 1, 2)
	n.bodySig = ""
	n.renderNow()
	g := n.bodyB.focus["name"]
	if from, to := win32.Selection(g); g == f || n.focused() != g || from != 1 || to != 2 || win32.Text(g) != "a/" {
		t.Errorf("focus or caret lost: %d–%d %q", from, to, win32.Text(g))
	}
}

func TestTable(t *testing.T) {
	n, s := newTest(t)
	n.show(t, s, "list")
	lv := n.bodyB.focus["files"]
	if got := win32.ListSelection(lv); !slices.Equal(got, []int{1}) {
		t.Fatalf("selected %v", got)
	}
	n.bodyB.grids[lv].all()
	n.until(t, "all selected", func() bool { return len(s.sel) == 400 && !n.dirty })
	win32.ListSetSelection(lv, nil, 400)
	n.until(t, "none selected", func() bool { return len(s.sel) == 0 && !n.dirty })
	if win32.IsEnabled(n.bodyB.focus["remove"]) {
		t.Error("Remove without a selection")
	}
	win32.SetFocus(lv)
	n.do(func() { s.sel = []int{399} })
	n.until(t, "the page", func() bool { return !n.dirty })
	if got := win32.ListSelection(lv); !slices.Equal(got, []int{399}) {
		t.Fatalf("selected %v", got)
	}
	n.do(func() { s.count, s.sel = 3, []int{2} })
	n.until(t, "fewer rows", func() bool { return !n.dirty })
	if got := win32.ListSelection(lv); !slices.Equal(got, []int{2}) {
		t.Fatalf("selected %v", got)
	}
}

// A path is drawn by DeskSafe itself, and has to look like the other cells of its row (SF-134).
func TestPathIsDrawnAsOthers(t *testing.T) {
	n, s := newTest(t)
	n.show(t, s, "list")
	dir := t.TempDir()
	t.Setenv("GUITEST_SHOTS", dir)
	// The background of the cell in row 1, and the colour of its text: the one that is most unlike it.
	look := func(name string) (back, text color.RGBA) {
		lv := n.bodyB.focus["files"]
		win32.RedrawAll(lv)
		guitest.Shot(t, windows.HWND(lv), name)
		f, err := os.Open(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		m, err := png.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		r, count := win32.ListSubItemRect(lv, 1, 1), map[color.RGBA]int{}
		for y := r.Top + 3; y < r.Bottom-3; y++ {
			for x := r.Left + 3; x < r.Right-3; x++ {
				c := color.RGBAModel.Convert(m.At(int(x), int(y))).(color.RGBA)
				if count[c]++; count[c] > count[back] {
					back = c
				}
			}
		}
		far := func(c color.RGBA) (d int) {
			for _, v := range []int{int(c.R) - int(back.R), int(c.G) - int(back.G), int(c.B) - int(back.B)} {
				d += v * v
			}
			return d
		}
		text = back
		for c := range count {
			if far(c) > far(text) {
				text = c
			}
		}
		return back, text
	}
	for name, set := range map[string]func(){
		"plain":    func() { s.sel = nil },
		"selected": func() { s.sel = []int{1}; win32.SetFocus(n.bodyB.focus["files"]) },
		"no focus": func() { s.sel = []int{1}; win32.SetFocus(n.bodyB.focus["name"]) },
	} {
		var back, text [2]color.RGBA
		for i, paths := range []bool{false, true} {
			n.do(func() { s.paths = paths; set() })
			n.until(t, name, func() bool { return !n.dirty })
			back[i], text[i] = look(fmt.Sprint(name, i))
		}
		t.Log(name, back, text)
		if back[0] != back[1] || text[0] != text[1] {
			t.Errorf("%s: background and text %v %v, a path %v %v", name, back[0], text[0], back[1], text[1])
		}
	}
}

// The result line is always there and as high without a result, with one and while a job runs: the page
// keeps its room (UI-5).
func TestResultLineStays(t *testing.T) {
	n, s := newTest(t)
	var foot *view.Foot
	cards := s.cards
	s.pages["cards"] = func() view.Screen { c := cards(); c.Foot = foot; return c }
	n.show(t, s, "form")
	n.show(t, s, "cards")
	want := win32.WindowRect(n.foot.HWND())
	if !win32.IsWindowVisible(n.foot.HWND()) || want.Height() < n.w.theme.Scale.Px(widget.ButtonHeight) || len(win32.ChildWindows(n.foot.HWND())) != 0 {
		t.Errorf("without a result: %v", want)
	}
	for _, f := range []*view.Foot{{Running: true, Progress: -1, Text: "Renaming…"}, {Tone: view.OK, Text: "Renamed 3 items"},
		{Tone: view.OK, Text: "Saved", Buttons: []view.Button{{ID: "open", Text: "Open"}}}, nil} {
		n.do(func() { foot = f })
		n.until(t, "the result line", func() bool { return !n.dirty })
		if got := win32.WindowRect(n.foot.HWND()); got != want {
			t.Errorf("%+v: %v, was %v", f, got, want)
		}
		checkLayout(t, n, fmt.Sprintf("result line %+v", f))
	}
}

func TestBusyKeepsCancel(t *testing.T) {
	n, s := newTest(t)
	n.show(t, s, "form")
	h := n.bodyB.focus["unlock"]
	win32.SetFocus(h)
	n.do(func() { s.busy = true })
	n.until(t, "busy", func() bool { return !n.dirty })
	if win32.IsEnabled(h) || win32.IsEnabled(n.bodyB.focus["format"]) || !win32.IsEnabled(n.footB.focus["cancel"]) {
		t.Error("only Cancel works while the page is busy")
	}
	win32.SendMessage(n.footB.focus["cancel"], win32.BM_CLICK, 0, 0)
	n.until(t, "cancel", logged(s, "cancel"))
	n.do(func() { s.busy = false })
	n.until(t, "ready", func() bool { return !n.dirty })
	if !win32.IsEnabled(h) || !n.away && n.focused() != h {
		t.Error("the control has no focus again")
	}
}

func TestFieldsGiveTheirValues(t *testing.T) {
	n, s := newTest(t)
	n.show(t, s, "form")
	click := func(id string) { win32.SendMessage(n.bodyB.focus[id], win32.BM_CLICK, 0, 0) }
	click("level=3")
	n.until(t, "radio", func() bool { return s.value["level"] == "3" && !n.dirty })
	if win32.IsChecked(n.bodyB.focus["level=2"]) || win32.Style(n.bodyB.focus["level=3"])&win32.WS_TABSTOP == 0 || win32.Style(n.bodyB.focus["level=2"])&win32.WS_TABSTOP != 0 {
		t.Error("the radio buttons don't show the value")
	}
	win32.SetText(n.bodyB.focus["secret"], "päss wörd")
	click("unlock")
	n.until(t, "the password", logged(s, "päss wörd"))
	if win32.Text(n.bodyB.focus["secret"]) != "" {
		t.Error("the password is still in the field")
	}
	n.show(t, s, "list")
	click("keep")
	n.until(t, "check", func() bool { return s.value["keep"] == "" })
}

func TestTabStops(t *testing.T) {
	n, s := newTest(t)
	for page := range s.pages {
		n.show(t, s, page)
		stops := guitest.TabStops(n.w.hwnd)
		if len(stops) < 3 {
			t.Errorf("%s: %d tab stops", page, len(stops))
		}
		for _, h := range stops {
			if win32.Class(h) == "Button" && win32.Text(h) == "" {
				t.Errorf("%s: a button without a text", page)
			}
		}
	}
}

func TestPlaceAndClose(t *testing.T) {
	n, s := newTest(t)
	var got []Place
	n.opt.SavePlace = func(p Place) { got = append(got, p) }
	width, height := n.w.theme.Scale.Px(1000), n.w.theme.Scale.Px(700)
	win32.SetWindowPos(n.w.hwnd, win32.Rect{Left: 30, Top: 40, Right: 30 + width, Bottom: 40 + height})
	n.savePlace()
	if len(got) != 1 || got[0].Width != int(width) || got[0].Height != int(height) || got[0].Maximized {
		t.Fatalf("%+v", got)
	}
	n.opt.Place = &Place{X: 90000, Y: 90000, Width: 900, Height: 700}
	n.showFirst()
	if r := win32.WindowRect(n.w.hwnd); r.Left > 80000 {
		t.Errorf("on no screen: %+v", r)
	}
	win32.PostMessage(n.w.hwnd, win32.WM_CLOSE, 0, 0) //nolint:errcheck // a test
	n.until(t, "closed", func() bool { return n.ended })
	if s.closing != 1 || len(got) != 2 {
		t.Errorf("closing %d, places %d", s.closing, len(got))
	}
}

// A panic in a page or the window ends the loop with an error, also from inside a control's message (AR-6).
func TestPanicEndsTheLoop(t *testing.T) {
	n, s := newTest(t)
	n.show(t, s, "list")
	n.bodyB.fns[1] = func(uint16) { panic("a bug") }
	n.w.post(func() { win32.SendMessage(n.body.HWND(), win32.WM_COMMAND, 1, 0) })
	err := guard.Call(func() error { return loop(n.preview, func() bool { return n.ended }) })
	if !errors.Is(err, guard.ErrPanic) || !strings.Contains(string(guard.Stack(err)), "TestPanicEndsTheLoop") {
		t.Errorf("%v", err)
	}
}
