package server

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/phsc84/desksafe/internal/protonpass"
)

// The Proton Pass export viewer (docs/SPEC-passwords.md). The server hands
// the page the encrypted message and never gets the passphrase or anything
// decrypted (PW-1): there is no endpoint that would take it (PSEC-1).

// PasswordsEnv is what the page can't find out itself.
type PasswordsEnv struct {
	// AppWindow: DeskSafe opened the page in its own Chrome window (PSEC-5).
	AppWindow bool `json:"appWindow"`
	// ForcedExtensions: a policy installs extensions into Chrome (PSEC-6).
	ForcedExtensions bool `json:"forcedExtensions"`
	// ClipboardHistory: Windows keeps what is copied (PUI-4).
	ClipboardHistory bool `json:"clipboardHistory"`
}

const (
	passwordsDoc = "/passwords.html"
	passwordsDir = "/passwords/"
	passviewWasm = "passwords/passview.wasm.gz" // made by cmd/passview/build

	// passwordsCSP is the policy of the page (PSEC-3). 'wasm-unsafe-eval'
	// allows compiling WebAssembly, not evaluating JavaScript.
	passwordsCSP = "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self'; img-src 'self' data:; " +
		"connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"

	// clipboardTime is how long a copied secret stays on the clipboard.
	clipboardTime = 30 * time.Second
)

// isPasswords reports whether a path belongs to the viewer.
func isPasswords(path string) bool {
	return path == passwordsDoc || strings.HasPrefix(path, passwordsDir) ||
		strings.HasPrefix(path, "/api/passwords/") || path == "/api/clipboard"
}

// servePasswords answers the files of the page that aren't served as they
// are, and reports whether it did.
func (s *Server) servePasswords(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Content-Security-Policy", passwordsCSP)
	switch r.URL.Path {
	case passwordsDir + "env.js":
		var env PasswordsEnv
		if s.opts.PasswordsEnv != nil {
			env = s.opts.PasswordsEnv()
		}
		b, err := json.Marshal(env)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return true
		}
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		fmt.Fprintf(w, "export const env = %s;\n", b)
	case passwordsDir + "passview.wasm":
		b, err := fs.ReadFile(s.opts.Assets, passviewWasm)
		if err != nil { // a build without it (PW-5)
			http.NotFound(w, r)
			return true
		}
		w.Header().Set("Content-Type", "application/wasm")
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Set("Content-Length", strconv.Itoa(len(b)))
			w.Write(b) //nolint:errcheck
			return true
		}
		z, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return true
		}
		if _, err := io.Copy(w, z); err != nil {
			log.Print(err)
		}
	default:
		return false
	}
	return true
}

// handlePasswordsRead returns the encrypted message of an export chosen in
// this page's Open dialog (PIN-2).
func (s *Server) handlePasswordsRead(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Handle string `json:"handle"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	f, ok := s.lookup(req.Handle)
	if !ok || !f.export {
		writeError(w, http.StatusBadRequest, "Unknown file.")
		return
	}
	in, err := os.Open(f.path)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "The file can't be read.")
		return
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "The file can't be read.")
		return
	}
	msg, made, err := protonpass.Extract(in, fi.Size())
	switch {
	case errors.Is(err, protonpass.ErrTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, err.Error())
		return
	case errors.Is(err, protonpass.ErrNotExport), errors.Is(err, protonpass.ErrNotEncrypted):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, "The file can't be read.")
		return
	}
	if made.IsZero() {
		made = fi.ModTime()
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(msg)))
	w.Header().Set("X-File-Modified", strconv.FormatInt(made.UnixMilli(), 10))
	w.Write(msg) //nolint:errcheck
}

// handleClipboard clears what the page has copied (PUI-4). It never gets the
// copied text. step: "expect" before the page copies, "copied" after it
// (the clipboard is cleared 30 s later), "clear" on Lock.
func (s *Server) handleClipboard(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Step string `json:"step"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	clears := s.clip != nil // else the page has to try itself
	if clears {
		switch req.Step {
		case "expect":
			s.clip.Expect()
		case "copied":
			clears = s.clip.Copied(clipboardTime)
		case "clear":
			s.clip.Clear()
		default:
			writeError(w, http.StatusBadRequest, "Invalid request.")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"clears": clears})
}
