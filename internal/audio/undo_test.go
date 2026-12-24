package audio

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/phsc84/desksafe/internal/audiotag"
	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
	"github.com/phsc84/desksafe/internal/fsutil"
)

// saved changes the title of a new file and returns its path, its old content and the Undo with its data.
func saved(t *testing.T) (path string, old []byte, u *Undo, data string) {
	t.Helper()
	old = mp3("Old")
	path = writeFile(t, t.TempDir(), "a.mp3", old)
	u = NewUndo(t.TempDir())
	if _, err := Apply(t.Context(), path, setTitle("New"), false, u); err != nil {
		t.Fatal(err)
	}
	return path, old, u, u.entries[path].data
}

// restoreOne is Restore for one file, which must leave no temporary file.
func restoreOne(t *testing.T, u *Undo) error {
	t.Helper()
	res := u.Restore(t.Context(), nil)
	if len(res) != 1 {
		t.Fatalf("%+v", res)
	}
	noTemp(t, res[0].Path)
	return res[0].Err
}

// TestUndoChecks: a file that wouldn't be the original again is not written, and the saved data stays.
func TestUndoChecks(t *testing.T) {
	for name, c := range map[string]struct {
		spoil func(t *testing.T, path, data string)
		want  error
	}{
		"other audio with the same size and time": {func(t *testing.T, path, _ string) {
			fi, _ := os.Stat(path)
			b, _ := os.ReadFile(path)
			b[len(b)-100] ^= 1
			os.WriteFile(path, b, 0o644)
			os.Chtimes(path, fi.ModTime(), fi.ModTime())
		}, errChangedSince},
		"saved data gone":    {func(t *testing.T, _, data string) { os.Remove(data) }, fs.ErrNotExist},
		"saved data shorter": {func(t *testing.T, _, data string) { os.Truncate(data, 5) }, audiotag.ErrCheck},
		"saved data damaged": {func(t *testing.T, _, data string) {
			b, _ := os.ReadFile(data)
			b[3] = 9 // no version of ID3v2
			os.WriteFile(data, b, 0o644)
		}, audiotag.ErrCheck},
		"no longer a sound file": {func(t *testing.T, path, _ string) {
			fi, _ := os.Stat(path)
			os.WriteFile(path, make([]byte, fi.Size()), 0o644)
			os.Chtimes(path, fi.ModTime(), fi.ModTime())
		}, errChangedSince},
		"no temporary file possible": {func(t *testing.T, path, _ string) {
			writeFile(t, TempName(path), "in the way", nil)
			t.Cleanup(func() { os.RemoveAll(TempName(path)) })
		}, errAny},
	} {
		t.Run(name, func(t *testing.T) {
			path, _, u, data := saved(t)
			c.spoil(t, path, data)
			before, _ := os.ReadFile(path)
			res := u.Restore(t.Context(), nil)
			if len(res) != 1 || !isError(res[0].Err, c.want) {
				t.Errorf("%+v, want %v", res, c.want)
			}
			if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
				t.Error("the file was changed")
			}
			if want := c.want != errChangedSince; (u.Len() == 1) != want {
				t.Errorf("the saved data is there: %v, want %v", !want, want)
			}
		})
	}
}

// TestCheckRestored: the last check before the file is replaced.
func TestCheckRestored(t *testing.T) {
	path, old, u, _ := saved(t)
	e := u.entries[path]
	if err := checkRestored(writeFile(t, t.TempDir(), "good.mp3", old), e); err != nil {
		t.Fatal(err)
	}
	other := slices.Clone(old)
	other[len(other)-100] ^= 1
	for name, b := range map[string][]byte{"shorter": old[:len(old)-1], "no sound file": make([]byte, len(old)), "other audio": other} {
		if err := checkRestored(writeFile(t, t.TempDir(), "x.mp3", b), e); !errors.Is(err, audiotag.ErrCheck) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := checkRestored(filepath.Join(t.TempDir(), "gone"), e); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("gone: %v", err)
	}
}

func TestUndoRenamed(t *testing.T) {
	path, old, u, _ := saved(t)
	to := filepath.Join(filepath.Dir(path), "b.mp3")
	if err := os.Rename(path, to); err != nil {
		t.Fatal(err)
	}
	u.Renamed(func(p string) string {
		if p == path {
			return to
		}
		return p
	})
	var steps [][2]int
	res := u.Restore(t.Context(), func(done, total int) { steps = append(steps, [2]int{done, total}) })
	if len(res) != 1 || res[0].Err != nil || res[0].Path != to {
		t.Fatalf("%+v", res)
	}
	if b, _ := os.ReadFile(to); !bytes.Equal(b, old) {
		t.Error("not restored under its new name")
	}
	if !slices.Equal(steps, [][2]int{{1, 1}}) {
		t.Errorf("progress %v", steps)
	}
}

func TestUndoClear(t *testing.T) {
	path, _, u, data := saved(t)
	u.Clear()
	if _, err := os.Stat(data); !errors.Is(err, fs.ErrNotExist) || u.Len() != 0 || len(u.Restore(t.Context(), nil)) != 0 {
		t.Errorf("something is left: %v, %d", err, u.Len())
	}
	// A second change of a file replaces what was saved.
	for _, title := range []string{"Second", "Third"} {
		if _, err := Apply(t.Context(), path, setTitle(title), false, u); err != nil {
			t.Fatal(err)
		}
	}
	if left, _ := os.ReadDir(u.dir); len(left) != 1 || u.Len() != 1 {
		t.Errorf("%d files of data for %d entries", len(left), u.Len())
	}
	if err := restoreOne(t, u); err != nil {
		t.Fatal(err)
	}
	if _, m, _ := readTag(t, path); m.First(audiotag.FieldTitle) != "Second" {
		t.Errorf("title %q", m.First(audiotag.FieldTitle))
	}
}

