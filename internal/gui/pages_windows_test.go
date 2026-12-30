package gui

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/phsc84/desksafe/internal/app"
	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
	"github.com/phsc84/desksafe/internal/gui/view"

	"github.com/phsc84/safekit/guitest"
	"github.com/phsc84/safekit/widget"
	"github.com/phsc84/safekit/win32"
)

// pageTest is DeskSafe with its real pages in a window.
type pageTest struct {
	*native
	t   *testing.T
	a   *app.App
	dir string
}

func newPages(t *testing.T) *pageTest {
	t.Helper()
	guitest.Thread(t)
	if err := initThread(); err != nil {
		t.Fatal(err)
	}
	a, err := app.New(app.Env{Version: "test", TempRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	n, err := newNative(Options{Source: func(f view.Front) view.Source { return a.Connect(f) }})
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
	return &pageTest{n, t, a, t.TempDir()}
}

func (p *pageTest) put(name string, b []byte) string {
	path := filepath.Join(p.dir, name)
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, b, 0o644); err != nil {
		p.t.Fatal(err)
	}
	return path
}

func (p *pageTest) read(path string) []byte {
	b, err := os.ReadFile(filepath.Join("..", path))
	if err != nil {
		p.t.Fatal(err)
	}
	return b
}

func (p *pageTest) open(tool string) {
	p.t.Helper()
	p.act(func() {
		for _, i := range p.a.Nav() {
			if i.ID == tool {
				i.Do()
			}
		}
	})
}

// act does something the way a control does and waits until it is shown.
func (p *pageTest) act(f func()) {
	p.t.Helper()
	p.do(f)
	p.until(p.t, "the page", func() bool { return !p.dirty })
}

func (p *pageTest) click(id string) {
	p.t.Helper()
	b, ok := p.a.Screen().ButtonOf(id)
	if !ok || b.Disabled {
		p.t.Fatalf("%s: no button %q to press", p.a.Screen().Title, id)
	}
	p.act(b.Do)
}

func (p *pageTest) set(id, v string) {
	p.t.Helper()
	f, ok := p.a.Screen().FieldOf(id)
	if !ok {
		p.t.Fatalf("%s: no field %q", p.a.Screen().Title, id)
	}
	p.act(func() { f.Set(v) })
}

func (p *pageTest) wait(what string, ok func(view.Screen) bool) {
	p.t.Helper()
	p.until(p.t, p.a.Screen().Title+": "+what, func() bool { return !p.dirty && ok(p.a.Screen()) })
}

func (p *pageTest) drop(paths ...string) { p.t.Helper(); p.act(func() { p.a.Screen().Drop(paths) }) }

func (p *pageTest) pick(rows ...int) {
	p.t.Helper()
	l, ok := view.BlockOf[view.Table](p.a.Screen(), "list")
	if !ok {
		p.t.Fatal("no list")
	}
	p.act(func() { l.Select(rows) })
}

func listed(n int) func(view.Screen) bool {
	return func(s view.Screen) bool {
		l, _ := view.BlockOf[view.Table](s, "list")
		g, _ := view.BlockOf[view.Tiles](s, "tiles")
		return max(l.Count, g.Count) >= n && !s.Busy
	}
}

type size struct {
	dpi  widget.Scale
	w, h int32
}

var (
	allSizes = []size{{96, 1000, 760}, {96, 820, 600}, {96, 1700, 900}, {144, 1000, 760}, {144, 820, 600}, {192, 820, 600}}
	fewSizes = []size{{96, 1000, 760}, {192, 820, 600}}
)

// fits checks the page at every scale and in a large and a small window.
func (p *pageTest) fits(where string) { p.t.Helper(); p.fitsAt(where, allSizes) }

func (p *pageTest) fitsAt(where string, sizes []size) {
	p.t.Helper()
	if g, ok := view.BlockOf[view.Tiles](p.a.Screen(), "tiles"); ok && g.Count > 0 {
		p.until(p.t, "the first thumbnail", func() bool { return p.pics.get(g.Tile(0).Key).Shown() })
	}
	for _, c := range sizes {
		p.w.setScale(c.dpi)
		resize(p.t, p.w, c.dpi, c.w, c.h)
		p.layout()
		at := fmt.Sprint(where, "-", int(c.dpi)*100/96, "-", c.w)
		checkLayout(p.t, p.native, at)
		guitest.Shot(p.t, p.w.hwnd, "app-"+at)
	}
	p.w.setScale(96)
}

const long = "A very long folder name, as they come from scanners and other programs & tools"

func (p *pageTest) pictures(folder string) []string {
	var l []string
	for i, c := range []color.RGBA{{220, 90, 60, 255}, {70, 140, 90, 255}, {60, 90, 180, 255}} {
		var b bytes.Buffer
		if err := png.Encode(&b, picture(300+i*100, 400-i*100, c)); err != nil {
			p.t.Fatal(err)
		}
		l = append(l, p.put(filepath.Join(folder, fmt.Sprintf("Photo %d & more.png", i+1)), b.Bytes()))
	}
	return append(l, p.put(filepath.Join(folder, "broken.jpg"), []byte("no")))
}

// The examples of regular expressions stand below their ?, which is closer to its option than to the next,
// and go when the mouse leaves (RN-4).
func TestHint(t *testing.T) {
	p := newPages(t)
	p.open("rename")
	for _, c := range allSizes {
		p.w.setScale(c.dpi)
		resize(p.t, p.w, c.dpi, c.w, c.h)
		p.layout()
		h := p.control("examples")
		at, box, next := win32.WindowRect(h), win32.WindowRect(p.control("regex")), win32.WindowRect(p.control("all"))
		if next.Top < at.Bottom && next.Left-at.Right < 2*(at.Left-box.Right)+c.dpi.Px(8) {
			t.Errorf("%v: the ? is at %v between %v and %v", c, at, box, next)
		}
		p.until(t, "the examples", func() bool {
			if p.hint.over != h { // at first, and after the real mouse has moved over the window
				p.preview(&win32.Msg{Hwnd: h, Message: win32.WM_MOUSEMOVE})
			}
			return p.hint.panel != nil
		})
		card := p.hint.panel.HWND()
		r, win := win32.WindowRect(card), win32.WindowRect(p.w.hwnd)
		if r.Top < at.Bottom || r.Right > win.Right || r.Bottom > win.Bottom {
			t.Errorf("%v: the examples are at %v, the ? at %v, the window at %v", c, r, at, win)
		}
		for _, l := range win32.ChildWindows(card) {
			lr := win32.WindowRect(l)
			if w, _ := p.w.theme.Fonts.Measure(win32.Text(l), widget.TextBody); w > lr.Width() || lr.Right > r.Right || lr.Bottom > r.Bottom {
				t.Errorf("%v: %q is cut off", c, win32.Text(l))
			}
		}
		guitest.Shot(t, p.w.hwnd, fmt.Sprint("hint-", int(c.dpi)*100/96, "-", c.w))
		p.preview(&win32.Msg{Hwnd: h, Message: win32.WM_MOUSELEAVE})
		if p.hint.panel != nil || win32.IsWindow(card) {
			t.Error("the examples stay")
		}
	}
	p.w.setScale(96)
}

// The names of the tools aren't cut off in the sidebar, and all of them are in sight (UI-2, SF-95).
func TestNavFits(t *testing.T) {
	p := newPages(t)
	for _, c := range allSizes {
		p.w.setScale(c.dpi)
		resize(p.t, p.w, c.dpi, c.w, c.h)
		p.layout()
		px, nav := c.dpi.Px, win32.ClientRect(p.nav.HWND())
		room := nav.Width() - px(8+8+20+4) - px(2+8) // what safekit's Sidebar leaves for the text
		high := px(2 * 8)
		for _, i := range p.items {
			if i.ID == "" {
				high += px(22)
				continue
			}
			high += px(26)
			if w, _ := p.w.theme.Fonts.Measure(i.Text, widget.TextBody); w > room {
				t.Errorf("%d%%: %q needs %d px and has %d", c.dpi*100/96, i.Text, w, room)
			}
		}
		if high > nav.Height() {
			t.Errorf("%d%%, %d high: the entries need %d px and have %d", c.dpi*100/96, c.h, high, nav.Height())
		}
	}
}

// The cards of the dashboard keep their size while the window gets wider, and their texts fit (DB-1, SF-137).
func TestCardsKeepTheirSize(t *testing.T) {
	p := newPages(t)
	for _, dpi := range []widget.Scale{96, 120, 144, 192} {
		p.w.setScale(dpi)
		px, fonts := dpi.Px, p.w.theme.Fonts
		for w := int32(820); w <= 1600; w += 60 {
			resize(t, p.w, dpi, w, 760)
			p.layout()
			columns := map[int32]bool{}
			for _, it := range p.a.Nav() {
				h := p.bodyB.focus[it.ID]
				if h == 0 {
					continue
				}
				r := win32.WindowRect(h)
				columns[r.Left] = true
				if r.Width() != px(cardWidth) {
					t.Errorf("%d%%, %d wide: %s is %d px wide, not %d", dpi*100/96, w, it.ID, r.Width(), px(cardWidth))
				}
			}
			if len(columns) < 2 || w >= 1000 && len(columns) < 3 {
				t.Errorf("%d%%, %d wide: %d columns", dpi*100/96, w, len(columns))
			}
		}
		for _, w := range []int32{1000, 1300, 1600} {
			resize(t, p.w, dpi, w, 760)
			p.layout()
			guitest.Shot(t, p.w.hwnd, fmt.Sprint("dashboard-", int(dpi)*100/96, "-", w))
		}
		// What safekit's CardButton leaves for the description.
		room, high := px(cardWidth)-px(12)-px(20)-px(8)-px(12), px(widget.CardHeight)-px(12)-px(20)-px(2)-px(4)
		cards := 0
		for _, b := range p.cur.Blocks {
			if c, ok := b.(view.Cards); ok {
				for _, c := range c.Cards {
					cards++
					if h := fonts.MeasureWrapped(c.Desc, widget.TextSmall, room); h > high {
						t.Errorf("%d%%: %q is cut off", dpi*100/96, c.Desc)
					}
				}
			}
		}
		if cards < 12 {
			t.Errorf("only %d cards", cards)
		}
	}
	p.w.setScale(96)
}

// A drop area has dots along all its edges, also in the corners (DND-1a).
func TestDots(t *testing.T) {
	r := win32.Rect{Left: 3, Top: 5, Right: 104, Bottom: 55}
	l := dots(r, 2, 6)
	for _, c := range []win32.Rect{{Left: 3, Top: 5, Right: 5, Bottom: 7}, {Left: 102, Top: 5, Right: 104, Bottom: 7},
		{Left: 3, Top: 53, Right: 5, Bottom: 55}, {Left: 102, Top: 53, Right: 104, Bottom: 55}} {
		if !slices.Contains(l, c) {
			t.Errorf("no dot at %v", c)
		}
	}
	for i, d := range l {
		if d.Left < r.Left || d.Top < r.Top || d.Right > r.Right || d.Bottom > r.Bottom {
			t.Errorf("%v is outside", d)
		}
		for _, o := range l[:i] {
			if d.Left < o.Right && o.Left < d.Right && d.Top < o.Bottom && o.Top < d.Bottom {
				t.Errorf("%v and %v overlap", d, o)
			}
		}
	}
	if dots(win32.Rect{Right: 2, Bottom: 50}, 2, 6) != nil {
		t.Error("dots without room")
	}
}

// The widths the user gives the columns of a list stay with its page: another page's list has other columns
// (SF-114).
func TestColumnWidths(t *testing.T) {
	p := newPages(t)
	list := func() *grid { return p.bodyB.grids[p.bodyB.focus["list"]] }
	set := map[string]int32{}
	for round := range 2 {
		for i, it := range p.a.Nav() {
			if it.ID == "" {
				continue
			}
			p.open(it.ID)
			g := list()
			if g == nil {
				continue
			}
			if round == 0 {
				win32.ListSetColumnWidth(g.hwnd, 0, int32(200+10*i))
				g.header(win32.HDN_ENDTRACK)
				p.until(t, "the widths", func() bool { return p.widths[g.key] != nil })
				set[it.ID] = int32(200 + 10*i)
			} else if w := win32.ListColumnWidth(g.hwnd, 0); max(w-set[it.ID], set[it.ID]-w) > 1 { // rounded to DIPs
				t.Errorf("%s: the first column is %d wide, not %d", it.ID, w, set[it.ID])
			}
		}
	}
	if len(set) < 5 {
		t.Errorf("only %d lists", len(set))
	}
}

func TestEmptyPagesFit(t *testing.T) {
	p := newPages(t)
	for _, i := range p.a.Nav() {
		if i.ID != "" {
			p.open(i.ID)
			p.fitsAt(i.ID+"-empty", fewSizes) // the filled pages are looked at in every size
		}
	}
}

func TestPDFPagesFit(t *testing.T) {
	p := newPages(t)
	five := p.put(filepath.Join(long, "Five & more pages.pdf"), p.read("pdf/testdata/five-pages.pdf"))
	photo := p.put(filepath.Join(long, "Photo with a name that is much too long for the column of a small window.pdf"), p.read("pdf/testdata/photo.pdf"))
	bad := p.put("damaged.pdf", []byte("no"))

	p.open("merge")
	p.drop(five, photo, five, bad)
	p.wait("the files", func(s view.Screen) bool { return listed(3)(s) && s.Foot != nil && !s.Foot.Running })
	p.pick(1)
	p.fits("merge")
	p.set("view", "thumbs")
	p.fits("merge-thumbs")

	p.open("pages")
	p.drop(p.put("signed.pdf", p.read("pdf/testdata/signed.pdf")))
	p.wait("the pages", listed(1))
	p.fits("pages-signed")
	p.drop(five)
	p.wait("the pages", listed(5))
	p.act(func() { g, _ := view.BlockOf[view.Tiles](p.a.Screen(), "tiles"); g.Select([]int{1, 2}) })
	p.click("right")
	p.click("down")
	p.fits("pages-thumbs")
	p.set("view", "list")
	p.fits("pages")

	p.open("compress")
	p.drop(five, photo, bad)
	p.wait("the files", listed(3))
	p.set("out", "folder")
	p.fits("compress")
	p.set("out", "beside")
	p.click("run")
	p.wait("the result", func(s view.Screen) bool { return !s.Busy && s.Foot != nil && s.Foot.Tone == view.OK })
	p.fits("compress-done")
}

func TestArchivePagesFit(t *testing.T) {
	p := newPages(t)
	signed, bad := p.put(filepath.Join(long, "Signed.pdf"), p.read("pdf/testdata/signed.pdf")), p.put("damaged.pdf", []byte("no"))
	p.open("compress")
	p.drop(filepath.Join(p.dir, long))
	p.wait("the folder", func(s view.Screen) bool { f, _ := s.FieldOf("source"); return f.Value == "folder" })
	p.wait("the scan", func(s view.Screen) bool { b, ok := s.ButtonOf("run"); return ok && !b.Disabled && !s.Busy })
	p.set("originals", "move")
	p.fits("compress-folder")

	p.open("pdfa")
	p.drop(signed, bad)
	p.wait("the files", listed(2))
	p.pick(0)
	p.fits("pdfa")
	p.pick(1)
	p.fitsAt("pdfa-bad", fewSizes)
	p.pick()
	p.set("source", "folder")
	p.fits("pdfa-folder")

	folder := filepath.Join(p.dir, "kept")
	p.put(filepath.Join("kept", long, "Signed.pdf"), p.read("pdf/testdata/signed.pdf"))
	p.put(filepath.Join("kept", long, "Signed-pdfa.pdf"), p.read("pdf/testdata/signed.pdf"))
	p.drop(folder)
	p.wait("the button", func(s view.Screen) bool { b, ok := s.ButtonOf("check-kept"); return ok && !b.Disabled && !s.Busy })
	p.fits("pdfa-folder-kept")
	p.click("check-kept")
	p.wait("the list", func(s view.Screen) bool { _, ok := s.ButtonOf("replace"); return ok && !s.Busy })
	p.fits("pdfa-kept")
}

func TestPicturePagesFit(t *testing.T) {
	p := newPages(t)
	l := p.pictures(long)
	for _, tool := range []string{"convert", "resize", "imgcompress"} {
		p.open(tool)
		p.drop(l...)
		p.wait("the files", listed(4))
		p.fits(tool)
	}
	p.set("view", "thumbs")
	p.fits("imgcompress-thumbs")
	g, _ := view.BlockOf[view.Tiles](p.a.Screen(), "tiles")
	p.act(func() { g.Open(1) })
	p.fits("large")

	p.open("convert")
	p.drop(filepath.Join(p.dir, long))
	scanned := func(s view.Screen) bool { b, ok := s.ButtonOf("run"); return ok && !b.Disabled && !s.Busy }
	p.wait("the folder", func(s view.Screen) bool { f, _ := s.FieldOf("source"); return f.Value == "folder" })
	p.set("filter", "all")
	p.wait("the scan", scanned)
	p.fits("convert-folder")
	p.set("originals", "move")
	p.fits("convert-folder-move")
	p.set("originals", "delete")
	p.click("run")
	p.fits("convert-confirm")
	p.click("back")
	p.set("originals", "stay")
	p.click("run")
	p.wait("the end", func(s view.Screen) bool { _, ok := s.ButtonOf("report"); return ok })
	p.fits("convert-summary")
}

func TestFilePagesFit(t *testing.T) {
	p := newPages(t)
	p.pictures(long)
	p.open("rename")
	p.drop(filepath.Join(p.dir, long))
	p.wait("the items", listed(5))
	p.set("search", "photo")
	p.set("replace", "Holiday")
	p.click("vars")
	p.fits("rename")
	p.click("vars")
	p.click("examples")
	p.fits("rename-examples")
	p.set("regex", view.On)
	p.set("search", "(")
	p.fits("rename-problem")

	tag := func(n int) []byte {
		title := fmt.Sprintf("Track %d & a title that is longer than most titles are", n)
		return append(append(at.ID3Tag(3, 0, 100, at.ID3Frame(3, "TPE1", 0, at.Text(0, "Beatles ")), at.ID3Frame(3, "TIT2", 0, at.Text(0, title)), at.ID3Frame(3, "TYER", 0, at.Text(0, "1965")),
			at.ID3Frame(3, "TXXX", 0, at.TXXX(0, "MOOD & MORE", "happy"))), at.MP3Audio(20)...), at.ID3v1("Help!", "Beatles", "", "1965", "", 0, 255)...)
	}
	music := []string{p.put("music/One & two.mp3", tag(1)), p.put("music/b.mp3", tag(2)), p.put("music/bad.mp3", []byte("no"))}
	quiet := func(s view.Screen) bool { b, _ := s.ButtonOf("run"); return listed(3)(s) && !b.Disabled }
	for _, tool := range []string{"tagclean", "replaygain"} {
		p.open(tool)
		p.drop(music...)
		p.wait("the preview", quiet)
		p.pick(0)
		p.fits(tool)
		f := view.Fold{}
		view.Walk(p.a.Screen().Blocks, func(b view.Block) {
			if x, ok := b.(view.Fold); ok {
				f = x
			}
		})
		p.act(f.Toggle)
		p.fits(tool + "-options")
	}
	p.open("tags")
	p.drop(music...)
	p.wait("the tags", func(s view.Screen) bool {
		l, _ := view.BlockOf[view.Table](s, "list")
		return l.Count == 3 && l.Row(1).Cells[2].Text != "" && l.Row(0).Cells[2].Text != ""
	})
	p.pick(0, 1)
	p.fits("tags")
	p.set("tag-DATE", "65")
	p.click("number")
	p.fits("tags-number")
	p.pick(0)
	p.fits("tags-one")

	p.open("passwords")
	p.drop(p.put("Proton & Pass export.zip", p.read("protonpass/testdata/proton.zip")))
	p.wait("the file", func(s view.Screen) bool { _, ok := s.ButtonOf("unlock"); return ok })
	p.fits("passwords-locked")
	p.act(func() { win32.SetText(p.native.control("passphrase"), "correct horse") })
	p.click("unlock")
	p.wait("the items", listed(1))
	p.fits("passwords")
	l, _ := view.BlockOf[view.Table](p.a.Screen(), "list")
	for i := range l.Count {
		p.pick(i)
		checkLayout(t, p.native, fmt.Sprint("passwords-", i))
		if i < 3 {
			p.fits(fmt.Sprint("passwords-", i))
		}
	}
	p.click("lock")
}
