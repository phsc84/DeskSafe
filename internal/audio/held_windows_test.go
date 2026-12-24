package audio

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"testing"

	"github.com/phsc84/desksafe/internal/audiotag"
	"github.com/phsc84/desksafe/internal/fsutil"
)

// TestApplyHoldsTheFile: while a file is processed, no other program can save it, not even one that keeps size
// and date, which nothing would show afterwards (AU-6, SF-18).
func TestApplyHoldsTheFile(t *testing.T) {
	path := writeFile(t, t.TempDir(), "a.mp3", mp3("Old"))
	change := func(ctx context.Context, src io.ReaderAt, f *audiotag.File) (audiotag.Plan, bool, error) {
		if err := os.WriteFile(path, mp3("Own"), 0o644); !fsutil.InUse(err) {
			t.Errorf("another program could write: %v", err)
		}
		return setTitle("New")(ctx, src, f)
	}
	if _, err := Apply(t.Context(), path, change, true, nil); err != nil {
		t.Fatal(err)
	}
	// One that is open for writing isn't touched.
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	w, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if _, err := Apply(t.Context(), path, setTitle("Newer"), true, nil); !errors.Is(err, ErrInUse) {
		t.Errorf("open for writing: %v", err)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Error("the file was changed")
	}
}
