package folderrun

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func cloud(t *testing.T) {
	t.Helper()
	a, b, c := inCloud, remove, flush
	t.Cleanup(func() { inCloud, remove, flush = a, b, c })
	inCloud = func(string) bool { return true }
}

// In a cloud folder, an original is copied and then deleted, as iCloud undoes a rename (SF-125): the moved file is
// another one, with the same content and time.
func TestMoveCloud(t *testing.T) {
	cloud(t)
	base := tree(t, map[string]string{"in/a.pdf": "", "in/x/y/b.pdf": "", "in/z/form.pdf": "FORM", "in-originals/a.pdf": "from an earlier run"})
	was, err := os.Stat(filepath.Join(base, "in", "x", "y", "b.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	o := RunOptions{Options: Options{Root: filepath.Join(base, "in"), Subfolders: true}, MoveOriginals: true}
	if _, p, err := Run(t.Context(), o, fakePDFA(false), Originals{}, nil); err != nil || p.Moved != 2 || p.Kept != 1 {
		t.Errorf("%+v %v", p, err)
	}
	eq(t, "files", list(t, base), []string{"in-originals/a (1).pdf", "in-originals/a.pdf", "in-originals/x/y/b.pdf", "in/a.pdf", "in/x/y/b.pdf", "in/z/form-pdfa.pdf", "in/z/form.pdf"})
	eq(t, "earlier", content(t, filepath.Join(base, "in-originals", "a.pdf")), "from an earlier run")
	eq(t, "content", content(t, filepath.Join(base, "in-originals", "x", "y", "b.pdf")), "in/x/y/b.pdf")
	is, err := os.Stat(filepath.Join(base, "in-originals", "x", "y", "b.pdf"))
	if err != nil || os.SameFile(was, is) || !is.ModTime().Equal(old) {
		t.Error("renamed, or another time", is, err)
	}
}

// Whatever goes wrong, the original stays and no copy is left.
func TestMoveCloudFails(t *testing.T) {
	in := filepath.Join("in-originals", "a.pdf")
	for name, spoil := range map[string]func(){
		"not deleted": func() { remove = func(string) error { return errors.New("no") } },
		"not flushed": func() {
			real := flush
			flush = func(p string) error {
				if strings.HasSuffix(p, in) {
					return errors.New("no")
				}
				return real(p)
			}
		},
		"changed copy": func() {
			real := flush
			flush = func(p string) error {
				if strings.HasSuffix(p, in) {
					return os.WriteFile(p, []byte("in/b.pdf"), 0o600)
				}
				return real(p)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			cloud(t)
			spoil()
			base := tree(t, map[string]string{"in/a.pdf": ""})
			rows, p, err := Run(t.Context(), RunOptions{Options: Options{Root: filepath.Join(base, "in")}, MoveOriginals: true}, fakePDFA(false), Originals{}, nil)
			if err != nil || p.Kept != 1 || !strings.HasPrefix(rows[0].Reason, "couldn't be moved: ") {
				t.Errorf("%+v %+v %v", rows, p, err)
			}
			eq(t, "files", list(t, base), []string{"in/a-pdfa.pdf", "in/a.pdf"})
			eq(t, "original", content(t, filepath.Join(base, "in", "a.pdf")), "in/a.pdf")
		})
	}
}

// An error after the original is gone, as a network can report one, leaves the copy.
func TestMoveCloudGone(t *testing.T) {
	cloud(t)
	remove = func(p string) error { os.Remove(p); return errors.New("connection lost") }
	base := tree(t, map[string]string{"in/a.pdf": ""})
	if _, _, err := Run(t.Context(), RunOptions{Options: Options{Root: filepath.Join(base, "in")}, MoveOriginals: true}, fakePDFA(false), Originals{}, nil); err != nil {
		t.Error(err)
	}
	eq(t, "files", list(t, base), []string{"in-originals/a.pdf", "in/a-pdfa.pdf"})
}