// TestApplyFails: whatever goes wrong, the original stays, no temporary file is left, and Undo has nothing to restore.
func TestApplyFails(t *testing.T) {
	boom := errors.New("boom")
	for name, c := range map[string]struct {
		content []byte
		prepare func(t *testing.T, path string, u *Undo)
		change  Change
		want    error
	}{
		"no sound file": {content: []byte("just some text"), want: audiotag.ErrNotAudio},
		"no plan": {change: func(context.Context, io.ReaderAt, *audiotag.File) (audiotag.Plan, bool, error) {
			return audiotag.Plan{}, false, boom
		}, want: boom},
		"no temporary file possible": {prepare: func(t *testing.T, path string, _ *Undo) {
			writeFile(t, TempName(path), "in the way", nil)
		}, want: errAny},
		"nowhere to save for Undo": {prepare: func(t *testing.T, _ string, u *Undo) { os.Remove(u.dir) }, want: fs.ErrNotExist},
	} {
		t.Run(name, func(t *testing.T) {
			if c.content == nil {
				c.content = mp3("Old")
			}
			if c.change == nil {
				c.change = setTitle("New")
			}
			path, u := writeFile(t, t.TempDir(), "a.mp3", c.content), NewUndo(t.TempDir())
			if c.prepare != nil {
				c.prepare(t, path, u)
			}
			if res, err := Apply(t.Context(), path, c.change, false, u); !isError(err, c.want) || res.Changed {
				t.Errorf("%+v %v, want %v", res, err, c.want)
			}
			if b, _ := os.ReadFile(path); !bytes.Equal(b, c.content) || u.Len() != 0 || len(u.entries) != 0 {
				t.Errorf("the original changed, or Undo has %d entries", len(u.entries))
			}
			if fi, err := os.Stat(TempName(path)); err == nil && !fi.IsDir() {
				t.Error("a temporary file is left")
			}
		})
	}
	if _, err := Apply(t.Context(), filepath.Join(t.TempDir(), "gone.mp3"), setTitle("New"), false, nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("gone: %v", err)
	}
}

// TestApplyChangedMeanwhile: another program saves the file while it is processed, on a file server that has no
// locks; its version wins.
func TestApplyChangedMeanwhile(t *testing.T) {
	openHeld = os.Open
	t.Cleanup(func() { openHeld = fsutil.OpenHeld })
	path, u := writeFile(t, t.TempDir(), "a.mp3", mp3("Old")), NewUndo(t.TempDir())
	other := mp3("Changed by another program")
	change := func(ctx context.Context, src io.ReaderAt, f *audiotag.File) (audiotag.Plan, bool, error) {
		p, changed, err := setTitle("New")(ctx, src, f)
		if werr := os.WriteFile(path, other, 0o644); werr != nil {
			t.Error(werr)
		}
		return p, changed, err
	}
	if _, err := Apply(t.Context(), path, change, false, u); !errors.Is(err, ErrChanged) && !errors.Is(err, audiotag.ErrCheck) {
		t.Errorf("error %v", err)
	}
	if b, _ := os.ReadFile(path); !bytes.Equal(b, other) || u.Len() != 0 {
		t.Error("the other program's version is lost")
	}
	noTemp(t, path)

	fi, _ := os.Stat(path)
	os.Remove(path)
	if err := sameAsBefore(path, fi); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("gone meanwhile: %v", err)
	}
}

// TestCheck: the new file is read back from the disk before it replaces the original (AU-5).
func TestCheck(t *testing.T) {
	dir := t.TempDir()
	b := at.MP3Audio(5)
	p := writeFile(t, dir, "x", b)
	if err := check(p, int64(len(b))+1, [32]byte{}, audiotag.MP3, [32]byte{}, audiotag.Plan{}); !errors.Is(err, audiotag.ErrCheck) {
		t.Errorf("another size: %v", err)
	}
	if err := check(p, int64(len(b)), [32]byte{}, audiotag.MP3, [32]byte{}, audiotag.Plan{}); !errors.Is(err, audiotag.ErrCheck) {
		t.Errorf("another content: %v", err)
	}
	if err := check(filepath.Join(dir, "gone"), 0, [32]byte{}, audiotag.MP3, [32]byte{}, audiotag.Plan{}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("gone: %v", err)
	}
}

// errAny stands for an error that each system words in its own way.
var errAny = errors.New("any error")

func isError(err, want error) bool { return err != nil && want == errAny || errors.Is(err, want) }

// TestUndoLeavesLaterChanges: tags that got other values of the same length after the run, by a program that keeps
// the date (as DeskSafe can), aren't set back (AU-9, SF-19).
func TestUndoLeavesLaterChanges(t *testing.T) {
	p := writeFile(t, t.TempDir(), "a.mp3", mp3("Old"))
	u := NewUndo(t.TempDir())
	for _, c := range []struct {
		title string
		undo  *Undo
	}{{"New", u}, {"Own", nil}} {
		if _, err := Apply(t.Context(), p, setTitle(c.title), true, c.undo); err != nil {
			t.Fatal(err)
		}
	}
	if err := restoreOne(t, u); !errors.Is(err, errChangedSince) {
		t.Errorf("restored: %v", err)
	}
	if _, m, _ := readTag(t, p); m.First("TITLE") != "Own" {
		t.Errorf("the title is %q", m.First("TITLE"))
	}
}
