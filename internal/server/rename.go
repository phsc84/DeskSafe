package server

// The Rename page's API (SPEC-webui 6.4): adding items, renaming, undo.
// The page computes the new names (RN-5 to RN-7); the server only accepts
// names, never paths, for items added here, checks them again and renames
// in place (RN-9).

import (
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/phsc84/desksafe/internal/rename"
)

// undoItem is one item of the last rename and the name it had before.
type undoItem struct{ handle, name string }

// problem is why one item can't be or wasn't renamed.
type problem struct {
	Handle string `json:"handle"`
	Error  string `json:"error"`
}

// renameResult answers a rename or undo.
type renameResult struct {
	Renamed int       `json:"renamed"`
	Failed  []problem `json:"failed"`
	Items   []file    `json:"items"` // every Rename item whose name or folder changed
	Undo    bool      `json:"undo"`  // the result can be undone (RN-10)
	Millis  int64     `json:"ms"`
}

func ms(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

// handleRenameAdd shows the Open dialog for files or the folder picker and
// returns the chosen items, folders with everything inside them (RN-1).
func (s *Server) handleRenameAdd(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Folders bool   `json:"folders"`
		Title   string `json:"title"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	var paths []string
	var err error
	if req.Folders {
		paths, err = s.opts.Dialogs.OpenFolders(orDefault(req.Title, "Add folders"))
	} else {
		paths, err = s.opts.Dialogs.OpenAny(orDefault(req.Title, "Add files"))
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if len(paths) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": true})
		return
	}
	items, left := []file{}, rename.MaxItems
	for _, p := range paths {
		e, err := rename.Stat(p)
		if err != nil {
			writeError(w, http.StatusBadRequest, filepath.Base(p)+" can't be read.")
			return
		}
		items = append(items, s.renameItem(e, false))
		if !e.Dir {
			continue
		}
		inner, err := rename.List(p, left)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		left -= len(inner)
		for _, ie := range inner {
			items = append(items, s.renameItem(ie, true))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// renameItem registers e as a Rename item, or refreshes it when its path
// was added before (an item is listed once, RN-1), and returns a copy.
func (s *Server) renameItem(e rename.Entry, inner bool) file {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := strings.ToLower(e.Path)
	f, ok := s.renaming[k]
	if ok {
		f.Inner = f.Inner && inner // added directly at least once: not inner
	} else {
		f = &file{Handle: randomHex(16), path: e.Path, renamable: true, Inner: inner}
		s.files[f.Handle] = f
		s.renaming[k] = f
	}
	f.Name, f.Folder = filepath.Base(e.Path), filepath.Dir(e.Path)
	f.Dir, f.Created, f.Modified = e.Dir, ms(e.Created), ms(e.Modified)
	return *f
}

// handleRename renames items to the names the page computed (RN-9): all
// or nothing as far as the checks go, then as many as possible.
func (s *Server) handleRename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Items []struct {
			Handle string `json:"handle"`
			Name   string `json:"name"`
		} `json:"items"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	s.renameMu.Lock()
	defer s.renameMu.Unlock()
	if s.busy() {
		writeError(w, http.StatusConflict, "An operation is still running.")
		return
	}
	var ops []rename.Op
	var handles []string
	for _, it := range req.Items {
		f, ok := s.lookup(it.Handle)
		if !ok || !f.renamable {
			writeError(w, http.StatusBadRequest, "Unknown item.")
			return
		}
		path := s.pathOf(f)
		if it.Name == filepath.Base(path) {
			continue
		}
		ops = append(ops, rename.Op{From: path, To: filepath.Join(filepath.Dir(path), it.Name)})
		handles = append(handles, it.Handle)
	}
	if len(ops) == 0 {
		writeError(w, http.StatusBadRequest, "Nothing to rename.")
		return
	}
	var problems []problem
	for i, err := range rename.Check(ops) {
		if err != nil {
			problems = append(problems, problem{handles[i], err.Error()})
		}
	}
	if len(problems) > 0 {
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":    fmt.Sprintf("Nothing was renamed: %s.", plural(len(problems), "problem")),
			"problems": problems,
		})
		return
	}
	res, undo := s.apply(handles, ops)
	s.mu.Lock()
	s.undo = undo
	s.mu.Unlock()
	res.Undo = len(undo) > 0
	writeJSON(w, http.StatusOK, res)
}

