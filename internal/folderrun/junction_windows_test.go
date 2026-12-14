//go:build windows

package folderrun

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/phsc84/desksafe/internal/recycle"
)

func junction(to, at string) error {
	return exec.Command("cmd", "/c", "mklink", "/J", at, to).Run()
}

func TestHiddenSkipped(t *testing.T) { // FR-2
	root := tree(t, map[string]string{"a.pdf": "", "hidden.pdf": "", "system.pdf": "", "hiddendir/b.pdf": ""})
	for n, a := range map[string]uint32{"hidden.pdf": windows.FILE_ATTRIBUTE_HIDDEN, "system.pdf": windows.FILE_ATTRIBUTE_SYSTEM, "hiddendir": windows.FILE_ATTRIBUTE_HIDDEN} {
		p, _ := windows.UTF16PtrFromString(filepath.Join(root, n))
		if err := windows.SetFileAttributes(p, a); err != nil {
			t.Fatal(err)
		}
	}
	f, err := Find(context.Background(), Options{Root: root, Subfolders: true}, fakePDFA(false), nil)
	if err != nil || len(f) != 1 {
		t.Errorf("%d files, %v", len(f), err)
	}
}

func created(t *testing.T, p string) time.Time {
	t.Helper()
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return time.Unix(0, fi.Sys().(*syscall.Win32FileAttributeData).CreationTime.Nanoseconds())
}

// TestRealDrives runs with the real Recycle Bin, locally and on this PC's
// administrative share, which is a network drive without one.
func TestRealDrives(t *testing.T) {
	b := recycle.New()
	defer b.Close()
	del := Originals{Recycle: b.Recycle, NoBin: recycle.NoBin}
	run := func(root string, permanently bool) (Row, string) {
		t.Helper()
		p := filepath.Join(root, "a.pdf")
		was := created(t, p)
		rows, _, err := Run(context.Background(), RunOptions{Options: Options{Root: root}, DeleteOriginals: true, DeletePermanently: permanently},
			fakePDFA(false), del, nil)
		if err != nil || len(rows) != 1 {
			t.Fatal(err, rows)
		}
		out := filepath.Join(root, rows[0].Output)
		if c := created(t, out); !c.Equal(was) { // FR-7a
			t.Errorf("%s created %v, want %v", out, c, was)
		}
		return rows[0], rows[0].Original
	}
	const content = "DeskSafe folder run test"
	if r, how := run(tree(t, map[string]string{"a.pdf": content}), true); how != Recycled {
		t.Errorf("local: %+v", r)
	}
	m, _ := filepath.Glob(filepath.Join(filepath.VolumeName(t.TempDir())+`\`, "$Recycle.Bin", "S-*", "$R*.pdf"))
	for _, p := range m { // take the test file out of the bin again
		if fi, err := os.Stat(p); err == nil && fi.Size() == int64(len(content)) {
			if b, _ := os.ReadFile(p); string(b) == content {
				os.Remove(p)
				os.Remove(filepath.Join(filepath.Dir(p), "$I"+strings.TrimPrefix(filepath.Base(p), "$R")))
			}
		}
	}
	local := tree(t, map[string]string{"a.pdf": ""})
	share := `\\localhost\` + local[:1] + `$` + local[2:]
	if _, err := os.Stat(share); errors.Is(err, os.ErrNotExist) || err != nil {
		t.Skip("no administrative share")
	}
	if r, how := run(share, false); how != Kept || r.Reason != "no Recycle Bin, not confirmed" {
		t.Errorf("share, not confirmed: %+v", r)
	}
	os.Remove(filepath.Join(local, "a-pdfa.pdf"))
	if r, how := run(share, true); how != Deleted || r.Output != "a.pdf" {
		t.Errorf("share, confirmed: %+v", r)
	}
}
