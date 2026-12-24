package fsutil

import (
	"os"
	"path/filepath"
	"testing"
)

// TestOpenHeld: nobody can change the file until it is closed, and one that is open for writing can't be held (SF-18).
func TestOpenHeld(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(path, []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}
	held, err := OpenHeld(path)
	if err != nil {
		t.Fatal(err)
	}
	for name, f := range map[string]func() error{
		"write":  func() error { return os.WriteFile(path, []byte("changed"), 0o600) },
		"rename": func() error { return os.Rename(path, path+"2") },
		"delete": func() error { return os.Remove(path) },
	} {
		if err := f(); !InUse(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "content" {
		t.Errorf("others can't read it: %q, %v", b, err)
	}
	held.Close()
	w, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("after closing: %v", err)
	}
	if f, err := OpenHeld(path); !InUse(err) {
		t.Errorf("open for writing: %v", err)
		f.Close()
	}
	w.Close()
	if _, err := OpenHeld(path + "\x00"); err == nil {
		t.Error("a path with NUL was opened")
	}
}
