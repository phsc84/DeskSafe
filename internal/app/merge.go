package app

import (
	"context"
	"image"
	"path/filepath"
	"slices"
	"time"

	"github.com/phsc84/desksafe/internal/batch"
	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/pdf"
)

// openPDFs reads chosen or dropped PDFs beside the window and hands them over in their order.
func (c *common) openPDFs(paths []string, done func([]*core.PDF)) {
	foot, files := c.running("Reading…"), []*core.PDF(nil)
	c.a.beside(func() error {
		files, _ = batch.Run(c.a.ctx, len(paths), batch.Task[*core.PDF]{Workers: 4,
			Do: func(ctx context.Context, i int) (*core.PDF, bool) { return c.a.core.OpenPDF(ctx, paths[i]), true },
			Failed: func(i int, err error) *core.PDF {
				return &core.PDF{File: core.File{Path: paths[i], Error: core.Message(err)}}
			}})
		return nil
	}, func(error) {
		if c.foot == foot {
			c.clear()
		}
		if c.a.ctx.Err() == nil {
			done(files)
		}
	})
}

// arranged is a page whose list the user arranges: Merge and Edit pages. Every change can be undone (UI-10a).
type arranged[T comparable] struct {
	views
	list  []T
	steps history[T]
}

// edit changes the list.
func (l *arranged[T]) edit(f func([]T, []int) ([]T, []int)) {
	list, sel := f(l.list, l.sel)
	if !slices.Equal(list, l.list) {
		l.steps.push(state[T]{l.list, l.sel})
	}
	l.list, l.sel = list, sel
}

func (l *arranged[T]) changes(f func([]T, []int) ([]T, []int)) func() { return func() { l.edit(f) } }

func (l *arranged[T]) undo() { l.set(l.steps.undo(state[T]{l.list, l.sel})) }
func (l *arranged[T]) redo() { l.set(l.steps.redo(state[T]{l.list, l.sel})) }

func (l *arranged[T]) set(s state[T]) { l.list, l.sel = s.items, s.sel }

// undoButtons are Undo and Redo with their shortcuts.
func (l *arranged[T]) undoButtons(s *view.Screen) []view.Button {
	u := view.Button{ID: "undo", Text: "Undo", Tip: "Ctrl+Z", Do: l.undo, Disabled: len(l.steps.past) == 0}
	r := view.Button{ID: "redo", Text: "Redo", Tip: "Ctrl+Y", Do: l.redo, Disabled: len(l.steps.future) == 0}
	key(s, "Ctrl+Z", u)
	key(s, "Ctrl+Y", r)
	key(s, "Ctrl+Shift+Z", r)
	return []view.Button{u, r}
}

func removed[T any](l []T, sel []int) ([]T, []int) { return without(l, sel), nil }
func none[T any]([]T, []int) ([]T, []int)          { return nil, nil }

// mergePage is 6.1.
type mergePage struct {
	common
	arranged[*core.PDF]
	optimize bool
	merged   []*core.PDF // the list that was merged last
}

func newMerge(c common) page {
	p := &mergePage{common: c}
	p.tiles, p.size = c.a.env.Experimental, "m" // SPEC-preview PD-6
	p.optimize = p.remembered("optimize", "false", "true") == "true"
	return p
}

func (p *mergePage) take(files []found) { p.add(pathsOf(files)) }

func (p *mergePage) choose() {
	p.a.openFiles(&p.common, func(d dialog.Dialogs) ([]string, error) { return d.Open("Add PDF files", true) }, p.add)
}

// add appends the readable files and names the others (MG-1, MG-2).
func (p *mergePage) add(paths []string) {
	p.openPDFs(paths, func(files []*core.PDF) {
		var good []*core.PDF
		var bad []string
		for _, f := range files {
			why := f.Error
			if why == "" && f.Protected {
				why = "Protected against changes, so it can't be merged."
			}
			if why != "" {
				bad = append(bad, f.Name()+": "+why)
				continue
			}
			good = append(good, f)
		}
		p.edit(func(l []*core.PDF, sel []int) ([]*core.PDF, []int) { return append(slices.Clone(l), good...), sel })
		if n := len(bad); n > 0 {
			were := " were skipped."
			if n == 1 {
				were = " was skipped."
			}
			p.error(plural(n, "file")+" couldn't be read and"+were, lines(bad))
		}
	})
}

