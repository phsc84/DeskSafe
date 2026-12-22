package server

// The audio tools' API (SPEC-audio section 10): listing MP3 and FLAC files,
// Clean up tags with its preview, Undo, and the Tag options. Like Rename,
// these change files in place, but only files listed here (AU-3), only
// their tags, through audio.Apply (section 4).

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/phsc84/desksafe/internal/audio"
	"github.com/phsc84/desksafe/internal/audiotag"
	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/guard"
	"github.com/phsc84/desksafe/internal/recycle"
	"github.com/phsc84/desksafe/internal/settings"
)

// audioRow is one file's result in a preview, run or undo.
type audioRow struct {
	Handle  string   `json:"handle"`
	Changed bool     `json:"changed"`
	Changes []string `json:"changes,omitempty"`
	Before  int64    `json:"before,omitempty"` // file size
	After   int64    `json:"after,omitempty"`
	Error   string   `json:"error,omitempty"`
	// ReplayGain (RG-10): the measured values as written, and a note such
	// as "skipped: has ReplayGain" or "no MD5 to check".
	Gain string `json:"gain,omitempty"`
	Peak string `json:"peak,omitempty"`
	Note string `json:"note,omitempty"`
}

// audioState is the server's state for the audio pages.
type audioState struct {
	mu    sync.Mutex
	files map[string]*file       // listed files by lowercase path (AU-2)
	undo  map[string]*audio.Undo // last run per tool (AU-9)
	tags  audio.TagOptions
}

func (s *Server) audioOn(w http.ResponseWriter) bool {
	if !s.opts.Experimental {
		writeError(w, http.StatusNotFound, "Unknown tool.")
		return false
	}
	return true
}

// tagOptions returns the Tag options (AU-8).
func (s *Server) tagOptions() audio.TagOptions {
	s.audio.mu.Lock()
	defer s.audio.mu.Unlock()
	return s.audio.tags
}

func tagsFromSettings(t *settings.AudioTags) audio.TagOptions {
	o := audio.DefaultTagOptions
	if t != nil {
		o = audio.TagOptions{ID3v2Version: t.ID3v2Version, APE: t.APE, ID3v1: t.ID3v1, Padding: audiotag.Padding(t.Padding)}
	}
	return checkTags(o)
}

func checkTags(o audio.TagOptions) audio.TagOptions {
	if o.ID3v2Version != 3 {
		o.ID3v2Version = 4
	}
	if o.Padding > audiotag.PadNone {
		o.Padding = audiotag.PadStandard
	}
	return o
}

// handleAudioOptions answers GET with the Tag options and what can be
// undone; POST saves new Tag options.
func (s *Server) handleAudioOptions(w http.ResponseWriter, r *http.Request) {
	if !s.audioOn(w) {
		return
	}
	if r.Method == http.MethodPost {
		var req struct {
			Tags audio.TagOptions `json:"tags"`
		}
		if !readJSON(w, r, &req) {
			return
		}
		t := checkTags(req.Tags)
		s.audio.mu.Lock()
		s.audio.tags = t
		s.audio.mu.Unlock()
		if s.opts.SaveAudioTags != nil {
			s.opts.SaveAudioTags(settings.AudioTags{ID3v2Version: t.ID3v2Version, APE: t.APE, ID3v1: t.ID3v1, Padding: int(t.Padding)})
		}
	}
	s.audio.mu.Lock()
	undo := map[string]int{}
	for tool, u := range s.audio.undo {
		undo[tool] = u.Len()
	}
	tags := s.audio.tags
	s.audio.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"tags": tags, "undo": undo,
		"defaults": map[string]any{"tagclean": audio.DefaultCleanOptions(tags), "replaygain": replayGainOptions{}}})
}

