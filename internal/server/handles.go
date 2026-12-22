package server

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/phsc84/desksafe/internal/fsutil"
	"github.com/phsc84/desksafe/internal/pdf"
)

// The page knows files only by handles (SEC-6). There is a type for each way
// a file may be used, and a handle is only good for that: lookup[pdfFile]
// doesn't find a picture, an output or an item to rename.

// base is what all of them have.
type base struct {
	Handle string `json:"handle"`
	Name   string `json:"name"`
	// Folder is shown to the user; empty for dropped files (DND-2).
	Folder string `json:"folder"`

	path string // never sent to the page
}

func (b *base) common() *base { return b }

// item is a pointer to one of the types below.
type item interface{ common() *base }

func baseOf(path string) base {
	return base{path: path, Name: filepath.Base(path), Folder: filepath.Dir(path)}
}

// input is a file to read: chosen in a dialog or dropped.
type input struct {
	base
	Kind  string `json:"kind"`
	Size  int64  `json:"size,omitempty"`
	Error string `json:"error,omitempty"` // why it can't be read

	dropped bool // in the temp folder; deleted when the page releases it
}

func (i *input) wasDropped() bool { return i.dropped }

// pdfFile is a PDF, kind "pdf".
type pdfFile struct {
	input
	Pages int `json:"pages,omitempty"`
	// Sizes are the pages' sizes in points, so their tiles have the right
	// shape before the preview is there (SPEC-preview VU-3).
	Sizes [][2]int `json:"sizes,omitempty"`
	// What a new file made from it can't keep (pdf.Info).
	Protected bool `json:"protected,omitempty"`
	Signed    bool `json:"signed,omitempty"`
	Tagged    bool `json:"tagged,omitempty"`

	pages []pdf.Size
}

// imageFile is a picture (SPEC-images IU-2), kind "image": detected format,
// size in pixels as displayed.
type imageFile struct {
	input
	Format string `json:"format,omitempty"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
}

// audioFile is a file listed on an audio page, so its tags may be changed
// (SPEC-audio AU-3, AU-13), kind "audio": format MP3 or FLAC, the tag types
// found and warnings about them, and the track gain and peak it has, as
// written (RG-10).
type audioFile struct {
	input
	Format   string   `json:"format,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
	Gain     string   `json:"gain,omitempty"`
	Peak     string   `json:"peak,omitempty"`

	metaSize int64 // bytes outside the audio region, for Undo (AU-9)
}

// coverFile is a picture chosen for Edit tags (ED-6); only read.
type coverFile struct{ base }

// exportFile is a Proton Pass export (SPEC-passwords PIN-2); only its
// encrypted message is read.
type exportFile struct{ base }

// renameItem was added on the Rename page, so it may be renamed (RN-1, RN-5):
// a file or folder; inner: found inside an added folder; times in ms since
// 1970.
type renameItem struct {
	base
	Dir      bool  `json:"dir,omitempty"`
	Inner    bool  `json:"inner,omitempty"`
	Created  int64 `json:"created,omitempty"`
	Modified int64 `json:"modified,omitempty"`
}

// inFolder is the folder of a folder run (SPEC-folders FR-1), outFolder an
// output folder (OUT-1), both chosen in the folder dialog.
type (
	inFolder  struct{ base }
	outFolder struct{ base }
)

// outputFile was chosen in a Save dialog or written by a job.
type outputFile struct{ base }

func newHandle() string { return randomHex(16) }

// register makes f known and gives it its handle.
func register[P item](s *Server, f P) P {
	s.mu.Lock()
	defer s.mu.Unlock()
	f.common().Handle = newHandle()
	s.files[f.common().Handle] = f
	return f
}

// lookup returns the file of kind T with this handle. It is a copy: renaming
// moves the original (repath) while others may be reading.
func lookup[T any, P interface {
	*T
	item
}](s *Server, handle string) (f T, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.files[handle].(P)
	if ok {
		f = *p
	}
	return f, ok
}

// find returns what files of all kinds have.
func (s *Server) find(handle string) (b base, dropped, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.files[handle]
	if f == nil {
		return base{}, false, false
	}
	d, is := f.(interface{ wasDropped() bool })
	return *f.common(), is && d.wasDropped(), true
}

// handleRelease forgets files the page doesn't need any more (AC-4): dropped
// ones are deleted, previews go. Without it, everything would stay until
// DeskSafe ends, and a few large drops can fill the drive. Items to rename
// stay: Undo may need them.
func (s *Server) handleRelease(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Handles []string `json:"handles"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	var drops []string
	s.mu.Lock()
	if s.job != nil && s.job.State == stateRunning {
		s.mu.Unlock()
		writeError(w, http.StatusConflict, "An operation is still running.")
		return
	}
	for _, h := range req.Handles {
		switch f := s.files[h].(type) {
		case *pdfFile:
			drops = append(drops, f.dropFolder())
		case *imageFile:
			drops = append(drops, f.dropFolder())
		case *coverFile, *exportFile:
		default:
			continue
		}
		delete(s.files, h)
	}
	s.mu.Unlock()
	s.preview.Forget(req.Handles...)
	for _, d := range drops {
		if d != "" {
			os.RemoveAll(d)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// dropFolder is the folder made for a dropped file (handleUpload), "" for
// one that wasn't.
func (i *input) dropFolder() string {
	if !i.dropped {
		return ""
	}
	return filepath.Dir(i.path)
}

// sameFile reports whether an output would replace one of the inputs (API-3).
func sameFile(out string, in input) bool { return fsutil.SameFile(in.path, out) }
