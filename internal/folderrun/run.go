package folderrun

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/phsc84/desksafe/internal/batch"
	"github.com/phsc84/desksafe/internal/fsutil"
	"github.com/phsc84/desksafe/internal/guard"
)

// Outcomes of a file.
const (
	Converted = "converted"
	Skipped   = "skipped"
	Failed    = "failed"
)

// What happened to an original (FR-21, FR-23); "" when it was to stay
// anyway or wasn't converted.
const (
	Recycled = "recycled"
	Deleted  = "deleted permanently"
	Moved    = "moved"
	Kept     = "kept"
)

// Row is the result for one file (section 8).
type Row struct {
	Path    string // relative to the chosen folder, for display
	Output  string // file name
	Outcome string
	// Reason says why a file was skipped or failed, or its original kept.
	Reason   string
	Before   int64
	After    int64
	Original string
	Warnings []string
}

// Progress are the counters of a run (FR-15).
type Progress struct {
	Done               int
	Total              int
	Current            string // relative path of the file started last
	Converted          int
	Skipped            int
	Failed             int
	Recycled           int
	DeletedPermanently int
	Moved              int
	Kept               int
	Before             int64 // of the converted files
	After              int64
	EtaMs              int64 // 0: not known yet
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
	// MoveOriginals puts converted originals into Options.OriginalsDir instead (FM-1).
	MoveOriginals bool
}

// away reports whether originals leave their place.
func (o *RunOptions) away() bool { return o.DeleteOriginals || o.MoveOriginals }

// OriginalsDir is the folder for moved originals: MoveTo, or one beside the chosen folder, so that it is on the
// same drive. It is "" for a whole drive or share, which has nothing beside it (FM-2).
func (o Options) OriginalsDir() string {
	if o.MoveTo != "" {
		return filepath.Clean(o.MoveTo)
	}
	root := filepath.Clean(o.Root)
	if rest := root[len(filepath.VolumeName(root)):]; rest == "" || rest == string(filepath.Separator) {
		return ""
	}
	return root + "-originals"
}

// CanMove says why the originals of a run can't be moved, nil if they can. It compares only the names of the
// folders, so that a page can ask while a drive is slow; Run looks at the folders themselves, too.
func CanMove(o Options) error { return canMove(o, strings.EqualFold) }

func canMove(o Options, same func(a, b string) bool) error {
	to := o.OriginalsDir()
	switch {
	case to == "":
		return errors.New("The originals of a whole drive have no place beside it. Choose a folder for them on another drive.")
	case within(to, o.Root, same): // the next run would find them again
		return errors.New("The folder for the originals is in the folder they come from. Choose another one.")
	// They are meant to be deleted together, so nothing else may be there.
	case within(o.Root, to, same):
		return errors.New("The folder for the originals contains the folder they come from. Choose another one.")
	case o.OutDir != "" && within(o.OutDir, to, same):
		return errors.New("The originals will be moved to the output folder. Choose another one.")
	}
	return nil
}

// within reports whether path is dir or below it.
func within(path, dir string, same func(a, b string) bool) bool {
	for path, dir = filepath.Clean(path), filepath.Clean(dir); ; path = filepath.Dir(path) {
		if same(path, dir) {
			return true
		}
		if path == filepath.Dir(path) {
			return false
		}
	}
}

// mustCopy reports whether originals can't simply be renamed into their folder: a cloud service would undo that,
// and it is impossible from one drive or share to another.
func mustCopy(o Options) bool {
	to := o.OriginalsDir()
	return !strings.EqualFold(filepath.VolumeName(filepath.Clean(o.Root)), filepath.VolumeName(to)) || inCloud(o.Root) || o.MoveTo != "" && inCloud(to)
}

