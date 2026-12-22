package audio

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/phsc84/desksafe/internal/audiotag"
	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
)

func mp3(title string) []byte {
	tag := at.ID3Tag(3, 0, 32, at.ID3Frame(3, "TIT2", 0, at.Text(0, title)))
	return append(tag, at.MP3Audio(30)...)
}

func writeFile(t *testing.T, dir, name string, b []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.Local)
	os.Chtimes(p, old, old)
	return p
}

// setTitle is a Change that sets TITLE in an ID3v2.4 tag.
func setTitle(title string) Change {
	return func(_ context.Context, _ io.ReaderAt, f *audiotag.File) (audiotag.Plan, bool, error) {
		m, _ := f.Merged()
		if m.First(audiotag.FieldTitle) == title {
			return audiotag.Plan{}, false, nil
		}
		m.Set(audiotag.FieldTitle, title)
		return audiotag.Plan{Meta: m, ID3v2Version: 4}, true, nil
	}
}

func readTag(t *testing.T, path string) (*audiotag.File, *audiotag.Metadata, [32]byte) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f, err := audiotag.Read(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	h, _ := audiotag.AudioHash(bytes.NewReader(b), f)
	m, _ := f.Merged()
	return f, m, h
}

func noTemp(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(TempName(path)); !os.IsNotExist(err) {
		t.Errorf("temporary file left: %v", err)
	}
}

func TestApply(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "a.mp3", mp3("Old"))
	_, _, h0 := readTag(t, p)
	before, _ := os.Stat(p)

	res, err := Apply(context.Background(), p, setTitle("New"), false, nil)
	if err != nil || !res.Changed || res.Before != before.Size() {
		t.Fatalf("Apply: %+v %v", res, err)
	}
	f, m, h := readTag(t, p)
	if m.First(audiotag.FieldTitle) != "New" || f.Tags[0].Version != 4 || h != h0 {
		t.Errorf("after Apply: %v v%d", m.Fields, f.Tags[0].Version)
	}
	after, _ := os.Stat(p)
	if !after.ModTime().After(before.ModTime()) {
		t.Errorf("modification time not updated (AU-7)")
	}
	noTemp(t, p)

	// Unchanged: not written at all.
	res, err = Apply(context.Background(), p, setTitle("New"), false, nil)
	again, _ := os.Stat(p)
	if err != nil || res.Changed || !again.ModTime().Equal(after.ModTime()) {
		t.Errorf("unchanged file was written: %+v %v", res, err)
	}

	// Keep modification date.
	q := writeFile(t, dir, "b.mp3", mp3("Old"))
	qb, _ := os.Stat(q)
	if _, err := Apply(context.Background(), q, setTitle("X"), true, nil); err != nil {
		t.Fatal(err)
	}
	qa, _ := os.Stat(q)
	if !qa.ModTime().Equal(qb.ModTime()) {
		t.Errorf("modification time %v, want %v", qa.ModTime(), qb.ModTime())
	}
}

func TestApplyLeavesOriginal(t *testing.T) {
	dir := t.TempDir()
	orig := mp3("Old")

	// Read-only.
	p := writeFile(t, dir, "ro.mp3", orig)
	os.Chmod(p, 0o444)
	defer os.Chmod(p, 0o644)
	if _, err := Apply(context.Background(), p, setTitle("New"), false, nil); !errors.Is(err, ErrReadOnly) {
		t.Errorf("read-only: %v", err)
	}

	// Cancelled while writing.
	p = writeFile(t, dir, "c.mp3", orig)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Apply(ctx, p, setTitle("New"), false, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("cancel: %v", err)
	}
	if b, _ := os.ReadFile(p); !bytes.Equal(b, orig) {
		t.Error("cancel changed the original")
	}
	noTemp(t, p)

	// A write that fails (a picture too large for FLAC).
	flac := at.FLAC(at.FLACAudio(1000), at.Block{Type: 4, Data: at.Vorbis("v", "TITLE=x")})
	p = writeFile(t, dir, "big.flac", flac)
	big := func(_ context.Context, _ io.ReaderAt, f *audiotag.File) (audiotag.Plan, bool, error) {
		m, _ := f.Merged()
		m.Pictures = []audiotag.Picture{{Type: 3, MIME: "image/jpeg", Data: make([]byte, 17<<20)}}
		return audiotag.Plan{Meta: m}, true, nil
	}
	if _, err := Apply(context.Background(), p, big, false, nil); !errors.Is(err, audiotag.ErrTooLarge) {
		t.Errorf("too large: %v", err)
	}
	if b, _ := os.ReadFile(p); !bytes.Equal(b, flac) {
		t.Error("failed write changed the original")
	}
	noTemp(t, p)

	// A temporary file left by a crash is replaced.
	p = writeFile(t, dir, "crash.mp3", orig)
	os.WriteFile(TempName(p), []byte("junk"), 0o644)
	if _, err := Apply(context.Background(), p, setTitle("New"), false, nil); err != nil {
		t.Errorf("with leftover temp: %v", err)
	}
	noTemp(t, p)
}

