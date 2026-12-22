package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/fsutil"
	"github.com/phsc84/desksafe/internal/guard"
	"github.com/phsc84/desksafe/internal/img"
	"github.com/phsc84/desksafe/internal/pdf"
	"github.com/phsc84/desksafe/internal/pdfa"
	"github.com/phsc84/desksafe/internal/recycle"
)

// pdfOps is the part of internal/pdf the jobs use; tests may slow it down.
type pdfOps interface {
	Open(ctx context.Context, in string) (pdf.Info, error)
	Merge(ctx context.Context, inputs []string, out string, optimize bool) error
	Rearrange(ctx context.Context, in, out string, pages []pdf.PageEdit) (lost []string, err error)
	Compress(ctx context.Context, in, out string, level pdf.Level, progress func(done, total int)) (pdf.CompressStats, error)
}

type realPDF struct{}

func (realPDF) Open(ctx context.Context, in string) (pdf.Info, error) { return pdf.Open(ctx, in) }
func (realPDF) Merge(ctx context.Context, in []string, out string, optimize bool) error {
	return pdf.Merge(ctx, in, out, optimize)
}
func (realPDF) Rearrange(ctx context.Context, in, out string, pages []pdf.PageEdit) ([]string, error) {
	return pdf.Rearrange(ctx, in, out, pages)
}
func (realPDF) Compress(ctx context.Context, in, out string, l pdf.Level, progress func(done, total int)) (pdf.CompressStats, error) {
	return pdf.Compress(ctx, in, out, l, progress)
}

// pdfaOps is internal/pdfa as the server uses it; tests replace it, since
// the real conversion runs Ghostscript.
type pdfaOps interface {
	Analyze(ctx context.Context, in string) (*pdfa.Analysis, error)
	Convert(ctx context.Context, in, out, workRoot string) (*pdfa.Result, error)
}

type realPDFA struct{}

func (realPDFA) Analyze(ctx context.Context, in string) (*pdfa.Analysis, error) {
	return pdfa.Analyze(ctx, in)
}
func (realPDFA) Convert(ctx context.Context, in, out, work string) (*pdfa.Result, error) {
	return pdfa.Convert(ctx, in, out, work)
}

const (
	stateRunning = "running"
	stateDone    = "done"
	stateFailed  = "failed"
)

// job is a running or finished operation (API-1).
type job struct {
	ID     string         `json:"id"`
	Tool   string         `json:"tool"`
	State  string         `json:"state"`
	Output *outputFile    `json:"output"`
	Result map[string]any `json:"result,omitempty"`
	Error  string         `json:"error,omitempty"`
	Millis int64          `json:"ms"`
	// Image batches (SPEC-images IU-3, IU-4) use done, total and current;
	// folder runs (SPEC-folders FR-15) all counters; scans only done.
	Progress *folderrun.Progress `json:"progress,omitempty"`
	Results  []img.FileResult    `json:"results,omitempty"`
	// Audio jobs (SPEC-audio AU-14): one row per file.
	Audio []audioRow `json:"audio,omitempty"`

	rows []folderrun.Row // a folder run's results (GET /api/jobs/{id}/results)

	cancel context.CancelFunc // ends a running job (POST /api/jobs/{id}/cancel)
}

type jobRequest struct {
	Tool   string   `json:"tool"`
	Inputs []string `json:"inputs"`
	Output string   `json:"output"`
	folderRequest
	Options struct {
		Pages    []pdf.PageEdit `json:"pages,omitempty"`    // rearrange
		Level    string         `json:"level,omitempty"`    // compress
		Optimize bool           `json:"optimize,omitempty"` // merge: optimize losslessly too (MG-7)
		// Image tools (SPEC-images section 5); level is shared with compress.
		Format   string `json:"format,omitempty"`
		Quality  int    `json:"quality,omitempty"`
		Percent  int    `json:"percent,omitempty"`
		StripGPS bool   `json:"stripGPS,omitempty"`
	} `json:"options"`
}

func (s *Server) handleStartJob(w http.ResponseWriter, r *http.Request) {
	var req jobRequest
	if !readJSON(w, r, &req) {
		return
	}
	var run runner
	var status int
	var msg string
	switch {
	case req.InputFolder != "":
		run, status, msg = s.prepareFolderJob(req)
	case req.Tool == "compress" && !s.isOutput(req.Output):
		run, status, msg = s.prepareCompressAll(req)
	case isImageTool(req.Tool):
		run, status, msg = s.prepareImageJob(req)
	default:
		run, status, msg = s.prepareJob(req)
	}
	if run == nil {
		writeError(w, status, msg)
		return
	}
	s.start(w, req.Tool, folderrun.Progress{}, run)
}

// runner is what a job does. Its result goes to the page; image batches and
// audio jobs return one after a cancel, too.
type runner func(ctx context.Context, r *reporter) (map[string]any, error)

// reporter is how a running job shows what it is doing; the page may be
// reading the job at any time.
type reporter struct {
	s *Server
	j *job
}

func (r *reporter) set(f func(*job)) {
	r.s.mu.Lock()
	defer r.s.mu.Unlock()
	f(r.j)
}

func (r *reporter) progress(p folderrun.Progress) { r.set(func(j *job) { j.Progress = &p }) }

// maxJobs is how many finished jobs are kept, for their results.
const maxJobs = 5

