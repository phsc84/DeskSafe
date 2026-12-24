package audio

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/phsc84/desksafe/internal/audiotag"
	"github.com/phsc84/desksafe/internal/testutil/drive"
)

// TestDriveGoneWhileSaving: the original stays as it is when the drive goes away before it is replaced.
func TestDriveGoneWhileSaving(t *testing.T) {
	dir := t.TempDir()
	orig := mp3("Old")
	p := writeFile(t, dir, "a.mp3", orig)
	root, unplug := drive.Map(t, dir)
	change := setTitle("New")
	_, err := Apply(context.Background(), filepath.Join(root, "a.mp3"), func(ctx context.Context, src io.ReaderAt, f *audiotag.File) (audiotag.Plan, bool, error) {
		defer unplug()
		return change(ctx, src, f)
	}, false, nil)
	if err == nil {
		t.Error("no error")
	}
	if b, _ := os.ReadFile(p); !bytes.Equal(b, orig) {
		t.Error("the original has changed")
	}
	noTemp(t, p)
}

// TestListUnreadableFolder: a subfolder that can't be read is on the list with its reason, so that nobody
// takes its files for done (SF-5).
func TestListUnreadableFolder(t *testing.T) {
	defer func() { readDir = os.ReadDir }()
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "locked"), 0o755)
	writeFile(t, dir, "a.mp3", nil)
	denied := &os.PathError{Op: "open", Path: "locked", Err: os.ErrPermission}
	readDir = func(d string) ([]os.DirEntry, error) {
		if filepath.Base(d) == "locked" {
			return nil, denied
		}
		return os.ReadDir(d)
	}
	got, err := List(t.Context(), dir, MaxFiles)
	if err != nil || len(got) != 2 || got[0].Err != nil || got[1].Path != filepath.Join(dir, "locked") || got[1].Err != denied {
		t.Errorf("%+v %v", got, err)
	}
}
