package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// openable are the kinds of outputs that Open starts in their default program
// (UX-4): documents and pictures, nothing that could run.
var openable = map[string]bool{".pdf": true, ".jpg": true, ".png": true}

// handleOpenFile opens a job's output.
func (s *Server) handleOpenFile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Handle string `json:"handle"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	f, ok := lookup[outputFile](s, req.Handle)
	if !ok || !openable[strings.ToLower(filepath.Ext(f.path))] {
		writeError(w, http.StatusBadRequest, "Unknown file.")
		return
	}
	if err := s.opts.Dialogs.OpenFile(f.path); err != nil {
		writeError(w, http.StatusInternalServerError, "The file couldn't be opened: "+err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleReuse makes an output the input of the next tool (UX-4). The page
// gets a new handle, and still no path (SEC-6).
func (s *Server) handleReuse(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Handle string `json:"handle"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	out, ok := lookup[outputFile](s, req.Handle)
	if !ok {
		writeError(w, http.StatusBadRequest, "Unknown file.")
		return
	}
	if fi, err := os.Stat(out.path); err != nil || fi.IsDir() {
		writeError(w, http.StatusNotFound, "The file isn't there any more.")
		return
	}
	in := input{base: baseOf(out.path)}
	switch {
	case strings.EqualFold(filepath.Ext(out.path), ".pdf"):
		writeJSON(w, http.StatusOK, register(s, s.inspect(&pdfFile{input: in})))
	case hasImageExt(out.path):
		writeJSON(w, http.StatusOK, register(s, inspectImage(&imageFile{input: in})))
	default:
		writeError(w, http.StatusBadRequest, "No tool takes this file.")
	}
}

// remembered are the options that are kept between runs (AR-9), with their
// values. Options that delete or remove something aren't among them: Delete
// originals (SPEC-folders FR-8) and Remove location have to be chosen anew.
var remembered = map[string]map[string][]string{
	"merge":       {"optimize": {"true", "false"}},
	"compress":    {"level": {"lossless", "medium", "high"}},
	"convert":     {"format": {"jpeg", "png"}, "quality": {"90", "80", "70"}},
	"resize":      {"percent": percents()},
	"imgcompress": {"level": {"light", "medium", "strong"}},
}

func percents() []string {
	var p []string
	for i := 1; i < 100; i++ {
		p = append(p, strconv.Itoa(i))
	}
	return p
}

// checkOptions returns what is valid in o. settings.json can be edited, and
// may come from another version.
func checkOptions(o map[string]map[string]string) map[string]map[string]string {
	ok := map[string]map[string]string{}
	for tool, names := range remembered {
		for name, values := range names {
			for _, v := range values {
				if o[tool][name] == v {
					if ok[tool] == nil {
						ok[tool] = map[string]string{}
					}
					ok[tool][name] = v
				}
			}
		}
	}
	return ok
}

// optionsJSON is for features.js: the pages start with these options.
func (s *Server) optionsJSON() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := json.Marshal(s.options)
	if err != nil {
		return []byte("{}")
	}
	return b
}

// handleOptions remembers a tool's options (AR-9).
func (s *Server) handleOptions(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Tool    string            `json:"tool"`
		Options map[string]string `json:"options"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	o := checkOptions(map[string]map[string]string{req.Tool: req.Options})[req.Tool]
	if len(o) == 0 || len(o) != len(req.Options) {
		writeError(w, http.StatusBadRequest, "Invalid options.")
		return
	}
	s.mu.Lock()
	s.options[req.Tool] = o
	s.mu.Unlock()
	if s.opts.SaveToolOptions != nil {
		s.opts.SaveToolOptions(req.Tool, o)
	}
	w.WriteHeader(http.StatusNoContent)
}