type run struct {
	o        RunOptions
	t        Tool
	del      Originals
	noBin    bool
	names    fsutil.Names
	copies   bool // originals are moved by a checked copy
	progress func(Progress)
	stop     context.CancelCauseFunc

	// Changed only before the batch and in its reports, which never overlap.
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
	if o.DeleteOriginals && !t.MayDelete() { // FR-25; the page doesn't offer it
		return nil, Progress{}, errors.New("The originals of this tool can't be deleted.")
	}
	if o.MoveOriginals {
		same := func(a, b string) bool { return strings.EqualFold(a, b) || fsutil.SameFile(a, b) }
		if err := canMove(o.Options, same); err != nil {
			return nil, Progress{}, err
		}
		if o.MoveTo != "" && !reachable(o.MoveTo) { // it was chosen, so it isn't made here
			return nil, Progress{}, errors.New("The folder for the originals can't be reached any more.")
		}
		o.DeleteOriginals, o.DeletePermanently = false, false
	}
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
	r.copies = o.MoveOriginals && mustCopy(o.Options)
	r.pending = len(todo)
	r.report()

	batch.Run(ctx, len(todo), batch.Task[Row]{
		Workers: t.Workers(),
		Do:      func(ctx context.Context, k int) (Row, bool) { return r.file(ctx, files[todo[k]]) },
		Failed: func(k int, err error) Row {
			f := files[todo[k]]
			return Row{Path: f.Rel, Before: f.Info.Size(), Warnings: []string{}, Outcome: Failed, Reason: fsutil.Reason(err)}
		},
		Started:  func(k int) { r.started(files[todo[k]].Rel) },
		Finished: func(k int, row Row) { rows[todo[k]] = row; r.finished(&row) },
	})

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
	fail := func(err error) (Row, bool) {
		if ctx.Err() != nil {
			return row, false
		}
		row.Outcome, row.Reason = Failed, fsutil.Reason(err)
		r.stopIfHopeless(err)
		return row, true
	}

	// The file as it is now: the output gets its times, and it is only
	// deleted if it is still the same then.
	in := filepath.Join(r.o.Root, f.Rel)
	var held *os.File // nobody changes it before it goes
	var heldErr error
	if r.o.away() {
		if held, heldErr = openHeld(in); heldErr == nil {
			defer held.Close() //nolint:errcheck // only read, and closed already before it goes
		}
	}
	before, err := os.Stat(in)
	if err != nil {
		return fail(err)
	}
	row.Before = before.Size()
	tmp, res, err := r.convert(ctx, in, f.Rel, before)
	if err != nil {
		return fail(err)
	}
	if res.Skip != "" {
		row.Outcome, row.Reason = Skipped, res.Skip
		return row, true
	}
	row.After = size(tmp)
	out, err := r.place(tmp, f.Rel, res.Name)
	if err != nil {
		return fail(err)
	}
	row.Outcome, row.Output, row.Warnings = Converted, filepath.Base(out), append(row.Warnings, res.Warnings...)
	if !r.o.away() {
		return row, true
	}

	keep := res.Keep
	if keep == "" && heldErr != nil {
		keep = "couldn't be protected from changes: " + fsutil.Reason(heldErr)
	}
	if keep == "" {
		keep = r.whyKeep(ctx, in, before, out, row.After)
	}
	if keep == "" {
		if r.o.MoveOriginals {
			row.Original, keep = r.move(held, before, in, f.Rel)
		} else {
			held.Close() //nolint:errcheck // only read
			row.Original, keep = r.delete(in)
		}
	}
	if keep != "" {
		row.Original, row.Reason = Kept, keep
		return row, true
	}
	r.takeName(&row, out, before)
	return row, true
}

// stopIfHopeless ends the run after an error that every other file would have, too.
func (r *run) stopIfHopeless(err error) {
	if fsutil.DiskFull(err) {
		r.stop(errors.New("The output drive is full."))
	} else if !reachable(r.o.Root) || (r.o.OutDir != "" && !reachable(r.o.OutDir)) {
		r.stop(errUnreachable)
	}
}

