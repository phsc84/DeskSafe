package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/fsutil"
	"github.com/phsc84/desksafe/internal/img"
	"github.com/phsc84/desksafe/internal/recycle"
)

// Folder runs (docs/SPEC-folders.md): Archive (PDF/A) and Convert over a
// whole folder tree.

// folderRequest are the parts of a scan or job request that only folder
// runs have (section 8).
type folderRequest struct {
	InputFolder  string `json:"inputFolder"`
	Subfolders   bool   `json:"subfolders"`
	Filter       string `json:"filter"` // convert: "heic" (default) or "all" (FC-1)
	SkipExisting bool   `json:"skipExisting"`
	AlsoPdfa     bool   `json:"alsoPdfa"` // pdfa: FP-2
	// Jobs only.
	DeleteOriginals   bool `json:"deleteOriginals"`
	DeletePermanently bool `json:"deletePermanently"` // confirmed (FR-12a)
}

// folderSetup turns a request into the options and tool of a run, or the
// message to refuse it with. Folders come only from handles (SEC-6).
func (s *Server) folderSetup(req jobRequest) (o folderrun.Options, t folderrun.Tool, msg string) {
	if !s.opts.Experimental {
		return o, nil, "Unknown tool."
	}
	in, ok := s.lookup(req.InputFolder)
	if !ok || !in.inDir {
		return o, nil, "Choose a folder first."
	}
	if len(req.Inputs) > 0 {
		return o, nil, "Files and a folder can't be combined."
	}
	o = folderrun.Options{Root: in.path, Subfolders: req.Subfolders, SkipExisting: req.SkipExisting}
	if req.Output != beside {
		out, ok := s.lookup(req.Output)
		if !ok || !out.outDir {
			return o, nil, "Choose an output folder first."
		}
		o.OutDir = out.path
	}
	switch req.Tool {
	case "pdfa":
		return o, folderrun.PDFA{Analyzer: s.pdfa.Analyze, Converter: s.pdfa.Convert, WorkRoot: s.tempDir, Also: req.AlsoPdfa}, ""
	case img.Convert:
		io := img.Options{Tool: img.Convert, Format: req.Options.Format, Quality: req.Options.Quality, StripGPS: req.Options.StripGPS}
		if err := io.Check(); err != nil {
			return o, nil, "Invalid options: " + err.Error()
		}
		if req.Filter != "" && req.Filter != "heic" && req.Filter != "all" {
			return o, nil, "Invalid options: unknown filter."
		}
		return o, folderrun.Images{Options: io, All: req.Filter == "all"}, ""
	}
	return o, nil, "This tool can't convert folders."
}

// handleScan counts the files of a folder (FR-4), as a job.
func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	var req jobRequest
	if !readJSON(w, r, &req) {
		return
	}
	o, t, msg := s.folderSetup(req)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	var j *job
	s.start(w, "scan", nil, func(started *job) { j = started }, func(ctx context.Context) (map[string]any, error) {
		files, err := folderrun.Find(ctx, o, t, func(n int) {
			if n%50 == 0 { // often enough to watch
				s.setProgress(j, folderrun.Progress{Done: n})
			}
		})
		if errors.Is(err, folderrun.ErrTooMany) { // FR-5
			return map[string]any{"tooMany": true}, nil
		}
		if err != nil {
			return nil, err
		}
		del, end := s.originals()
		defer end()
		sc := folderrun.Summarize(o, files, del.NoBin)
		return map[string]any{
			"files": sc.Files, "folders": sc.Folders, "bytes": sc.Bytes, "skipped": sc.Skipped,
			"unreadable": sc.Unreadable, "noRecycleBin": sc.NoRecycleBin, "tooMany": false,
		}, nil
	})
}

func (s *Server) setProgress(j *job, p folderrun.Progress) {
	s.mu.Lock()
	j.Progress = &p
	s.mu.Unlock()
}

