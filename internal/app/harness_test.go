package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/phsc84/desksafe/internal/clipboard"
	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/gui/view"
)

// window stands in for the window: posted functions run in the test's goroutine, while it waits.
type window struct {
	t       *testing.T
	a       *App
	dir     string
	posts   chan func()
	dlg     *dialogs
	asked   []view.Question
	answer  func(view.Question) int // nil: cancel
	menu    []string
	choose  string // from the next menu
	focus   string
	secret  string
	copied  string
	hidden  bool // the copy was a secret
	closed  bool
	options map[string]map[string]string
}

func (w *window) Post(f func()) { w.posts <- f }
func (w *window) Render()       {}
func (w *window) Ask(q view.Question, answer func(int)) {
	w.asked = append(w.asked, q)
	i := -1
	if w.answer != nil {
		i = w.answer(q)
	}
	answer(i)
}
func (w *window) Menu(id string, entries []string, chosen func(int)) {
	w.menu = entries
	if _, ok := w.screen().ButtonOf(id); !ok {
		w.t.Errorf("a menu below %q, which isn't there", id)
	}
	if i := slices.Index(entries, w.choose); i >= 0 {
		chosen(i)
	}
}
func (w *window) Focus(id string)         { w.focus = id }
func (w *window) Secret(id string) []byte { return []byte(w.secret) }
func (w *window) Copy(text string, secret bool) bool {
	w.copied, w.hidden = text, secret
	return true
}
func (w *window) Close() { w.closed = true }

// dialogs answers every file dialog with what the test has set.
type dialogs struct {
	paths     []string // chosen next; none is a cancel
	save      string
	suggested string
	titles    []string
	opened    []string
	err       error
}

func (d *dialogs) many(title string) ([]string, error) {
	d.titles = append(d.titles, title)
	return d.paths, d.err
}
func (d *dialogs) one(title string) (string, error) {
	p, err := d.many(title)
	if len(p) == 0 {
		return "", err
	}
	return p[0], err
}
func (d *dialogs) saving(title, suggested string) (string, error) {
	d.titles, d.suggested = append(d.titles, title), suggested
	return d.save, d.err
}
func (d *dialogs) Open(title string, _ bool) ([]string, error)  { return d.many(title) }
func (d *dialogs) OpenAny(title string) ([]string, error)       { return d.many(title) }
func (d *dialogs) OpenImages(title string) ([]string, error)    { return d.many(title) }
func (d *dialogs) OpenAudio(title string) ([]string, error)     { return d.many(title) }
func (d *dialogs) OpenFolders(title string) ([]string, error)   { return d.many(title) }
func (d *dialogs) OpenFolder(title string) (string, error)      { return d.one(title) }
func (d *dialogs) OpenCover(title string) (string, error)       { return d.one(title) }
func (d *dialogs) OpenExport(title string) (string, error)      { return d.one(title) }
func (d *dialogs) Save(title, suggested string) (string, error) { return d.saving(title, suggested) }
func (d *dialogs) SaveReport(title, suggested string) (string, error) {
	return d.saving(title, suggested)
}
func (d *dialogs) SavePicture(title, suggested, _ string) (string, error) {
	return d.saving(title, suggested)
}
func (d *dialogs) OpenFile(path string) error { d.opened = append(d.opened, "open "+path); return nil }
func (d *dialogs) Reveal(path string) error   { d.opened = append(d.opened, "show "+path); return nil }

var _ dialog.Dialogs = (*dialogs)(nil)

func start(t *testing.T, change ...func(*Env)) *window {
	t.Helper()
	w := &window{t: t, dir: t.TempDir(), posts: make(chan func(), 1000), dlg: &dialogs{}, options: map[string]map[string]string{}}
	env := Env{Version: "test", Experimental: true, Delete: true, Dialogs: w.dlg, TempRoot: t.TempDir(), SettingsPath: filepath.Join(w.dir, "settings", "settings.json"),
		SaveOptions: func(tool string, o map[string]string) { w.options[tool] = o }}
	for _, f := range change {
		f(&env)
	}
	a, err := New(env)
	if err != nil {
		t.Fatal(err)
	}
	w.a = a
	a.Connect(w)
	t.Cleanup(a.Closed)
	return w
}

func (w *window) screen() view.Screen { return w.a.Screen() }

// until runs what is posted until ok. The limit is only there to end a test that hangs: it says nothing about
// speed, and a busy PC must not reach it (3,000 renames took over 20 s beside other builds).
func (w *window) until(what string, ok func() bool) {
	w.t.Helper()
	late := time.After(2 * time.Minute)
	for !ok() {
		select {
		case f := <-w.posts:
			f()
		case <-late:
			foot := ""
			if f := w.screen().Foot; f != nil {
				foot = f.Text
			}
			w.t.Fatalf("waited in vain: %s; the result line says %q", what, foot)
		}
	}
}

