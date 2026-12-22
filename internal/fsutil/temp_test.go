package fsutil

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSweepTemp(t *testing.T) { // WN-4
	dir := t.TempDir()
	old := time.Now().Add(-25 * time.Hour)
	make := func(name string, stale bool) {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if stale {
			os.Chtimes(p, old, old)
		}
	}
	gone := []string{".desksafe-123456.tmp", ".song.mp3.desksafe-tmp"}
	stay := []string{".desksafe-notes.tmp", "desksafe-1.tmp", ".desksafe-1.tmp.bak", ".desksafe-.tmp", "song.mp3.desksafe-tmp", ".desksafe-tmp", "song.mp3",
		".lost.mp3.desksafe-tmp"} // its file is gone: perhaps the only copy
	for _, n := range append(gone, stay...) {
		make(n, true)
	}
	make(".desksafe-99.tmp", false) // another instance is writing it
	f, err := CreateTemp(dir)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	for _, n := range gone {
		if _, err := os.Stat(filepath.Join(dir, n)); err == nil {
			t.Errorf("%s is still there", n)
		}
	}
	for _, n := range append(stay, ".desksafe-99.tmp", filepath.Base(f.Name())) {
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			t.Errorf("%s: %v", n, err)
		}
	}
	make(gone[0], true)
	SweepTemp(dir) // only once per folder
	if _, err := os.Stat(filepath.Join(dir, gone[0])); err != nil {
		t.Error("looked through again")
	}
}
