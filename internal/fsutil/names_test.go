package fsutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func place(t *testing.T, n *Names, dir, name string) (string, error) {
	t.Helper()
	tmp := filepath.Join(dir, "x.tmp")
	if err := os.WriteFile(tmp, []byte("x"), 0o600); err != nil {
		t.Error(err)
	}
	return n.Place(tmp, dir, name)
}

func TestPlaceNumbersNames(t *testing.T) { // IM-11
	dir := t.TempDir()
	var n Names
	for _, want := range []string{"a.jpg", "a (1).jpg", "a (2).jpg"} {
		got, err := place(t, &n, dir, "a.jpg")
		if err != nil || filepath.Base(got) != want {
			t.Errorf("%s, %v, want %s", got, err, want)
		}
	}
}

// A name that can't exist is an error; the search for a free number must not
// go on for ever (it held up the job, and with it the end of the program).
func TestPlaceImpossibleName(t *testing.T) {
	dir := t.TempDir()
	done := make(chan error, 1)
	go func() {
		_, err := place(t, &Names{}, dir, strings.Repeat("a", 250)+"-compressed.jpg")
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Error("no error")
		}
		if _, err := os.Stat(filepath.Join(dir, "x.tmp")); err == nil {
			t.Error("the temporary file is still there")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("still searching")
	}
}

func TestSameFile(t *testing.T) { // API-3
	dir := t.TempDir()
	a, b, link := filepath.Join(dir, "a.pdf"), filepath.Join(dir, "b.pdf"), filepath.Join(dir, "c.pdf")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if !SameFile(a, filepath.Join(dir, "x", "..", "A.pdf")) || SameFile(a, b) || SameFile(a, filepath.Join(dir, "new.pdf")) {
		t.Error("compared by path")
	}
	if err := os.Link(a, link); err != nil {
		t.Skip(err)
	}
	if !SameFile(a, link) {
		t.Error("another way to the same file isn't recognised")
	}
}
