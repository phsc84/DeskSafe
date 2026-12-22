package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/phsc84/desksafe/internal/fsutil"
	"github.com/phsc84/desksafe/internal/pdf"
)

// file is a file the page may refer to by handle (SEC-6).
type file struct {
	Handle string `json:"handle"`
	Name   string `json:"name"`
	// Folder is shown to the user; empty for dropped files (DND-2).
	Folder string `json:"folder"`
	Size   int64  `json:"size,omitempty"`
	Pages  int    `json:"pages,omitempty"`
	// Sizes are the pages' sizes in points, so their tiles have the right
	// shape before the preview is there (SPEC-preview VU-3).
	Sizes [][2]int `json:"sizes,omitempty"`
	Error string   `json:"error,omitempty"`
	// PDFs: what a new file made from it lacks (pdf.Info).
	Protected bool     `json:"protected,omitempty"`
	Signed    bool     `json:"signed,omitempty"`
	NotKept   []string `json:"notKept,omitempty"`
	// Rename items (RN-1, RN-5): a folder; found inside an added folder;
	// times in ms since 1970.
	Dir      bool  `json:"dir,omitempty"`
	Inner    bool  `json:"inner,omitempty"`
	Created  int64 `json:"created,omitempty"`
	Modified int64 `json:"modified,omitempty"`
	// Pictures (SPEC-images IU-2): kind "image", detected format, size in
	// pixels as displayed. PDFs have kind "pdf".
	Kind   string `json:"kind,omitempty"`
	Format string `json:"format,omitempty"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
	// Audio files (SPEC-audio AU-13): kind "audio", format MP3 or FLAC, the tag
	// types found and warnings about them.
	Tags     []string `json:"tags,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
	// The track gain and peak the file has, as written (SPEC-audio RG-10).
	Gain string `json:"gain,omitempty"`
	Peak string `json:"peak,omitempty"`

	path      string // never sent to the page
	audio     bool   // listed on an audio page: its tags may be changed (AU-3)
	cover     bool   // a picture chosen for Edit tags (ED-6); only read
	metaSize  int64  // bytes outside the audio region, for Undo (AU-9)
	pages     []pdf.Size
	output    bool // chosen in a Save dialog
	uploaded  bool // dropped onto the page
	renamable bool // added on the Rename page, so it may be renamed (SEC-6)
	outDir    bool // an output folder chosen in the folder dialog (OUT-1)
	inDir     bool // the folder of a folder run (SPEC-folders FR-1)
	export    bool // chosen on the Proton Pass export page (SPEC-passwords PIN-2)
}

const (
	maxUpload = 2 << 30 // SEC-7
	// maxJSON has room for the largest request: 20,000 items to rename, each
	// with a new name of 255 characters (RN-1, RN-7).
	maxJSON = 32 << 20
)

func (s *Server) register(f *file) *file {
	f.Handle = randomHex(16)
	s.mu.Lock()
	s.files[f.Handle] = f
	s.mu.Unlock()
	return f
}

func (s *Server) lookup(handle string) (*file, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.files[handle]
	return f, ok
}

// inspect fills size and page count of an input file.
func (s *Server) inspect(f *file) *file {
	f.Kind = "pdf"
	if fi, err := os.Stat(f.path); err == nil {
		f.Size = fi.Size()
	}
	info, err := s.pdf.Open(context.Background(), f.path)
	if err != nil {
		f.Error = err.Error()
		return f
	}
	f.Pages, f.pages = len(info.Pages), info.Pages
	f.Protected, f.Signed, f.NotKept = info.Protected, info.Signed, info.NotKept
	for _, p := range info.Pages {
		f.Sizes = append(f.Sizes, [2]int{int(p.W + 0.5), int(p.H + 0.5)})
	}
	return f
}

// --- dialogs -------------------------------------------------------------------

