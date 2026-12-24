package app

import (
	"context"
	"image"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/phsc84/desksafe/internal/batch"
	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/img"
	"github.com/phsc84/desksafe/internal/pdf"
)

// entry is a file on a page that makes one output per file: a PDF or a picture.
type entry struct {
	pdf    *core.PDF
	pic    *core.Picture
	result *img.FileResult // of the last run (IU-3)
}

func (e *entry) file() *core.File {
	if e.pdf != nil {
		return &e.pdf.File
	}
	return &e.pic.File
}

// batchPage lists files and makes one output of each (SPEC-images section 5): Compress for PDFs, and the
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
	folder  *folderMode // nil if the page has none
}

func (p *batchPage) init() {
	p.size, p.ready, p.single = "m", func() bool { return true }, func() bool { return false }
}

func (p *batchPage) opened(shown bool) {
	if p.folder != nil {
		p.folder.opened(shown)
	}
}

func (p *batchPage) take(files []found) {
	if p.folder != nil && p.folder.take(files) {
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
			done(l)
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
	var ids []string
	for _, f := range p.files {
		if !slices.Contains(files, f) {
			ids = append(ids, f.file().ID)
		}
	}
	p.a.core.Forget(ids...)
	p.files, p.sel = files, nil
}

func (p *batchPage) moved(moves []core.Move) {
	for _, e := range p.files {
		if to := core.Moved(e.file().Path, moves); to != e.file().Path {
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
	if p.folder != nil {
		p.folder.moved(moves)
	}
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
	t := view.Table{Name: "Files to compress", Count: len(p.files), Empty: "Drop " + p.noun + " here, or click Add " + p.noun + "…"}
	if p.noun == "PDFs" {
		t.Columns = []view.Column{{Title: "#", Width: 44, Right: true}, {Title: "File", Width: 190, Grow: 2}, {Title: "Pages", Width: 60, Right: true},
			{Title: "Size", Width: 76, Right: true}, {Title: "Result", Width: 130, Grow: 1}, {Title: "Folder", Width: 90, Grow: 1}}
		t.Row = func(i int) view.Rec {
			e := p.files[i]
			return view.Rec{Tip: e.tip(), Cells: []view.Cell{{Text: count(i + 1)}, {Text: e.pdf.Name()}, {Text: when(len(e.pdf.Pages) > 0, count(len(e.pdf.Pages)))},
				{Text: size(e.pdf.Size)}, e.outcome(), {Text: e.pdf.Folder(), Quiet: true, Path: true}}}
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
	if p.folder != nil && p.folder.step != 0 {
		p.folder.show(s)
		return
	}
	folder := p.folder != nil && p.folder.on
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
	value, shown := "beside", dir
	if inFolder {
		value = "folder"
	}
	if dir == "" {
		shown = "No folder chosen"
	}
	return view.Row{ID: "output", Items: []view.Item{view.Label{Text: "Output"},
		view.Field{ID: "out", Kind: view.Radio, Value: value, Set: func(v string) { set(v == "folder") },
			Options: []view.Option{{Value: "beside", Text: "Ne&xt to each original"}, {Value: "folder", Text: text}}},
		view.Label{ID: "dir", Text: view.Escape(shown), Tip: dir, Quiet: true, Fill: true}, view.Button{ID: "choose-dir", Text: button, Do: choose}}}
}

func (p *batchPage) chooseDir() {
	p.a.choosePath(&p.common, func(d dialog.Dialogs) (string, error) { return d.OpenFolder("Choose the output folder") }, func(dir string) { p.dir, p.inFolder = dir, true })
}

func (p *batchPage) info(usable []*entry) string {
	if len(p.files) == 0 {
		return ""
	}
	total, signed := int64(0), 0
	for _, e := range usable {
		total += e.file().Size
		if e.pdf != nil && e.pdf.Signed {
			signed++
		}
	}
	return join(" · ", plural(len(usable), p.unit), size(total), unreadable(len(p.files)-len(usable)), signedNote(signed))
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
			// The results are in the order of the files; after a cancel, only of those that were finished.
			var bad []string
			k := 0
			for _, e := range files {
				if k < len(b.Rows) && b.Rows[k].Name == e.file().Name() {
					if e.result = &b.Rows[k]; e.result.Error != "" {
						bad = append(bad, e.result.Name+": "+e.result.Error)
					}
					k++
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

// --- Compress for PDFs (6.3) -----------------------------------------------------------------------

var levels = []struct{ option, note string }{
	{"lossless", "Optimizes the file structure. Looks exactly the same."},
	{"medium", "Re-encodes photos as JPEG quality 75, at most 2400 px. CMYK and non-JPEG images are kept as they are."},
	{"high", "Smallest file: JPEG quality 55, at most 1600 px. CMYK and non-JPEG images are kept as they are."},
}

func newCompress(c common) page {
	p := &batchPage{common: c, noun: "PDFs", unit: "file", runText: "Com&press"}
	p.init()
	p.tiles = c.a.env.Experimental // SPEC-preview PD-6
	level := p.remembered("level", "medium", "lossless", "medium", "high")
	p.single = func() bool { return len(p.usable()) == 1 }
	p.top = func(s *view.Screen) []view.Block {
		s.Title, s.Desc = "Compress PDFs", "Make PDFs smaller. Images are only replaced when the result is smaller. The originals stay as they are."
		if p.single() {
			p.runText = "Com&press…"
		} else {
			p.runText = "Com&press"
		}
		note := ""
		for _, l := range levels {
			if l.option == level {
				note = l.note
			}
		}
		return []view.Block{view.Row{ID: "level", Items: []view.Item{view.Label{Text: "Level"}, view.Field{ID: "level", Kind: view.Radio, Value: level,
			Set:     func(v string) { level = v; p.remember(map[string]string{"level": v}) },
			Options: []view.Option{{Value: "lossless", Text: "&Lossless"}, {Value: "medium", Text: "&Medium (recommended)"}, {Value: "high", Text: "H&igh"}}}}},
			view.Text{ID: "note", Text: note, Quiet: true}}
	}
	p.run = func(files []*entry, dir string) {
		lv, err := pdf.ParseLevel(level)
		if err != nil {
			p.fail("The PDF couldn't be compressed.", err)
			return
		}
		if len(files) == 1 {
			p.compressOne(files[0], lv)
			return
		}
		var l []*core.PDF
		for _, e := range files {
			l = append(l, e.pdf)
		}
		p.runAll(files, "compressed", func(ctx context.Context, report func(core.Progress)) (core.Batch, error) {
			return p.a.core.CompressAll(ctx, l, dir, lv, report)
		})
	}
	return p
}

// compressOne asks for the name of the new file and tells more about the result (CP-3, CP-4, CP-6).
func (p *batchPage) compressOne(e *entry, level pdf.Level) {
	f := e.pdf
	var r core.Compressed
	p.save("Save compressed PDF", core.Suggest(f.Path, "compressed"), "The PDF couldn't be compressed.",
		job{text: "Compressing…", progress: func(g core.Progress) string {
			return when(g.Total > 1, count(g.Done)+" of "+plural(g.Total, "picture"))
		}},
		func(ctx context.Context, out string, report func(core.Progress)) (err error) {
			r, err = p.a.core.Compress(ctx, f, out, level, report)
			return err
		},
		func(out string, took time.Duration) {
			e.result = &img.FileResult{Name: f.Name(), Output: filepath.Base(out), After: r.After}
			p.ok(join(" · ", size(r.Before)+" → "+size(r.After)+" ("+change(r.Before, r.After)+")", count(r.Rewritten)+" of "+plural(r.Seen, "image")+" re-encoded",
				duration(took), when(r.After >= r.Before, "already well optimized")), "", out, true)
		})
}

// --- the pages for pictures (SPEC-images section 5) ------------------------------------------------

// pictureOptions are what the pages for pictures offer.
type pictureOptions struct {
	format, quality, percent, level string
	gps                             bool // Remove location; never remembered (AR-9)
}

func (o *pictureOptions) of(tool string) img.Options {
	q, _ := strconv.Atoi(o.quality)
	n, _ := strconv.Atoi(o.percent)
	return img.Options{Tool: tool, Format: o.format, Quality: q, Percent: n, Level: o.level, StripGPS: o.gps}
}

const (
	gpsText = "Remove location (&GPS)"
	gpsTip  = "Removes the location from EXIF and XMP. Everything else is kept."
)

func newPictures(c common) page {
	p := &batchPage{common: c, noun: "pictures", unit: "picture"}
	p.init()
	p.tiles = true // SPEC-preview VU-13
	o := &pictureOptions{format: p.remembered("format", "jpeg", "jpeg", "png"), quality: p.remembered("quality", "90", "90", "80", "70"),
		percent: "50", level: p.remembered("level", "medium", "light", "medium", "strong")}
	if v := c.a.env.Options["resize"]["percent"]; validPercent(v) {
		o.percent = v
	}
	keep := func(names ...string) {
		all := map[string]string{"format": o.format, "quality": o.quality, "percent": o.percent, "level": o.level}
		m := map[string]string{}
		for _, n := range names {
			m[n] = all[n]
		}
		p.remember(m)
	}
	gps := view.Field{ID: "gps", Kind: view.Check, Text: gpsText, Tip: gpsTip, Set: func(v string) { o.gps = v == view.On }}
	verb := ""
	switch c.tool.id {
	case "convert":
		verb, p.runText = "converted", "Con&vert"
		p.folder = newFolderMode(&p.common, func() img.Options { return o.of(img.Convert) })
		p.top = func(s *view.Screen) []view.Block {
			s.Title, s.Desc = "Convert pictures", "Turn iPhone HEIC, WebP and other pictures into JPEG or PNG."+when(!p.folder.on, " The originals stay as they are.")
			items := []view.Item{view.Label{Text: "Format"}, view.Field{ID: "format", Kind: view.Radio, Value: o.format,
				Set:     func(v string) { o.format = v; keep("format", "quality"); p.folder.rescan() },
				Options: []view.Option{{Value: "jpeg", Text: "&JPEG"}, {Value: "png", Text: "P&NG"}}},
				view.Label{Text: "Quality"}, view.Field{ID: "quality", Kind: view.Radio, Value: o.quality, Disabled: o.format == "png", // CV-2
					Set:     func(v string) { o.quality = v; keep("format", "quality") },
					Options: []view.Option{{Value: "90", Text: "H&igh"}, {Value: "80", Text: "&Medium"}, {Value: "70", Text: "&Small"}}}}
			g := gps
			g.Value = view.Checked(o.gps)
			return []view.Block{p.folder.source(), view.Row{ID: "options", Items: append(items, g)}}
		}
	case "resize":
		verb, p.runText = "resized", "Re&size"
		p.ready = func() bool { return validPercent(o.percent) }
		p.top = func(s *view.Screen) []view.Block {
			s.Title, s.Desc = "Resize pictures", "Make pictures smaller in proportion; nothing is cut off. The originals stay as they are."
			after := ""
			if l := p.usable(); len(l) > 0 && p.ready() { // RS-2
				n, _ := strconv.Atoi(o.percent)
				w, h := img.ResizedSize(l[0].pic.Width, l[0].pic.Height, n)
				after = pixels(l[0].pic) + " → " + strconv.Itoa(w) + "×" + strconv.Itoa(h)
			}
			if !p.ready() {
				after = "1 to 99"
			}
			g := gps
			g.Value = view.Checked(o.gps)
			return []view.Block{view.Row{ID: "options", Items: []view.Item{view.Label{Text: "Shrin&k the longer side by"},
				view.Field{ID: "percent", Kind: view.Edit, Value: o.percent, Width: 56, Set: func(v string) {
					if o.percent = v; p.ready() {
						keep("percent")
					}
				}}, view.Label{Text: "%"}, view.Label{ID: "after", Text: after, Quiet: true}, g}},
				view.Text{ID: "note", Text: "HEIC, WebP and other formats are saved as JPEG.", Quiet: true}}
		}
	default:
		verb, p.runText = "compressed", "Com&press"
		p.top = func(s *view.Screen) []view.Block {
			s.Title, s.Desc = "Compress pictures", "Make pictures smaller by saving them again as JPEG. The originals stay as they are."
			g := gps
			g.Value = view.Checked(o.gps)
			return []view.Block{view.Row{ID: "options", Items: []view.Item{view.Label{Text: "Level"}, view.Field{ID: "level", Kind: view.Radio, Value: o.level,
				Set:     func(v string) { o.level = v; keep("level") },
				Options: []view.Option{{Value: "light", Text: "&Light (quality 85)"}, {Value: "medium", Text: "&Medium (75, recommended)"}, {Value: "strong", Text: "S&trong (60)"}}}, g}},
				view.Text{ID: "note", Text: "Pictures with transparency stay PNG.", Quiet: true}}
		}
	}
	p.run = func(files []*entry, dir string) {
		var l []*core.Picture
		for _, e := range files {
			l = append(l, e.pic)
		}
		opt := o.of(c.tool.id)
		p.runAll(files, verb, func(ctx context.Context, report func(core.Progress)) (core.Batch, error) {
			return p.a.core.Pictures(ctx, l, dir, opt, report)
		})
	}
	return p
}

func validPercent(v string) bool { // RS-1
	n, err := strconv.Atoi(v)
	return err == nil && n >= 1 && n <= 99 && strconv.Itoa(n) == v
}
