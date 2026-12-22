package server

import (
	"context"
	"net/http"
	"os"
	"path/filepath"

	"github.com/phsc84/desksafe/internal/batch"
	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/fsutil"
	"github.com/phsc84/desksafe/internal/img"
	"github.com/phsc84/desksafe/internal/pdf"
)

// isOutput reports whether a handle is a file chosen in a Save dialog.
func (s *Server) isOutput(handle string) bool {
	_, ok := lookup[outputFile](s, handle)
	return ok
}

// prepareCompressAll is Compress for several PDFs (CP-5): each gets
// "<name>-compressed.pdf" beside it or in the chosen folder. One after the
// other, as the pictures of one already use all CPUs.
func (s *Server) prepareCompressAll(req jobRequest) (runner, int, string) {
	level, err := pdf.ParseLevel(req.Options.Level)
	if err != nil {
		return nil, http.StatusBadRequest, "Unknown compression level."
	}
	chosen, msg := s.outputDir(req.Output)
	if msg != "" {
		return nil, http.StatusBadRequest, msg
	}
	if len(req.Inputs) == 0 {
		return nil, http.StatusBadRequest, "No input file."
	}
	type task struct{ in, dir string }
	tasks := make([]task, len(req.Inputs))
	for i, h := range req.Inputs {
		in, ok := lookup[pdfFile](s, h)
		if !ok {
			return nil, http.StatusBadRequest, "Unknown input file."
		}
		dir, ok := in.outDir(chosen)
		if !ok {
			return nil, http.StatusBadRequest, "Dropped files have no folder: choose an output folder."
		}
		tasks[i] = task{in.path, dir}
	}
	return func(ctx context.Context, rep *reporter) (map[string]any, error) {
		names := &fsutil.Names{}
		p := folderrun.Progress{Total: len(tasks)}
		rows, done := batch.Run(ctx, len(tasks), batch.Task[img.FileResult]{
			Workers: 1,
			Do: func(ctx context.Context, i int) (img.FileResult, bool) {
				r := s.compressOne(ctx, tasks[i].in, tasks[i].dir, level, names)
				return r, r.Error == "" || ctx.Err() == nil
			},
			Failed: func(i int, err error) img.FileResult {
				return img.FileResult{Name: filepath.Base(tasks[i].in), Error: err.Error()}
			},
			Started:  func(i int) { p.Current = filepath.Base(tasks[i].in); rep.progress(p) },
			Finished: func(int, img.FileResult) { p.Done++; rep.progress(p) },
		})
		var kept []img.FileResult
		for i, r := range rows {
			if done[i] {
				kept = append(kept, r)
			}
		}
		return s.batchResult(rep, kept), ctx.Err()
	}, 0, ""
}

func (s *Server) compressOne(ctx context.Context, in, dir string, level pdf.Level, names *fsutil.Names) img.FileResult {
	r := img.FileResult{Name: filepath.Base(in), Before: size(in)}
	// Written beside its place first, so that it gets there complete.
	f, err := fsutil.CreateTemp(dir)
	if err == nil {
		tmp := f.Name()
		f.Close()
		if _, err = s.pdf.Compress(ctx, in, tmp, level, nil); err != nil {
			os.Remove(tmp)
		} else {
			r.After = size(tmp)
			r.Path, err = names.Place(tmp, dir, fsutil.SiblingName(r.Name, "compressed"))
		}
	}
	if err != nil {
		r.Error = capitalize(err.Error())
		return r
	}
	r.Output = filepath.Base(r.Path)
	if r.After >= r.Before {
		r.Note = "already well optimized"
	}
	return r
}
