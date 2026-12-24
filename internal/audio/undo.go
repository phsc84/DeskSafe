package audio

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/phsc84/desksafe/internal/audiotag"
	"github.com/phsc84/desksafe/internal/fsutil"
)

// UndoLimit is the most metadata one run may save for Undo (AU-9).
const UndoLimit = 2 << 30

// Undo keeps the metadata of the files a run changed, so that they can be
// restored byte for byte (AU-9): everything outside the audio region,
// written back around the file's current audio region.
type Undo struct {
	mu      sync.Mutex
	dir     string
	n       int
	entries map[string]*undoEntry
	order   []string
}

type undoEntry struct {
	path       string
	data       string // file with head and tail
	head, tail int64
	hash       [32]byte    // audio region
	orig       fs.FileInfo // the original's times
	after      fs.FileInfo // the changed file, to notice changes by others
	sum        [32]byte    // its content: a change can keep its size and time (SF-19)
}

// NewUndo keeps its data in dir, which must exist (SEC-7's temp folder).
func NewUndo(dir string) *Undo {
	return &Undo{dir: dir, entries: map[string]*undoEntry{}}
}

// Len is the number of files that can be restored.
func (u *Undo) Len() int {
	u.mu.Lock()
	defer u.mu.Unlock()
	n := 0
	for _, e := range u.entries {
		if e.after != nil {
			n++
		}
	}
	return n
}

// Clear forgets everything and removes the saved data.
func (u *Undo) Clear() {
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, e := range u.entries {
		os.Remove(e.data)
	}
	u.entries = map[string]*undoEntry{}
	u.order = nil
}

func (u *Undo) save(path string, src io.ReaderAt, f *audiotag.File, fi fs.FileInfo, hash [32]byte) error {
	u.mu.Lock()
	u.n++
	data := filepath.Join(u.dir, fmt.Sprintf("undo-%d.bin", u.n))
	u.mu.Unlock()
	out, err := os.Create(data)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(out)
	_, err = io.Copy(w, io.NewSectionReader(src, 0, f.AudioStart))
	if err == nil {
		_, err = io.Copy(w, io.NewSectionReader(src, f.AudioEnd, f.Size-f.AudioEnd))
	}
	if err == nil {
		err = w.Flush()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(data)
		return err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if old := u.entries[path]; old != nil {
		os.Remove(old.data)
	} else {
		u.order = append(u.order, path)
	}
	u.entries[path] = &undoEntry{path: path, data: data, head: f.AudioStart, tail: f.Size - f.AudioEnd, hash: hash, orig: fi}
	return nil
}

// drop forgets a file whose change failed.
func (u *Undo) drop(path string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if e := u.entries[path]; e != nil && e.after == nil {
		os.Remove(e.data)
		delete(u.entries, path)
	}
}

// written records the changed file's size and time, and the SHA-256 of its content.
func (u *Undo) written(path string, sum [32]byte) {
	fi, err := os.Stat(path)
	u.mu.Lock()
	defer u.mu.Unlock()
	if e := u.entries[path]; e != nil && err == nil {
		e.after, e.sum = fi, sum
	}
}

// Restored is the outcome of restoring one file.
type Restored struct {
	Path string
	Err  error
}

// Restore writes every saved file back as it was before the run, through
// the same steps as Apply; progress is called after each file. Files
// changed by others since are skipped and forgotten. Files that couldn't be
// restored for another reason (in use, drive gone) and those not reached
// before a cancel stay, so that Restore can be called again: this is the
// only copy of their old metadata.
func (u *Undo) Restore(ctx context.Context, progress func(done, total int)) []Restored {
	u.mu.Lock()
	var list []*undoEntry
	for _, p := range u.order {
		if e := u.entries[p]; e != nil && e.after != nil {
			list = append(list, e)
		}
	}
	u.mu.Unlock()
	var out []Restored
	for i, e := range list {
		if ctx.Err() != nil {
			break
		}
		err := restore(ctx, e)
		if err == nil || errors.Is(err, errChangedSince) {
			u.forget(e)
		}
		out = append(out, Restored{Path: e.path, Err: describe(err)})
		if progress != nil {
			progress(i+1, len(list))
		}
	}
	return out
}

// forget removes one file and its saved data.
func (u *Undo) forget(e *undoEntry) {
	u.mu.Lock()
	defer u.mu.Unlock()
	os.Remove(e.data)
	delete(u.entries, e.path)
	u.order = slices.DeleteFunc(u.order, func(p string) bool { return p == e.path })
}

var errChangedSince = errors.New("changed by another program since the run; left as it is")

func restore(ctx context.Context, e *undoEntry) error {
	if err := sameAsBefore(e.path, e.after); err != nil {
		if errors.Is(err, ErrChanged) {
			return errChangedSince
		}
		return err
	}
	in, err := openHeld(e.path)
	if err != nil {
		return err
	}
	defer in.Close()
	h := sha256.New()
	if _, err := io.Copy(h, in); err != nil {
		return err
	}
	if !bytes.Equal(h.Sum(nil), e.sum[:]) {
		return errChangedSince
	}
	f, err := audiotag.Read(in, e.after.Size())
	if err != nil {
		return err
	}
	saved, err := os.Open(e.data)
	if err != nil {
		return err
	}
	defer saved.Close()

	tmp := TempName(e.path)
	os.Remove(tmp)
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	cw := &ctxWriter{ctx: ctx, w: out}
	w := bufio.NewWriterSize(cw, 1<<20)
	_, err = io.Copy(w, io.NewSectionReader(saved, 0, e.head))
	if err == nil {
		_, err = io.Copy(w, io.NewSectionReader(in, f.AudioStart, f.AudioEnd-f.AudioStart))
	}
	if err == nil {
		_, err = io.Copy(w, io.NewSectionReader(saved, e.head, e.tail))
	}
	if err == nil {
		err = w.Flush()
	}
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = checkRestored(tmp, e)
	}
	if err == nil {
		err = fsutil.CopyTimes(e.orig, tmp)
	}
	in.Close()
	if err == nil {
		return fsutil.ReplaceFile(tmp, e.path) // removes tmp itself, if it may
	}
	os.Remove(tmp)
	return err
}

// checkRestored reads the restored file: the original's size and audio.
func checkRestored(tmp string, e *undoEntry) error {
	r, err := os.Open(tmp)
	if err != nil {
		return err
	}
	defer r.Close()
	fi, err := r.Stat()
	if err != nil {
		return err
	}
	if fi.Size() != e.orig.Size() {
		return fmt.Errorf("%w: the restored file has the wrong size", audiotag.ErrCheck)
	}
	f, err := audiotag.Read(r, fi.Size())
	if err != nil {
		return fmt.Errorf("%w: the restored file can't be read (%v)", audiotag.ErrCheck, err)
	}
	h, err := audiotag.AudioHash(r, f)
	if err != nil {
		return err
	}
	if h != e.hash {
		return fmt.Errorf("%w: the audio data differs", audiotag.ErrCheck)
	}
	return nil
}

// Renamed tells where the files are now that others have renamed (RN-9); now returns the new path of an old one.
func (u *Undo) Renamed(now func(path string) string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	entries, order := map[string]*undoEntry{}, []string(nil)
	for _, old := range u.order {
		if e := u.entries[old]; e != nil { // not dropped
			e.path = now(old)
			entries[e.path], order = e, append(order, e.path)
		}
	}
	u.entries, u.order = entries, order
}
