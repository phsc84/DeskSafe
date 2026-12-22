package server

// Edit tags' API (SPEC-audio 5.3): the fields and pictures of listed files,
// pictures to show and to save, a cover chosen in a dialog, and Save, which
// changes listed files through audio.Apply (section 4) with Undo (AU-9).

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/jpeg" // picture sizes (ED-6)
	_ "image/png"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/phsc84/desksafe/internal/audio"
	"github.com/phsc84/desksafe/internal/audiotag"
	"github.com/phsc84/desksafe/internal/fsutil"
)

// tagsItem is what the editor gets of one file (ED-1, ED-2, ED-6).
type tagsItem struct {
	Handle   string            `json:"handle"`
	Fields   []audio.FieldEdit `json:"fields"`
	Pictures []pictureInfo     `json:"pictures"`
	ID3v2    int               `json:"id3v2,omitempty"` // MP3: the ID3v2 version a save writes (ED-4)
	ID3v1    bool              `json:"id3v1,omitempty"` // MP3: a save writes ID3v1 (ED-4)
	Error    string            `json:"error,omitempty"`
}

// pictureInfo describes an embedded picture; the bytes come from
// GET /api/audio/picture/{handle}?i=index.
type pictureInfo struct {
	Index       int    `json:"index"`
	Type        uint8  `json:"type"`
	MIME        string `json:"mime"`
	Description string `json:"description,omitempty"`
	Size        int    `json:"size"`
	Width       int    `json:"width,omitempty"`
	Height      int    `json:"height,omitempty"`
	Hash        string `json:"hash"` // tells equal pictures of several files apart (ED-6)
}

func describePicture(i int, p audiotag.Picture) pictureInfo {
	sum := sha256.Sum256(p.Data)
	info := pictureInfo{Index: i, Type: p.Type, MIME: p.MIME, Description: p.Description, Size: len(p.Data),
		Width: int(p.Width), Height: int(p.Height), Hash: hex.EncodeToString(sum[:8])}
	if c, _, err := image.DecodeConfig(bytes.NewReader(p.Data)); err == nil {
		info.Width, info.Height = c.Width, c.Height // the stored size may be wrong
	}
	return info
}

