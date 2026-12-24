// Package fsutil contains small file helpers shared by all tools.
package fsutil

import (
	"os"
	"path/filepath"
	"strings"
)

// Sync writes what Windows still holds back of the file path to the drive: its
// content, and its name if it was renamed.
func Sync(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	err = f.Sync()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// flush is Sync; tests let it fail.
var flush = Sync

// WriteAtomic creates dst by letting write fill a temporary file in the same
// directory and renaming it into place only on success. An existing dst is
// replaced (overwriting was confirmed in the Save dialog). The input files
// are never touched. The new content is on the drive before it takes the name,
// so that a power cut leaves the old file or the new one.
func WriteAtomic(dst string, write func(tmp string) error) error {
	f, err := CreateTemp(filepath.Dir(dst))
	if err != nil {
		return err
	}
	tmp := f.Name()
	f.Close()

	done := false
	defer func() { // also when write panics
		if !done {
			os.Remove(tmp)
		}
	}()
	if err := write(tmp); err != nil {
		return err
	}
	if err := flush(tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		return err
	}
	done = true
	return nil
}

// SiblingName returns "<dir>/<base>-<suffix><ext>" for path.
func SiblingName(path, suffix string) string {
	ext := filepath.Ext(path)
	return strings.TrimSuffix(path, ext) + "-" + suffix + ext
}

// SameFile reports whether a and b are the same file: the same path, or two
// ways to one file (a mapped drive and its network path, a hard link).
func SameFile(a, b string) bool {
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	if err1 != nil || err2 != nil {
		return a == b
	}
	if strings.EqualFold(filepath.Clean(aa), filepath.Clean(bb)) {
		return true
	}
	x, err1 := os.Stat(aa)
	y, err2 := os.Stat(bb)
	return err1 == nil && err2 == nil && os.SameFile(x, y)
}

// GoneError is a replacement in which the original is gone and the new file couldn't get its name.
type GoneError struct {
	At  string // where the new, complete file is
	Err error
}

func (e *GoneError) Error() string {
	return "Windows couldn't give the new file its name; the complete file is " + e.At
}
func (e *GoneError) Unwrap() error { return e.Err }