// handleAudioAdd shows the Open dialog or the folder picker and lists the
// MP3 and FLAC files chosen, folders with all their subfolders (AU-2).
func (s *Server) handleAudioAdd(w http.ResponseWriter, r *http.Request) {
	if !s.audioOn(w) {
		return
	}
	var req struct {
		Folders bool   `json:"folders"`
		Title   string `json:"title"`
		Listed  int    `json:"listed"` // files on the page already
	}
	if !readJSON(w, r, &req) {
		return
	}
	var paths []string
	var err error
	if req.Folders {
		paths, err = s.opts.Dialogs.OpenFolders(orDefault(req.Title, "Add folders"))
	} else {
		paths, err = s.opts.Dialogs.OpenAudio(orDefault(req.Title, "Add files"))
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if len(paths) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": true})
		return
	}
	left := audio.MaxFiles - max(0, req.Listed)
	var found []audio.Entry
	for _, p := range paths {
		fi, err := os.Stat(p)
		if err != nil {
			writeError(w, http.StatusBadRequest, filepath.Base(p)+" can't be read.")
			return
		}
		if !fi.IsDir() {
			if len(found) >= left {
				writeError(w, http.StatusUnprocessableEntity, "More than 20,000 files. Choose fewer.")
				return
			}
			found = append(found, audio.Entry{Path: p, Info: fi})
			continue
		}
		inner, err := audio.List(r.Context(), p, left-len(found))
		if err != nil {
			if errors.Is(err, audio.ErrTooMany) {
				writeError(w, http.StatusUnprocessableEntity, "More than 20,000 files. Choose a smaller folder.")
			} else {
				writeError(w, http.StatusBadRequest, filepath.Base(p)+" can't be read.")
			}
			return
		}
		found = append(found, inner...)
	}
	items := make([]file, len(found))
	parallel(len(found), func(i int) { items[i] = s.audioItem(found[i]) })
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// audioItem registers a listed file, or refreshes it when it was listed
// before, reads its tags (AU-13) and returns a copy.
func (s *Server) audioItem(e audio.Entry) file {
	k := strings.ToLower(e.Path)
	s.audio.mu.Lock()
	f, ok := s.audio.files[k]
	if !ok {
		f = &file{path: e.Path, audio: true}
		s.register(f)
		s.audio.files[k] = f
	}
	s.audio.mu.Unlock()

	item := file{Handle: f.Handle, Name: filepath.Base(e.Path), Folder: filepath.Dir(e.Path), Size: e.Info.Size(), Kind: "audio"}
	var meta int64
	if af, err := readAudio(e.Path); err != nil {
		item.Error = describeAudio(err)
	} else {
		item.Format = af.Format.String()
		item.Tags = af.Labels()
		item.Warnings = af.Warnings
		item.Gain, item.Peak = audio.Existing(af)
		meta = af.Size - (af.AudioEnd - af.AudioStart)
	}
	s.mu.Lock()
	f.Name, f.Folder, f.Size, f.Kind, f.Format, f.Error = item.Name, item.Folder, item.Size, item.Kind, item.Format, item.Error
	f.Tags, f.Warnings, f.Gain, f.Peak, f.metaSize = item.Tags, item.Warnings, item.Gain, item.Peak, meta
	s.mu.Unlock()
	return item
}

func readAudio(path string) (f *audiotag.File, err error) {
	in, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return nil, err
	}
	// Called from the goroutines of parallel, too.
	err = guard.Call(func() (err error) { f, err = audiotag.Read(in, fi.Size()); return err })
	return f, err
}

// describeAudio is the text of a failed row.
func describeAudio(err error) string {
	switch {
	case errors.Is(err, audiotag.ErrNotAudio):
		return "Not an MP3 or FLAC file."
	case errors.Is(err, audiotag.ErrDamaged):
		return "Damaged tags: " + strings.TrimPrefix(err.Error(), audiotag.ErrDamaged.Error()+": ") + "."
	case errors.Is(err, context.Canceled):
		return "Cancelled."
	}
	msg := err.Error()
	if msg != "" {
		msg = strings.ToUpper(msg[:1]) + msg[1:]
	}
	if !strings.HasSuffix(msg, ".") {
		msg += "."
	}
	return msg
}

// audioFiles resolves the handles of a request to listed audio files.
func (s *Server) audioFiles(handles []string) ([]*file, bool) {
	out := make([]*file, 0, len(handles))
	for _, h := range handles {
		f, ok := s.lookup(h)
		if !ok || !f.audio {
			return nil, false
		}
		out = append(out, f)
	}
	return out, len(out) > 0
}

type cleanRequest struct {
	Handles     []string           `json:"handles"`
	Options     audio.CleanOptions `json:"options"`
	KeepModTime bool               `json:"keepModTime"`
}

func (o *cleanRequest) check() bool {
	switch o.Options.APE {
	case audio.APEMerge, audio.APEKeep, audio.APEWrite:
	default:
		return false
	}
	o.Options.Tags = checkTags(o.Options.Tags)
	return len(o.Options.RemoveFields) <= 200
}

