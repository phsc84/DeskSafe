package fsutil

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

// What the original has besides its content stays (AU-6).
func TestReplaceKeeps(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "tmp"), filepath.Join(dir, "a.mp3")
	write(t, dst, "old")
	write(t, dst+":note", "stream")
	name, _ := windows.UTF16PtrFromString(dst)
	if err := windows.SetFileAttributes(name, windows.FILE_ATTRIBUTE_HIDDEN); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !Hidden(before) {
		t.Error("hidden isn't recognised")
	}
	created := func(fi os.FileInfo) syscall.Filetime { return fi.Sys().(*syscall.Win32FileAttributeData).CreationTime }
	real := replaceFileW
	defer func() { replaceFileW = real }()
	for _, way := range []func(d, s *uint16) error{real, func(d, s *uint16) error { return windows.ERROR_INVALID_FUNCTION }} {
		replaceFileW = way
		write(t, src, "new")
		if err := ReplaceFile(src, dst); err != nil {
			t.Fatal(err)
		}
		after, err := os.Stat(dst)
		if err != nil {
			t.Fatal(err)
		}
		holds(t, dst, "new")
		if created(after) != created(before) {
			t.Error("the creation time changed")
		}
	}
}

// Error 1177 of ReplaceFileW: the original is gone already. The new file is the only one left and must
// survive, whatever happens to its name.
func TestReplaceNeverLosesTheFile(t *testing.T) {
	r, m := replaceFileW, moveOver
	defer func() { replaceFileW, moveOver = r, m }()
	replaceFileW = func(d, _ *uint16) error {
		if err := windows.DeleteFile(d); err != nil {
			t.Error(err)
		}
		return windows.ERROR_UNABLE_TO_MOVE_REPLACEMENT_2
	}
	moveOver = func(s, d *uint16) error { return windows.ERROR_SHARING_VIOLATION }

	// in use for a moment only
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "tmp"), filepath.Join(dir, "a.mp3")
	write(t, src, "new")
	write(t, dst, "old")
	if err := ReplaceFile(src, dst); err != nil {
		t.Error(err)
	}
	holds(t, dst, "new")

	// for good
	write(t, src, "newer")
	name, _ := windows.UTF16PtrFromString(src)
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	err = ReplaceFile(src, dst)
	windows.CloseHandle(h) //nolint:errcheck
	var gone *GoneError
	if !errors.As(err, &gone) || gone.At != src {
		t.Fatalf("%v", err)
	}
	holds(t, src, "newer")
}

// Any other failure leaves the original and nothing else.
func TestReplaceInUse(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "tmp"), filepath.Join(dir, "a.mp3")
	write(t, src, "new")
	write(t, dst, "old")
	name, _ := windows.UTF16PtrFromString(dst)
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	err = ReplaceFile(src, dst)
	windows.CloseHandle(h) //nolint:errcheck
	if !InUse(err) {
		t.Errorf("%v", err)
	}
	holds(t, dst, "old")
	files(t, dir, 1)
}
