// Package server is the local HTTP server behind the web interface
// (SPEC-webui sections 2–5): static files, a token-protected JSON API,
// file handles, jobs and the process lifecycle.
package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/phsc84/desksafe/internal/audio"
	"github.com/phsc84/desksafe/internal/clipboard"
	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/guard"
	"github.com/phsc84/desksafe/internal/preview"
	"github.com/phsc84/desksafe/internal/recycle"
	"github.com/phsc84/desksafe/internal/settings"
)

// Options configure a Server.
type Options struct {
	Dialogs dialog.Dialogs
	Assets  fs.FS // the web interface; must contain index.html
	// TempRoot is where the folder for dropped files is created
	// (default os.TempDir()).
	TempRoot string
	// DefaultFolder is where Save dialogs start for dropped files
	// (default: the user's Documents folder, DND-2).
	DefaultFolder string
	// Version is reported to the page (shown in the sidebar).
	Version string
	// IdleTimeout ends the server when no request arrived for this long
	// (AR-5, default 3 min). ByeGrace is how long a page that said goodbye
	// has to come back, e.g. after a reload (default 10 s).
	IdleTimeout, ByeGrace time.Duration
	// OnWindow gets each valid window report of the page (AR-7) and saves
	// it at once: the exe outlives the window by ByeGrace, and a start in
	// that time must already find the new place. Optional; called from
	// request handlers, so possibly concurrently.
	OnWindow func(settings.Window)
	// SettingsPath is settings.json, shown in Explorer on request (AR-8).
	// Empty: there is none.
	SettingsPath string
	// Experimental shows and enables tools that aren't released yet
	// (Archive (PDF/A), docs/SPEC-pdfa.md SP-7).
	Experimental bool
	// ExperimentalDelete offers Delete originals in folder runs, which waits
	// for the tests with real files (docs/SPEC-folders.md FR-8a).
	ExperimentalDelete bool
	// AudioTags are the saved Tag options of the audio tools (SPEC-audio
	// AU-8); SaveAudioTags saves new ones. Both optional.
	AudioTags     *settings.AudioTags
	SaveAudioTags func(settings.AudioTags)
	// ToolOptions are the options of the tools as last used (UX-5);
	// SaveToolOptions saves those of one tool. Both optional.
	ToolOptions     map[string]map[string]string
	SaveToolOptions func(tool string, options map[string]string)
	// PasswordsEnv is asked when the Proton Pass export viewer opens; Clipboard
	// clears what it copied (SPEC-passwords PUI-4). Both optional.
	PasswordsEnv func() PasswordsEnv
	Clipboard    clipboard.System
}

// Server is one instance of the local server.
type Server struct {
	opts    Options
	token   string
	ln      net.Listener
	host    string // "127.0.0.1:<port>", the only accepted Host (SEC-3)
	origin  string // "http://" + host (SEC-4)
	tempDir string
	http    *http.Server
	pdf     pdfOps
	pdfa    pdfaOps
	preview *preview.Maker
	// originals deletes the originals of one folder run; end releases it.
	originals func() (del folderrun.Originals, end func())

	mu       sync.Mutex
	files    map[string]item // by handle
	job      *job
	jobs     map[string]*job
	jobOrder []string                     // ids in jobs, the oldest first
	quiet    time.Duration                // running time since the last sign of the page
	left     bool                         // the page said goodbye and hasn't come back
	renaming map[string]*renameItem       // items added for Rename, by lowercase path (RN-1)
	undo     []undoItem                   // the last rename (RN-10)
	renameMu sync.Mutex                   // one rename or undo at a time
	audio    audioState                   // the audio pages (SPEC-audio)
	options  map[string]map[string]string // per tool, as last used (UX-5)
	clip     *clipboard.Guard             // nil where the clipboard can't be cleared

	done     chan struct{}
	doneOnce sync.Once
}

