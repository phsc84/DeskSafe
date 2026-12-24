package folderrun

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/phsc84/desksafe/internal/fsutil"
	"github.com/phsc84/desksafe/internal/pdfa"
)

// TestOriginalIsHeld: an original that is to be deleted can't be changed after it was read, not even by a program
// that keeps its size and date; one that a program has open for writing stays (FR-9, SF-18).
func TestOriginalIsHeld(t *testing.T) {
	root := tree(t, map[string]string{"a.pdf": ""})
	in := filepath.Join(root, "a.pdf")
	tool := fakePDFA(false)
	conv := tool.Converter
	open := true
	tool.Converter = func(ctx context.Context, path, out, w string) (*pdfa.Result, error) {
		if !open {
			if err := os.WriteFile(in, []byte("newer"), 0o600); !fsutil.InUse(err) {
				t.Errorf("another program could write: %v", err)
			}
		}
		return conv(ctx, path, out, w)
	}
	o := RunOptions{Options: Options{Root: root}, DeleteOriginals: true}
	w, err := os.OpenFile(in, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	rows, _, err := Run(t.Context(), o, tool, (&bin{}).originals(), nil)
	w.Close()
	open = false
	if err != nil || rows[0].Outcome != Converted || rows[0].Original != Kept || !strings.Contains(rows[0].Reason, "in use") {
		t.Errorf("open for writing: %+v, %v", rows, err)
	}
	if err := os.Remove(filepath.Join(root, rows[0].Output)); err != nil {
		t.Fatal(err)
	}
	if rows, _, err = Run(t.Context(), o, tool, (&bin{}).originals(), nil); err != nil || rows[0].Original != Recycled {
		t.Errorf("%+v, %v", rows, err)
	}
}
