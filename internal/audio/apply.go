// Package audio holds the audio tools (SPEC-audio): listing files, Clean up
// tags, and changing a file's tags in place safely (section 4).
package audio

import (
	"bufio"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/phsc84/desksafe/internal/audiotag"
	"github.com/phsc84/desksafe/internal/fsutil"
)

// Change works out the plan for a file. It returns changed false when the
// file stays as it is; then nothing is written. src is the open original,
// for changes that need the audio (ReplayGain decodes it).
type Change func(ctx context.Context, src io.ReaderAt, f *audiotag.File) (p audiotag.Plan, changed bool, err error)

// Result is what Apply did to one file.
type Result struct {
	Changed       bool
	Before, After int64 // file sizes
}

// Errors for the result rows (AU-10).
var (
	ErrReadOnly = errors.New("read-only file")
	ErrInUse    = errors.New("in use, e.g. by a music player")
	ErrChanged  = errors.New("changed by another program while it was processed")
)

// TempName is the hidden temporary file a write of path uses (AU-4).
func TempName(path string) string {
	return filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+fsutil.AuxSuffix)
}

// openHeld is fsutil.OpenHeld; tests put a file server without locks there.
var openHeld = fsutil.OpenHeld

// Apply changes the tags of the file at path (SPEC-audio section 4): it
// reads the file, lets change work out the plan, writes a complete new file
// under TempName, checks it (AU-5), saves the old metadata in undo (if not
// nil), and replaces the original (AU-6). On any error the original is
// unchanged and the temporary file is gone.
func Apply(ctx context.Context, path string, change Change, keepModTime bool, undo *Undo) (Result, error) {
	in, err := openHeld(path) // nobody changes it meanwhile (SF-18)
	if err != nil {
		return Result{}, describe(err)
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return Result{}, describe(err)
	}
	res := Result{Before: fi.Size(), After: fi.Size()}
	f, err := audiotag.Read(in, fi.Size())
	if err != nil {
		return res, err
	}
	p, changed, err := change(ctx, in, f)
	if err != nil || !changed {
		return res, err
	}
	if fi.Mode().Perm()&0o200 == 0 {
		return res, ErrReadOnly
	}
	hash, err := audiotag.AudioHash(in, f)
	if err != nil {
		return res, describe(err)
	}

	tmp := TempName(path)
	os.Remove(tmp) // left by a crash (AU-6)
	fsutil.SweepTemp(filepath.Dir(path))
	size, sum, err := writeTemp(ctx, tmp, in, f, p)
	if err == nil {
		err = check(tmp, size, sum, f.Format, hash, p)
	}
	if err == nil && keepModTime {
		err = fsutil.CopyTimes(fi, tmp)
	}
	if err == nil && undo != nil {
		err = undo.save(path, in, f, fi, hash)
	}
	if err == nil {
		err = sameAsBefore(path, fi)
	}
	in.Close() // ReplaceFile needs the original closed
	if err == nil {
		err = fsutil.ReplaceFile(tmp, path) // removes tmp itself, if it may
	} else {
		os.Remove(tmp)
	}
	if err != nil {
		if undo != nil {
			undo.drop(path)
		}
		return res, describe(err)
	}
	if undo != nil {
		undo.written(path, sum)
	}
	res.Changed, res.After = true, size
	return res, nil
}

// writeTemp writes the new file and returns its size and SHA-256. What it
// leaves on an error, Apply removes.
func writeTemp(ctx context.Context, tmp string, src io.ReaderAt, f *audiotag.File, p audiotag.Plan) (int64, [32]byte, error) {
	var sum [32]byte
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return 0, sum, err
	}
	h := sha256.New()
	cw := &ctxWriter{ctx: ctx, w: io.MultiWriter(out, h)}
	bw := bufio.NewWriterSize(cw, 1<<20)
	err = audiotag.Write(bw, src, f, p)
	if err == nil {
		err = bw.Flush()
	}
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return 0, sum, err
	}
	copy(sum[:], h.Sum(nil))
	return cw.n, sum, nil
}

// check reads the new file back from disk (AU-5): the same bytes as
// written, the same audio, the intended tags.
func check(tmp string, size int64, sum [32]byte, format audiotag.Format, hash [32]byte, p audiotag.Plan) error {
	r, err := os.Open(tmp)
	if err != nil {
		return err
	}
	defer r.Close()
	h := sha256.New()
	n, err := io.Copy(h, r)
	if err != nil {
		return err
	}
	if n != size || string(h.Sum(nil)) != string(sum[:]) {
		return fmt.Errorf("%w: the file on disk differs from what was written", audiotag.ErrCheck)
	}
	return audiotag.Verify(r, size, format, hash, p)
}

// sameAsBefore makes sure that the original is still the one that was read:
// some file servers don't hold a file for one program (fsutil.OpenHeld).
func sameAsBefore(path string, before fs.FileInfo) error {
	now, err := os.Stat(path)
	if err != nil {
		return err
	}
	if now.Size() != before.Size() || !now.ModTime().Equal(before.ModTime()) {
		return ErrChanged
	}
	return nil
}

type ctxWriter struct {
	ctx context.Context
	w   io.Writer
	n   int64
}

func (c *ctxWriter) Write(b []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := c.w.Write(b)
	c.n += int64(n)
	return n, err
}

// describe finds the reasons that AU-10 names; the others are explained where they are shown (fsutil.Reason).
func describe(err error) error {
	var gone *fsutil.GoneError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &gone):
		return gone
	case fsutil.InUse(err):
		return ErrInUse
	}
	return err
}
