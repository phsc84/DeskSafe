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
)

const (
	maxUpload = 2 << 30 // SEC-7
	// maxJSON has room for the largest request: 20,000 items to rename, each
	// with a new name of 255 characters (RN-1, RN-7).
	maxJSON = 32 << 20
)

// inspect fills size and page count of an input file.
func (s *Server) inspect(f *pdfFile) *pdfFile {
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
	f.Protected, f.Signed, f.Tagged = info.Protected, info.Signed, info.Tagged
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
	files := make([]item, 0, len(paths))
	for _, p := range paths {
		var f item
		switch {
		case export:
			f = &exportFile{baseOf(p)}
		case images:
			f = inspectImage(&imageFile{input: input{base: baseOf(p)}})
		default:
			f = s.inspect(&pdfFile{input: input{base: baseOf(p)}})
		}
		files = append(files, register(s, f))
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
	near, dropped, ok := s.find(req.Near)
	if !ok {
		writeError(w, http.StatusBadRequest, "Unknown file.")
		return
	}
	folder := near.Folder
	if dropped || folder == "" {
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
	out := register(s, &outputFile{baseOf(path)})
	writeJSON(w, http.StatusOK, map[string]any{"output": out})
}

func (s *Server) handleReveal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Handle string `json:"handle"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	f, dropped, ok := s.find(req.Handle)
	if !ok || dropped {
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
	in := input{base: base{path: path, Name: name}, dropped: true}
	if images {
		writeJSON(w, http.StatusOK, register(s, inspectImage(&imageFile{input: in})))
	} else {
		writeJSON(w, http.StatusOK, register(s, s.inspect(&pdfFile{input: in})))
	}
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