// unsaved: files that weren't merged (UI-10b).
func (p *mergePage) unsaved() string {
	if len(p.list) < 2 || slices.Equal(p.list, p.merged) {
		return ""
	}
	return "The " + count(len(p.list)) + " files in the list of Merge haven't been merged."
}

func (p *mergePage) moved(moves core.Moves) {
	f := movedFiles(moves, func(f *core.PDF) (*core.PDF, *core.File) { n := *f; return &n, &n.File })
	p.list, p.merged = f(p.list), f(p.merged)
	for _, l := range [][]state[*core.PDF]{p.steps.past, p.steps.future} {
		for i := range l {
			l[i].items = f(l[i].items)
		}
	}
}

// movedFiles returns what gives the files of lists their new paths. Files are never changed, as work beside
// the window may be reading them: a file with a new path is a copy, the same one in every list.
func movedFiles[T comparable](moves core.Moves, clone func(T) (T, *core.File)) func([]T) []T {
	known := map[T]T{}
	return func(list []T) []T {
		out := make([]T, len(list))
		for i, f := range list {
			n, ok := known[f]
			if !ok {
				c, file := clone(f)
				if n = f; moves.Of(file.Path) != file.Path {
					file.Path, n = moves.Of(file.Path), c
				}
				known[f] = n
			}
			out[i] = n
		}
		return out
	}
}

func (p *mergePage) tile(i int) view.Tile {
	f := p.list[i]
	pages := plural(len(f.Pages), "page")
	t := view.Tile{Key: pageKey(f.ID, 1), Caption: count(i+1) + " · " + f.Name(), Sub: pages, Tip: f.Path,
		Name: f.Name() + ", at position " + count(i+1) + ", " + pages}
	if len(f.Pages) > 0 {
		t.W, t.H = proportions(f.Pages[0].W, f.Pages[0].H)
	}
	return t
}

func (p *mergePage) load(i int, large bool) func(context.Context) (image.Image, error) {
	return p.a.thumbOf(p.list[i], 1, large)
}

func (a *App) thumbOf(f *core.PDF, page int, large bool) func(context.Context) (image.Image, error) {
	return func(ctx context.Context) (image.Image, error) { return a.core.Thumb(ctx, f, page, large) }
}

func (p *mergePage) show(s *view.Screen) {
	if p.showLarge(s, len(p.list), p.tile, p.load) {
		return
	}
	s.Title, s.Desc = "Merge PDFs", "Combine PDF files into one, in the order of the list."
	n, some := len(p.list), len(p.sel) > 0
	add := view.Button{ID: "add", Text: "&Add files…", Tip: "Ctrl+O", Do: p.choose}
	up := view.Button{ID: "up", Text: "Move &up", Tip: "Alt+Up", Do: p.changes(moveUp[*core.PDF]), Disabled: !some}
	down := view.Button{ID: "down", Text: "Move &down", Tip: "Alt+Down", Do: p.changes(moveDown[*core.PDF]), Disabled: !some}
	remove := view.Button{ID: "remove", Text: "&Remove", Tip: "Del", Do: p.changes(removed[*core.PDF]), Disabled: !some}
	clear := view.Button{ID: "clear", Text: "&Clear", Do: p.changes(none[*core.PDF]), Disabled: n == 0}
	run := view.Button{ID: "run", Text: "&Merge…", Tip: "Ctrl+S", Primary: true, Do: p.merge, Disabled: n < 2} // MG-4

	list := p.block(view.Table{Name: "Files to merge", Count: n, Row: p.row, Empty: "Drop PDF files here, or click Add files…",
		Columns: []view.Column{{Title: "#", Width: 44, Right: true}, {Title: "File", Width: 230, Grow: 2}, {Title: "Pages", Width: 60, Right: true},
			{Title: "Size", Width: 76, Right: true}, {Title: "Folder", Width: 120, Grow: 1}}}, p.tile, p.load,
		func(to int) {
			p.edit(func(l []*core.PDF, sel []int) ([]*core.PDF, []int) { return moveTo(l, sel, to) })
		})
	s.Blocks = append(p.bar(),
		view.Beside{Main: []view.Block{list}, Side: []view.Block{view.Buttons{Rows: [][]view.Button{{add}, {}, {up}, {down}, {}, {remove}, {clear}, {}, p.undoButtons(s)}}}},
		view.Row{ID: "bar", Items: []view.Item{view.Label{ID: "info", Text: p.info(), Tip: p.info(), Quiet: true, Fill: true},
			view.Field{ID: "optimize", Kind: view.Check, Text: "&Optimize losslessly", Value: view.Checked(p.optimize), Set: p.setOptimize,
				Tip: "Stores identical fonts and images once and drops unused objects. Looks exactly the same."}, run}})
	key(s, "Ctrl+O", add)
	key(s, "Ctrl+S", run)
	key(s, "Del", remove)
	p.moveKeys(s, up, down)
}

