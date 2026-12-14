//go:build windows

package recycle

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func file(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("DeskSafe recycle test "+name), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func gone(p string) bool { _, err := os.Lstat(p); return errors.Is(err, os.ErrNotExist) }

// share is dir as seen through this PC's administrative share: a network
// drive without a Recycle Bin, without needing another computer.
func share(t *testing.T, dir string) string {
	t.Helper()
	if len(dir) < 3 || dir[1] != ':' {
		t.Skip("no drive letter")
	}
	p := `\\localhost\` + dir[:1] + `$` + dir[2:]
	if _, err := os.Stat(p); err != nil {
		t.Skipf("no administrative share: %v", err)
	}
	return p
}

// inBin looks for a file's content in the bins of the drive.
func inBin(t *testing.T, drive, content string) bool {
	t.Helper()
	m, _ := filepath.Glob(filepath.Join(drive+`\`, "$Recycle.Bin", "S-*", "$R*"))
	for _, p := range m {
		if fi, err := os.Stat(p); err != nil || fi.Size() != int64(len(content)) {
			continue
		}
		if b, _ := os.ReadFile(p); string(b) == content {
			os.Remove(p) // tidy up after the test
			os.Remove(filepath.Join(filepath.Dir(p), "$I"+strings.TrimPrefix(filepath.Base(p), "$R")))
			return true
		}
	}
	return false
}

func TestRecycle(t *testing.T) { // FR-10
	dir := t.TempDir()
	name := filepath.Base(filepath.Dir(dir)) + " ünïcode.txt"
	p := file(t, dir, name)
	b := New()
	defer b.Close()
	if err := b.Recycle(p); err != nil {
		t.Fatal(err)
	}
	if !gone(p) {
		t.Fatal("the file is still there")
	}
	if !inBin(t, filepath.VolumeName(dir), "DeskSafe recycle test "+name) {
		t.Fatal("the file isn't in the Recycle Bin: it was deleted permanently")
	}
	if err := b.Recycle(filepath.Join(dir, "missing.txt")); err == nil {
		t.Error("recycling a missing file worked")
	}
}

func TestRecycleConcurrent(t *testing.T) {
	dir := t.TempDir()
	b := New()
	defer b.Close()
	var wg sync.WaitGroup
	for _, n := range []string{"c1.txt", "c2.txt", "c3.txt", "c4.txt"} {
		p := file(t, dir, n)
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := b.Recycle(p); err != nil || !gone(p) {
				t.Errorf("%s: %v", n, err)
			}
		}()
	}
	wg.Wait()
	for _, n := range []string{"c1.txt", "c2.txt", "c3.txt", "c4.txt"} {
		inBin(t, filepath.VolumeName(dir), "DeskSafe recycle test "+n)
	}
}

// TestNeverPermanent: where there is no bin, the file stays.
func TestNeverPermanent(t *testing.T) {
	p := file(t, share(t, t.TempDir()), "keep.txt")
	b := New()
	defer b.Close()
	if err := b.Recycle(p); !errors.Is(err, ErrNotRecycled) {
		t.Errorf("err = %v, want ErrNotRecycled", err)
	}
	if gone(p) {
		t.Fatal("the file was deleted permanently")
	}
}

// TestLocked: a file in use stays.
func TestLocked(t *testing.T) {
	p := file(t, t.TempDir(), "open.txt")
	f, err := os.Open(p) // Go opens without FILE_SHARE_DELETE
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b := New()
	defer b.Close()
	if err := b.Recycle(p); err == nil || gone(p) {
		t.Errorf("err = %v, gone = %v", err, gone(p))
	}
}

func TestNoBin(t *testing.T) {
	dir := t.TempDir()
	if d, none := NoBin(dir); none {
		t.Errorf("local folder counts as without a bin (%s)", d)
	}
	s := share(t, dir)
	if d, none := NoBin(s); !none || !strings.HasPrefix(strings.ToLower(d), `\\localhost\`) {
		t.Errorf("share: %q, %v", d, none)
	}
	if _, none := NoBin(filepath.Join(dir, "missing")); none {
		t.Error("a missing folder counts as without a bin")
	}
}

func TestKeepAwake(t *testing.T) {
	release := KeepAwake()
	release()
	release() // twice is harmless
}
