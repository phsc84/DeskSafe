package server

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/img"
)

// Image tools (docs/SPEC-images.md), shown behind -experimental until
// tested on Windows with real iPhone photos (HS-2, HS-3).

func isImageTool(tool string) bool {
	return tool == img.Convert || tool == img.Resize || tool == img.Compress
}

// inspectImage fills size, format and pixel size of a picture (IU-2).
func inspectImage(f *file) *file {
	f.Kind = "image"
	if fi, err := os.Stat(f.path); err == nil {
		f.Size = fi.Size()
	}
	info, err := img.Inspect(f.path)
	f.Format, f.Width, f.Height = info.Format, info.Width, info.Height
	if err != nil {
		f.Error = img.Message(err)
	}
	return f
}

// handleDialogFolder lets the user choose an output folder (OUT-1) or, with
// purpose "input", the folder of a folder run (SPEC-folders FR-1). The page
// gets a handle that is valid for that purpose only, and the path to show.
func (s *Server) handleDialogFolder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title   string `json:"title"`
		Purpose string `json:"purpose"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.Purpose != "" && req.Purpose != "input" && req.Purpose != "output" {
		writeError(w, http.StatusBadRequest, "Unknown purpose.")
		return
	}
	input := req.Purpose == "input"
	path, err := s.opts.Dialogs.OpenFolder(orDefault(req.Title, "Choose a folder"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if path == "" {
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": true})
		return
	}
	f := s.register(&file{path: path, Name: filepath.Base(path), Folder: path, Dir: true, inDir: input, outDir: !input})
	writeJSON(w, http.StatusOK, map[string]any{"folder": f})
}

// beside is the output choice "Next to each original" (OUT-1).
const beside = "beside"

// prepareImageJob validates an image batch (section 3, 4) and returns the
// function that runs it.
func (s *Server) prepareImageJob(j func() *job, req jobRequest) (func(context.Context) (map[string]any, error), int, string) {
	if !s.opts.Experimental {
		return nil, http.StatusBadRequest, "Unknown tool."
	}
	o := img.Options{
		Tool: req.Tool, Format: req.Options.Format, Quality: req.Options.Quality,
		Percent: req.Options.Percent, Level: req.Options.Level, StripGPS: req.Options.StripGPS,
	}
	if err := o.Check(); err != nil {
		return nil, http.StatusBadRequest, "Invalid options: " + err.Error()
	}
	if len(req.Inputs) == 0 {
		return nil, http.StatusBadRequest, "No pictures to process."
	}
	outDir := ""
	if req.Output != beside {
		out, ok := s.lookup(req.Output)
		if !ok || !out.outDir {
			return nil, http.StatusBadRequest, "Choose an output folder first."
		}
		outDir = out.path
	}
	items := make([]img.Item, 0, len(req.Inputs))
	for _, h := range req.Inputs {
		in, ok := s.lookup(h)
		if !ok || in.output || in.outDir || in.Dir {
			return nil, http.StatusBadRequest, "Unknown input file."
		}
		dir := outDir
		if dir == "" {
			if in.uploaded { // OUT-2
				return nil, http.StatusBadRequest, "Dropped pictures have no folder: choose an output folder."
			}
			dir = filepath.Dir(in.path)
		}
		items = append(items, img.Item{Path: in.path, OutDir: dir})
	}

	return func(ctx context.Context) (map[string]any, error) {
		results, err := img.Run(ctx, items, o, func(p img.Progress) {
			s.mu.Lock()
			j().Progress = &folderrun.Progress{Done: p.Done, Total: p.Total, Current: p.Current}
			s.mu.Unlock()
		})
		var before, after int64
		processed, failed := 0, 0
		var first *file
		for i := range results {
			r := &results[i]
			if r.Error != "" {
				failed++
				continue
			}
			processed++
			before += r.Before
			after += r.After
			if first == nil { // IU-5: Show in Explorer selects the first output
				first = s.register(&file{path: r.Path, Name: r.Output, Folder: filepath.Dir(r.Path), output: true})
			}
		}
		s.mu.Lock()
		jb := j()
		jb.Results = results
		if first != nil {
			jb.Output = first
		}
		s.mu.Unlock()
		return map[string]any{"processed": processed, "failed": failed, "before": before, "after": after}, err
	}, 0, ""
}

func hasImageExt(name string) bool {
	return folderrun.ImageExts[strings.ToLower(filepath.Ext(name))]
}