// convert writes the output of in to a temporary file, which is left only
// when there is neither an error nor a reason to skip the file.
func (r *run) convert(ctx context.Context, in, rel string, before fs.FileInfo) (tmp string, res Outcome, err error) {
	dir := r.o.outDir(rel)
	if !r.o.beside() { // subfolders are only made for files that are written
		dir = r.o.OutDir
	}
	tf, err := fsutil.CreateTemp(dir)
	if err != nil {
		return "", res, err
	}
	tmp = tf.Name()
	tf.Close()

	err = guard.Call(func() (err error) { res, err = r.t.Convert(ctx, in, tmp, r.o.away()); return err })
	if err == nil && res.Skip == "" {
		err = r.complete(tmp, before)
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil || res.Skip != "" {
		os.Remove(tmp)
	}
	return tmp, res, err
}

// place gives a finished output its folder and name ("": as the tool says beforehand); on error it is removed.
func (r *run) place(tmp, rel, name string) (out string, err error) {
	dir := r.o.outDir(rel)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		os.Remove(tmp)
		return "", err
	}
	if name == "" {
		name = r.t.OutputNames(filepath.Base(rel))[0]
	}
	return r.names.Place(tmp, dir, name)
}

// flush is fsutil.Sync; tests let it fail. openHeld is fsutil.OpenHeld (SF-18); tests put a file server without
// locks there.
var (
	flush    = fsutil.Sync
	openHeld = fsutil.OpenHeld
)

// whyKeep is the reason not to delete the original in, "" if there is none
// (FR-9): out must be complete, in what was converted, and out must keep its
// name even if the power fails now. Without that, a power cut could leave the
// only copy under its temporary name, which the next run deletes (WN-4).
func (r *run) whyKeep(ctx context.Context, in string, before fs.FileInfo, out string, written int64) string {
	now, err := os.Stat(in)
	switch {
	case ctx.Err() != nil:
		return "cancelled before it was deleted"
	case written < 0 || size(out) != written: // renamed into place and complete
		return "the output is incomplete"
	case err != nil || now.Size() != before.Size() || !now.ModTime().Equal(before.ModTime()):
		return "changed during the conversion"
	case flush(out) != nil:
		return "the output couldn't be written to the drive for certain"
	}
	return ""
}

// takeName gives an output its final name after the original is gone, if it has another one (FP-3).
func (r *run) takeName(row *Row, out string, before fs.FileInfo) {
	name := filepath.Base(row.Path)
	final := r.t.FinalName(name)
	if final == r.t.OutputNames(name)[0] {
		return
	}
	to := filepath.Join(filepath.Dir(out), final)
	if err := fsutil.RenameNoReplace(out, to); err != nil {
		row.Warnings = append(row.Warnings, "couldn't be renamed to "+final+": "+fsutil.Reason(err))
		return
	}
	fsutil.CopyTimes(before, to) //nolint:errcheck // Windows may keep other times for a reused name
	row.Output = final
}

// complete gives a written output the original's times (FR-7a) and, before
// an original is deleted, makes sure it is on the disk (FR-11).
func (r *run) complete(tmp string, original fs.FileInfo) error {
	if r.o.away() {
		if err := flush(tmp); err != nil {
			return err
		}
	}
	return fsutil.CopyTimes(original, tmp)
}

// move puts a converted original into the folder for originals, below the same subfolders (FM-1).
func (r *run) move(held *os.File, before fs.FileInfo, path, rel string) (how, keep string) {
	dir := filepath.Join(r.o.OriginalsDir(), filepath.Dir(rel))
	err := os.MkdirAll(dir, 0o755)
	if err == nil && r.copies {
		err = r.moveByCopy(held, before, path, dir)
	} else if err == nil {
		held.Close() //nolint:errcheck // only read
		_, err = r.names.Move(path, dir, filepath.Base(rel))
	}
	if err != nil {
		return "", "couldn't be moved: " + fsutil.Reason(err)
	}
	return Moved, ""
}

// delete removes a converted original (FR-10): to the Recycle Bin, or
// permanently only on a drive without one and only when confirmed.
func (r *run) delete(path string) (how, keep string) {
	if r.noBin {
		if !r.o.DeletePermanently {
			return "", "no Recycle Bin, not confirmed"
		}
		if err := os.Remove(path); err != nil {
			return "", "couldn't be deleted: " + fsutil.Reason(err)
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
	r.p.Current = rel
	r.report()
}

func (r *run) finished(row *Row) {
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
	case Moved:
		r.p.Moved++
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
