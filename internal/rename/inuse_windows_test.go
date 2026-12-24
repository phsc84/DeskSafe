package rename

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// lock opens a file as a program does that lets nobody rename it.
func lock(t *testing.T, path string) windows.Handle {
	t.Helper()
	h, err := windows.CreateFile(windows.StringToUTF16Ptr(path), windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestInUse(t *testing.T) { // RN-9
	dir := t.TempDir()
	var ops []Op
	for _, name := range []string{"a", "b", "c"} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		ops = append(ops, Op{From: p, To: p + "2"})
	}
	short := lock(t, ops[0].From)
	time.AfterFunc(100*time.Millisecond, func() { windows.CloseHandle(short) }) //nolint:errcheck // a test
	if errs := Execute(ops[:1]); errs[0] != nil {
		t.Errorf("a file that is in use for a moment: %v", errs[0])
	}
	for _, op := range ops[1:] {
		defer windows.CloseHandle(lock(t, op.From)) //nolint:errcheck // a test
	}
	began := time.Now()
	errs := Execute(ops[1:])
	if errs[0] == nil || errs[1] == nil {
		t.Errorf("files in use: %v", errs)
	}
	if took := time.Since(began); took > 3*time.Second {
		t.Errorf("waited %v for two files", took)
	}
}
