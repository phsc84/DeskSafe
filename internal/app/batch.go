package app

import (
	"cmp"
	"context"
	"image"
	"slices"
	"strconv"
	"time"

	"github.com/phsc84/desksafe/internal/batch"
	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/img"
	"github.com/phsc84/desksafe/internal/pdfa"
)

// entry is a file on a page that makes one output per file: a PDF or a picture.
type entry struct {
	pdf    *core.PDF
	pic    *core.Picture
	result *img.FileResult // of the last run (IU-3)
	// analysis is what the conversion to PDF/A changes; only on that page.
	analysis *pdfa.Analysis
}

func (e *entry) file() *core.File {
	if e.pdf != nil {
		return &e.pdf.File
	}
	return &e.pic.File
}

// batchPage lists files and makes one output of each (SPEC-images section 5): Compress and Archive for PDFs, and the
// pages for pictures. What differs is in these functions.
type batchPage struct {
	common
	views
	files []*entry
	noun  string // "PDFs"
	unit  string // "file"

	inFolder bool // the output goes to dir, not beside each original (OUT-1)
	dir      string

	top     func(s *view.Screen) []view.Block // title and options
	runText string
	ready   func() bool // the options are valid
	run     func(files []*entry, dir string)
	single  func() bool // the output is chosen in a Save dialog instead (CP-3)
	folder  *folderMode
	look    func(ctx context.Context, files []*entry) // reads more of new files, beside the window; nil for none
}

func (p *batchPage) init() {
	p.size, p.ready, p.single = "m", func() bool { return true }, func() bool { return false }
}

func (p *batchPage) opened(shown bool) {
	p.folder.opened(shown)
}

func (p *batchPage) toStart() { p.folder.toStart() }

func (p *batchPage) take(files []found) {
	if p.folder.take(files) {
		return
	}
	p.add(pathsOf(slices.DeleteFunc(files, func(f found) bool { return f.dir })))
}

func (p *batchPage) choose() {
	p.a.openFiles(&p.common, func(d dialog.Dialogs) ([]string, error) {
		if p.noun == "PDFs" {
			return d.Open("Add PDF files", true)
		}
		return d.OpenImages("Add pictures")
	}, p.add)
}

// add lists files; those that can't be read, too, with the reason (IU-2).
func (p *batchPage) add(paths []string) {
	done := func(files []*entry) {
		p.files = append(slices.Clone(p.files), files...)
		p.forgetResults()
	}
	if p.noun == "PDFs" {
		p.openPDFs(paths, func(files []*core.PDF) {
			var l []*entry
			for _, f := range files {
				l = append(l, &entry{pdf: f})
			}
			if p.look == nil {
				done(l)
				return
			}
			foot := p.running("Reading the file structure…")
			p.a.beside(func() error { p.look(p.a.ctx, l); return nil }, func(error) {
				if p.foot == foot {
					p.clear()
				}
				done(l)
			})
		})
		return
	}
	foot, files := p.running("Reading…"), []*core.Picture(nil)
	p.a.beside(func() error {
		files, _ = batch.Run(p.a.ctx, len(paths), batch.Task[*core.Picture]{Workers: 4,
			Do: func(_ context.Context, i int) (*core.Picture, bool) { return core.OpenPicture(paths[i]), true },
			Failed: func(i int, err error) *core.Picture {
				return &core.Picture{File: core.File{Path: paths[i], Error: core.Message(err)}}
			}})
		return nil
	}, func(error) {
		if p.foot == foot {
			p.clear()
		}
		var l []*entry
		for _, f := range files {
			if f != nil {
				l = append(l, &entry{pic: f})
			}
		}
		done(l)
	})
}

func (p *batchPage) forgetResults() {
	for _, f := range p.files {
		f.result = nil
	}
}

