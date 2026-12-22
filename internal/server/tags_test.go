package server

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/phsc84/desksafe/internal/audiotag"
	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
)

func testPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 12, 10))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestEditTagsFlow(t *testing.T) {
	f := newFixture(t)
	f.s.opts.Experimental = true
	music := filepath.Join(f.dir, "music")
	pic := testPNG(t)
	a := writeAudio(t, music, "a.flac", at.FLAC(at.FLACAudio(300),
		at.Block{Type: audiotag.BlockVorbis, Data: at.Vorbis("v", "TITLE=A", "ARTIST=Band", "COMMENT=x")},
		at.Block{Type: audiotag.BlockPicture, Data: at.FLACPicture(4, "image/png", "back", pic)}))
	b := writeAudio(t, music, "b.mp3", mp3v23("B"))
	coverPath := filepath.Join(f.dir, "cover.png")
	os.WriteFile(coverPath, pic, 0o644)
	origA, _ := os.ReadFile(a)

	items := f.addAudio(true, music)
	byName := map[string]string{}
	for _, it := range items {
		byName[it.Name] = it.Handle
	}
	ha, hb := byName["a.flac"], byName["b.mp3"]

	// Fields and pictures (ED-2, ED-6).
	w := f.do("POST", "/api/audio/tags", map[string]any{"handles": []string{ha, hb}})
	if !bytes.Contains(w.Body.Bytes(), []byte(`{"name":"TITLE","values":["A"]}`)) {
		t.Errorf("field JSON: %s", w.Body)
	}
	tags := decode[struct{ Items []tagsItem }](t, w).Items
	if len(tags) != 2 || len(tags[0].Fields) != 3 || len(tags[0].Pictures) != 1 || tags[0].Pictures[0].Width != 12 {
		t.Fatalf("tags %+v", tags)
	}
	if tags[1].ID3v2 != 3 || tags[1].ID3v1 {
		t.Errorf("mp3 %+v", tags[1])
	}
	// The picture's bytes, as an image type only.
	w = f.do("GET", "/api/audio/picture/"+ha+"?i=0", nil)
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || !bytes.Equal(w.Body.Bytes(), pic) {
		t.Fatalf("picture: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	if w := f.do("GET", "/api/audio/picture/"+ha+"?i=5", nil); w.Code != 404 {
		t.Errorf("missing picture: %d", w.Code)
	}

	// Replace…: a cover from the Open dialog.
	f.dlg.open = append(f.dlg.open, []string{coverPath})
	w = f.do("POST", "/api/audio/cover", map[string]any{})
	cover := decode[struct {
		Cover struct {
			Handle  string
			Picture pictureInfo
		}
	}](t, w).Cover
	if cover.Handle == "" || cover.Picture.MIME != "image/png" || f.dlg.kinds[len(f.dlg.kinds)-1] != "cover" {
		t.Fatalf("cover: %s", w.Body)
	}
	if w := f.do("GET", "/api/audio/picture/"+cover.Handle, nil); w.Code != 200 {
		t.Errorf("cover picture: %d", w.Code)
	}
	// A cover can't be saved over a listed file's tags by its handle alone:
	// only listed audio files can be edited (AU-3).
	if w := f.do("POST", "/api/audio/save", map[string]any{"edits": []map[string]any{{"handle": cover.Handle}}}); w.Code != 400 {
		t.Errorf("save to a cover handle: %d", w.Code)
	}

	// Refusals: twice the same file, a bad field name.
	twice := []map[string]any{{"handle": ha}, {"handle": ha}}
	if w := f.do("POST", "/api/audio/save", map[string]any{"edits": twice}); w.Code != 400 {
		t.Errorf("same file twice: %d", w.Code)
	}
	bad := []map[string]any{{"handle": ha, "fields": []map[string]any{{"name": "A=B", "values": []string{"x"}}}}}
	if w := f.do("POST", "/api/audio/save", map[string]any{"edits": bad}); w.Code != 400 {
		t.Errorf("bad field: %d", w.Code)
	}

	// Save (ED-7).
	edits := []map[string]any{
		{"handle": ha, "fields": []map[string]any{{"name": "TITLE", "values": []string{"New A"}}, {"name": "COMMENT", "values": []string{}}},
			"cover": cover.Handle},
		{"handle": hb, "fields": []map[string]any{{"name": "ALBUM", "values": []string{"Album"}}}, "cover": cover.Handle},
	}
	w = f.do("POST", "/api/audio/save", map[string]any{"edits": edits, "handles": []string{ha, hb}, "keepModTime": false})
	j := f.wait(decode[job](t, w).ID)
	if j.State != stateDone || j.Result["changed"] != 2.0 || j.Result["undo"] != true {
		t.Fatalf("save: %+v", j)
	}
	got, _ := os.ReadFile(a)
	af, _ := audiotag.Read(bytes.NewReader(got), int64(len(got)))
	m, _ := af.Merged()
	if m.First("TITLE") != "New A" || m.Get("COMMENT") != nil || m.First("ARTIST") != "Band" || len(m.Pictures) != 2 || m.Pictures[0].Type != 3 {
		t.Errorf("a.flac: %+v, %d pictures", m.Fields, len(m.Pictures))
	}
	got, _ = os.ReadFile(b)
	bf, _ := audiotag.Read(bytes.NewReader(got), int64(len(got)))
	if m, _ := bf.Merged(); m.First("ALBUM") != "Album" || len(m.Pictures) != 1 || !slices.Equal(bf.Labels(), []string{"ID3v2.3"}) {
		t.Errorf("b.mp3: %v %+v", bf.Labels(), m.Fields)
	}

	// Save as… writes the shown picture.
	out := filepath.Join(f.dir, "saved.png")
	f.dlg.save = append(f.dlg.save, out)
	w = f.do("POST", "/api/audio/picture/save", map[string]any{"handle": ha, "index": 0})
	if w.Code != 200 {
		t.Fatalf("save picture: %d %s", w.Code, w.Body)
	}
	if data, _ := os.ReadFile(out); !bytes.Equal(data, pic) {
		t.Error("saved picture differs")
	}
	if s := f.dlg.saved[len(f.dlg.saved)-1]; filepath.Base(s) != "a - Front cover.png" {
		t.Errorf("suggested %q", s)
	}

	// Undo.
	w = f.do("POST", "/api/audio/undo", map[string]any{"tool": "tags"})
	if j = f.wait(decode[job](t, w).ID); j.Result["restored"] != 2.0 {
		t.Fatalf("undo: %+v", j)
	}
	if now, _ := os.ReadFile(a); !bytes.Equal(now, origA) {
		t.Error("undo didn't restore a.flac")
	}
}

func mp3v23(title string) []byte {
	tag := at.ID3Tag(3, 0, 32, at.ID3Frame(3, "TIT2", 0, at.Text(0, title)))
	return append(tag, at.MP3Audio(20)...)
}

func TestEditTagsOff(t *testing.T) {
	f := newFixture(t)
	for _, p := range []string{"/api/audio/tags", "/api/audio/save", "/api/audio/cover", "/api/audio/picture/save"} {
		if w := f.do("POST", p, map[string]any{}); w.Code != 404 {
			t.Errorf("%s without -experimental: %d", p, w.Code)
		}
	}
	if w := f.do("GET", "/api/audio/picture/x", nil); w.Code != 404 {
		t.Errorf("picture without -experimental: %d", w.Code)
	}
}
