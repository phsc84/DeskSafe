package folderrun

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/phsc84/desksafe/internal/batch"
	"github.com/phsc84/desksafe/internal/fsutil"
	"github.com/phsc84/desksafe/internal/pdfa"
)

// Pair is an original that is still there although it has its PDF/A (section 6a).
type Pair struct {
	Rel     string // relative to the chosen folder
	Path    string
	Output  string // path of its PDF/A
	Differs string // what is different in the PDF/A, "" for nothing known
	Problem string // why the PDF/A can't take its place, "" if it can

	original, output fs.FileInfo // as they were when the user compared them
}

// FindKept lists the originals that have their PDF/A, and looks into both (KO-1, KO-2).
func FindKept(ctx context.Context, o Options, t PDFA, progress func(Progress)) ([]Pair, error) {
	o.SkipExisting = true
	files, err := Find(ctx, o, t, nil)
	if err != nil {
		return nil, err
	}
	var kept []Pair
	for _, f := range files {
		if f.Skip == t.Done() {
			kept = append(kept, Pair{Rel: f.Rel, Path: filepath.Join(o.Root, f.Rel),
				Output: filepath.Join(o.outDir(f.Rel), t.OutputNames(filepath.Base(f.Rel))[0])})
		}
	}
	p := Progress{Total: len(kept)}
	batch.Run(ctx, len(kept), batch.Task[Pair]{Workers: t.Workers(),
		Do: func(ctx context.Context, i int) (Pair, bool) {
			k := kept[i]
			k.look(ctx, t)
			return k, ctx.Err() == nil
		},
		Failed: func(i int, err error) Pair {
			k := kept[i]
			k.Problem = fsutil.Reason(err)
			return k
		},
		Started: func(i int) { p.Current = kept[i].Rel; progress(p) },
		Finished: func(i int, k Pair) {
			kept[i] = k
			p.Done++
			progress(p)
		}})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return kept, nil
}

// look finds out what is different, and whether the PDF/A can be the only file left.
func (k *Pair) look(ctx context.Context, t PDFA) {
	k.Problem = func() string {
		var err, outErr error
		k.original, err = os.Stat(k.Path)
		k.output, outErr = os.Stat(k.Output)
		if err = errors.Join(err, outErr); err != nil {
			return "one of the two files can't be read"
		}
		// The output has the time of its original (FR-7a) or a later one. Some drives only keep even seconds.
		if k.original.ModTime().Sub(k.output.ModTime()) > 2*time.Second {
			return "the original was changed after the conversion; convert it again"
		}
		was, err := t.Analyzer(ctx, k.Path)
		if err != nil {
			return "the original can't be read: " + fsutil.Reason(err)
		}
		if len(was.Blocking) > 0 { // then the PDF/A wasn't made from it as it is now
			return "the original can't be compared: " + strings.TrimSuffix(was.Blocking[0], ".")
		}
		k.Differs = strings.Join(was.Losses, "; ")
		is, err := t.Analyzer(ctx, k.Output)
		switch {
		case err != nil:
			return "the new file can't be read: " + fsutil.Reason(err)
		case len(is.Blocking) > 0 || is.PDFA == nil || *is.PDFA != pdfa.Claim{Part: 2, Conformance: "B"}:
			return "the new file isn't PDF/A-2b"
		case was.Pages > 0 && was.Pages != is.Pages: // 0: too damaged to count
			return fmt.Sprintf("the number of pages differs: %d instead of %d", is.Pages, was.Pages)
		}
		// What the run said of its checks is remembered nowhere (SF-133).
		if failed, err := t.Rechecker(ctx, k.Path, k.Output, t.WorkRoot); err != nil {
			k.differs("the conversion couldn't be checked again: " + fsutil.Reason(err))
		} else if len(failed) > 0 {
			k.differs(checkFailed + strings.Join(failed, ", "))
		}
		return ""
	}()
}

// differs puts what before the other differences.
func (k *Pair) differs(what string) {
	if k.Differs != "" {
		what += "; " + k.Differs
	}
	k.Differs = what
}

// ReplaceKept moves or deletes originals that the user has compared with their PDF/A, which then takes their name
// (KO-4). Everything else that keeps an original in a run keeps it here, too (FR-9).
func ReplaceKept(ctx context.Context, o RunOptions, t PDFA, del Originals, kept []Pair, progress func(Progress)) ([]Row, Progress, error) {
	if !o.away() {
		return nil, Progress{}, errors.New("Choose what becomes of the originals.")
	}
	if err := o.settle(t); err != nil {
		return nil, Progress{}, err
	}
	r := &run{o: o, t: t, del: del, progress: progress, start: time.Now(), copies: o.MoveOriginals && mustCopy(o.Options)}
	if o.DeleteOriginals {
		_, r.noBin = del.NoBin(o.Root)
	}
	r.p.Total = len(kept)
	rows := make([]Row, 0, len(kept))
	for _, k := range kept {
		if ctx.Err() != nil {
			break
		}
		r.started(k.Rel)
		rows = append(rows, r.replace(ctx, k))
		r.count(&rows[len(rows)-1])
	}
	r.nameLate(ctx, rows)
	r.p.Current = ""
	return rows, r.p, ctx.Err()
}

func (r *run) replace(ctx context.Context, k Pair) Row {
	row := Row{Path: k.Rel, Output: filepath.Base(k.Output), Outcome: Converted, Warnings: []string{}}
	keep := k.Problem
	if k.original == nil || k.output == nil {
		row.Original, row.Reason = Kept, keep
		return row
	}
	row.Before, row.After = k.original.Size(), k.output.Size()
	if now, err := os.Stat(k.Output); keep == "" && (err != nil || !now.ModTime().Equal(k.output.ModTime())) {
		keep = "the new file was changed meanwhile"
	}
	held, err := openHeld(k.Path)
	if err == nil {
		defer held.Close() //nolint:errcheck // only read, and closed already before it goes
	}
	r.sendAway(ctx, &row, keep, original{k.Path, k.original, held, err}, k.Output)
	return row
}