func (s *Server) handleDialogOpen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title    string `json:"title"`
		Multiple bool   `json:"multiple"`
		Kind     string `json:"kind"` // "image" for the image tools (IU-1), "export" for Proton Pass exports
	}
	if !readJSON(w, r, &req) {
		return
	}
	images, export := req.Kind == "image", req.Kind == "export" && s.opts.Experimental
	var paths []string
	var err error
	if images {
		paths, err = s.opts.Dialogs.OpenImages(orDefault(req.Title, "Add pictures"))
	} else if export {
		var path string
		if path, err = s.opts.Dialogs.OpenExport(orDefault(req.Title, "Open export")); path != "" {
			paths = []string{path}
		}
	} else {
		paths, err = s.opts.Dialogs.Open(orDefault(req.Title, "Open PDF"), req.Multiple)
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if len(paths) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": true})
		return
	}
	files := make([]*file, 0, len(paths))
	for _, p := range paths {
		f := &file{path: p, Name: filepath.Base(p), Folder: filepath.Dir(p)}
		if export {
			f.export = true
		} else if images {
			f = inspectImage(f)
		} else {
			f = s.inspect(f)
		}
		files = append(files, s.register(f))
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": files})
}

func (s *Server) handleDialogSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title string `json:"title"`
		// Near is the input the proposal is based on: its folder, and its
		// name plus Suffix unless Name is given.
		Near   string `json:"near"`
		Name   string `json:"name"`
		Suffix string `json:"suffix"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	near, ok := s.lookup(req.Near)
	if !ok {
		writeError(w, http.StatusBadRequest, "Unknown file.")
		return
	}
	folder := near.Folder
	if near.uploaded || folder == "" {
		folder = s.opts.DefaultFolder // DND-2
	}
	name := req.Name
	if name == "" {
		name = fsutil.SiblingName(near.Name, orDefault(req.Suffix, "new"))
	}
	path, err := s.opts.Dialogs.Save(orDefault(req.Title, "Save PDF"), filepath.Join(folder, name))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if path == "" {
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": true})
		return
	}
	out := s.register(&file{path: path, Name: filepath.Base(path), Folder: filepath.Dir(path), output: true})
	writeJSON(w, http.StatusOK, map[string]any{"output": out})
}

func (s *Server) handleReveal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Handle string `json:"handle"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	f, ok := s.lookup(req.Handle)
	if !ok || f.uploaded {
		writeError(w, http.StatusBadRequest, "Unknown file.")
		return
	}
	if err := s.opts.Dialogs.Reveal(f.path); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleRevealSettings shows the settings file in Explorer (AR-8), or its
// folder while nothing has been saved yet. The page never learns the path.
func (s *Server) handleRevealSettings(w http.ResponseWriter, r *http.Request) {
	target := s.opts.SettingsPath
	if target == "" {
		writeError(w, http.StatusNotFound, "There is no settings file.")
		return
	}
	if _, err := os.Stat(target); err != nil {
		target = filepath.Dir(target)
		if _, err := os.Stat(target); err != nil {
			writeError(w, http.StatusNotFound, "Nothing has been saved yet.")
			return
		}
	}
	if err := s.opts.Dialogs.Reveal(target); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- drop ------------------------------------------------------------------------

// handleUpload stores a dropped PDF, or a picture when the page sends
// X-File-Kind: image, in the instance's temp folder (DND-1, IU-1).
func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	images := r.Header.Get("X-File-Kind") == "image"
	name, err := url.PathUnescape(r.Header.Get("X-File-Name"))
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	if err != nil || name == "" || name == "." || name == "/" {
		writeError(w, http.StatusBadRequest, "The file name is missing.")
		return
	}
	switch {
	case images && !hasImageExt(name):
		writeError(w, http.StatusUnsupportedMediaType, "Only pictures can be dropped here.")
		return
	case !images && !strings.EqualFold(filepath.Ext(name), ".pdf"):
		writeError(w, http.StatusUnsupportedMediaType, "Only PDF files can be dropped here.")
		return
	}
	dir, err := os.MkdirTemp(s.tempDir, "u") // own folder keeps the original name
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	path := filepath.Join(dir, name)
	dst, err := os.Create(path)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, err = io.Copy(dst, http.MaxBytesReader(w, r.Body, maxUpload)) // streamed (PERF-3)
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.RemoveAll(dir)
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "The file is larger than 2 GB.")
			return
		}
		writeError(w, http.StatusBadRequest, "The file couldn't be received.")
		return
	}
	f := &file{path: path, Name: name, uploaded: true}
	if images {
		f = inspectImage(f)
	} else {
		f = s.inspect(f)
	}
	writeJSON(w, http.StatusOK, s.register(f))
}

// --- JSON helpers -------------------------------------------------------------------

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSON))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v) //nolint:errcheck
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