// handleRenameUndo gives the items of the last rename their previous
// names (RN-10). Items that fail are reported and can be tried again; the
// rest are restored.
func (s *Server) handleRenameUndo(w http.ResponseWriter, r *http.Request) {
	s.renameMu.Lock()
	defer s.renameMu.Unlock()
	if s.busy() {
		writeError(w, http.StatusConflict, "An operation is still running.")
		return
	}
	s.mu.Lock()
	last := s.undo
	s.undo = nil
	s.mu.Unlock()
	if len(last) == 0 {
		writeError(w, http.StatusConflict, "There is nothing to undo.")
		return
	}
	var ops []rename.Op
	var handles []string
	for _, u := range last {
		f, ok := s.lookup(u.handle)
		if !ok {
			continue
		}
		path := s.pathOf(f)
		if filepath.Base(path) != u.name {
			ops = append(ops, rename.Op{From: path, To: filepath.Join(filepath.Dir(path), u.name)})
			handles = append(handles, u.handle)
		}
	}
	var okOps []rename.Op
	var okHandles []string
	var failed []problem
	for i, err := range rename.Check(ops) {
		if err != nil {
			failed = append(failed, problem{handles[i], err.Error()})
		} else {
			okOps, okHandles = append(okOps, ops[i]), append(okHandles, handles[i])
		}
	}
	res, _ := s.apply(okHandles, okOps)
	res.Failed = append(res.Failed, failed...)
	// What failed (e.g. a file in use) can be tried again.
	again := map[string]bool{}
	for _, p := range res.Failed {
		again[p.Handle] = true
	}
	last = slices.DeleteFunc(last, func(u undoItem) bool { return !again[u.handle] })
	s.mu.Lock()
	s.undo = last
	s.mu.Unlock()
	res.Undo = len(last) > 0
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) pathOf(f *file) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return f.path
}

// apply executes ops, moves the handles of renamed items and of everything
// inside renamed folders to their new paths, and returns the result and
// what undoes it.
func (s *Server) apply(handles []string, ops []rename.Op) (renameResult, []undoItem) {
	start := time.Now()
	errs := rename.Execute(ops)
	res := renameResult{Failed: []problem{}, Items: []file{}}
	var undo []undoItem
	changed := map[*file]bool{}
	for _, i := range rename.Order(ops) { // the order Execute used, so folders move last
		if errs[i] != nil {
			res.Failed = append(res.Failed, problem{handles[i], errs[i].Error()})
			continue
		}
		res.Renamed++
		undo = append(undo, undoItem{handles[i], filepath.Base(ops[i].From)})
		s.repath(ops[i].From, ops[i].To, changed)
	}
	s.mu.Lock()
	for f := range changed {
		if f.renamable {
			res.Items = append(res.Items, *f)
		}
	}
	s.mu.Unlock()
	res.Millis = time.Since(start).Milliseconds()
	return res, undo
}

// repath points every handle at from, or inside it, to the same place
// under to.
func (s *Server) repath(from, to string, changed map[*file]bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	prefix := from + string(filepath.Separator)
	for _, f := range s.files {
		var p string
		switch {
		case f.path == from:
			p = to
		case strings.HasPrefix(f.path, prefix):
			p = to + f.path[len(from):]
		default:
			continue
		}
		if f.renamable {
			delete(s.renaming, strings.ToLower(f.path))
			s.renaming[strings.ToLower(p)] = f
		}
		f.path, f.Name = p, filepath.Base(p)
		if f.Folder != "" { // dropped files keep their empty folder (DND-2)
			f.Folder = filepath.Dir(p)
		}
		changed[f] = true
	}
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}
