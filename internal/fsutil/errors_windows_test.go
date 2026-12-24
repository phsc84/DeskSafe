package fsutil

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestSystemReasons(t *testing.T) { // UI-5c
	for no, want := range map[windows.Errno]string{
		windows.ERROR_PATH_NOT_FOUND:       "the folder can't be found",
		windows.ERROR_INVALID_DRIVE:        "the folder can't be found",
		windows.ERROR_NOT_READY:            "the drive or network folder can't be reached",
		windows.ERROR_WRITE_PROTECT:        "the drive is write-protected",
		windows.ERROR_CRC:                  "the drive reports an error",
		windows.ERROR_IO_DEVICE:            "the drive reports an error",
		windows.ERROR_FILENAME_EXCED_RANGE: "the name or path is too long",
		windows.ERROR_HANDLE_DISK_FULL:     "the disk is full",
		windows.ERROR_LOCK_VIOLATION:       "the file is in use by another program",
	} {
		if got := Reason(&fs.PathError{Op: "write", Path: "x", Err: no}); got != want {
			t.Errorf("%v: %q, want %q", no, got, want)
		}
	}
}

// TestImpossibleNames: a name with a NUL is an error of every function, and nothing changes.
func TestImpossibleNames(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "b\x00")
	for name, err := range map[string]error{
		"rename to": RenameNoReplace(p, bad), "rename from": RenameNoReplace(bad, p), "replace": replace(p, bad), "replace with": replace(bad, p),
		"times": CopyTimes(fi, bad), "times of a missing file": CopyTimes(fi, filepath.Join(dir, "missing")),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if b, err := os.ReadFile(p); err != nil || string(b) != "x" {
		t.Errorf("%q, %v", b, err)
	}
}

// TestPlaceErrors: when the finished file can't get its name, the temporary one goes (IM-11).
func TestPlaceErrors(t *testing.T) {
	dir := t.TempDir()
	if _, err := (&Names{}).Place(filepath.Join(dir, "missing.tmp"), dir, "a.jpg"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("without a file: %v", err)
	}
	if _, err := place(t, &Names{}, dir, strings.Repeat("a", 300)); err == nil {
		t.Error("a name that is too long")
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}
