package rename

import (
	"os"
	"path/filepath"
	"slices"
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
	if _, errs := Execute(ops[:1]); errs[0] != nil {
		t.Errorf("a file that is in use for a moment: %v", errs[0])
	}
	for _, op := range ops[1:] {
		defer windows.CloseHandle(lock(t, op.From)) //nolint:errcheck // a test
	}
	began := time.Now()
	_, errs := Execute(ops[1:])
	if errs[0] == nil || errs[1] == nil || errs[0].Error() != "In use." {
		t.Errorf("files in use: %v", errs)
	}
	if took := time.Since(began); took > 3*time.Second {
		t.Errorf("waited %v for two files", took)
	}
}

// TestStranded: an item that gets neither its new name nor its old one back is reported under the name it
// has now, which still tells which item it is (RN-9).
func TestStranded(t *testing.T) {
	dir := tree(t, "a.txt", "b.txt", "c.txt")
	// c.txt is there, so b.txt can't become it. It was set aside, as a.txt wants its name; the order lets
	// a.txt have that before b.txt fails.
	now, errs := Execute(ops(dir, "a.txt", "b.txt", "b.txt", "c.txt"))
	if errs[0] != nil || errs[1] == nil || now[0] != "b.txt" || now[1] != "b (renaming).txt" {
		t.Errorf("%q %v", now, errs)
	}
	if got, want := names(t, dir), []string{"b (renaming).txt=b.txt", "b.txt=a.txt", "c.txt=c.txt"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
