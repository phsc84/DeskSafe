package fsutil

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// aged is a file whose creation and modification time are different, and old.
func aged(t *testing.T, path string) os.FileInfo {
	t.Helper()
	write(t, path, "old")
	created := windows.NsecToFiletime(time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC).UnixNano())
	modified := windows.NsecToFiletime(time.Date(2011, 2, 3, 4, 5, 6, 0, time.UTC).UnixNano())
	h, err := windows.CreateFile(windows.StringToUTF16Ptr(path), windows.FILE_WRITE_ATTRIBUTES, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h) //nolint:errcheck
	if err := windows.SetFileTime(h, &created, nil, &modified); err != nil {
		t.Fatal(err)
	}
	return stat(t, path)
}

func stat(t *testing.T, path string) os.FileInfo {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi
}

func created(fi os.FileInfo) syscall.Filetime {
	return fi.Sys().(*syscall.Win32FileAttributeData).CreationTime
}

// otherSystem is a FileInfo without what Windows knows.
type otherSystem struct{ fs.FileInfo }

func (otherSystem) Sys() any { return nil }

func TestTimes(t *testing.T) {
	dir := t.TempDir()
	from := aged(t, filepath.Join(dir, "a"))
	b := filepath.Join(dir, "b")
	write(t, b, "new")
	now := stat(t, b)

	keepCreation(otherSystem{from}, b)
	if created(stat(t, b)) != created(now) {
		t.Error("a creation time out of nowhere")
	}
	keepCreation(from, b)
	if got := stat(t, b); created(got) != created(from) || !got.ModTime().Equal(now.ModTime()) {
		t.Errorf("created %v, modified %v", created(got), got.ModTime())
	}
	keepCreation(from, filepath.Join(dir, "gone")) // nothing to do
	keepCreation(from, "a\x00b")

	c := filepath.Join(dir, "c")
	write(t, c, "new")
	if err := CopyTimes(from, c); err != nil {
		t.Fatal(err)
	}
	if got := stat(t, c); created(got) != created(from) || !got.ModTime().Equal(from.ModTime()) {
		t.Errorf("created %v, modified %v", created(got), got.ModTime())
	}
	if err := CopyTimes(otherSystem{from}, c); err != nil {
		t.Fatal(err)
	}
	if at := created(stat(t, c)); at.Nanoseconds() != from.ModTime().UnixNano() {
		t.Errorf("without a creation time: %v", at)
	}
	for _, bad := range []string{filepath.Join(dir, "gone"), "a\x00b"} {
		if CopyTimes(from, bad) == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

// TestReplaceFailures: when another program has the file, nothing else is tried; without a file to replace
// there is nothing to rescue.
func TestReplaceFailures(t *testing.T) {
	r, m := replaceFileW, moveOver
	defer func() { replaceFileW, moveOver = r, m }()
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "tmp"), filepath.Join(dir, "a.mp3")
	write(t, dst, "old")
	moved := 0
	moveOver = func(_, _ *uint16) error { moved++; return windows.ERROR_ACCESS_DENIED }
	for _, e := range []error{windows.ERROR_SHARING_VIOLATION, windows.ERROR_LOCK_VIOLATION, windows.ERROR_ACCESS_DENIED, windows.ERROR_USER_MAPPED_FILE} {
		write(t, src, "new")
		replaceFileW = func(_, _ *uint16) error { return e }
		if err := ReplaceFile(src, dst); !errors.Is(err, e) || moved != 0 {
			t.Errorf("%v: %v, moved %d times", e, err, moved)
		}
		files(t, dir, 1)
	}
	holds(t, dst, "old")
	os.Remove(dst)
	write(t, src, "new")
	replaceFileW = func(_, _ *uint16) error { return windows.ERROR_FILE_NOT_FOUND }
	var gone *GoneError
	if err := ReplaceFile(src, dst); err == nil || errors.As(err, &gone) || moved != 1 {
		t.Errorf("%v, moved %d times", err, moved)
	}
	files(t, dir, 0)
	for _, bad := range [][2]string{{"a\x00", dst}, {src, "a\x00"}} {
		if ReplaceFile(bad[0], bad[1]) == nil {
			t.Errorf("%q: no error", bad)
		}
	}
	if err := error(&GoneError{At: "x", Err: windows.ERROR_ACCESS_DENIED}); !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), "x") {
		t.Errorf("%v", err)
	}
}

// TestNamesStayTaken: a run gives a name only once, also when its file is gone again, and gives up
// after 1000 that others take (IM-11).
func TestNamesStayTaken(t *testing.T) {
	dir := t.TempDir()
	tmp := filepath.Join(dir, "tmp")
	n := &Names{}
	for _, want := range []string{"a.pdf", "a (1).pdf"} {
		write(t, tmp, "x")
		got, err := n.Place(tmp, dir, "A.pdf")
		if err != nil || !strings.EqualFold(filepath.Base(got), want) {
			t.Errorf("%s %v, want %s", got, err, want)
		}
		os.Remove(got)
	}
	if !isTemp(".a"+AuxSuffix) || isTemp("."+AuxSuffix) || isTemp(".desksafe-.tmp") || isTemp(".desksafe-1x.tmp") || !isTemp(".desksafe-12.tmp") {
		t.Error("names of temporary files")
	}
}
