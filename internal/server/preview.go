package server

import (
	"net/http"
	"strconv"

	"github.com/phsc84/desksafe/internal/img"
	"github.com/phsc84/desksafe/internal/preview"
)

// handlePreview answers with a small picture of an input file: a picture,
// or a page of a PDF (docs/SPEC-preview.md section 6). It never returns the
// file itself (PV-1), and it isn't a job (PV-3).
func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	h := r.PathValue("handle")
	pic, isPicture := lookup[imageFile](s, h)
	doc, ok := lookup[pdfFile](s, h)
	in := doc.input
	if isPicture {
		in = pic.input
	} else if !ok { // PP-2
		writeError(w, http.StatusNotFound, "Unknown file.")
		return
	}
	q := r.URL.Query()
	size := orDefault(q.Get("size"), "thumb")
	if size != "thumb" && size != "large" {
		writeError(w, http.StatusBadRequest, "Invalid request.")
		return
	}
	large := size == "large"
	if in.Error != "" { // PV-5
		writeError(w, http.StatusUnprocessableEntity, in.Error)
		return
	}

	var b []byte
	var err error
	if isPicture {
		b, err = s.preview.Picture(r.Context(), h, in.path, large)
		if err != nil {
			err = errText(img.Message(err))
		}
	} else {
		if !s.opts.Experimental { // PD-6
			w.Header().Set("Retry-After", "86400")
			writeError(w, http.StatusServiceUnavailable, "Previews of PDFs aren't available yet.")
			return
		}
		page, perr := strconv.Atoi(q.Get("page"))
		if perr != nil || page < 1 || page > doc.Pages {
			writeError(w, http.StatusNotFound, "Unknown page.")
			return
		}
		b, err = s.preview.Page(r.Context(), preview.PDF{Handle: h, Path: in.path, Bytes: in.Size, Pages: doc.pages}, page, large)
	}
	if r.Context().Err() != nil {
		return // nobody is waiting any more (PP-3)
	}
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/jpeg") // Cache-Control: no-store is set for everything (PP-4)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.Write(b) //nolint:errcheck
}

type errText string

func (e errText) Error() string { return string(e) }
