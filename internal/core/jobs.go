package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/phsc84/desksafe/internal/batch"
	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/fsutil"
	"github.com/phsc84/desksafe/internal/guard"
	"github.com/phsc84/desksafe/internal/img"
	"github.com/phsc84/desksafe/internal/pdf"
	"github.com/phsc84/desksafe/internal/pdfa"
)

// Progress is what a running job shows: Total is 0 while it isn't known.
type Progress = folderrun.Progress

func paths(files []*PDF) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.Path
	}
	return out
}

// Merge writes the pages of all files into out; optimize makes it smaller without loss, too (MG-7).
func (c *Core) Merge(ctx context.Context, files []*PDF, out string, optimize bool) error {
	in := paths(files)
	return write(out, in, func(tmp string) error { return c.pdf.Merge(ctx, in, tmp, optimize) })
}

// Rearrange writes the pages of f into out as told. lost names what the new file couldn't keep.
func (c *Core) Rearrange(ctx context.Context, f *PDF, out string, pages []pdf.PageEdit) (lost []string, err error) {
	err = write(out, []string{f.Path}, func(tmp string) (err error) {
		lost, err = c.pdf.Rearrange(ctx, f.Path, tmp, pages)
		return err
	})
	return lost, err
}

// Compressed is the result of Compress.
type Compressed struct {
	Before, After   int64
	Seen, Rewritten int // pictures in the file
}

// Compress makes one PDF smaller.
func (c *Core) Compress(ctx context.Context, f *PDF, out string, level pdf.Level, report func(Progress)) (r Compressed, err error) {
	var st pdf.CompressStats
	err = write(out, []string{f.Path}, func(tmp string) (err error) {
		st, err = c.pdf.Compress(ctx, f.Path, tmp, level, func(done, total int) { report(Progress{Done: done, Total: total}) })
		return err
	})
	return Compressed{Before: size(f.Path), After: size(out), Seen: st.ImagesSeen, Rewritten: st.ImagesRewritten}, err
}

// Archived is the result of Archive.
type Archived struct {
	pdfa.Result
	Before, After int64
}

// Archive converts one PDF to PDF/A (docs/SPEC-pdfa.md).
func (c *Core) Archive(ctx context.Context, f *PDF, out string) (r Archived, err error) {
	err = write(out, []string{f.Path}, func(tmp string) error {
		res, err := c.PDFA.Convert(ctx, f.Path, tmp, c.tempDir)
		if err == nil {
			r.Result = *res
		}
		return err
	})
	r.Before, r.After = size(f.Path), size(out)
	return r, err
}

// Analyze reads a PDF's structure before it is converted (SPEC-pdfa section 4).
func (c *Core) Analyze(ctx context.Context, f *PDF) (a *pdfa.Analysis, err error) {
	err = guard.Call(func() (err error) { a, err = c.PDFA.Analyze(ctx, f.Path); return err })
	return a, err
}

// Batch is the result of a batch: one row per file.
type Batch struct {
	Rows              []img.FileResult
	Processed, Failed int
	Before, After     int64
	First             string // the first output, for Show in Explorer (IU-5)
}

func sum(rows []img.FileResult) Batch {
	b := Batch{Rows: rows}
	for _, r := range rows {
		if !r.Done {
			continue
		}
		if r.Error != "" {
			b.Failed++
			continue
		}
		b.Processed++
		b.Before += r.Before
		b.After += r.After
		if b.First == "" {
			b.First = r.Path
		}
	}
	return b
}

// CompressAll makes several PDFs smaller (CP-5): each gets "<name>-compressed.pdf" beside it or in dir. One
// after the other, as the pictures of one already use all CPUs.
func (c *Core) CompressAll(ctx context.Context, files []*PDF, dir string, level pdf.Level, report func(Progress)) (Batch, error) {
	return eachPDF(ctx, files, dir, "compressed", report, func(in, tmp string) (note string, err error) {
		if _, err = c.pdf.Compress(ctx, in, tmp, level, nil); err == nil && size(tmp) >= size(in) {
			note = "already well optimized"
		}
		return note, err
	})
}

// ArchiveAll converts several PDFs to PDF/A, one after the other (PA-5): each gets "<name>-pdfa.pdf" beside it or
// in dir.
func (c *Core) ArchiveAll(ctx context.Context, files []*PDF, dir string, report func(Progress)) (Batch, error) {
	return eachPDF(ctx, files, dir, "pdfa", report, func(in, tmp string) (note string, err error) {
		r, err := c.PDFA.Convert(ctx, in, tmp, c.tempDir)
		if err == nil && len(r.Failed) > 0 { // CK-2
			note = "check failed: " + strings.Join(r.Failed, ", ")
		}
		return note, err
	})
}

// eachPDF writes a new file for each of files, one after the other; do makes it and may add a note.
func eachPDF(ctx context.Context, files []*PDF, dir, suffix string, report func(Progress), do func(in, tmp string) (string, error)) (Batch, error) {
	names := &fsutil.Names{}
	p := Progress{Total: len(files)}
	rows, done := batch.Run(ctx, len(files), batch.Task[img.FileResult]{
		Workers: 1,
		Do: func(ctx context.Context, i int) (img.FileResult, bool) {
			r := onePDF(files[i].Path, outDir(files[i].Path, dir), suffix, names, do)
			return r, r.Error == "" || ctx.Err() == nil
		},
		Failed: func(i int, err error) img.FileResult {
			return img.FileResult{Name: files[i].Name(), Error: sentence(err)}
		},
		Started:  func(i int) { p.Current = files[i].Name(); report(p) },
		Finished: func(int, img.FileResult) { p.Done++; report(p) },
	})
	for i := range rows {
		if rows[i].Done = done[i]; !done[i] {
			rows[i] = img.FileResult{}
		}
	}
	return sum(rows), ctx.Err()
}

func onePDF(in, dir, suffix string, names *fsutil.Names, do func(in, tmp string) (string, error)) img.FileResult {
	r := img.FileResult{Name: filepath.Base(in), Before: size(in)}
	// Written beside its place first, so that it gets there complete.
	f, err := fsutil.CreateTemp(dir)
	if err == nil {
		tmp := f.Name()
		f.Close()
		// A damaged file may also cause a panic in pdfcpu: nothing may stay beside the user's files.
		err = guard.Call(func() (err error) { r.Note, err = do(in, tmp); return err })
		if err != nil {
			os.Remove(tmp)
		} else {
			r.After = size(tmp)
			r.Path, err = names.Place(tmp, dir, fsutil.SiblingName(r.Name, suffix))
		}
	}
	if err != nil {
		r.Error = sentence(err)
		return r
	}
	r.Output = filepath.Base(r.Path)
	return r
}

// Pictures runs an image tool over files; the outputs go beside them or to dir (SPEC-images sections 3–5).
func (c *Core) Pictures(ctx context.Context, files []*Picture, dir string, o img.Options, report func(Progress)) (Batch, error) {
	if err := o.Check(); err != nil {
		return Batch{}, err
	}
	items := make([]img.Item, len(files))
	for i, f := range files {
		items[i] = img.Item{Path: f.Path, OutDir: outDir(f.Path, dir)}
	}
	rows, err := img.Run(ctx, items, o, func(p img.Progress) {
		report(Progress{Done: p.Done, Total: p.Total, Current: p.Current})
	})
	return sum(rows), err
}