// New listens on 127.0.0.1 with a random port (SEC-1) and prepares the
// session token and the temp folder.
func New(opts Options) (*Server, error) {
	if opts.Dialogs == nil || opts.Assets == nil {
		return nil, errors.New("server: Dialogs and Assets are required")
	}
	if opts.TempRoot == "" {
		opts.TempRoot = os.TempDir()
	}
	if opts.DefaultFolder == "" {
		if home, err := os.UserHomeDir(); err == nil {
			opts.DefaultFolder = filepath.Join(home, "Documents")
		}
	}
	if opts.IdleTimeout == 0 {
		opts.IdleTimeout = 3 * time.Minute
	}
	if opts.ByeGrace == 0 {
		opts.ByeGrace = 10 * time.Second
	}
	removeStaleTempDirs(opts.TempRoot, 24*time.Hour) // DND-3

	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("starting the local server failed: %w", err)
	}
	tmp, err := os.MkdirTemp(opts.TempRoot, tempPrefix+"*")
	if err != nil {
		ln.Close()
		return nil, err
	}
	s := &Server{
		opts:    opts,
		token:   randomHex(32),
		ln:      ln,
		host:    ln.Addr().String(),
		tempDir: tmp,
		pdf:     realPDF{},
		pdfa:    realPDFA{},
		originals: func() (folderrun.Originals, func()) {
			bin := recycle.New()
			return folderrun.Originals{Recycle: bin.Recycle, NoBin: recycle.NoBin}, bin.Close
		},
		files:    map[string]item{},
		jobs:     map[string]*job{},
		renaming: map[string]*renameItem{},
		audio:    audioState{files: map[string]*audioFile{}, undo: map[string]*audio.Undo{}, tags: tagsFromSettings(opts.AudioTags)},
		done:     make(chan struct{}),
		options:  checkOptions(opts.ToolOptions),
		clip:     clipboard.NewGuard(opts.Clipboard),
	}
	s.preview = preview.New(s.busy)
	s.preview.TempDir = s.tempDir
	s.origin = "http://" + s.host
	s.http = &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	return s, nil
}

// URL is the address to open: the token travels in the fragment, which
// browsers never send to the server (AR-3).
func (s *Server) URL() string { return s.origin + "/#t=" + s.token }

// Done is closed when the server decided to end (window closed,
// idle).
func (s *Server) Done() <-chan struct{} { return s.done }

// Serve runs until Done, then shuts down and removes the temp folder.
func (s *Server) Serve() error {
	go s.watch()
	errc := make(chan error, 1)
	go func() { errc <- s.http.Serve(s.ln) }()
	select {
	case err := <-errc:
		s.cleanup()
		return err
	case <-s.done:
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	s.http.Shutdown(ctx) //nolint:errcheck
	s.cleanup()
	return nil
}

// Stop ends the server (e.g. when the browser couldn't be opened).
func (s *Server) Stop() { s.stop() }

func (s *Server) stop() { s.doneOnce.Do(func() { close(s.done) }) }

func (s *Server) cleanup() {
	if s.clip != nil {
		s.clip.Clear()
	}
	os.RemoveAll(s.tempDir)
}

// watch ends the server when the page has gone (AR-5). It never ends it
// while a job runs.
func (s *Server) watch() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	last, touched := time.Now(), time.Now()
	for {
		select {
		case <-s.done:
			return
		case <-t.C:
			now := time.Now()
			if s.tick(now.Sub(last)) {
				s.stop()
				return
			}
			last = now
			if now.Sub(touched) > touchEvery {
				touched = now
				os.Chtimes(s.tempDir, now, now) //nolint:errcheck // DND-3: still in use, not stale
			}
		}
	}
}

const (
	// maxTick is the most one tick adds to the quiet time. Go's clock on
	// Windows goes on while the PC sleeps; the page can't send a ping then,
	// so waking up must not look like minutes without one.
	maxTick = 5 * time.Second
	// touchEvery keeps the temp folder from looking stale to an instance
	// started later (removeStaleTempDirs, 24 h).
	touchEvery = time.Hour
)

// tick adds the time since the last tick and reports whether the page has
// gone.
func (s *Server) tick(since time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.job != nil && s.job.State == stateRunning {
		s.quiet = 0
		return false
	}
	s.quiet += min(since, maxTick)
	return s.left && s.quiet > s.opts.ByeGrace || s.quiet > s.opts.IdleTimeout
}

// --- HTTP -----------------------------------------------------------------------

