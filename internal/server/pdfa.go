package server

import (
	"net/http"
)

// handleAnalyze reads a PDF's structure for Archive (PDF/A) before
// converting (docs/SPEC-pdfa.md section 4).
func (s *Server) handleAnalyze(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Handle string `json:"handle"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	f, ok := s.lookup(req.Handle)
	if !ok || f.output || f.Dir {
		writeError(w, http.StatusBadRequest, "Unknown file.")
		return
	}
	a, err := s.pdfa.Analyze(r.Context(), f.path)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, a)
}
