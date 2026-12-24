package fsutil

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func holds(t *testing.T, path, want string) {
	t.Helper()
	if b, err := os.ReadFile(path); err != nil || string(b) != want {
		t.Errorf("%s holds %q, %v; want %q", filepath.Base(path), b, err, want)
	}
}

func files(t *testing.T, dir string, want int) {
	t.Helper()
	if l, err := os.ReadDir(dir); err != nil || len(l) != want {
		t.Errorf("%d files, %v; want %d", len(l), err, want)
	}
}

func TestWriteAtomic(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "a.pdf")
	write(t, dst, "old")
	failed := errors.New("failed")
	if err := WriteAtomic(dst, func(tmp string) error { write(t, tmp, "half"); return failed }); err != failed {
		t.Error(err)
	}
	func() {
		defer func() { recover() }()                            //nolint:errcheck
		WriteAtomic(dst, func(string) error { panic("a bug") }) //nolint:errcheck
	}()
	holds(t, dst, "old")
	files(t, dir, 1)
	if err := WriteAtomic(dst, func(tmp string) error { write(t, tmp, "new"); return nil }); err != nil {
		t.Error(err)
	}
	holds(t, dst, "new")
	files(t, dir, 1)
}

func TestSiblingName(t *testing.T) {
	for in, want := range map[string]string{"a.pdf": "a-x.pdf", "a.b.pdf": "a.b-x.pdf", "a": "a-x"} {
		if got := SiblingName(in, "x"); got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
}

func TestReplaceFile(t *testing.T) { // AU-6
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "tmp"), filepath.Join(dir, "a.mp3")
	write(t, src, "new")
	write(t, dst, "old")
	if err := ReplaceFile(src, dst); err != nil {
		t.Fatal(err)
	}
	holds(t, dst, "new")
	files(t, dir, 1)
}

func TestCopyTimes(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "from"), filepath.Join(dir, "to")
	write(t, from, "")
	write(t, to, "")
	then := time.Date(2011, 5, 6, 7, 8, 9, 0, time.UTC)
	if err := os.Chtimes(from, then, then); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := CopyTimes(fi, to); err != nil {
		t.Fatal(err)
	}
	if fi, err = os.Stat(to); err != nil || !fi.ModTime().Equal(then) {
		t.Errorf("%v, %v", fi.ModTime(), err)
	}
}
