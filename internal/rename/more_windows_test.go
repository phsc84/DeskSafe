package rename

import (
	"io/fs"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/phsc84/desksafe/internal/fsutil"
)

// TestSwapFails: when an item can't even be set aside, it and the one that wants its name stay.
func TestSwapFails(t *testing.T) {
	dir := tree(t, "a.txt", "b.txt")
	defer windows.CloseHandle(lock(t, filepath.Join(dir, "b.txt"))) //nolint:errcheck // a test
	now, errs := Execute(ops(dir, "a.txt", "b.txt", "b.txt", "a.txt"))
	if errs[0] == nil || errs[1] == nil || !slices.Equal(now, []string{"a.txt", "b.txt"}) {
		t.Errorf("%q %v", now, errs)
	}
	if got := names(t, dir); !slices.Equal(got, []string{"a.txt=a.txt", "b.txt=b.txt"}) {
		t.Errorf("%q", got)
	}
}

func TestSetAsideGivesUp(t *testing.T) {
	defer func() { renameFile = fsutil.RenameNoReplace }()
	tries := 0
	renameFile = func(string, string) error { tries++; return fs.ErrExist }
	pause := patience(0)
	if _, err := pause.setAside(filepath.Join(t.TempDir(), "a"), nil); err != fs.ErrExist || tries != 1000 {
		t.Errorf("%v after %d tries", err, tries)
	}
	if _, err := Stat(filepath.Join(t.TempDir(), "gone")); err == nil {
		t.Error("an item that isn't there")
	}
	for _, name := range []string{".", ".."} {
		if ValidName(name) == nil {
			t.Errorf("%q is allowed", name)
		}
	}
}
