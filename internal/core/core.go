// Package core is what DeskSafe's tools do, without a window: opening files, the output rules, single
// files and batches, folder runs, renaming, the audio tools and reading Proton Pass exports
// (docs/SPEC-gui.md section 7). Its functions run until they are done; internal/app calls them as jobs
// beside the window's thread and cancels them with their context. Errors have the text to show.
package core

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/phsc84/desksafe/internal/audio"
	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/fsutil"
	"github.com/phsc84/desksafe/internal/guard"
	"github.com/phsc84/desksafe/internal/img"
	"github.com/phsc84/desksafe/internal/pdf"
	"github.com/phsc84/desksafe/internal/pdfa"
	"github.com/phsc84/desksafe/internal/preview"
	"github.com/phsc84/desksafe/internal/recycle"
)

// pdfOps is the part of internal/pdf that is used; tests may slow it down.
type pdfOps interface {
	Open(ctx context.Context, in string) (pdf.Info, error)
	Merge(ctx context.Context, inputs []string, out string, optimize bool) error
	Rearrange(ctx context.Context, in, out string, pages []pdf.PageEdit) (lost []string, err error)
	Compress(ctx context.Context, in, out string, level pdf.Level, progress func(done, total int)) (pdf.CompressStats, error)
}

type realPDF struct{}

func (realPDF) Open(ctx context.Context, in string) (pdf.Info, error) { return pdf.Open(ctx, in) }
func (realPDF) Merge(ctx context.Context, in []string, out string, optimize bool) error {
	return pdf.Merge(ctx, in, out, optimize)
}
func (realPDF) Rearrange(ctx context.Context, in, out string, pages []pdf.PageEdit) ([]string, error) {
	return pdf.Rearrange(ctx, in, out, pages)
}
func (realPDF) Compress(ctx context.Context, in, out string, l pdf.Level, progress func(done, total int)) (pdf.CompressStats, error) {
	return pdf.Compress(ctx, in, out, l, progress)
}

// PDFA is internal/pdfa as it is used here; tests replace it, since the real conversion runs Ghostscript.
type PDFA interface {
	Analyze(ctx context.Context, in string) (*pdfa.Analysis, error)
	Convert(ctx context.Context, in, out, workRoot string) (*pdfa.Result, error)
	Recheck(ctx context.Context, in, out, workRoot string) (failed []string, err error)
}

type realPDFA struct{}

func (realPDFA) Analyze(ctx context.Context, in string) (*pdfa.Analysis, error) {
	return pdfa.Analyze(ctx, in)
}
func (realPDFA) Convert(ctx context.Context, in, out, work string) (*pdfa.Result, error) {
	return pdfa.Convert(ctx, in, out, work)
}

func (realPDFA) Recheck(ctx context.Context, in, out, work string) ([]string, error) {
	return pdfa.Recheck(ctx, in, out, work)
}

// Core has what the tools share: the temporary folder, the previews and the Undo of the audio tools.
type Core struct {
	PDFA PDFA
	// Originals deletes the originals of one folder run; end releases it.
	Originals func() (del folderrun.Originals, end func())

	pdf     pdfOps
	tempDir string
	inUse   *os.File // open while DeskSafe runs
	preview *preview.Maker
	undo    undos
	stop    chan struct{}
	closed  sync.Once
}

const (
	tempPrefix = "desksafe-"
	// inUse is a file in the temporary folder that stays open: Windows deletes no open file. The time alone
	// doesn't tell after the PC slept for a day (SF-29).
	inUse = "in-use"
	// touchEvery keeps the temporary folder from looking left over to a DeskSafe started later.
	touchEvery = time.Hour
	staleAfter = 24 * time.Hour
)

// New makes the temporary folder below root, "" for the usual place, and removes those that a crash has
// left. busy tells whether a job runs: previews take less of the PC then.
func New(root string, busy func() bool) (*Core, error) {
	if root == "" {
		root = os.TempDir()
	}
	removeStale(root, staleAfter)
	tmp, err := os.MkdirTemp(root, tempPrefix+"*")
	if err != nil {
		return nil, err
	}
	used, err := os.Create(filepath.Join(tmp, inUse))
	if err != nil {
		return nil, err
	}
	c := &Core{
		inUse: used,
		PDFA:  realPDFA{}, pdf: realPDF{}, tempDir: tmp, preview: preview.New(busy), stop: make(chan struct{}),
		Originals: func() (folderrun.Originals, func()) {
			bin := recycle.New()
			return folderrun.Originals{Recycle: bin.Recycle, NoBin: recycle.NoBin}, bin.Close
		},
		undo: undos{m: map[string]*audio.Undo{}},
	}
	c.preview.TempDir = tmp
	go func() {
		t := time.NewTicker(touchEvery)
		defer t.Stop()
		for {
			select {
			case <-c.stop:
				return
			case now := <-t.C:
				os.Chtimes(tmp, now, now) //nolint:errcheck // only a sign
			}
		}
	}()
	return c, nil
}

// Close removes the temporary folder, once nothing uses it any more. Calling it again does nothing.
func (c *Core) Close() {
	c.closed.Do(func() {
		close(c.stop)
		c.preview.Close()
		c.inUse.Close()
		os.RemoveAll(c.tempDir)
	})
}