func (p *batchPage) remove(files []*entry) {
	stay := map[*entry]bool{}
	for _, f := range files {
		stay[f] = true
	}
	var ids []string
	for _, f := range p.files {
		if !stay[f] {
			ids = append(ids, f.file().ID)
		}
	}
	p.a.core.Forget(ids...)
	p.files, p.sel = files, nil
}

func (p *batchPage) moved(moves core.Moves) {
	for _, e := range p.files {
		if to := moves.Of(e.file().Path); to != e.file().Path {
			if e.pdf != nil {
				f := *e.pdf
				e.pdf = &f
			} else {
				f := *e.pic
				e.pic = &f
			}
			e.file().Path = to
		}
	}
	p.folder.moved(moves)
}

// usable are the files a run takes.
func (p *batchPage) usable() []*entry {
	return slices.DeleteFunc(slices.Clone(p.files), func(e *entry) bool { return e.file().Error != "" })
}

// result is the Result column: an error, or what became of the file.
func (e *entry) outcome() view.Cell {
	r := e.result
	switch {
	case e.file().Error != "":
		return view.Cell{Text: e.file().Error, Tone: view.Problem}
	case r == nil:
		return view.Cell{}
	case r.Error != "":
		return view.Cell{Text: r.Error, Tone: view.Problem}
	}
	return view.Cell{Text: join(" · ", size(r.After), r.Note), Tone: view.OK}
}

func (e *entry) tip() string {
	tip := []string{e.file().Path, e.file().Error}
	if r := e.result; r != nil {
		tip = append(tip, r.Error, when(r.Output != "", "→ "+r.Output))
	}
	return join("\n", tip...)
}

func (p *batchPage) table() view.Table {
	t := view.Table{Name: "PDFs", Count: len(p.files), Empty: "Drop " + p.noun + " here, or click Add " + p.noun + "…"}
	if p.noun == "PDFs" {
		t.Columns = []view.Column{{Title: "#", Width: 44, Right: true}, {Title: "File", Width: 190, Grow: 2}, {Title: "Pages", Width: 60, Right: true},
			{Title: "Size", Width: 76, Right: true}, {Title: "Result", Width: 130, Grow: 1}, {Title: "Folder", Width: 90, Grow: 1}}
		t.Row = func(i int) view.Rec {
			e := p.files[i]
			return view.Rec{Tip: e.tip(), Cells: []view.Cell{{Text: count(i + 1)}, {Text: e.pdf.Name()}, {Text: when(len(e.pdf.Pages) > 0, count(len(e.pdf.Pages)))},
				{Text: size(e.pdf.Size)}, e.outcome(), {Text: e.pdf.Folder(), Quiet: true, Path: true}}}
		}
		if p.look != nil { // PU-1
			t.Columns = []view.Column{{Title: "#", Width: 44, Right: true}, {Title: "File", Width: 150, Grow: 2}, {Title: "Pages", Width: 60, Right: true},
				{Title: "Size", Width: 76, Right: true}, {Title: "Changes", Width: 66, Right: true}, {Title: "Result", Width: 106, Grow: 1}, {Title: "Folder", Width: 80, Grow: 1}}
			plain := t.Row
			t.Row = func(i int) view.Rec {
				r, e := plain(i), p.files[i]
				changes := view.Cell{}
				if e.analysis != nil && e.pdf.Error == "" && len(e.analysis.Warnings) > 0 {
					changes = view.Cell{Text: count(len(e.analysis.Warnings)), Tone: view.Warning}
				}
				r.Cells = slices.Insert(r.Cells, 4, changes)
				return r
			}
		}
		return t
	}
	t.Name = "Pictures"
	t.Columns = []view.Column{{Title: "#", Width: 44, Right: true}, {Title: "File", Width: 150, Grow: 2}, {Title: "Format", Width: 62}, {Title: "Size (px)", Width: 92, Right: true},
		{Title: "File size", Width: 76, Right: true}, {Title: "Result", Width: 110, Grow: 1}, {Title: "Folder", Width: 80, Grow: 1}}
	t.Row = func(i int) view.Rec {
		e := p.files[i]
		return view.Rec{Tip: e.tip(), Cells: []view.Cell{{Text: count(i + 1)}, {Text: e.pic.Name()}, {Text: e.pic.Format}, {Text: pixels(e.pic)},
			{Text: size(e.pic.Size)}, e.outcome(), {Text: e.pic.Folder(), Quiet: true, Path: true}}}
	}
	return t
}