// Handler returns the server's handler with the security checks of
// SPEC-webui section 4 in front of everything.
func (s *Server) Handler() http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("POST /api/dialog/open", s.handleDialogOpen)
	api.HandleFunc("POST /api/dialog/save", s.handleDialogSave)
	api.HandleFunc("POST /api/dialog/folder", s.handleDialogFolder)
	api.HandleFunc("POST /api/upload", s.handleUpload)
	api.HandleFunc("POST /api/files/release", s.handleRelease)
	api.HandleFunc("POST /api/files/reuse", s.handleReuse)
	api.HandleFunc("POST /api/files/open", s.handleOpenFile)
	api.HandleFunc("POST /api/options", s.handleOptions)
	api.HandleFunc("POST /api/jobs", s.handleStartJob)
	api.HandleFunc("GET /api/jobs/{id}", s.handleJob)
	api.HandleFunc("POST /api/jobs/{id}/cancel", s.handleCancelJob)
	api.HandleFunc("POST /api/scan", s.handleScan)
	api.HandleFunc("GET /api/preview/{handle}", s.handlePreview)
	api.HandleFunc("GET /api/jobs/{id}/results", s.handleResults)
	api.HandleFunc("POST /api/jobs/{id}/report", s.handleReport)
	api.HandleFunc("POST /api/pdf/analyze", s.handleAnalyze)
	api.HandleFunc("POST /api/reveal", s.handleReveal)
	api.HandleFunc("POST /api/ping", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, http.StatusOK, s.status()) })
	api.HandleFunc("POST /api/bye", s.handleBye)
	api.HandleFunc("POST /api/window", s.handleWindow)
	api.HandleFunc("POST /api/settings/reveal", s.handleRevealSettings)
	api.HandleFunc("POST /api/rename/add", s.handleRenameAdd)
	api.HandleFunc("POST /api/rename", s.handleRename)
	api.HandleFunc("POST /api/rename/undo", s.handleRenameUndo)
	api.HandleFunc("GET /api/audio/options", s.handleAudioOptions)
	api.HandleFunc("POST /api/audio/options", s.handleAudioOptions)
	api.HandleFunc("POST /api/audio/add", s.handleAudioAdd)
	api.HandleFunc("POST /api/audio/items", s.handleAudioItems)
	api.HandleFunc("POST /api/audio/clean/preview", s.handleCleanPreview)
	api.HandleFunc("POST /api/audio/clean", s.handleClean)
	api.HandleFunc("POST /api/audio/undo", s.handleAudioUndo)
	api.HandleFunc("POST /api/audio/replaygain", s.handleReplayGain)
	api.HandleFunc("POST /api/audio/replaygain/remove", s.handleReplayGainRemove)
	api.HandleFunc("POST /api/audio/tags", s.handleAudioTags)
	api.HandleFunc("GET /api/audio/picture/{handle}", s.handleAudioPicture)
	api.HandleFunc("POST /api/audio/picture/save", s.handleAudioPictureSave)
	api.HandleFunc("POST /api/audio/cover", s.handleAudioCover)
	api.HandleFunc("POST /api/audio/save", s.handleAudioSave)
	api.HandleFunc("POST /api/passwords/read", s.handlePasswordsRead)
	api.HandleFunc("POST /api/clipboard", s.handleClipboard)
	static := http.FileServerFS(s.opts.Assets)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != s.host { // SEC-3: DNS rebinding
			http.Error(w, "misdirected request", http.StatusMisdirectedRequest)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != s.origin { // SEC-4
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		if isPasswords(r.URL.Path) && !s.opts.Experimental {
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			got := r.Header.Get("X-DeskSafe-Token") // SEC-2
			if subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			// The window's place is reported once more while the page goes, and
			// may arrive after its goodbye.
			if r.URL.Path != "/api/window" {
				s.seen()
			}
			// net/http would catch a panic, too, but by closing the connection,
			// which looks to the page as if DeskSafe had ended.
			if err := guard.Call(func() error { api.ServeHTTP(w, r); return nil }); err != nil {
				log.Printf("%s %s: %v\n%s", r.Method, r.URL.Path, err, guard.Stack(err))
				writeError(w, http.StatusInternalServerError, err.Error())
			}
			return
		}
		w.Header().Set("Content-Security-Policy", csp) // SEC-5
		w.Header().Set("X-Frame-Options", "DENY")
		if isPasswords(r.URL.Path) && s.servePasswords(w, r) {
			return
		}
		if r.URL.Path == "/js/features.js" { // which tools the page shows
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			fmt.Fprintf(w, "export const experimental = %t;\nexport const deleteOriginals = %t;\nexport const options = %s;\n",
				s.opts.Experimental, s.opts.Experimental && s.opts.ExperimentalDelete, s.optionsJSON())
			return
		}
		static.ServeHTTP(w, r)
	})
}

const csp = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data: blob:; " +
	"connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"

func (s *Server) seen() {
	s.mu.Lock()
	s.quiet, s.left = 0, false
	s.mu.Unlock()
}

func (s *Server) handleBye(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.quiet, s.left = 0, true
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

// handleWindow passes the window's place, as the page reports it, to
// OnWindow (AR-7).
func (s *Server) handleWindow(w http.ResponseWriter, r *http.Request) {
	var win settings.Window
	if !readJSON(w, r, &win) {
		return
	}
	if !win.Valid() {
		writeError(w, http.StatusBadRequest, "Invalid window bounds.")
		return
	}
	if s.opts.OnWindow != nil {
		s.opts.OnWindow(win)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.job != nil && s.job.State == stateRunning
}

// status is the answer to a ping: whether a job runs, so every open page
// can show the busy state (UI-6).
func (s *Server) status() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := map[string]any{"busy": false, "version": s.opts.Version}
	if s.job != nil && s.job.State == stateRunning {
		st["busy"], st["job"] = true, s.job.ID
	}
	return st
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	return hex.EncodeToString(b)
}

const tempPrefix = "desksafe-"

// removeStaleTempDirs deletes temp folders of instances that didn't clean
// up (crash, power loss).
func removeStaleTempDirs(root string, age time.Duration) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), tempPrefix) {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > age {
			os.RemoveAll(filepath.Join(root, e.Name()))
		}
	}
}
