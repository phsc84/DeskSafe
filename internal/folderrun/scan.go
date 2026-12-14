// Package folderrun converts whole folder trees (docs/SPEC-folders.md):
// scanning, the run over every file with optional deletion of the
// originals, counters, results and the report. What is converted and how is
// up to a Tool (tools.go).
package folderrun

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/phsc84/desksafe/internal/fsutil"
)

// MaxFiles is how many matching files one run may have (FR-5).
const MaxFiles = 20000

var maxFiles = MaxFiles // tests lower it

// ErrTooMany: the folder has more than MaxFiles matching files.
var ErrTooMany = errors.New("More than 20,000 files. Choose a smaller folder.")

// Options are the choices that decide which files a run has.
type Options struct {
	Root         string // the chosen folder
	Subfolders   bool   // FR-2
	OutDir       string // FR-6; "": next to each original
	SkipExisting bool   // FR-7
}

// beside reports whether outputs go next to their originals, which is also
// the case when the chosen output folder is the source folder itself.
func (o Options) beside() bool { return o.OutDir == "" || sameDir(o.Root, o.OutDir) }

// outDir is where the output of the file rel goes.
func (o Options) outDir(rel string) string {
	if o.beside() {
		return filepath.Join(o.Root, filepath.Dir(rel))
	}
	return filepath.Join(o.OutDir, filepath.Dir(rel))
}

// File is a file (or an unreadable folder) found by Find.
type File struct {
	Rel  string // relative to the chosen folder
	Info fs.FileInfo
	Skip string // why it isn't converted, e.g. "already converted"
	Fail string // why it can't be, for folders that can't be read
}

// Scan is the result shown on the page (FR-4).
type Scan struct {
	Files   int            `json:"files"`   // to convert
	Folders int            `json:"folders"` // with files to convert
	Bytes   int64          `json:"bytes"`
	Skipped map[string]int `json:"skipped"` // by reason
	// Unreadable counts folders that couldn't be read.
	Unreadable   int     `json:"unreadable"`
	NoRecycleBin []Drive `json:"noRecycleBin"` // FR-10
	TooMany      bool    `json:"tooMany"`
}

// Drive is a drive without a Recycle Bin and how many files are on it.
type Drive struct {
	Drive string `json:"drive"`
	Files int    `json:"files"`
}

// Find lists the files a tool picks up, in the folders' order (FR-2, FR-3).
// It reads no file contents. found is told the number of files so far.
func Find(ctx context.Context, o Options, t Tool, found func(int)) ([]File, error) {
	if fi, err := os.Stat(o.Root); err != nil || !fi.IsDir() {
		return nil, errUnreachable
	}
	// The output folder isn't a source (FR-2). It is compared by identity, so
	// a mapped drive and its network path are recognised as the same.
	var exclude fs.FileInfo
	if !o.beside() {
		exclude, _ = os.Stat(o.OutDir)
	}
	var files []File
	var walk func(rel string) error
	walk = func(rel string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		dir := filepath.Join(o.Root, rel)
		entries, err := os.ReadDir(dir)
		if err != nil {
			if rel == "" {
				return errUnreachable
			}
			files = append(files, File{Rel: rel, Fail: "The folder can't be read: " + reason(err)})
			return nil
		}
		var dirs []string
		for _, e := range entries {
			name := e.Name()
			// Names starting with a dot are hidden on Unix and macOS, whose
			// shares don't always set the attribute; "._x.heic" there is not a
			// picture. DeskSafe's temporary files start with a dot, too.
			if strings.HasPrefix(name, ".") {
				continue
			}
			if !e.IsDir() && !t.Picks(name) && e.Type()&fs.ModeIrregular == 0 {
				continue
			}
			fi, err := e.Info()
			if err != nil || fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 || fsutil.Hidden(fi) {
				continue // gone meanwhile; links, junctions, mount points; hidden or system
			}
			p := filepath.Join(rel, name)
			switch {
			case fi.IsDir():
				if o.Subfolders && !(exclude != nil && os.SameFile(fi, exclude)) {
					dirs = append(dirs, p)
				}
			case fi.Mode().IsRegular() && t.Picks(name):
				if len(files) == maxFiles {
					return ErrTooMany
				}
				files = append(files, File{Rel: p, Info: fi, Skip: skip(o, t, p)})
				if found != nil {
					found(len(files))
				}
			}
		}
		for _, d := range dirs {
			if err := walk(d); err != nil {
				return err
			}
		}
		return nil
	}
	err := walk("")
	return files, err
}

// skip is the reason to leave a file out that its names alone give.
func skip(o Options, t Tool, rel string) string {
	name := filepath.Base(rel)
	if why := t.SkipName(name); why != "" {
		return why
	}
	if o.SkipExisting { // FR-7
		if _, err := os.Lstat(filepath.Join(o.outDir(rel), t.OutputName(name))); err == nil {
			return "already converted"
		}
		if src := t.SourceName(name); src != "" {
			if _, err := os.Lstat(filepath.Join(o.Root, filepath.Dir(rel), src)); err == nil {
				return "made by an earlier run"
			}
		}
	}
	return ""
}

// Summarize counts the files of a scan. noBin tells drives without a
// Recycle Bin; links aren't followed, so all files are on the same one.
func Summarize(o Options, files []File, noBin func(string) (string, bool)) *Scan {
	s := &Scan{Skipped: map[string]int{}, NoRecycleBin: []Drive{}}
	dirs := map[string]bool{}
	for _, f := range files {
		switch {
		case f.Fail != "":
			s.Unreadable++
		case f.Skip != "":
			s.Skipped[f.Skip]++
		default:
			s.Files++
			s.Bytes += f.Info.Size()
			dirs[filepath.Dir(f.Rel)] = true
		}
	}
	s.Folders = len(dirs)
	if drive, none := noBin(o.Root); none && s.Files > 0 {
		s.NoRecycleBin = append(s.NoRecycleBin, Drive{Drive: drive, Files: s.Files})
	}
	return s
}

func sameDir(a, b string) bool {
	if fsutil.SameFile(a, b) {
		return true
	}
	x, err1 := os.Stat(a)
	y, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(x, y)
}

var errUnreachable = errors.New("The folder can't be reached any more.")

// reason is an error without the operation and path that Go adds: the path
// is shown anyway.
func reason(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) && pe.Err != nil {
		return fmt.Sprint(pe.Err)
	}
	var le *os.LinkError
	if errors.As(err, &le) && le.Err != nil {
		return fmt.Sprint(le.Err)
	}
	return err.Error()
}