func TestUndo(t *testing.T) {
	dir := t.TempDir()
	u := NewUndo(t.TempDir())
	orig := map[string][]byte{}
	var paths []string
	for _, name := range []string{"a.mp3", "b.flac", "c.mp3"} {
		b := mp3("Old " + name)
		if filepath.Ext(name) == ".flac" {
			b = at.FLAC(at.FLACAudio(2000), at.Block{Type: 1, Data: make([]byte, 50)},
				at.Block{Type: 4, Data: at.Vorbis("v", "TITLE=Old")})
		}
		p := writeFile(t, dir, name, b)
		orig[p] = b
		paths = append(paths, p)
	}
	origTime, _ := os.Stat(paths[0])
	for _, p := range paths {
		if _, err := Apply(context.Background(), p, setTitle("New"), false, u); err != nil {
			t.Fatal(err)
		}
	}
	if u.Len() != 3 {
		t.Fatalf("Len %d", u.Len())
	}
	// c.mp3 is changed by someone else after the run.
	time.Sleep(10 * time.Millisecond)
	os.WriteFile(paths[2], mp3("Other"), 0o644)

	res := u.Restore(context.Background(), nil)
	if len(res) != 3 || res[0].Err != nil || res[1].Err != nil || res[2].Err == nil {
		t.Fatalf("Restore: %+v", res)
	}
	for _, p := range paths[:2] {
		if b, _ := os.ReadFile(p); !bytes.Equal(b, orig[p]) {
			t.Errorf("%s not restored byte for byte", filepath.Base(p))
		}
		noTemp(t, p)
	}
	if fi, _ := os.Stat(paths[0]); !fi.ModTime().Equal(origTime.ModTime()) {
		t.Errorf("modification time not restored")
	}
	if u.Len() != 0 {
		t.Error("Undo not empty after Restore")
	}
}

// Undo holds the only copy of the old tags: what can't be restored now, or
// isn't reached before a cancel, must stay restorable.
func TestUndoCanBeRepeated(t *testing.T) {
	dir := t.TempDir()
	u := NewUndo(t.TempDir())
	a, b := writeFile(t, dir, "a.mp3", mp3("Old a")), writeFile(t, dir, "b.mp3", mp3("Old b"))
	for _, p := range []string{a, b} {
		if _, err := Apply(t.Context(), p, setTitle("New"), false, u); err != nil {
			t.Fatal(err)
		}
	}
	away := a + ".away" // as with a drive that is gone for a moment
	if err := os.Rename(a, away); err != nil {
		t.Fatal(err)
	}
	if res := u.Restore(t.Context(), nil); len(res) != 2 || res[0].Err == nil || res[1].Err != nil {
		t.Fatalf("%+v", res)
	}
	if err := os.Rename(away, a); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if res := u.Restore(ctx, nil); len(res) != 0 || u.Len() != 1 {
		t.Fatalf("cancelled: %+v, %d left", res, u.Len())
	}
	if res := u.Restore(t.Context(), nil); len(res) != 1 || res[0].Err != nil || u.Len() != 0 {
		t.Fatalf("%+v, %d left", res, u.Len())
	}
	if got, _ := os.ReadFile(a); !bytes.Equal(got, mp3("Old a")) {
		t.Error("a.mp3 not restored byte for byte")
	}
}

func TestList(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.mp3", nil)
	writeFile(t, dir, "sub/b.FLAC", nil)
	writeFile(t, dir, "sub/deeper/c.mp3", nil)
	writeFile(t, dir, "sub/notes.txt", nil)
	writeFile(t, dir, "._a.mp3", nil)
	writeFile(t, dir, ".hidden/d.mp3", nil)
	got, err := List(context.Background(), dir, MaxFiles)
	if err != nil || len(got) != 3 {
		t.Fatalf("List: %d %v", len(got), err)
	}
	if _, err := List(context.Background(), dir, 2); !errors.Is(err, ErrTooMany) {
		t.Errorf("limit: %v", err)
	}
}

func TestApplyWindowsSpecifics(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	dir := t.TempDir()
	p := writeFile(t, dir, "w.mp3", mp3("Old"))
	created := creationTime(t, p)
	if err := os.WriteFile(p+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(context.Background(), p, setTitle("New"), false, nil); err != nil {
		t.Fatal(err)
	}
	if got := creationTime(t, p); !got.Equal(created) {
		t.Errorf("creation time %v, want %v", got, created)
	}
	if b, err := os.ReadFile(p + ":Zone.Identifier"); err != nil || !bytes.Contains(b, []byte("ZoneId=3")) {
		t.Errorf("alternate data stream lost: %v", err)
	}

	// Held open without sharing by another program.
	release := lockFile(t, p)
	_, err := Apply(context.Background(), p, setTitle("Again"), false, nil)
	release()
	if !errors.Is(err, ErrInUse) {
		t.Errorf("in use: %v", err)
	}
	noTemp(t, p)
}
