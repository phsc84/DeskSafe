package rename

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// MaxItems is how many items one Add may list (RN-1).
const MaxItems = 20000

// Entry is an item found by List or Stat.
type Entry struct {
	Path              string
	Dir               bool
	Created, Modified time.Time
}

// link reports whether mode is a symbolic link or a junction (Go reports
// junctions and other mount points as irregular). Links are neither listed
// nor followed (RN-1).
func link(mode fs.FileMode) bool { return mode&(fs.ModeSymlink|fs.ModeIrregular) != 0 }

// Stat returns the entry for one item.
func Stat(path string) (Entry, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return Entry{}, err
	}
	return entry(path, fi), nil
}

func entry(path string, fi fs.FileInfo) Entry {
	return Entry{Path: path, Dir: fi.IsDir(), Created: created(fi), Modified: fi.ModTime()}
}

// List returns everything inside the folder root, at all levels, in
// lexical order with each folder before its contents; root itself isn't
// included. Links are skipped, as are folders that can't be read. It fails
// when there are more than limit items.
func List(root string, limit int) ([]Entry, error) {
	var out []Entry
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if path == root {
			return err // an unreadable root is an error
		}
		if err != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		if link(fi.Mode()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if len(out) == limit {
			return fmt.Errorf("%s has more than %d items.", filepath.Base(root), limit)
		}
		out = append(out, entry(path, fi))
		return nil
	})
	return out, err
}
