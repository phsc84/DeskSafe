package fsutil

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// TestReasonWindows: real failures of the ways outputs are written (UI-5c).
func TestReasonWindows(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.pdf")
	if err := os.WriteFile(out, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	fill := func(tmp string) error { return os.WriteFile(tmp, []byte("new"), 0o600) }
	h, err := windows.CreateFile(windows.StringToUTF16Ptr(out), windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	open := WriteAtomic(out, fill)
	windows.CloseHandle(h) //nolint:errcheck // a test
	for _, c := range []struct {
		err  error
		want string
	}{
		{open, "open in another program"},
		{WriteAtomic(filepath.Join(dir, "gone", "out.pdf"), fill), "the folder can't be found"},
		{WriteAtomic(filepath.Join(dir, strings.Repeat("x", 300)), fill), ""},
		{&fs.PathError{Op: "open", Path: "x", Err: windows.ERROR_SHARING_VIOLATION}, "the file is in use by another program"},
		{&fs.PathError{Op: "write", Path: "x", Err: windows.ERROR_DISK_FULL}, "the disk is full"},
		{&fs.PathError{Op: "read", Path: "x", Err: windows.ERROR_NETNAME_DELETED}, "can't be reached"},
		{&fs.PathError{Op: "open", Path: "x", Err: windows.ERROR_BAD_NETPATH}, "can't be reached"},
	} {
		if c.err == nil {
			t.Fatalf("no error for %q", c.want)
		}
		if got := Reason(c.err); !strings.Contains(got, c.want) || strings.Contains(got, dir) || strings.Contains(got, ".tmp") {
			t.Errorf("%v: %q, want %q", c.err, got, c.want)
		}
	}
}
