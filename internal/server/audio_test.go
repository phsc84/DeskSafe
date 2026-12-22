package server

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/phsc84/desksafe/internal/audiotag"
	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
	"github.com/phsc84/desksafe/internal/settings"
)

func writeAudio(t *testing.T, dir, name string, b []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func messyMP3() []byte {
	return slices.Concat(
		at.ID3Tag(3, 0, 64, at.ID3Frame(3, "TIT2", 0, at.Text(0, " Title "))),
		at.MP3Audio(10),
		at.ID3v1("Title", "", "", "", "", 0, 255))
}

func (f *fixture) addAudio(folders bool, paths ...string) []file {
	f.t.Helper()
	f.dlg.open = append(f.dlg.open, paths)
	w := f.do("POST", "/api/audio/add", map[string]any{"folders": folders})
	if w.Code != 200 {
		f.t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	return decode[struct{ Items []file }](f.t, w).Items
}

func TestAudioOffUnlessExperimental(t *testing.T) {
	f := newFixture(t)
	for _, p := range []string{"/api/audio/add", "/api/audio/clean", "/api/audio/clean/preview", "/api/audio/undo"} {
		if w := f.do("POST", p, map[string]any{}); w.Code != 404 {
			t.Errorf("%s without -experimental: %d", p, w.Code)
		}
	}
}

func TestAudioCleanFlow(t *testing.T) {
	f := newFixture(t)
	f.s.opts.Experimental = true
	var saved []settings.AudioTags
	f.s.opts.SaveAudioTags = func(t settings.AudioTags) { saved = append(saved, t) }

	music := filepath.Join(f.dir, "music")
	a := writeAudio(t, music, "a.mp3", messyMP3())
	b := writeAudio(t, music, "sub/b.flac", at.FLAC(at.FLACAudio(300),
		at.Block{Type: audiotag.BlockVorbis, Data: at.Vorbis("v", "TITLE=Fine")}))
	writeAudio(t, music, "notes.txt", []byte("x"))
	broken := writeAudio(t, music, "broken.mp3", []byte("not audio"))
	origA, _ := os.ReadFile(a)

	items := f.addAudio(true, music)
	if f.dlg.kinds[0] != "folders" || len(items) != 3 {
		t.Fatalf("listed %d items: %+v", len(items), items)
	}
	byName := map[string]file{}
	for _, it := range items {
		byName[it.Name] = it
	}
	if it := byName["a.mp3"]; it.Format != "MP3" || !slices.Equal(it.Tags, []string{"ID3v2.3", "ID3v1"}) {
		t.Errorf("a.mp3: %+v", it)
	}
	if byName["broken.mp3"].Error == "" {
		t.Error("broken.mp3 has no error")
	}
	// Adding again lists the same handle (AU-2).
	again := f.addAudio(false, a)
	if f.dlg.kinds[1] != "audio" || again[0].Handle != byName["a.mp3"].Handle {
		t.Errorf("listed again: %+v", again)
	}

	// Options and defaults.
	w := f.do("GET", "/api/audio/options", nil)
	opts := decode[struct {
		Tags     map[string]any
		Defaults map[string]map[string]any
	}](t, w)
	if opts.Tags["id3v2Version"] != 4.0 || opts.Defaults["tagclean"]["ape"] != "merge" {
		t.Errorf("options %+v", opts)
	}
	clean := opts.Defaults["tagclean"]
	handles := []string{byName["a.mp3"].Handle, byName["b.flac"].Handle, byName["broken.mp3"].Handle}

	// Preview: a changes, b doesn't, broken fails; nothing is written.
	w = f.do("POST", "/api/audio/clean/preview", map[string]any{"handles": handles, "options": clean})
	if w.Code != 202 {
		t.Fatalf("preview: %d %s", w.Code, w.Body)
	}
	j := f.wait(decode[job](t, w).ID)
	if len(j.Audio) != 3 || !j.Audio[0].Changed || j.Audio[1].Changed || j.Audio[2].Error == "" {
		t.Fatalf("preview rows %+v", j.Audio)
	}
	if !slices.Contains(j.Audio[0].Changes, `TITLE: " Title " → "Title"`) {
		t.Errorf("changes %q", j.Audio[0].Changes)
	}
	if now, _ := os.ReadFile(a); !bytes.Equal(now, origA) {
		t.Fatal("preview wrote the file")
	}

	// Run.
	w = f.do("POST", "/api/audio/clean", map[string]any{"handles": handles, "options": clean})
	j = f.wait(decode[job](t, w).ID)
	if j.State != stateDone || j.Result["changed"] != 1.0 || j.Result["failed"] != 1.0 || j.Result["undo"] != true {
		t.Fatalf("run: %+v", j)
	}
	got, _ := os.ReadFile(a)
	af, err := audiotag.Read(bytes.NewReader(got), int64(len(got)))
	if err != nil || !slices.Equal(af.Labels(), []string{"ID3v2.4"}) {
		t.Fatalf("after clean: %v %v", af.Labels(), err)
	}
	if m, _ := af.Merged(); m.First("TITLE") != "Title" {
		t.Errorf("title %q", m.First("TITLE"))
	}
	// The list shows the new tag types.
	w = f.do("POST", "/api/audio/items", map[string]any{"handles": handles[:1]})
	if it := decode[struct{ Items []file }](t, w).Items[0]; !slices.Equal(it.Tags, []string{"ID3v2.4"}) {
		t.Errorf("refreshed item %+v", it)
	}

	// A run refused because another job runs keeps the last one's Undo.
	f.s.mu.Lock()
	f.s.job.State = stateRunning
	f.s.mu.Unlock()
	if w := f.do("POST", "/api/audio/clean", map[string]any{"handles": handles, "options": clean}); w.Code != 409 {
		t.Errorf("run during a job: %d, want 409", w.Code)
	}
	f.s.mu.Lock()
	f.s.job.State = stateDone
	f.s.mu.Unlock()

	// Undo restores byte for byte.
	w = f.do("POST", "/api/audio/undo", map[string]any{"tool": "tagclean"})
	j = f.wait(decode[job](t, w).ID)
	if j.State != stateDone || j.Result["restored"] != 1.0 {
		t.Fatalf("undo: %+v", j)
	}
	if now, _ := os.ReadFile(a); !bytes.Equal(now, origA) {
		t.Error("undo didn't restore the file")
	}
	if w := f.do("POST", "/api/audio/undo", map[string]any{"tool": "tagclean"}); w.Code != 409 {
		t.Errorf("second undo: %d", w.Code)
	}

	// Tag options are saved.
	w = f.do("POST", "/api/audio/options", map[string]any{"tags": map[string]any{"id3v2Version": 3, "ape": true}})
	if w.Code != 200 || len(saved) != 1 || saved[0].ID3v2Version != 3 || !saved[0].APE {
		t.Errorf("save options: %d %+v", w.Code, saved)
	}
	_ = b
	_ = broken
}

func TestAudioHandlesOnly(t *testing.T) { // AU-3
	f := newFixture(t)
	f.s.opts.Experimental = true
	pdf := f.openFiles(fivePages)
	w := f.do("POST", "/api/audio/clean", map[string]any{"handles": []string{pdf[0].Handle},
		"options": map[string]any{"ape": "merge"}})
	if w.Code != 400 {
		t.Errorf("clean of a PDF handle: %d", w.Code)
	}
}