// settle waits until nothing runs any more.
func (w *window) settle() {
	w.t.Helper()
	w.until("the end of the work", func() bool {
		f := w.a.page().shared().foot
		return w.a.job == nil && w.a.besides == 0 && !w.a.modal && (f == nil || !f.Running) && len(w.posts) == 0
	})
}

// click presses a button that must be there and enabled.
func (w *window) click(id string) {
	w.t.Helper()
	s := w.screen()
	b, ok := s.ButtonOf(id)
	if !ok || b.Disabled || b.Do == nil || s.Busy && id != "cancel" {
		w.t.Fatalf("%s: button %q can't be pressed (there: %t, disabled: %t, busy: %t)", s.Title, id, ok, b.Disabled, s.Busy)
	}
	b.Do()
}

func (w *window) enabled(id string) bool {
	b, ok := w.screen().ButtonOf(id)
	return ok && !b.Disabled
}

func (w *window) set(id, value string) {
	w.t.Helper()
	f, ok := w.screen().FieldOf(id)
	if !ok || f.Disabled {
		w.t.Fatalf("%s: field %q can't be changed", w.screen().Title, id)
	}
	f.Set(value)
}

func (w *window) press(key string) {
	w.t.Helper()
	f := w.screen().Keys[key]
	if f == nil {
		w.t.Fatalf("%s: %s does nothing", w.screen().Title, key)
	}
	f()
}

// drop drops files on the page and waits until they are there.
func (w *window) drop(paths ...string) {
	w.t.Helper()
	w.screen().Drop(paths)
	w.settle()
}

// step runs the next posted function.
func (w *window) step() {
	w.t.Helper()
	select {
	case f := <-w.posts:
		f()
	case <-time.After(20 * time.Second):
		w.t.Fatal("nothing happens")
	}
}

// choosing presses a button whose dialog returns these paths.
func (w *window) choosing(id string, paths ...string) {
	w.t.Helper()
	w.dlg.paths = paths
	w.click(id)
	w.step()
	w.settle()
}

// saving presses a button whose Save dialog returns this path.
func (w *window) saving(id, path string) {
	w.t.Helper()
	w.dlg.save = path
	w.click(id)
	w.step()
	w.settle()
}

func (w *window) foot(tone view.Tone, texts ...string) {
	w.t.Helper()
	f := w.screen().Foot
	if f == nil {
		w.t.Fatalf("no result line, want %q", texts)
	}
	if f.Tone != tone {
		w.t.Errorf("result line %q (%s) has tone %d, want %d", f.Text, f.Tip, f.Tone, tone)
	}
	for _, x := range texts {
		if !strings.Contains(f.Text, x) {
			w.t.Errorf("result line %q lacks %q", f.Text, x)
		}
	}
}

func (w *window) label(id, want string) {
	w.t.Helper()
	if got := w.labelText(id); got != want {
		w.t.Errorf("%s: %q, want %q", id, got, want)
	}
}

func (w *window) labelText(id string) string {
	for _, it := range view.ItemsOf(w.screen().Blocks) {
		if l, ok := it.(view.Label); ok && l.ID == id {
			return l.Text
		}
	}
	if x, ok := view.BlockOf[view.Text](w.screen(), id); ok {
		return x.Text
	}
	return ""
}

func (w *window) table(id string) view.Table {
	w.t.Helper()
	l, ok := view.BlockOf[view.Table](w.screen(), id)
	if !ok {
		w.t.Fatalf("%s has no list", w.screen().Title)
	}
	return l
}

// column is a column of the list.
func (w *window) column(n int) []string {
	w.t.Helper()
	l := w.table("list")
	out := []string{}
	for i := range l.Count {
		out = append(out, l.Row(i).Cells[n].Text)
	}
	return out
}

func (w *window) rows(n int, want ...string) {
	w.t.Helper()
	if got := w.column(n); !slices.Equal(got, want) {
		w.t.Errorf("column %d: %q, want %q", n, got, want)
	}
}

func (w *window) pick(rows ...int) { w.t.Helper(); w.table("list").Select(rows) }

func (w *window) put(name string, b []byte) string {
	w.t.Helper()
	p := filepath.Join(w.dir, name)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		w.t.Fatal(err)
	}
	return p
}

func (w *window) pdf(name, from string) string {
	w.t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "pdf", "testdata", from))
	if err != nil {
		w.t.Fatal(err)
	}
	return w.put(name, b)
}

func (w *window) png(name string, width, height int) string {
	w.t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, width, height))
	for i := range im.Pix {
		im.Pix[i] = 200 | byte(i%4/3*255)
	}
	im.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		w.t.Fatal(err)
	}
	return w.put(name, b.Bytes())
}

func there(path string) bool { _, err := os.Stat(path); return err == nil }

type noClipboard struct{ cleared int }

func (c *noClipboard) Sequence() uint32 { return 1 }
func (c *noClipboard) Clear() error     { c.cleared++; return nil }

func guardOf(c *noClipboard) *clipboard.Guard { return clipboard.NewGuard(c) }