func pdfsOf(files []*entry) []*core.PDF {
	out := make([]*core.PDF, len(files))
	for i, e := range files {
		out[i] = e.pdf
	}
	return out
}

func pixels(f *core.Picture) string {
	if f.Width == 0 {
		return ""
	}
	return strconv.Itoa(f.Width) + "×" + strconv.Itoa(f.Height)
}

func (p *batchPage) tile(i int) view.Tile {
	e := p.files[i]
	f := e.file()
	t := view.Tile{Key: pageKey(f.ID, 1), Caption: f.Name(), Tip: e.tip(), Error: f.Error}
	if e.pdf != nil {
		t.Sub = plural(len(e.pdf.Pages), "page")
		if len(e.pdf.Pages) > 0 {
			t.W, t.H = proportions(e.pdf.Pages[0].W, e.pdf.Pages[0].H)
		}
	} else {
		t.W, t.H, t.Sub = e.pic.Width, e.pic.Height, join(" · ", e.pic.Format, pixels(e.pic))
	}
	why := f.Error
	if r := e.result; r != nil {
		if t.Mark = view.OK; r.Error != "" {
			t.Mark, why = view.Problem, r.Error
		}
	}
	t.Name = join(", ", f.Name(), t.Sub, why)
	return t
}

func (p *batchPage) load(i int, large bool) func(context.Context) (image.Image, error) {
	e := p.files[i]
	if e.pdf != nil {
		return p.a.thumbOf(e.pdf, 1, large)
	}
	pic := e.pic
	return func(ctx context.Context) (image.Image, error) { return p.a.core.PictureThumb(ctx, pic, large) }
}

func (p *batchPage) show(s *view.Screen) {
	if p.folder.step != choosing {
		if p.folder.step != converting {
			s.Crumbs = append(s.Crumbs, view.Crumb{Text: p.tool.name, Do: func() { p.a.open(p.tool.id) }})
		}
		p.folder.show(s)
		return
	}
	folder := p.folder.on
	if !folder && p.showLarge(s, len(p.files), p.tile, p.load) {
		return
	}
	s.Blocks = p.top(s)
	if folder {
		p.folder.show(s)
		return
	}
	usable, some := p.usable(), len(p.sel) > 0
	add := view.Button{ID: "add", Text: "&Add " + p.noun + "…", Tip: "Ctrl+O", Do: p.choose}
	remove := view.Button{ID: "remove", Text: "&Remove", Tip: "Del", Do: func() { p.remove(without(p.files, p.sel)) }, Disabled: !some}
	clear := view.Button{ID: "clear", Text: "&Clear", Do: func() { p.remove(nil); p.common.clear() }, Disabled: len(p.files) == 0}
	run := view.Button{ID: "run", Text: p.runText, Tip: "Ctrl+S", Primary: true, Do: p.start,
		Disabled: len(usable) == 0 || !p.ready() || !p.single() && p.inFolder && p.dir == ""}
	s.Blocks = append(append(s.Blocks, p.bar()...), view.Beside{Main: []view.Block{p.block(p.table(), p.tile, p.load, nil)},
		Side: []view.Block{view.Buttons{Rows: [][]view.Button{{add}, {}, {remove}, {clear}}}}})
	if p.look != nil {
		s.Blocks = append(s.Blocks, p.details()...)
	}
	if p.noun != "PDFs" || len(usable) > 1 { // CP-3
		s.Blocks = append(s.Blocks, output(p.inFolder, p.dir, "In this &folder:", "C&hoose…", func(in bool) { p.inFolder = in }, p.chooseDir))
	}
	info := p.info(usable)
	s.Blocks = append(s.Blocks, view.Row{ID: "bar", Items: []view.Item{view.Label{ID: "info", Text: info, Tip: info, Quiet: true, Fill: true}, run}})
	key(s, "Ctrl+O", add)
	key(s, "Ctrl+S", run)
	key(s, "Del", remove)
}

