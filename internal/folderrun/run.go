package folderrun

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/phsc84/desksafe/internal/fsutil"
	"github.com/phsc84/desksafe/internal/guard"
)

// Outcomes of a file.
const (
	Converted = "converted"
	Skipped   = "skipped"
	Failed    = "failed"
)

// What happened to an original (FR-21, FR-23); "" when it wasn't to be
// deleted or wasn't converted.
const (
	Recycled = "recycled"
	Deleted  = "deleted permanently"
	Kept     = "kept"
)

// Row is the result for one file (section 8).
type Row struct {
	Path    string `json:"path"`   // relative to the chosen folder, for display
	Output  string `json:"output"` // file name
	Outcome string `json:"outcome"`
	// Reason says why a file was skipped or failed, or its original kept.
	Reason   string   `json:"reason"`
	Before   int64    `json:"before"`
	After    int64    `json:"after"`
	Original string   `json:"original"`
	Warnings []string `json:"warnings"`
}

// Progress are the counters of a run (FR-15).
type Progress struct {
	Done               int    `json:"done"`
	Total              int    `json:"total"`
	Current            string `json:"current"` // relative path of the file started last
	Converted          int    `json:"converted"`
	Skipped            int    `json:"skipped"`
	Failed             int    `json:"failed"`
	Recycled           int    `json:"recycled"`
	DeletedPermanently int    `json:"deletedPermanently"`
	Kept               int    `json:"kept"`
	Before             int64  `json:"before"` // of the converted files
	After              int64  `json:"after"`
	EtaMs              int64  `json:"etaMs,omitempty"` // 0: not known yet
}

// Originals deletes originals; tests replace it.
type Originals struct {
	// Recycle moves a file to the Recycle Bin; on error the file is still
	// there.
	Recycle func(path string) error
	// NoBin reports whether a folder's drive has no Recycle Bin.
	NoBin func(dir string) (drive string, none bool)
}

// RunOptions are the choices for a run.
type RunOptions struct {
	Options
	DeleteOriginals bool // FR-8
	// DeletePermanently was confirmed for this run (FR-12a). It only counts
	// on drives without a Recycle Bin.
	DeletePermanently bool
}

type run struct {
	o        RunOptions
	t        Tool
	del      Originals
	noBin    bool
	names    fsutil.Names
	progress func(Progress)
	stop     context.CancelCauseFunc

	mu      sync.Mutex
	p       Progress
	start   time.Time
	pending int // files that need converting, for the time left
	worked  int // of these, finished
}

// Run scans again (FR-5a) and converts every file. A failed file doesn't
// end the run (IM-12). On cancel, finished outputs stay and the files being
// processed are discarded (FR-17). Run returns the rows of all finished
// files and the final counters; err is the context's error after a cancel,
// or says why the run couldn't go on.
func Run(ctx context.Context, o RunOptions, t Tool, del Originals, progress func(Progress)) ([]Row, Progress, error) {
	files, err := Find(ctx, o.Options, t, nil)
	if err != nil {
		return nil, Progress{}, err
	}
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	r := &run{o: o, t: t, del: del, progress: progress, stop: stop, start: time.Now()}
	if o.DeleteOriginals {
		_, r.noBin = del.NoBin(o.Root)
	}
	r.p.Total = len(files)

	rows := make([]Row, len(files))
	var todo []int
	for i, f := range files { // what the scan already decided
		rows[i] = Row{Path: f.Rel, Warnings: []string{}}
		switch {
		case f.Fail != "":
			rows[i].Outcome, rows[i].Reason = Failed, f.Fail
		case f.Skip != "":
			rows[i].Outcome, rows[i].Reason, rows[i].Before = Skipped, f.Skip, f.Info.Size()
		default:
			todo = append(todo, i)
			continue
		}
		r.count(&rows[i])
	}
	r.pending = len(todo)
	r.report()

	next := make(chan int)
	var wg sync.WaitGroup
	for range min(t.Workers(), len(todo)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				if ctx.Err() != nil {
					continue // cancelled while this file was handed out
				}
				r.started(files[i].Rel)
				if row, ok := r.file(ctx, files[i]); ok {
					rows[i] = row
					r.finished(&rows[i])
				}
			}
		}()
	}
feed:
	for _, i := range todo {
		select {
		case next <- i:
		case <-ctx.Done():
			break feed
		}
	}
	close(next)
	wg.Wait()

	done := rows[:0]
	for _, row := range rows {
		if row.Outcome != "" {
			done = append(done, row)
		}
	}
	r.p.Current, r.p.EtaMs = "", 0
	if ctx.Err() != nil {
		return done, r.p, context.Cause(ctx)
	}
	return done, r.p, nil
}

