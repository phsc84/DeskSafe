package fsutil

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/phsc84/desksafe/internal/testutil/drive"
)

// TestDriveGoneWhileWriting: a drive that goes away while a file is written is an error, and the file that
// would have been replaced stays as it is.
func TestDriveGoneWhileWriting(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.pdf"), "old")
	root, unplug := drive.Map(t, dir)
	err := WriteAtomic(filepath.Join(root, "a.pdf"), func(tmp string) error {
		write(t, tmp, "new")
		unplug()
		return nil
	})
	if err == nil {
		t.Error("no error")
	}
	holds(t, filepath.Join(dir, "a.pdf"), "old")
}

// TestReplaceDriveGone: when the drive goes away while a file is replaced, nobody knows what is on it: the
// error is that of the drive, and the new file isn't deleted should it be the only one (SF-5).
func TestReplaceDriveGone(t *testing.T) {
	r := replaceFileW
	defer func() { replaceFileW = r }()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.mp3"), "old")
	write(t, filepath.Join(dir, "tmp"), "new")
	root, unplug := drive.Map(t, dir)
	replaceFileW = func(_, _ *uint16) error { unplug(); return windows.ERROR_UNABLE_TO_MOVE_REPLACEMENT_2 }
	err := ReplaceFile(filepath.Join(root, "tmp"), filepath.Join(root, "a.mp3"))
	var gone *GoneError
	if err == nil || errors.As(err, &gone) {
		t.Errorf("%v", err)
	}
	if got := Reason(err); got != "the folder can't be found" {
		t.Errorf("reason %q", got)
	}
	holds(t, filepath.Join(dir, "a.mp3"), "old")
	holds(t, filepath.Join(dir, "tmp"), "new")
}

// TestPlaceNotFlushed: content that isn't on the drive for certain doesn't get the name of a finished file (SF-13).
func TestPlaceNotFlushed(t *testing.T) {
	defer func() { flush = Sync }()
	dir := t.TempDir()
	tmp := filepath.Join(dir, "x.tmp")
	write(t, tmp, "new")
	failed := errors.New("no")
	flush = func(p string) error { holds(t, p, "new"); return failed }
	if got, err := (&Names{}).Place(tmp, dir, "a.pdf"); got != "" || err != failed {
		t.Errorf("%q, %v", got, err)
	}
	files(t, dir, 0)
}

// TestNotFlushed: content that isn't on the drive for certain doesn't replace a file (SF-1).
func TestNotFlushed(t *testing.T) {
	defer func() { flush = Sync }()
	dir := t.TempDir()
	dst := filepath.Join(dir, "a.pdf")
	write(t, dst, "old")
	failed := errors.New("no")
	flush = func(p string) error { holds(t, p, "new"); return failed }
	if err := WriteAtomic(dst, func(tmp string) error { write(t, tmp, "new"); return nil }); err != failed {
		t.Errorf("%v", err)
	}
	holds(t, dst, "old")
	files(t, dir, 1)
	if err := Sync(dst); err != nil {
		t.Error(err)
	}
	if err := Sync(filepath.Join(dir, "gone")); !os.IsNotExist(err) {
		t.Errorf("%v", err)
	}
}
