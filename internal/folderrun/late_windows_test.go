package folderrun

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/phsc84/desksafe/internal/fsutil"
)

// A cloud service holds new files while it uploads them: they get their names when it is done (SF-130).
func TestNameLate(t *testing.T) {
	was, wasPatience := rename, patience
	t.Cleanup(func() { rename, patience = was, wasPatience })
	patience = 500 * time.Millisecond
	start := func(t *testing.T, ctx context.Context) (map[string]Row, []string, error) {
		t.Helper()
		base := tree(t, map[string]string{"in/a.pdf": "", "in/b.pdf": ""})
		o := RunOptions{Options: Options{Root: filepath.Join(base, "in")}, MoveOriginals: true}
		rows, p, err := Run(ctx, o, fakePDFA(false), Originals{}, nil)
		if p.Moved != 2 {
			t.Errorf("%+v", p)
		}
		return rowsByPath(rows), list(t, base), err
	}

	tries := 0
	rename = func(from, to string) error {
		if tries++; tries < 5 && strings.HasSuffix(to, "a.pdf") {
			return windows.ERROR_SHARING_VIOLATION
		}
		return fsutil.RenameNoReplace(from, to)
	}
	r, files, err := start(t, t.Context())
	if err != nil || r["a.pdf"].Output != "a.pdf" || len(r["a.pdf"].Warnings) != 0 {
		t.Errorf("%+v %v", r["a.pdf"], err)
	}
	eq(t, "files", files, []string{"in-originals/a.pdf", "in-originals/b.pdf", "in/a.pdf", "in/b.pdf"})

	ctx, cancel := context.WithCancel(t.Context())
	for name, c := range map[string]struct {
		ctx  context.Context
		fail func() error
		want string
	}{
		"always in use": {t.Context(), func() error { return windows.ERROR_SHARING_VIOLATION }, "still called a-pdfa.pdf"},
		"another error": {t.Context(), func() error { return errors.New("no") }, "still called a-pdfa.pdf: no"},
		"cancel": {ctx, func() error {
			if tries++; tries > 1 { // all files are done
				cancel()
			}
			return windows.ERROR_SHARING_VIOLATION
		}, "still called a-pdfa.pdf"},
	} {
		t.Run(name, func(t *testing.T) {
			if patience = 500 * time.Millisecond; name == "cancel" {
				patience = time.Hour
			}
			tries = 0
			rename = func(from, to string) error {
				if strings.HasSuffix(to, "a.pdf") {
					return c.fail()
				}
				return fsutil.RenameNoReplace(from, to)
			}
			r, files, _ := start(t, c.ctx)
			if w := r["a.pdf"].Warnings; len(w) != 1 || !strings.Contains(w[0], c.want) || r["a.pdf"].Output != "a-pdfa.pdf" {
				t.Errorf("%+v", r["a.pdf"])
			}
			eq(t, "files", files, []string{"in-originals/a.pdf", "in-originals/b.pdf", "in/a-pdfa.pdf", "in/b.pdf"})
		})
	}
}