func (p *mergePage) row(i int) view.Rec {
	f := p.list[i]
	return view.Rec{Tip: f.Path, Cells: []view.Cell{{Text: count(i + 1)}, {Text: f.Name()}, {Text: count(len(f.Pages))}, {Text: size(f.Size)}, {Text: f.Folder(), Quiet: true, Path: true}}}
}

func (p *mergePage) info() string { // MG-6
	if len(p.list) == 0 {
		return ""
	}
	pages, form := 0, false
	var l losses
	for _, f := range p.list {
		pages += len(f.Pages)
		l.add(f)
		if f.Tagged {
			l.tagged++
		}
		if f.Described {
			l.described++
		}
		if form && f.Calculates { // the first form keeps its scripts (SPEC-pdf, Merge)
			l.calculating++
		}
		form = form || f.Form
	}
	return join(" · ", plural(len(p.list), "file"), plural(pages, "page"), l.note())
}

// moreProperties are what the metadata of a PDF say beyond its title, author and the like (pdf.Info.Described).
const moreProperties = "additional properties (XMP), such as a copyright"

// losses counts the files with something that a new file doesn't keep (PG-6a).
type losses struct{ signed, archives, tagged, described, calculating int }

// add counts what no new file keeps, whatever is done.
func (l *losses) add(f *core.PDF) {
	if f.Signed {
		l.signed++
	}
	if f.Archive {
		l.archives++
	}
}

func (l *losses) note() string {
	lost := func(n int, what string) string { return when(n > 0, plural(n, "file")+" "+what) }
	return join(" · ", signedNote(l.signed), lost(l.archives, "marked as PDF/A: the mark is lost"),
		lost(l.tagged, "with tags for screen readers: the tags are lost"), lost(l.described, "with "+moreProperties+": they are lost"),
		lost(l.calculating, "with calculations in the form: they are lost"))
}

// signedNote says that signatures don't survive (PG-6a).
func signedNote(n int) string {
	switch n {
	case 0:
		return ""
	case 1:
		return "1 file digitally signed: the signature is lost"
	}
	return count(n) + " files digitally signed: signatures are lost"
}

func (p *mergePage) setOptimize(v string) { // MG-7
	p.optimize = v == view.On
	p.remember(map[string]string{"optimize": map[bool]string{true: "true", false: "false"}[p.optimize]})
}

func (p *mergePage) merge() { // MG-5
	files, optimize := p.list, p.optimize
	p.save("Save merged PDF", filepath.Join(files[0].Folder(), "merged.pdf"), "The PDFs couldn't be merged.", job{text: "Merging…"},
		func(ctx context.Context, out string, _ func(core.Progress)) error {
			return p.a.core.Merge(ctx, files, out, optimize)
		},
		func(out string, took time.Duration) {
			p.merged = files
			p.ok("Merged "+plural(len(files), "file")+" into "+filepath.Base(out)+" · "+duration(took), "", out, true)
		})
}

// --- Edit pages -------------------------------------------------------------------------------

// editPages is 6.2.
type editPages struct {
	common
	arranged[pdf.PageEdit]
	file  *core.PDF
	saved []pdf.PageEdit // the list as it was opened or last saved
	asked int            // counts the files opened, so that only the last one is shown
}

func newEditPages(c common) page {
	p := &editPages{common: c}
	p.tiles, p.size = c.a.env.Experimental, "m"
	p.thumbs = p.tiles // PG-2
	return p
}

func original(f *core.PDF) []pdf.PageEdit {
	l := make([]pdf.PageEdit, len(f.Pages))
	for i := range l {
		l[i].Page = i + 1
	}
	return l
}

func (p *editPages) unsaved() string {
	if p.file == nil || slices.Equal(p.list, p.saved) {
		return ""
	}
	return "The changes to " + p.file.Name() + " haven't been saved."
}

