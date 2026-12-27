package app

import (
	"context"
	"slices"
	"time"

	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/pdfa"
)

// archive is SPEC-pdfa section 7.
type archive struct {
	common
	file     *core.PDF
	analysis *pdfa.Analysis
	folder   *folderMode
	hidden   bool // the note about PDF versions (PU-6)
	asked    int  // counts the files opened, so that only the last one is shown
}

func newArchive(c common) page {
	p := &archive{common: c}
	p.folder = newFolderMode(&p.common, archiveWords, nil)
	return p
}

func (p *archive) opened(shown bool) { p.folder.opened(shown) }

func (p *archive) moved(moves core.Moves) {
	p.folder.moved(moves)
	if p.file != nil {
		f := *p.file
		f.Path = moves.Of(f.Path)
		p.file = &f
	}
}

func (p *archive) take(files []found) {
	if !p.folder.take(files) {
		if i := slices.IndexFunc(files, func(f found) bool { return !f.dir }); i >= 0 {
			p.open(files[i].path)
		}
	}
}

func (p *archive) choose() {
	p.a.openFiles(&p.common, func(d dialog.Dialogs) ([]string, error) { return d.Open("Open PDF", false) }, func(paths []string) { p.open(paths[0]) })
}

// open analyzes a file. One that pdfcpu can't read is still offered: Ghostscript repairs many (AN-2).
func (p *archive) open(path string) {
	p.asked++
	mine := p.asked
	foot := p.running("Reading the file structure…")
	var f *core.PDF
	var an *pdfa.Analysis
	p.a.beside(func() (err error) {
		f = p.a.core.OpenPDF(p.a.ctx, path)
		an, err = p.a.core.Analyze(p.a.ctx, f)
		return err
	}, func(err error) {
		if p.asked != mine {
			return
		}
		if p.foot == foot {
			p.clear()
		}
		if err != nil {
			p.fail("The PDF couldn't be read.", err)
			return
		}
		p.file, p.analysis = f, an
	})
}

func (p *archive) show(s *view.Screen) {
	if p.folder.step != choosing {
		p.folder.show(s)
		return
	}
	s.Title, s.Desc = "Archive (PDF/A)", "Convert a PDF to PDF/A-2b for long-term storage."+when(!p.folder.on, " The original stays as it is.")
	if !p.hidden {
		s.Blocks = append(s.Blocks, view.Text{ID: "why", Quiet: true,
			Text: "A newer PDF version alone doesn't make files more durable. PDF/A does, by embedding everything needed to display the file."},
			view.Row{ID: "hide", Items: []view.Item{view.Button{ID: "hide", Text: "Hide this &note", Link: true, Do: func() { p.hidden = true }}}})
	}
	s.Blocks = append(s.Blocks, p.folder.source())
	if p.folder.on {
		p.folder.show(s)
		return
	}
	open := view.Button{ID: "open", Text: "&Open PDF…", Tip: "Ctrl+O", Do: p.choose}
	name, path, about, notes, tone := "No file open. Drop a PDF here, or click Open PDF…", "", "", []string(nil), view.Warning
	if a := p.analysis; a != nil {
		name, path = join(" · ", p.file.Name(), plural(max(a.Pages, len(p.file.Pages)), "page"), size(p.file.Size)), p.file.Path
		version, claim := a.Version, "not PDF/A"
		if version == "" {
			version = "?"
		}
		if a.PDFA != nil {
			claim = a.PDFA.String()
		}
		about, notes = "PDF "+version+" · "+claim, a.Warnings
		if len(a.Blocking) > 0 {
			notes, tone = a.Blocking, view.Problem
		}
	}
	main := []view.Block{view.Text{ID: "file", Text: name, Style: view.Strong}, view.Text{ID: "path", Text: path, Quiet: true}, view.Text{ID: "about", Text: about}}
	for _, n := range notes { // PU-2
		main = append(main, view.Text{Text: n, Tone: tone})
	}
	run := view.Button{ID: "run", Text: "&Convert…", Tip: "Ctrl+S", Primary: true, Do: p.convert, Disabled: p.analysis == nil || len(p.analysis.Blocking) > 0}
	info := "Colours become RGB; scripts, attachments and non-printing annotations are removed."
	s.Blocks = append(s.Blocks, view.Beside{Main: main, Side: []view.Block{view.Buttons{Rows: [][]view.Button{{open}}}}},
		view.Row{ID: "bar", Items: []view.Item{view.Label{ID: "info", Text: info, Tip: info, Quiet: true, Fill: true}, run}})
	key(s, "Ctrl+O", open)
	key(s, "Ctrl+S", run)
}

func (p *archive) convert() {
	f := p.file
	var r core.Archived
	p.save("Save PDF/A", core.Suggest(f.Path, "pdfa"), "The PDF couldn't be converted.", job{text: "Converting…"}, // PU-3, PU-4
		func(ctx context.Context, out string, _ func(core.Progress)) (err error) {
			r, err = p.a.core.Archive(ctx, f, out)
			return err
		},
		func(out string, took time.Duration) { // PU-5, CK-2
			checks := "basic checks passed"
			if len(r.Failed) > 0 {
				checks = "check failed: " + join(", ", r.Failed...)
			}
			p.ok(join(" · ", size(r.Before)+" → "+size(r.After), plural(r.Pages, "page"), duration(took), "PDF/A-2b", checks), "", out, true)
		})
}
