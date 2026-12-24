package folderrun

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/phsc84/desksafe/internal/fsutil"
	"github.com/phsc84/desksafe/internal/pdfa"
)

// TestOriginalGoesLast: whenever a crash or power cut stops a run, the original or a complete output is
// there under a name that no later run deletes. So the output has its name, and that is on the drive, before
// the original goes (FR-11, SF-1).
func TestOriginalGoesLast(t *testing.T) {
	defer func() { flush = fsutil.Sync }()
	root := tree(t, map[string]string{"a.pdf": ""})
	out := filepath.Join(root, "a-pdfa.pdf")
	var flushed []string
	flush = func(p string) error {
		flushed = append(flushed, filepath.Base(p))
		return fsutil.Sync(p)
	}
	b := &bin{}
	del := b.originals()
	recycle := del.Recycle
	del.Recycle = func(p string) error {
		if n := len(flushed); n == 0 || flushed[n-1] != "a-pdfa.pdf" {
			t.Errorf("deleted after %q were flushed", flushed)
		}
		if c, err := os.ReadFile(out); err != nil || string(c) != "PDFA a.pdf" {
			t.Errorf("the output holds %q, %v", c, err)
		}
		return recycle(p)
	}
	o := RunOptions{Options: Options{Root: root}, DeleteOriginals: true}
	if rows, _, err := Run(context.Background(), o, fakePDFA(false), del, nil); err != nil || rows[0].Original != Recycled {
		t.Errorf("%+v %v", rows, err)
	}

	// An output whose name may not survive a power cut keeps the original.
	root = tree(t, map[string]string{"a.pdf": ""})
	o.Root = root
	flush = func(p string) error {
		if filepath.Base(p) == "a-pdfa.pdf" {
			return errors.New("no")
		}
		return nil
	}
	rows, _, _ := Run(context.Background(), o, fakePDFA(false), (&bin{}).originals(), nil)
	eq(t, "not flushed", []string{rows[0].Original, rows[0].Reason}, []string{Kept, "the output couldn't be written to the drive for certain"})
	eq(t, "files", list(t, root), []string{"a-pdfa.pdf", "a.pdf"})
}

// TestDiskFull: a full drive ends the run; every original that has no complete output stays, and nothing
// half written is left (FR-20).
func TestDiskFull(t *testing.T) {
	root := tree(t, map[string]string{"a.pdf": "", "b.pdf": "", "c.pdf": ""})
	tool := fakePDFA(false)
	convert := tool.Converter
	tool.Converter = func(ctx context.Context, in, out, w string) (*pdfa.Result, error) {
		if filepath.Base(in) == "a.pdf" {
			return convert(ctx, in, out, w)
		}
		os.WriteFile(out, []byte("half"), 0o600)
		return nil, &os.PathError{Op: "write", Path: out, Err: windows.ERROR_DISK_FULL}
	}
	o := RunOptions{Options: Options{Root: root}, DeleteOriginals: true}
	rows, p, err := Run(context.Background(), o, tool, (&bin{}).originals(), nil)
	if err == nil || err.Error() != "The output drive is full." {
		t.Errorf("%v", err)
	}
	if r := rowsByPath(rows)["b.pdf"]; r.Outcome != "" && r.Reason != "the disk is full" {
		t.Errorf("%+v", r)
	}
	if p.Failed == 0 {
		t.Errorf("%+v", p)
	}
	got := list(t, root)
	for _, f := range got {
		if f != "a.pdf" && f != "b.pdf" && f != "c.pdf" && f != "a-pdfa.pdf" {
			t.Errorf("left: %q", got)
		}
	}
	for _, f := range []string{"b.pdf", "c.pdf"} {
		if c, _ := os.ReadFile(filepath.Join(root, f)); string(c) != f {
			t.Errorf("%s holds %q", f, c)
		}
	}
}
