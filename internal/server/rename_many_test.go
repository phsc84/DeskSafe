package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// RN-1: 20,000 items can be added, so they can be renamed, too.
func TestRenameManyItems(t *testing.T) {
	f := newFixture(t)
	dir := filepath.Join(f.dir, "many")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	type item struct {
		Handle string `json:"handle"`
		Name   string `json:"name"`
	}
	items := make([]item, 20000)
	for i := range items {
		h := f.s.register(&file{path: filepath.Join(dir, fmt.Sprintf("%05d.jpg", i)), renamable: true})
		items[i] = item{h.Handle, fmt.Sprintf("Holiday in the mountains %05d.jpg", i)}
	}
	// The files don't exist: the checks refuse them, but the request is read.
	if w := f.do("POST", "/api/rename", map[string]any{"items": items}); w.Code != http.StatusConflict {
		t.Errorf("%d %.80s", w.Code, w.Body)
	}
}
