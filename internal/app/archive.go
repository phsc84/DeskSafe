package app

import (
	"context"
	"path/filepath"
	"time"

	"github.com/phsc84/desksafe/internal/batch"
	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/img"
	"github.com/phsc84/desksafe/internal/pdfa"
)

// newArchive is SPEC-pdfa section 7: the list of Compress, with what the conversion changes in each file.
func newArchive(c common) page {
	p := &batchPage{common: c, noun: "PDFs", unit: "file", runText: "Con&vert"}
	p.init()
	p.folder = newFolderMode(&p.common, archiveWork, func(m *folderMode) (folderrun.Tool, error) { return p.a.core.ArchiveTool(m.also), nil })
	p.single = func() bool { return len(p.usable()) == 1 }
	p.look = p.analyze
	hidden := false // the note about PDF versions (PU-6)
	p.top = func(s *view.Screen) []view.Block {
		s.Title, s.Desc = "Archive (PDF/A)", "Convert PDFs to PDF/A-2b for long-term storage."+originalsStay(p.folder)
		p.runText = "Con&vert" + when(p.single(), "…")
		var out []view.Block
		if !hidden {
			out = append(out, view.Text{ID: "why", Quiet: true,
				Text: "A newer PDF version alone doesn't make files more durable. PDF/A does, by embedding everything needed to display the file."},
				view.Row{ID: "hide", Items: []view.Item{view.Button{ID: "hide", Text: "Hide this &note", Link: true, Do: func() { hidden = true }}}})
		}
		return append(out, p.folder.source())
	}
	p.run = func(files []*entry, dir string) {
		if len(files) == 1 {
			p.archiveOne(files[0])
			return
		}
		l := pdfsOf(files)
		p.runAll(files, "converted", func(ctx context.Context, report func(core.Progress)) (core.Batch, error) {
			return p.a.core.ArchiveAll(ctx, l, dir, report)
		})
	}
	return p
}

// analyze finds out what the conversion changes (AN-1 to AN-3). One that pdfcpu can't read is still offered:
// Ghostscript repairs many (AN-2).
func (p *batchPage) analyze(ctx context.Context, files []*entry) {
	batch.Run(ctx, len(files), batch.Task[*pdfa.Analysis]{Workers: 4,
		Do: func(ctx context.Context, i int) (*pdfa.Analysis, bool) {
			e := files[i]
			a, err := p.a.core.Analyze(ctx, e.pdf)
			switch {
			case err != nil:
				e.pdf.Error = core.Message(err)
			case len(a.Blocking) > 0:
				e.pdf.Error = a.Blocking[0]
			default:
				e.pdf.Error = ""
			}
			e.analysis = a
			return a, true
		},
		Failed: func(int, error) *pdfa.Analysis { return nil }})
}

// format is "PDF 1.4 · not PDF/A" (AN-1).
func (e *entry) format() string {
	a := e.analysis
	if a == nil {
		return ""
	}
	claim, version := "not PDF/A", a.Version
	if a.PDFA != nil {
		claim = a.PDFA.String()
	}
	if version == "" {
		version = "?"
	}
	return "PDF " + version + " · " + claim
}

// details says what the conversion changes in the selected file, or in the only one (PU-2).
func (p *batchPage) details() []view.Block {
	about, notes, tone := "", "", view.Warning
	i := -1
	if len(p.files) == 1 {
		i = 0
	} else if len(p.sel) == 1 && p.sel[0] < len(p.files) {
		i = p.sel[0]
	}
	switch {
	case i >= 0:
		e := p.files[i]
		about = join(" · ", when(len(p.files) > 1, e.pdf.Name()), e.format())
		if e.pdf.Error != "" {
			notes, tone = e.pdf.Error, view.Problem
		} else if e.analysis != nil {
			notes = lines(e.analysis.Warnings)
		}
	case len(p.files) > 0:
		about = "Select a file to see what the conversion changes in it."
	}
	if notes == "" {
		tone = view.None
	}
	return []view.Block{view.Text{ID: "about", Text: about}, view.Text{ID: "notes", Text: notes, Tone: tone}}
}

// archiveOne asks for the name of the new file and tells more about the result (PU-3 to PU-5, CK-2).
func (p *batchPage) archiveOne(e *entry) {
	f := e.pdf
	var r core.Archived
	p.save("Save PDF/A", core.Suggest(f.Path, "pdfa"), "The PDF couldn't be converted.", job{text: "Converting…"},
		func(ctx context.Context, out string, _ func(core.Progress)) (err error) {
			r, err = p.a.core.Archive(ctx, f, out)
			return err
		},
		func(out string, took time.Duration) {
			checks := "basic checks passed"
			if len(r.Failed) > 0 {
				checks = "check failed: " + join(", ", r.Failed...)
			}
			e.result = &img.FileResult{Name: f.Name(), Output: filepath.Base(out), After: r.After}
			p.ok(join(" · ", size(r.Before)+" → "+size(r.After), plural(r.Pages, "page"), duration(took), "PDF/A-2b", checks), "", out, true)
		})
}