// handleAudioTags returns the fields and pictures of listed files.
func (s *Server) handleAudioTags(w http.ResponseWriter, r *http.Request) {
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
	tags := s.tagOptions()
	items := make([]tagsItem, len(files))
	parallel(len(files), func(i int) {
		it := tagsItem{Handle: files[i].Handle, Fields: []audio.FieldEdit{}, Pictures: []pictureInfo{}}
		af, err := readAudio(files[i].path)
		if err != nil {
			it.Error = describeAudio(err)
			items[i] = it
			return
		}
		m, _ := af.Merged()
		for _, fl := range m.Fields {
			it.Fields = append(it.Fields, audio.FieldEdit{Name: fl.Name, Values: fl.Values})
		}
		for k, p := range m.Pictures {
			it.Pictures = append(it.Pictures, describePicture(k, p))
		}
		if af.Format == audiotag.MP3 {
			p, _, _ := audio.EditPlan(af, audio.Edit{}, tags)
			it.ID3v2, it.ID3v1 = p.ID3v2Version, p.ID3v1
		}
		items[i] = it
	})
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// pictureOf returns picture i of a listed file, or the picture of a cover
// chosen with handleAudioCover.
func (s *Server) pictureOf(handle, index string) (*audiotag.Picture, *file, error) {
	f, ok := s.lookup(handle)
	if !ok || !f.audio && !f.cover {
		return nil, nil, fmt.Errorf("unknown file")
	}
	if f.cover {
		data, err := os.ReadFile(f.path)
		if err != nil {
			return nil, f, err
		}
		c, err := audio.LoadCover(data)
		return c, f, err
	}
	af, err := readAudio(f.path)
	if err != nil {
		return nil, f, err
	}
	m, _ := af.Merged()
	i, err := strconv.Atoi(index)
	if err != nil || i < 0 || i >= len(m.Pictures) {
		return nil, f, fmt.Errorf("no such picture")
	}
	return &m.Pictures[i], f, nil
}

// handleAudioPicture answers with a picture's bytes (ED-6), as an image
// type only: what the browser gets to show is never anything else.
func (s *Server) handleAudioPicture(w http.ResponseWriter, r *http.Request) {
	if !s.audioOn(w) {
		return
	}
	p, _, err := s.pictureOf(r.PathValue("handle"), r.URL.Query().Get("i"))
	if err != nil {
		writeError(w, http.StatusNotFound, "The picture can't be read.")
		return
	}
	ct := http.DetectContentType(p.Data)
	switch ct {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "image/bmp":
	default:
		writeError(w, http.StatusUnsupportedMediaType, "This picture can't be shown.")
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(p.Data) //nolint:errcheck
}

// handleAudioCover shows the Open dialog for a JPEG or PNG picture and
// returns a handle for it (ED-6, Replace…).
func (s *Server) handleAudioCover(w http.ResponseWriter, r *http.Request) {
	if !s.audioOn(w) {
		return
	}
	var req struct {
		Title string `json:"title"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	path, err := s.opts.Dialogs.OpenCover(orDefault(req.Title, "Choose a cover picture"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if path == "" {
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": true})
		return
	}
	fi, err := os.Stat(path)
	if err != nil || fi.Size() > audio.MaxPicture {
		writeError(w, http.StatusUnprocessableEntity, "The picture is larger than 16 MB or can't be read.")
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		writeError(w, http.StatusBadRequest, filepath.Base(path)+" can't be read.")
		return
	}
	c, err := audio.LoadCover(data)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, capitalize(err.Error())+".")
		return
	}
	f := s.register(&file{path: path, Name: filepath.Base(path), Folder: filepath.Dir(path), cover: true})
	writeJSON(w, http.StatusOK, map[string]any{"cover": map[string]any{"handle": f.Handle, "name": f.Name,
		"picture": describePicture(0, *c)}})
}

// pictureNames are the names Save as… proposes per picture type.
var pictureNames = map[uint8]string{0: "Picture", 3: "Front cover", 4: "Back cover", 5: "Leaflet", 6: "Media", 8: "Artist"}

// handleAudioPictureSave writes a picture to a file chosen in the Save
// dialog (ED-6, Save as…).
func (s *Server) handleAudioPictureSave(w http.ResponseWriter, r *http.Request) {
	if !s.audioOn(w) {
		return
	}
	var req struct {
		Handle string `json:"handle"`
		Index  int    `json:"index"`
		Title  string `json:"title"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	p, f, err := s.pictureOf(req.Handle, strconv.Itoa(req.Index))
	if err != nil || f.cover {
		writeError(w, http.StatusBadRequest, "The picture can't be read.")
		return
	}
	ext := "jpg"
	switch http.DetectContentType(p.Data) {
	case "image/jpeg":
	case "image/png":
		ext = "png"
	default:
		writeError(w, http.StatusUnsupportedMediaType, "Only JPEG and PNG pictures can be saved.")
		return
	}
	kind := pictureNames[p.Type]
	if kind == "" {
		kind = "Picture"
	}
	base := strings.TrimSuffix(filepath.Base(f.path), filepath.Ext(f.path))
	suggested := filepath.Join(filepath.Dir(f.path), base+" - "+kind+"."+ext)
	path, err := s.opts.Dialogs.SavePicture(orDefault(req.Title, "Save picture"), suggested, ext)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if path == "" {
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": true})
		return
	}
	// The Save dialog asked before overwriting (DLG-3).
	err = fsutil.WriteAtomic(path, func(tmp string) error { return os.WriteFile(tmp, p.Data, 0o644) })
	if err != nil {
		writeError(w, http.StatusInternalServerError, describeAudio(err))
		return
	}
	out := s.register(&file{path: path, Name: filepath.Base(path), Folder: filepath.Dir(path), output: true})
	writeJSON(w, http.StatusOK, map[string]any{"output": out})
}

// tagEdit is one file's changes in a Save request.
type tagEdit struct {
	Handle         string            `json:"handle"`
	Fields         []audio.FieldEdit `json:"fields"`
	RemovePictures bool              `json:"removePictures"`
	RemoveTypes    []uint8           `json:"removeTypes"`
	Cover          string            `json:"cover"` // a handle from /api/audio/cover
}

// handleAudioSave writes the changed files (ED-7) as a job, with Undo.
func (s *Server) handleAudioSave(w http.ResponseWriter, r *http.Request) {
	if !s.audioOn(w) {
		return
	}
	var req struct {
		Edits       []tagEdit `json:"edits"`
		KeepModTime bool      `json:"keepModTime"`
		Handles     []string  `json:"handles"` // sent by the page with every audio run; the edits name the files
	}
	if !readJSON(w, r, &req) {
		return
	}
	handles := make([]string, len(req.Edits))
	for i, e := range req.Edits {
		handles[i] = e.Handle
	}
	seen := map[string]bool{}
	for _, h := range handles {
		if seen[h] {
			writeError(w, http.StatusBadRequest, "A file is listed twice.")
			return
		}
		seen[h] = true
	}
	files, ok := s.audioFiles(handles)
	if !ok {
		writeError(w, http.StatusBadRequest, "Nothing to save.")
		return
	}
	covers := map[string]*audio.Picture{}
	edits := make([]audio.Edit, len(req.Edits))
	for i, e := range req.Edits {
		for _, fe := range e.Fields {
			if _, err := audio.FieldName(fe.Name); err != nil {
				writeError(w, http.StatusBadRequest, fmt.Sprintf("%q: %s.", fe.Name, capitalize(err.Error())))
				return
			}
		}
		edits[i] = audio.Edit{Fields: e.Fields, RemovePictures: e.RemovePictures, RemoveTypes: e.RemoveTypes}
		if e.Cover == "" {
			continue
		}
		c, ok := covers[e.Cover]
		if !ok {
			cf, found := s.lookup(e.Cover)
			if !found || !cf.cover {
				writeError(w, http.StatusBadRequest, "Unknown picture.")
				return
			}
			data, err := os.ReadFile(cf.path)
			if err == nil {
				c, err = audio.LoadCover(data)
			}
			if err != nil {
				writeError(w, http.StatusUnprocessableEntity, cf.Name+": "+err.Error()+".")
				return
			}
			covers[e.Cover] = c
		}
		edits[i].Cover = c
	}
	index := map[*file]int{}
	for i, f := range files {
		index[f] = i
	}
	tags := s.tagOptions()
	var undo *audio.Undo
	s.audioJob(w, "tags", files, func() { undo = s.newUndo("tags", files) }, func(ctx context.Context, f *file) audioRow {
		res, err := audio.Apply(ctx, f.path, audio.EditTags(edits[index[f]], tags), req.KeepModTime, undo)
		row := audioRow{Handle: f.Handle, Changed: res.Changed, Before: res.Before, After: res.After}
		if err != nil {
			row.Error = describeAudio(err)
		} else if !res.Changed {
			row.Note = "the file already had these tags"
		}
		return row
	}, func(result map[string]any) {
		result["undo"] = undo != nil && undo.Len() > 0
	})
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