// handleCleanPreview works out what Clean up tags would change, per file,
// without writing (CL-6).
func (s *Server) handleCleanPreview(w http.ResponseWriter, r *http.Request) {
	if !s.audioOn(w) {
		return
	}
	var req cleanRequest
	if !readJSON(w, r, &req) {
		return
	}
	files, ok := s.audioFiles(req.Handles)
	if !ok || !req.check() {
		writeError(w, http.StatusBadRequest, "Add files first.")
		return
	}
	s.audioJob(w, "tagclean-preview", files, nil, func(ctx context.Context, f *file) audioRow {
		row := audioRow{Handle: f.Handle}
		af, err := readAudio(f.path)
		if err != nil {
			row.Error = describeAudio(err)
			return row
		}
		c := audio.Clean(af, req.Options)
		row.Changed, row.Changes = c.Changed, c.Changes
		row.Before = c.Before
		row.After = c.After
		return row
	}, nil)
}

// handleClean runs Clean up tags (CL-6), saving the old metadata for Undo
// (AU-9) when it fits.
func (s *Server) handleClean(w http.ResponseWriter, r *http.Request) {
	if !s.audioOn(w) {
		return
	}
	var req cleanRequest
	if !readJSON(w, r, &req) {
		return
	}
	files, ok := s.audioFiles(req.Handles)
	if !ok || !req.check() {
		writeError(w, http.StatusBadRequest, "Add files first.")
		return
	}
	var undo *audio.Undo
	s.audioJob(w, "tagclean", files, func() { undo = s.newUndo("tagclean", files) }, func(ctx context.Context, f *file) audioRow {
		var changes []string
		res, err := audio.Apply(ctx, f.path, func(_ context.Context, _ io.ReaderAt, af *audiotag.File) (audiotag.Plan, bool, error) {
			c := audio.Clean(af, req.Options)
			changes = c.Changes
			return c.Plan, c.Changed, nil
		}, req.KeepModTime, undo)
		row := audioRow{Handle: f.Handle, Changed: res.Changed, Before: res.Before, After: res.After}
		if res.Changed {
			row.Changes = changes
		}
		if err != nil {
			row.Error = describeAudio(err)
		}
		return row
	}, func(result map[string]any) {
		result["undo"] = undo != nil && undo.Len() > 0
	})
}

// newUndo replaces the tool's Undo with a new one for files, or with none
// when their metadata would exceed audio.UndoLimit (AU-9).
func (s *Server) newUndo(tool string, files []*file) *audio.Undo {
	var meta int64
	s.mu.Lock()
	for _, f := range files {
		meta += f.metaSize
	}
	s.mu.Unlock()
	s.audio.mu.Lock()
	defer s.audio.mu.Unlock()
	if old := s.audio.undo[tool]; old != nil {
		old.Clear()
	}
	delete(s.audio.undo, tool)
	if meta > audio.UndoLimit {
		return nil
	}
	dir := filepath.Join(s.tempDir, "undo-"+tool)
	os.RemoveAll(dir)
	if os.MkdirAll(dir, 0o700) != nil {
		return nil
	}
	u := audio.NewUndo(dir)
	s.audio.undo[tool] = u
	return u
}