// start runs a job in the background, unless one is running already
// (API-1), and answers with its first state. The PC stays awake meanwhile
// (FR-18, AU-12). begin shows the progress before the first report, if it
// has a total.
func (s *Server) start(w http.ResponseWriter, tool string, begin folderrun.Progress, run runner) {
	s.mu.Lock()
	if s.job != nil && s.job.State == stateRunning {
		s.mu.Unlock()
		writeError(w, http.StatusConflict, "An operation is already running.")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	j := &job{ID: randomHex(8), Tool: tool, State: stateRunning, cancel: cancel}
	if begin.Total > 0 {
		j.Progress = &begin
	}
	s.job, s.jobs[j.ID] = j, j
	s.jobOrder = append(s.jobOrder, j.ID)
	for len(s.jobOrder) > maxJobs {
		delete(s.jobs, s.jobOrder[0])
		s.jobOrder = s.jobOrder[1:]
	}
	started := j.snapshot()
	s.mu.Unlock()

	go func() {
		defer cancel()
		defer recycle.KeepAwake()()
		start := time.Now()
		var result map[string]any
		err := guard.Call(func() (err error) { result, err = run(ctx, &reporter{s, j}); return err })
		s.mu.Lock()
		defer s.mu.Unlock()
		j.Millis = time.Since(start).Milliseconds()
		j.Result = result
		if err != nil {
			j.State, j.Error = stateFailed, err.Error()
			if errors.Is(err, context.Canceled) {
				j.Error = "Cancelled."
			}
			return
		}
		j.State = stateDone
	}()
	writeJSON(w, http.StatusAccepted, started)
}

func (s *Server) handleJob(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	j, ok := s.jobs[r.PathValue("id")]
	var snap job
	if ok {
		snap = j.snapshot()
	}
	s.mu.Unlock()
	if !ok {
		writeError(w, http.StatusNotFound, "Unknown operation.")
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (j *job) snapshot() job {
	c := *j
	c.cancel, c.rows = nil, nil
	return c
}

// handleCancelJob asks a running job to stop; it then ends as failed with
// "Cancelled." (PA-8). Jobs that can't be interrupted finish normally.
func (s *Server) handleCancelJob(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	j, ok := s.jobs[r.PathValue("id")]
	if ok && j.State == stateRunning && j.cancel != nil {
		j.cancel()
	}
	s.mu.Unlock()
	if !ok {
		writeError(w, http.StatusNotFound, "Unknown operation.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// prepareJob validates a request and returns the function that runs it,
// or the status and message to refuse it with.
func (s *Server) prepareJob(req jobRequest) (runner, int, string) {
	out, ok := lookup[outputFile](s, req.Output)
	if !ok {
		return nil, http.StatusBadRequest, "Choose where to save the result first."
	}
	if len(req.Inputs) == 0 {
		return nil, http.StatusBadRequest, "No input file."
	}
	inputs := make([]string, len(req.Inputs))
	for i, h := range req.Inputs {
		in, ok := lookup[pdfFile](s, h)
		if !ok {
			return nil, http.StatusBadRequest, "Unknown input file."
		}
		if sameFile(out.path, in.input) { // API-3
			return nil, http.StatusBadRequest, "Choose another file name: the original can't be overwritten."
		}
		inputs[i] = in.path
	}
	dst := out.path
	write := func(rep *reporter, f func(tmp string) error) error { // API-2
		rep.set(func(j *job) { j.Output = &out })
		return fsutil.WriteAtomic(dst, f)
	}

	switch req.Tool {
	case "merge":
		if len(inputs) < 2 {
			return nil, http.StatusBadRequest, "Add at least two PDF files to merge."
		}
		optimize := req.Options.Optimize
		return func(ctx context.Context, rep *reporter) (map[string]any, error) {
			err := write(rep, func(tmp string) error { return s.pdf.Merge(ctx, inputs, tmp, optimize) })
			return map[string]any{"files": len(inputs)}, err
		}, 0, ""
	case "rearrange":
		if len(inputs) != 1 {
			return nil, http.StatusBadRequest, "Exactly one input file is needed."
		}
		pages := req.Options.Pages
		return func(ctx context.Context, rep *reporter) (map[string]any, error) {
			var lost []string
			err := write(rep, func(tmp string) (err error) {
				lost, err = s.pdf.Rearrange(ctx, inputs[0], tmp, pages)
				return err
			})
			return map[string]any{"pages": len(pages), "lost": lost}, err
		}, 0, ""
	case "compress":
		if len(inputs) != 1 {
			return nil, http.StatusBadRequest, "Exactly one input file is needed."
		}
		level, err := pdf.ParseLevel(req.Options.Level)
		if err != nil {
			return nil, http.StatusBadRequest, "Unknown compression level."
		}
		return func(ctx context.Context, rep *reporter) (map[string]any, error) {
			var st pdf.CompressStats
			err := write(rep, func(tmp string) (err error) {
				st, err = s.pdf.Compress(ctx, inputs[0], tmp, level, func(done, total int) {
					rep.progress(folderrun.Progress{Done: done, Total: total})
				})
				return err
			})
			return map[string]any{
				"before": size(inputs[0]), "after": size(dst),
				"seen": st.ImagesSeen, "rewritten": st.ImagesRewritten,
			}, err
		}, 0, ""
	case "pdfa":
		if !s.opts.Experimental {
			break // switched off until tested (docs/SPEC-pdfa.md SP-7)
		}
		if len(inputs) != 1 {
			return nil, http.StatusBadRequest, "Exactly one input file is needed."
		}
		return func(ctx context.Context, rep *reporter) (map[string]any, error) {
			var r *pdfa.Result
			err := write(rep, func(tmp string) (err error) {
				r, err = s.pdfa.Convert(ctx, inputs[0], tmp, s.tempDir)
				return err
			})
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"before": size(inputs[0]), "after": size(dst),
				"pages": r.Pages, "failed": r.Failed,
			}, nil
		}, 0, ""
	}
	return nil, http.StatusBadRequest, "Unknown tool."
}

func size(path string) int64 {
	fi, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return fi.Size()
}
