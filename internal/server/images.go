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
func inspectImage(f *imageFile) *imageFile {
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
	b := base{path: path, Name: filepath.Base(path), Folder: path}
	var f item = &outFolder{b}
	if input {
		f = &inFolder{b}
	}
	register(s, f)
	writeJSON(w, http.StatusOK, map[string]any{"folder": f})
}

// beside is the output choice "Next to each original" (OUT-1).
const beside = "beside"

// outputDir is the folder of an output choice, "" for beside.
func (s *Server) outputDir(output string) (dir, msg string) {
	if output == beside {
		return "", ""
	}
	out, ok := lookup[outFolder](s, output)
	if !ok {
		return "", "Choose an output folder first."
	}
	return out.path, ""
}

// outDir is where the output for i goes: chosen, or beside it, which a
// dropped file doesn't have (OUT-2).
func (i *input) outDir(chosen string) (dir string, ok bool) {
	if chosen != "" {
		return chosen, true
	}
	return filepath.Dir(i.path), !i.dropped
}

// batchResult shows the rows of a batch on the page and sums them up. Show in
// Explorer selects the first output (IU-5).
func (s *Server) batchResult(rep *reporter, results []img.FileResult) map[string]any {
	var before, after int64
	processed, failed := 0, 0
	var first *outputFile
	for _, r := range results {
		if r.Error != "" {
			failed++
			continue
		}
		processed++
		before += r.Before
		after += r.After
		if first == nil {
			first = register(s, &outputFile{baseOf(r.Path)})
		}
	}
	rep.set(func(j *job) { j.Results, j.Output = results, first })
	return map[string]any{"processed": processed, "failed": failed, "before": before, "after": after}
}

// prepareImageJob validates an image batch (section 3, 4) and returns the
// function that runs it.
func (s *Server) prepareImageJob(req jobRequest) (runner, int, string) {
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
	outDir, msg := s.outputDir(req.Output)
	if msg != "" {
		return nil, http.StatusBadRequest, msg
	}
	if len(req.Inputs) == 0 {
		return nil, http.StatusBadRequest, "No pictures to process."
	}
	items := make([]img.Item, 0, len(req.Inputs))
	for _, h := range req.Inputs {
		in, ok := lookup[imageFile](s, h)
		if !ok {
			return nil, http.StatusBadRequest, "Unknown input file."
		}
		dir, ok := in.outDir(outDir)
		if !ok {
			return nil, http.StatusBadRequest, "Dropped pictures have no folder: choose an output folder."
		}
		items = append(items, img.Item{Path: in.path, OutDir: dir})
	}

	return func(ctx context.Context, rep *reporter) (map[string]any, error) {
		results, err := img.Run(ctx, items, o, func(p img.Progress) {
			rep.progress(folderrun.Progress{Done: p.Done, Total: p.Total, Current: p.Current})
		})
		return s.batchResult(rep, results), err
	}, 0, ""
}

func hasImageExt(name string) bool {
	return folderrun.ImageExts[strings.ToLower(filepath.Ext(name))]
}