// file converts one file. ok is false when it was cancelled: then nothing
// was written and it has no result.
func (r *run) file(ctx context.Context, f File) (row Row, ok bool) {
	row = Row{Path: f.Rel, Before: f.Info.Size(), Warnings: []string{}}
	in := filepath.Join(r.o.Root, f.Rel)
	fail := func(err error) (Row, bool) {
		if ctx.Err() != nil {
			return row, false
		}
		row.Outcome, row.Reason = Failed, reason(err)
		if fsutil.DiskFull(err) {
			r.stop(errors.New("The output drive is full."))
		} else if !reachable(r.o.Root) || (r.o.OutDir != "" && !reachable(r.o.OutDir)) {
			r.stop(errUnreachable)
		}
		return row, true
	}

	// The file as it is now: the output gets its times, and it is only
	// deleted if it is still the same then.
	before, err := os.Stat(in)
	if err != nil {
		return fail(err)
	}
	row.Before = before.Size()
	dir := r.o.outDir(f.Rel)
	tmpDir := dir
	if !r.o.beside() { // subfolders are only made for files that are written
		tmpDir = r.o.OutDir
	}
	tf, err := os.CreateTemp(tmpDir, fsutil.TempPattern)
	if err != nil {
		return fail(err)
	}
	tmp := tf.Name()
	tf.Close()

	var res Outcome
	err = guard.Call(func() (err error) { res, err = r.t.Convert(ctx, in, tmp, r.o.DeleteOriginals); return err })
	if err == nil && res.Skip == "" {
		err = r.complete(tmp, before)
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil || res.Skip != "" {
		os.Remove(tmp)
		if err != nil {
			return fail(err)
		}
		row.Outcome, row.Reason = Skipped, res.Skip
		return row, true
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		os.Remove(tmp)
		return fail(err)
	}
	row.After = size(tmp)
	out, err := r.names.Place(tmp, dir, r.t.OutputName(filepath.Base(f.Rel)))
	if err != nil {
		return fail(err)
	}
	row.Outcome, row.Output, row.Warnings = Converted, filepath.Base(out), append(row.Warnings, res.Warnings...)
	if !r.o.DeleteOriginals {
		return row, true
	}

	keep := res.Keep
	switch now, err := os.Stat(in); {
	case keep != "":
	case ctx.Err() != nil:
		keep = "cancelled before it was deleted"
	case size(out) != row.After: // renamed into place and complete (FR-9)
		keep = "the output is incomplete"
	case err != nil || now.Size() != before.Size() || !now.ModTime().Equal(before.ModTime()):
		keep = "changed during the conversion"
	}
	if keep == "" {
		row.Original, keep = r.delete(in)
	}
	if keep != "" {
		row.Original, row.Reason = Kept, keep
		return row, true
	}
	if final := r.t.FinalName(filepath.Base(f.Rel)); final != r.t.OutputName(filepath.Base(f.Rel)) { // FP-3
		to := filepath.Join(dir, final)
		if err := fsutil.RenameNoReplace(out, to); err != nil {
			row.Warnings = append(row.Warnings, "couldn't be renamed to "+final+": "+reason(err))
		} else {
			fsutil.CopyTimes(before, to) //nolint:errcheck // Windows may keep other times for a reused name
			row.Output = final
		}
	}
	return row, true
}

// complete gives a written output the original's times (FR-7a) and, before
// an original is deleted, makes sure it is on the disk (FR-11).
func (r *run) complete(tmp string, original fs.FileInfo) error {
	if r.o.DeleteOriginals {
		f, err := os.OpenFile(tmp, os.O_RDWR, 0)
		if err != nil {
			return err
		}
		err = f.Sync()
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return fsutil.CopyTimes(original, tmp)
}

// delete removes a converted original (FR-10): to the Recycle Bin, or
// permanently only on a drive without one and only when confirmed.
func (r *run) delete(path string) (how, keep string) {
	if r.noBin {
		if !r.o.DeletePermanently {
			return "", "no Recycle Bin, not confirmed"
		}
		if err := os.Remove(path); err != nil {
			return "", "couldn't be deleted: " + reason(err)
		}
		return Deleted, ""
	}
	if err := r.del.Recycle(path); err != nil {
		return "", "couldn't be moved to the Recycle Bin"
	}
	return Recycled, ""
}

// --- counters ---------------------------------------------------------------

func (r *run) started(rel string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.p.Current = rel
	r.report()
}

func (r *run) finished(row *Row) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.worked++
	r.count(row)
	r.p.EtaMs = eta(time.Since(r.start), r.worked, r.pending)
	r.report()
}

func (r *run) report() {
	if r.progress != nil {
		r.progress(r.p)
	}
}

func (r *run) count(row *Row) {
	r.p.Done++
	switch row.Outcome {
	case Converted:
		r.p.Converted++
		r.p.Before += row.Before
		r.p.After += row.After
	case Skipped:
		r.p.Skipped++
	case Failed:
		r.p.Failed++
	}
	switch row.Original {
	case Recycled:
		r.p.Recycled++
	case Deleted:
		r.p.DeletedPermanently++
	case Kept:
		r.p.Kept++
	}
}

// eta is the estimated time left in ms, from the average so far; 0 before 5
// files or 10 s (FR-15).
func eta(elapsed time.Duration, done, total int) int64 {
	if done == 0 || (done < 5 && elapsed < 10*time.Second) {
		return 0
	}
	return (elapsed * time.Duration(total-done) / time.Duration(done)).Milliseconds()
}

func reachable(dir string) bool { _, err := os.Stat(dir); return err == nil }

func size(path string) int64 {
	fi, err := os.Stat(path)
	if err != nil {
		return -1
	}
	return fi.Size()
}
