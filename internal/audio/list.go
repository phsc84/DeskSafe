package audio

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/phsc84/desksafe/internal/fsutil"
)

// MaxFiles is the most files one list holds (AU-2).
const MaxFiles = 20000

// ErrTooMany means that a list would exceed MaxFiles.
var ErrTooMany = errors.New("more than 20,000 files")

// IsAudioName reports whether name has an extension the audio tools pick
// up (AU-1).
func IsAudioName(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp3", ".flac":
		return true
	}
	return false
}

// Entry is a listed file, or a subfolder that can't be read, with the reason in Err.
type Entry struct {
	Path string
	Info fs.FileInfo
	Err  error
}

var readDir = os.ReadDir // tests let it fail

// List returns the MP3 and FLAC files in root and all its subfolders, with
// SPEC-folders FR-2's rules: links, junctions and mount points are neither
// listed nor followed; hidden and system items and names starting with a
// dot are skipped. limit is how many more files the list may take.
func List(ctx context.Context, root string, limit int) ([]Entry, error) {
	var out []Entry
	var walk func(dir string) error
	walk = func(dir string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		entries, err := readDir(dir)
		if err != nil {
			if dir == root {
				return err
			}
			out = append(out, Entry{Path: dir, Err: err})
			return nil
		}
		var dirs []string
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, ".") || !e.IsDir() && !IsAudioName(name) {
				continue
			}
			fi, err := e.Info()
			if err != nil || fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 || fsutil.Hidden(fi) {
				continue
			}
			p := filepath.Join(dir, name)
			switch {
			case fi.IsDir():
				dirs = append(dirs, p)
			case fi.Mode().IsRegular():
				if len(out) >= limit {
					return ErrTooMany
				}
				out = append(out, Entry{Path: p, Info: fi})
			}
		}
		for _, d := range dirs {
			if err := walk(d); err != nil {
				return err
			}
		}
		return nil
	}
	err := walk(root)
	return out, err
}