// ask makes sure that no change is lost (UI-10b), then goes on.
func (p *editPages) ask(then func()) {
	if p.unsaved() == "" {
		then()
		return
	}
	p.a.front.Ask(view.Question{Title: "Discard the changes to " + p.file.Name() + "?", Buttons: []string{"Discard", "Keep editing"}, Default: 1, Warning: true}, func(i int) {
		if i == 0 {
			then()
		}
	})
}

func (p *editPages) take(files []found) {
	p.ask(func() { p.open(files[0].path) })
}

func (p *editPages) choose() {
	p.ask(func() {
		p.a.openFiles(&p.common, func(d dialog.Dialogs) ([]string, error) { return d.Open("Open PDF", false) }, func(paths []string) { p.open(paths[0]) })
	})
}

// open shows a file; one that can't be read leaves the current one (PG-1).
func (p *editPages) open(path string) {
	p.asked++
	mine, was := p.asked, p.list
	p.openPDFs([]string{path}, func(files []*core.PDF) {
		if p.asked != mine {
			return
		}
		f := files[0]
		if f.Error != "" {
			p.error(f.Name()+" can't be read.", f.Error)
			return
		}
		if slices.Equal(p.list, was) {
			p.begin(f)
		} else { // changed while the new file was being read
			p.ask(func() { p.begin(f) })
		}
	})
}

func (p *editPages) begin(f *core.PDF) {
	if p.file != nil {
		p.a.core.Forget(p.file.ID)
	}
	p.file, p.saved, p.large = f, original(f), 0
	p.steps = history[pdf.PageEdit]{}
	p.set(state[pdf.PageEdit]{items: original(f)})
}

func (p *editPages) moved(moves core.Moves) {
	if p.file != nil {
		f := *p.file
		f.Path = moves.Of(f.Path)
		p.file = &f
	}
}

// changeOf says what was done to a page (PG-2, PG-8).
func changeOf(moved bool, rotate int) string {
	return join(", ", when(moved, "moved"), when(rotate != 0, "rotated"))
}

func (p *editPages) deletePages() {
	if len(valid(p.sel, len(p.list))) >= len(p.list) { // PG-4
		p.error("At least one page must stay.", "")
		return
	}
	p.edit(removed[pdf.PageEdit])
}

func (p *editPages) show(s *view.Screen) {
	marks := movedMarks(p.list)
	tile := func(i int) view.Tile {
		e, pos := p.list[i], count(i+1)
		c := changeOf(marks[i], e.Rotate)
		t := view.Tile{Key: pageKey(p.file.ID, e.Page), Rotate: e.Rotate, Caption: pos, Badge: c,
			Name: "Page " + count(e.Page) + ", at position " + pos + when(c != "", ", "+c)}
		if e.Page != i+1 {
			t.Caption += " · p." + count(e.Page)
		}
		t.W, t.H = proportions(p.file.Pages[e.Page-1].W, p.file.Pages[e.Page-1].H)
		return t
	}
	load := func(i int, large bool) func(context.Context) (image.Image, error) {
		return p.a.thumbOf(p.file, p.list[i].Page, large)
	}
	if p.showLarge(s, len(p.list), tile, load) {
		return
	}
	s.Title, s.Desc = "Edit pages", "Reorder, rotate or remove pages, then save a new PDF. Bookmarks, attachments and forms stay."
	n, none, open := len(p.list), len(p.sel) == 0, p.file != nil
	type E = pdf.PageEdit
	button := func(id, text, tip string, off bool, f func([]E, []int) ([]E, []int)) view.Button {
		return view.Button{ID: id, Text: text, Tip: tip, Do: p.changes(f), Disabled: off}
	}
	choose := view.Button{ID: "open", Text: "&Open PDF…", Tip: "Ctrl+O", Do: p.choose}
	up, down := button("up", "Move &up", "Alt+Up", none, moveUp[E]), button("down", "Move &down", "Alt+Down", none, moveDown[E])
	remove := view.Button{ID: "remove", Text: "De&lete", Tip: "Del", Do: p.deletePages, Disabled: none}
	run := view.Button{ID: "run", Text: "&Save as…", Tip: "Ctrl+S", Primary: true, Disabled: !open, Do: func() { p.write(p.list, false) }}
	name, path, notes := "No file open.", "", ""
	if open {
		name = join(" · ", p.file.Name(), plural(len(p.file.Pages), "page"), size(p.file.Size))
		path = p.file.Path
		notes = p.notes()
	}
	rows := [][]view.Button{{choose}, {}, {up, down},
		{button("top", "To &top", "Move to the top", none, moveTop[E]), button("bottom", "To &bottom", "Move to the bottom", none, moveBottom[E])}, {},
		{button("left", "Rotat&e left", "", none, func(l []E, s []int) ([]E, []int) { return turn(l, s, -90) }),
			button("right", "Rotate ri&ght", "", none, func(l []E, s []int) ([]E, []int) { return turn(l, s, 90) })}, {},
		{remove, button("reverse", "Re&verse all", "", n < 2, func(l []E, _ []int) ([]E, []int) { l = slices.Clone(l); slices.Reverse(l); return l, nil })}, {},
		p.undoButtons(s), {button("reset", "&Reset", "Brings back the pages as they were", !open || slices.Equal(p.list, original(p.file)), func([]E, []int) ([]E, []int) { return original(p.file), nil })}}
	list := p.block(view.Table{Name: "Pages", Count: n, Empty: "Drop a PDF here, or click Open PDF…",
		Columns: []view.Column{{Title: "Position", Width: 76, Right: true}, {Title: "Page", Width: 110}, {Title: "Change", Width: 120, Grow: 1}},
		Row: func(i int) view.Rec {
			return view.Rec{Cells: []view.Cell{{Text: count(i + 1)}, {Text: "Page " + count(p.list[i].Page)}, {Text: changeOf(marks[i], p.list[i].Rotate), Quiet: true}}}
		}}, tile, load, func(to int) { p.edit(func(l []E, sel []int) ([]E, []int) { return moveTo(l, sel, to) }) })
	s.Blocks = append([]view.Block{view.Text{ID: "file", Text: name, Style: view.Strong}, view.Text{ID: "path", Text: path, Quiet: true}, view.Text{ID: "notes", Text: notes, Tone: view.Info}},
		append(p.bar(), view.Beside{Width: 212, Main: []view.Block{list}, Side: []view.Block{view.Buttons{Rows: rows}}},
			view.Row{ID: "bar", Items: []view.Item{view.Label{ID: "info", Text: p.info(marks), Tip: p.info(marks), Quiet: true, Fill: true},
				view.Button{ID: "extract", Text: "Save selectio&n as…", Do: func() { p.write(pick(p.list, p.sel), true) }, Disabled: none}, run}})...)
	key(s, "Ctrl+O", choose)
	key(s, "Ctrl+S", run)
	key(s, "Del", remove)
	p.moveKeys(s, up, down)
}

