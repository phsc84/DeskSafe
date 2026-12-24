package rename

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/phsc84/desksafe/internal/fsutil"
	"github.com/phsc84/desksafe/internal/testutil/drive"
)

// stopAfter lets n renames happen, then calls stop before the next one.
func stopAfter(t *testing.T, n int, stop func()) {
	t.Cleanup(func() { renameFile = fsutil.RenameNoReplace })
	renameFile = func(from, to string) error {
		if n == 0 {
			stop()
		}
		n--
		return fsutil.RenameNoReplace(from, to)
	}
}

// TestStopWhileRenaming: wherever a crash stops a run, every item is there with its content, under its old
// name, its new one, or one that still tells which item it is (RN-9).
func TestStopWhileRenaming(t *testing.T) {
	pairs := []string{"a.txt", "b.txt", "b.txt", "c.txt", "c.txt", "a.txt", "d.txt", "e.txt"}
	stopped := errors.New("stopped")
	const renames = 7 // three are set aside first
	for n := range renames {
		dir := tree(t, "a.txt", "b.txt", "c.txt", "d.txt")
		stopAfter(t, n, func() { panic(stopped) })
		func() {
			defer func() {
				if r := recover(); r != stopped {
					t.Errorf("after %d renames: %v", n, r)
				}
			}()
			Execute(ops(dir, pairs...))
		}()
		found := names(t, dir)
		if len(found) != 4 {
			t.Errorf("after %d renames: %q", n, found)
		}
		for i := 0; i < len(pairs); i += 2 {
			from, to := pairs[i], pairs[i+1]
			ok := func(name string) bool {
				return name == from || name == to || strings.HasPrefix(name, strings.TrimSuffix(from, ".txt")+" (renaming")
			}
			if !slices.ContainsFunc(found, func(f string) bool {
				name, content, _ := strings.Cut(f, "=")
				return content == from && ok(name)
			}) {
				t.Errorf("after %d renames %s can't be recognised: %q", n, from, found)
			}
		}
	}
}

// TestDriveGoneWhileRenaming: the items that weren't renamed yet stay as they are, and the user reads that
// the folder can't be reached, not that the items no longer exist (SF-5).
func TestDriveGoneWhileRenaming(t *testing.T) {
	dir := tree(t, "a.txt", "b.txt", "c.txt")
	root, unplug := drive.Map(t, dir)
	stopAfter(t, 1, unplug)
	o := ops(root, "a.txt", "x.txt", "b.txt", "y.txt", "c.txt", "z.txt")
	now, errs := Execute(o)
	if !slices.Equal(now, []string{"x.txt", "b.txt", "c.txt"}) {
		t.Errorf("names %q", now)
	}
	const want = "The folder can't be reached."
	if errs[0] != nil || errs[1] == nil || errs[1].Error() != want || errs[2] == nil || errs[2].Error() != want {
		t.Errorf("errors %q", errs)
	}
	if got := names(t, dir); !slices.Equal(got, []string{"b.txt=b.txt", "c.txt=c.txt", "x.txt=a.txt"}) {
		t.Errorf("files %q", got)
	}
	if err := Check(o)[1]; err == nil || err.Error() != want {
		t.Errorf("check: %v", err)
	}
	os.Remove(filepath.Join(dir, "b.txt"))
	if err := Check(ops(dir, "b.txt", "y.txt"))[0]; err == nil || err.Error() != "The item no longer exists." {
		t.Errorf("a file that is gone: %v", err)
	}
}