// prepareFolderJob validates a folder run and returns the function that
// runs it. Originals are only deleted when the run was started with
// deleteOriginals, and only files this run finds itself (FR-25).
func (s *Server) prepareFolderJob(j func() *job, req jobRequest) (func(context.Context) (map[string]any, error), int, string) {
	o, t, msg := s.folderSetup(req)
	if msg != "" {
		return nil, http.StatusBadRequest, msg
	}
	if req.DeleteOriginals && !s.opts.ExperimentalDelete { // FR-8a
		return nil, http.StatusBadRequest, "Deleting originals isn't available yet."
	}
	if req.DeletePermanently && !req.DeleteOriginals {
		return nil, http.StatusBadRequest, "Invalid options."
	}
	return func(ctx context.Context) (map[string]any, error) {
		defer recycle.KeepAwake()() // FR-18
		del, end := s.originals()
		defer end()
		target := o.OutDir
		if target == "" {
			target = o.Root
		}
		out := s.register(&file{path: target, Name: filepath.Base(target), Folder: target, Dir: true, output: true})
		s.mu.Lock()
		for _, other := range s.jobs { // FR-24: only the last run has a report
			other.rows = nil
		}
		j().Output = out // Show in Explorer (FR-23)
		s.mu.Unlock()

		rows, p, err := folderrun.Run(ctx, folderrun.RunOptions{
			Options: o, DeleteOriginals: req.DeleteOriginals, DeletePermanently: req.DeletePermanently,
		}, t, del, func(p folderrun.Progress) { s.setProgress(j(), p) })
		if rows == nil {
			rows = []folderrun.Row{}
		}
		s.mu.Lock()
		j().rows, j().Progress = rows, &p
		s.mu.Unlock()
		return nil, err
	}, 0, ""
}

// folderResults returns a finished folder run's rows; otherwise it answers
// the request itself.
func (s *Server) folderResults(w http.ResponseWriter, r *http.Request) (j job, rows []folderrun.Row, ok bool) {
	s.mu.Lock()
	p, known := s.jobs[r.PathValue("id")]
	if known {
		j, rows = p.snapshot(), p.rows
	}
	s.mu.Unlock()
	switch {
	case !known || (rows == nil && j.State != stateRunning):
		writeError(w, http.StatusNotFound, "There are no results.")
	case j.State == stateRunning:
		writeError(w, http.StatusConflict, "The operation is still running.")
	default:
		return j, rows, true
	}
	return j, nil, false
}

// handleResults returns a part of the results per file. group limits them to
// one list of the summary: failed, kept or skipped (FR-22).
func (s *Server) handleResults(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, err1 := strconv.Atoi(orDefault(q.Get("offset"), "0"))
	limit, err2 := strconv.Atoi(orDefault(q.Get("limit"), "1000"))
	group := q.Get("group")
	if err1 != nil || err2 != nil || offset < 0 || limit < 1 || limit > 1000 ||
		(group != "" && group != folderrun.Failed && group != folderrun.Kept && group != folderrun.Skipped) {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	_, rows, ok := s.folderResults(w, r)
	if !ok {
		return
	}
	if group != "" {
		part := []folderrun.Row{}
		for _, row := range rows {
			if row.Outcome == group || row.Original == group {
				part = append(part, row)
			}
		}
		rows = part
	}
	total := len(rows)
	rows = rows[min(offset, total):min(offset+limit, total)]
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows, "total": total})
}

// handleReport saves the results as CSV (FR-23).
func (s *Server) handleReport(w http.ResponseWriter, r *http.Request) {
	j, rows, ok := s.folderResults(w, r)
	if !ok {
		return
	}
	name := "DeskSafe-" + j.Tool + "-" + time.Now().Format("2006-01-02-1504") + ".csv"
	path, err := s.opts.Dialogs.SaveReport("Save report", filepath.Join(s.opts.DefaultFolder, name))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if path == "" {
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": true})
		return
	}
	err = fsutil.WriteAtomic(path, func(tmp string) error {
		f, err := os.Create(tmp)
		if err != nil {
			return err
		}
		err = folderrun.WriteReport(f, rows)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		return err
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "The report couldn't be saved: "+err.Error())
		return
	}
	out := s.register(&file{path: path, Name: filepath.Base(path), Folder: filepath.Dir(path), output: true})
	writeJSON(w, http.StatusOK, map[string]any{"output": out})
}