// handleAudioUndo restores the files of a tool's last run (AU-9).
func (s *Server) handleAudioUndo(w http.ResponseWriter, r *http.Request) {
	if !s.audioOn(w) {
		return
	}
	var req struct {
		Tool string `json:"tool"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	s.audio.mu.Lock()
	u := s.audio.undo[req.Tool]
	s.audio.mu.Unlock()
	if u == nil || u.Len() == 0 {
		writeError(w, http.StatusConflict, "There is nothing to undo.")
		return
	}
	byPath := map[string]string{}
	s.audio.mu.Lock()
	for k, f := range s.audio.files {
		byPath[k] = f.Handle
	}
	s.audio.mu.Unlock()
	var j *job
	s.start(w, "audioundo", nil, func(started *job) { j = started }, func(ctx context.Context) (map[string]any, error) {
		restored := u.Restore(ctx, func(done, total int) {
			s.mu.Lock()
			j.Progress = &folderrun.Progress{Done: done, Total: total}
			s.mu.Unlock()
		})
		var rows []audioRow
		failed := 0
		for _, r := range restored {
			row := audioRow{Handle: byPath[strings.ToLower(r.Path)], Changed: r.Err == nil}
			if r.Err != nil {
				row.Error = describeAudio(r.Err)
				failed++
			} else if fi, err := os.Stat(r.Path); err == nil {
				s.audioItem(audio.Entry{Path: r.Path, Info: fi}) // sizes and tag types as before
			}
			rows = append(rows, row)
		}
		s.mu.Lock()
		j.Audio = rows
		s.mu.Unlock()
		return map[string]any{"restored": len(restored) - failed, "failed": failed, "undo": u.Len()}, ctx.Err()
	})
}

// audioJob runs one function per file with up to four files at a time
// (AU-11), with progress and per-file rows; finish may add to the result.
// begin, if any, runs first, once the job has really started: a refused one
// (API-1) must not cost the last run's Undo.
func (s *Server) audioJob(w http.ResponseWriter, tool string, files []*file, begin func(), one func(context.Context, *file) audioRow, finish func(map[string]any)) {
	var j *job
	s.start(w, tool, nil, func(started *job) {
		j = started
		j.Progress = &folderrun.Progress{Total: len(files)}
	}, func(ctx context.Context) (map[string]any, error) {
		if begin != nil {
			begin()
		}
		rows := make([]audioRow, len(files))
		var stopKeepingAwake func()
		if tool != "tagclean-preview" {
			stopKeepingAwake = recycle.KeepAwake() // AU-12
		}
		p := folderrun.Progress{Total: len(files)}
		var pmu sync.Mutex
		update := func(f func()) {
			pmu.Lock()
			f()
			s.setProgress(j, p) // a fresh copy each time: the page may be reading the last one
			pmu.Unlock()
		}
		parallelCtx(ctx, len(files), func(i int) {
			update(func() { p.Current = files[i].Name })
			if err := guard.Call(func() error { rows[i] = one(ctx, files[i]); return nil }); err != nil {
				rows[i] = audioRow{Handle: files[i].Handle, Error: describeAudio(err)}
			}
			update(func() { p.Done++ })
		})
		if stopKeepingAwake != nil {
			stopKeepingAwake()
		}
		result := map[string]any{}
		changed, failed := 0, 0
		var before, after int64
		for i, r := range rows {
			if r.Handle == "" { // not reached after a cancel
				rows[i] = audioRow{Handle: files[i].Handle}
				continue
			}
			if r.Error != "" {
				failed++
			}
			if r.Changed {
				changed++
				before += r.Before
				after += r.After
			}
		}
		result["changed"], result["failed"], result["total"] = changed, failed, len(files)
		result["before"], result["after"] = before, after
		if finish != nil {
			finish(result)
		}
		s.mu.Lock()
		j.Audio = rows
		s.mu.Unlock()
		if tool != "tagclean-preview" && changed > 0 {
			s.refreshAudio(files, rows)
		}
		return result, ctx.Err()
	})
}

// refreshAudio updates the sizes and tag types of changed files.
func (s *Server) refreshAudio(files []*file, rows []audioRow) {
	for i, r := range rows {
		if !r.Changed {
			continue
		}
		if fi, err := os.Stat(files[i].path); err == nil {
			s.audioItem(audio.Entry{Path: files[i].path, Info: fi})
		}
	}
}

// handleAudioItems returns the current state of listed files (after a run).
func (s *Server) handleAudioItems(w http.ResponseWriter, r *http.Request) {
	if !s.audioOn(w) {
		return
	}
	var req struct {
		Handles []string `json:"handles"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	files, ok := s.audioFiles(req.Handles)
	if !ok {
		writeError(w, http.StatusBadRequest, "Unknown file.")
		return
	}
	items := make([]file, len(files))
	s.mu.Lock()
	for i, f := range files {
		items[i] = *f
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// parallel runs fn for 0..n-1 with up to eight at a time (reading tags is
// mostly waiting for the disk).
func parallel(n int, fn func(i int)) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i := range n {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			fn(i)
		}()
	}
	wg.Wait()
}

// parallelCtx runs fn for 0..n-1 with up to four at a time (AU-11) and
// stops starting new ones when ctx ends.
func parallelCtx(ctx context.Context, n int, fn func(i int)) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, min(runtime.NumCPU(), 4))
	for i := range n {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			if ctx.Err() == nil {
				fn(i)
			}
		}()
	}
	wg.Wait()
}