// removeStale deletes the temporary folders of instances that didn't clean up (crash, power loss).
func removeStale(root string, age time.Duration) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), tempPrefix) {
			continue
		}
		info, err := e.Info()
		if err != nil || time.Since(info.ModTime()) <= age {
			continue
		}
		dir := filepath.Join(root, e.Name())
		if err := os.Remove(filepath.Join(dir, inUse)); err == nil || errors.Is(err, fs.ErrNotExist) { // none in older ones
			os.RemoveAll(dir)
		}
	}
}

// --- files --------------------------------------------------------------------

// File is what all listed files have.
type File struct {
	ID    string // of this opening of the file; previews are kept by it
	Path  string
	Size  int64
	Error string // why it can't be used
}

// Name is the file's name without its folder.
func (f *File) Name() string { return filepath.Base(f.Path) }

// Folder is where the file is.
func (f *File) Folder() string { return filepath.Dir(f.Path) }

var lastID atomic.Int64

func newFile(path string) File {
	f := File{ID: strconv.FormatInt(lastID.Add(1), 10), Path: path}
	if fi, err := os.Stat(path); err == nil {
		f.Size = fi.Size()
	}
	return f
}

// PDF is a PDF with its pages' sizes in points, so their tiles have the right shape before the preview is
// there (SPEC-preview VU-3), and what a new file made from it can't keep.
type PDF struct {
	File
	pdf.Info
}

// OpenPDF reads what is shown of a PDF. What is wrong with it is in Error.
func (c *Core) OpenPDF(ctx context.Context, path string) *PDF {
	f := &PDF{File: newFile(path)}
	err := guard.Call(func() error {
		info, err := c.pdf.Open(ctx, path)
		f.Info = info
		return err
	})
	if err != nil {
		f.Error = sentence(err)
	}
	return f
}

// Picture is a picture with its detected format and its size in pixels as displayed (SPEC-images IU-2).
type Picture struct {
	File
	Format        string
	Width, Height int
}

// OpenPicture reads what is shown of a picture. What is wrong with it is in Error.
func OpenPicture(path string) *Picture {
	f := &Picture{File: newFile(path)}
	err := guard.Call(func() error {
		info, err := img.Inspect(path)
		f.Format, f.Width, f.Height = info.Format, info.Width, info.Height
		return err
	})
	if err != nil {
		f.Error = img.Message(err)
	}
	return f
}

// IsPDF and IsPicture tell by the name which tools take a file.
func IsPDF(path string) bool     { return strings.EqualFold(filepath.Ext(path), ".pdf") }
func IsPicture(path string) bool { return folderrun.ImageExts[strings.ToLower(filepath.Ext(path))] }

// Thumb returns a small picture of page of a PDF, from 1, or a large one (docs/SPEC-preview.md).
func (c *Core) Thumb(ctx context.Context, f *PDF, page int, large bool) (image.Image, error) {
	if f.Error != "" { // PV-5
		return nil, errors.New(f.Error)
	}
	b, err := c.preview.Page(ctx, preview.PDF{Handle: f.ID, Path: f.Path, Bytes: f.Size, Pages: f.Pages}, page, large)
	return decode(b, err)
}

// PictureThumb is Thumb for a picture.
func (c *Core) PictureThumb(ctx context.Context, f *Picture, large bool) (image.Image, error) {
	if f.Error != "" {
		return nil, errors.New(f.Error)
	}
	b, err := c.preview.Picture(ctx, f.ID, f.Path, large)
	if err != nil && ctx.Err() == nil {
		err = errors.New(img.Message(err))
	}
	return decode(b, err)
}

func decode(b []byte, err error) (image.Image, error) {
	if err != nil {
		return nil, err
	}
	return jpeg.Decode(bytes.NewReader(b))
}

// Forget drops the previews of files that aren't listed any more.
func (c *Core) Forget(ids ...string) { c.preview.Forget(ids...) }

// --- output rules ----------------------------------------------------------------

// ErrOverwrites refuses an output that would replace one of the inputs (API-3).
var ErrOverwrites = errors.New("Choose another file name: the original can't be overwritten.") //nolint:staticcheck // shown as it is

// write calls f with a temporary file that then becomes out (API-2), unless out is one of the inputs.
func write(out string, inputs []string, f func(tmp string) error) error {
	for _, in := range inputs {
		if fsutil.SameFile(in, out) {
			return ErrOverwrites
		}
	}
	return fsutil.WriteAtomic(out, f)
}

// Suggest is the name proposed for a new file made from path: "<name>-<suffix>.pdf" beside it.
func Suggest(path, suffix string) string {
	return filepath.Join(filepath.Dir(path), fsutil.SiblingName(filepath.Base(path), suffix))
}

// outDir is where the output for a file goes: dir, or beside it if that is "" (OUT-1).
func outDir(path, dir string) string {
	if dir != "" {
		return dir
	}
	return filepath.Dir(path)
}

func size(path string) int64 {
	fi, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return fi.Size()
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	first, n := utf8.DecodeRuneInString(s) // it may be the ä of a file name
	return strings.ToUpper(string(first)) + s[n:]
}

// sentence is an error as it is shown: in words for the user (UI-5c), with a capital letter and a full stop.
func sentence(err error) string {
	s := capitalize(fsutil.Reason(err))
	if s != "" && !strings.ContainsAny(s[len(s)-1:], ".!?") {
		s += "."
	}
	return s
}

// Message is the text to show for an error of a job.
func Message(err error) string {
	if errors.Is(err, context.Canceled) {
		return "Cancelled."
	}
	return sentence(err)
}
