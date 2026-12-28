// Package folderrun converts whole folder trees (docs/SPEC-folders.md):
// scanning, the run over every file with optional deletion of the
// originals, counters, results and the report. What is converted and how is
// up to a Tool (tools.go).
package folderrun

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/phsc84/desksafe/internal/fsutil"
)

// MaxFiles is how many matching files one run may have (FR-5).
const MaxFiles = 20000

var maxFiles = MaxFiles // tests lower it

// ErrTooMany says that the folder has more than MaxFiles matching files.
var ErrTooMany = errors.New("More than 20,000 files. Choose a smaller folder.")

// Options are the choices that decide which files a run has.
type Options struct {
	Root         string // the chosen folder
	Subfolders   bool   // FR-2
	OutDir       string // FR-6; "": next to each original
	SkipExisting bool   // FR-7
	MoveTo       string // folder for moved originals (FM-1); "": beside Root
}

// beside reports whether outputs go next to their originals, which is also
// the case when the chosen output folder is the source folder itself.
func (o Options) beside() bool { return o.OutDir == "" || fsutil.SameFile(o.Root, o.OutDir) }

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
	Files   int // to convert
	Folders int // with files to convert
	Bytes   int64
	Skipped map[string]int // by reason
	// Unreadable counts folders that couldn't be read.
	Unreadable   int
	NoRecycleBin []Drive // FR-10
	TooMany      bool
}

// Drive is a drive without a Recycle Bin and how many files are on it.
type Drive struct {
	Drive string
	Files int
}

// Find lists the files a tool picks up, in the folders' order (FR-2, FR-3).
// It reads no file contents. found is told the number of files so far.
func Find(ctx context.Context, o Options, t Tool, found func(int)) ([]File, error) {
	if fi, err := os.Stat(o.Root); err != nil || !fi.IsDir() {
		return nil, errUnreachable
	}
	f := &finder{ctx: ctx, o: o, t: t, found: found}
	if !o.beside() {
		f.exclude, _ = os.Stat(o.OutDir)
	}
	err := f.folder("")
	return f.files, err
}

// finder is one Find.
type finder struct {
	ctx   context.Context
	o     Options
	t     Tool
	found func(int)
	// exclude is the output folder, which isn't a source (FR-2). It is compared
	// by identity, so a mapped drive and its network path are recognised as the same.
	exclude fs.FileInfo
	files   []File
}

// folder lists the files of a folder, then those of its subfolders.
func (f *finder) folder(rel string) error {
	if err := f.ctx.Err(); err != nil {
		return err
	}
	entries, err := os.ReadDir(filepath.Join(f.o.Root, rel))
	if err != nil {
		if rel == "" {
			return errUnreachable
		}
		f.files = append(f.files, File{Rel: rel, Fail: "The folder can't be read: " + fsutil.Reason(err)})
		return nil
	}
	var dirs []string
	for _, e := range entries {
		fi := f.info(e)
		if fi == nil {
			continue
		}
		p := filepath.Join(rel, e.Name())
		switch {
		case fi.IsDir():
			if f.o.Subfolders && !(f.exclude != nil && os.SameFile(fi, f.exclude)) {
				dirs = append(dirs, p)
			}
		case fi.Mode().IsRegular() && f.t.Picks(e.Name()):
			if len(f.files) == maxFiles {
				return ErrTooMany
			}
			f.files = append(f.files, File{Rel: p, Info: fi, Skip: skip(f.o, f.t, p)})
			if f.found != nil {
				f.found(len(f.files))
			}
		}
	}
	for _, d := range dirs {
		if err := f.folder(d); err != nil {
			return err
		}
	}
	return nil
}

// info returns what Windows knows of an item; nil for one that is never looked at (FR-3).
func (f *finder) info(e fs.DirEntry) fs.FileInfo {
	name := e.Name()
	// Names starting with a dot are hidden on Unix and macOS, whose
	// shares don't always set the attribute; "._x.heic" there is not a
	// picture. DeskSafe's temporary files start with a dot, too.
	if strings.HasPrefix(name, ".") {
		return nil
	}
	if !e.IsDir() && !f.t.Picks(name) && e.Type()&fs.ModeIrregular == 0 {
		return nil
	}
	fi, err := e.Info()
	if err != nil || fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 || fsutil.Hidden(fi) {
		return nil // gone meanwhile; links, junctions, mount points; hidden or system
	}
	return fi
}

// skip is the reason to leave a file out that its names alone give.
func skip(o Options, t Tool, rel string) string {
	name := filepath.Base(rel)
	if why := t.SkipName(name); why != "" {
		return why
	}
	if o.SkipExisting && anyIn(o.outDir(rel), t.OutputNames(name)) { // FR-7
		return t.Done()
	}
	if src := t.SourceName(name); src != "" && anyIn(filepath.Join(o.Root, filepath.Dir(rel)), []string{src}) {
		return "made by an earlier run"
	}
	return ""
}

// anyIn reports whether dir has something with one of the names.
func anyIn(dir string, names []string) bool {
	return slices.ContainsFunc(names, func(n string) bool {
		_, err := os.Lstat(filepath.Join(dir, n))
		return err == nil
	})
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

var errUnreachable = errors.New("The folder can't be reached any more.")