// output is the choice of where the new files go (OUT-1).
func output(inFolder bool, dir, text, button string, set func(bool), choose func()) view.Block {
	value := "beside"
	if inFolder {
		value = "folder"
	}
	return view.Row{ID: "output", Items: []view.Item{view.Label{Text: "Output"},
		view.Field{ID: "out", Kind: view.Radio, Value: value, Set: func(v string) { set(v == "folder") },
			Options: []view.Option{{Value: "beside", Text: "Ne&xt to each original"}, {Value: "folder", Text: text}}},
		folderLabel("dir", dir), view.Button{ID: "choose-dir", Text: button, Do: choose}}}
}

// folderLabel shows a folder after a text with a colon.
func folderLabel(id, dir string) view.Label {
	return view.Label{ID: id, Text: view.Escape(cmp.Or(dir, "No folder chosen")), Tip: dir, Quiet: true, Fill: true}
}

func (p *batchPage) chooseDir() {
	p.a.choosePath(&p.common, func(d dialog.Dialogs) (string, error) { return d.OpenFolder("Choose the output folder") }, func(dir string) { p.dir, p.inFolder = dir, true })
}

func (p *batchPage) info(usable []*entry) string {
	if len(p.files) == 0 {
		return ""
	}
	total := int64(0)
	var l losses
	for _, e := range usable {
		total += e.file().Size
		if e.pdf != nil && e.analysis == nil { // the analysis says it
			l.add(e.pdf)
		}
	}
	return join(" · ", plural(len(usable), p.unit), size(total), unreadable(len(p.files)-len(usable)), l.note())
}

func unreadable(n int) string { return when(n > 0, count(n)+" can't be read") }

func (p *batchPage) start() {
	dir := ""
	if p.inFolder {
		dir = p.dir
	}
	p.forgetResults()
	p.run(p.usable(), dir)
}

// runAll is a run over several files, with a row and a tile mark for each (IU-3, IU-4).
func (p *batchPage) runAll(files []*entry, verb string, run func(ctx context.Context, report func(core.Progress)) (core.Batch, error)) {
	failed := "The " + p.noun + " couldn't be processed."
	var b core.Batch
	p.common.start(job{text: "0 of " + count(len(files)),
		run: func(ctx context.Context, report func(core.Progress)) (err error) {
			b, err = run(ctx, report)
			return err
		},
		done: func(err error, took time.Duration) {
			var bad []string
			for i, e := range files {
				if i < len(b.Rows) && b.Rows[i].Done { // after a cancel, some aren't
					if e.result = &b.Rows[i]; e.result.Error != "" {
						bad = append(bad, e.result.Name+": "+e.result.Error)
					}
				}
			}
			switch {
			case cancelled(err):
				p.error(cancelledText(b.Processed, p.unit), "")
			case err != nil:
				p.fail(failed, err)
			default:
				text := join(" · ", count(b.Processed)+" "+verb, size(b.Before)+" → "+size(b.After), duration(took), when(b.Failed > 0, count(b.Failed)+" failed"))
				if b.Processed == 0 {
					p.error(text, lines(bad))
					return
				}
				p.ok(text, lines(bad), b.First, b.Processed == 1)
			}
		}})
}

func cancelledText(kept int, unit string) string {
	switch kept {
	case 0:
		return "Cancelled. Nothing was written."
	case 1:
		return "Cancelled. 1 finished " + unit + " was kept."
	}
	return "Cancelled. " + count(kept) + " finished " + unit + "s were kept."
}