const signedOne = "Digitally signed: the signature won't be valid in the new file."

func (p *editPages) info(marks []bool) string { // PG-7
	if p.file == nil {
		return ""
	}
	turned := 0
	for _, e := range p.list {
		if e.Rotate != 0 {
			turned++
		}
	}
	all := len(p.file.Pages)
	gone, moved := all-len(p.list), slices.Contains(marks, true)
	return join(" · ", count(len(p.list))+" of "+plural(all, "page"), when(gone > 0, count(gone)+" deleted"), when(moved, "order changed"),
		when(turned > 0, count(turned)+" rotated"), when(gone == 0 && !moved && turned == 0, "unchanged"))
}

// write saves pages as a new file; only is Save selection as… (PG-6, PG-9).
// notes says what a new file won't have (PG-6a).
func (p *editPages) notes() string {
	var gone []string
	if p.file.Tagged {
		gone = append(gone, "tags for screen readers")
	}
	if p.file.Described {
		gone = append(gone, moreProperties)
	}
	return join(" ", when(len(gone) > 0, "Deleting pages, or saving only some, also removes this PDF's "+and(gone)+"."),
		when(p.file.Archive, "Marked as PDF/A: the new file isn't."), when(p.file.Signed, signedOne))
}

func (p *editPages) write(pages []pdf.PageEdit, only bool) {
	f, title, suffix := p.file, "Save edited PDF", "edited"
	if only {
		title, suffix = "Save selected pages", "pages"
	}
	var lost []string
	p.save(title, core.Suggest(f.Path, suffix), "The PDF couldn't be saved.", job{text: "Saving…"},
		func(ctx context.Context, out string, _ func(core.Progress)) (err error) {
			lost, err = p.a.core.Rearrange(ctx, f, out, pages)
			return err
		},
		func(out string, took time.Duration) {
			if !only && p.file == f {
				p.saved = pages
			}
			p.ok("Saved "+filepath.Base(out)+" ("+plural(len(pages), "page")+") · "+duration(took)+when(len(lost) > 0, " · without its "+and(lost)), "", out, true)
		})
}
