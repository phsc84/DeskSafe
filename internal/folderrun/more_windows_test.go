package folderrun

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/phsc84/desksafe/internal/fsutil"
)

// TestProgress: which file is worked on, how many are done, and nothing of that at the end (FR-15).
func TestProgress(t *testing.T) {
	root := tree(t, map[string]string{"a.pdf": "", "b.pdf": "", "c.pdf": ""})
	var seen []Progress
	r := &run{o: RunOptions{Options: Options{Root: root}}, progress: func(p Progress) { seen = append(seen, p) }}
	r.pending = 20
	for range 5 {
		r.started("x.pdf")
		r.finished(&Row{Outcome: Converted})
	}
	if r.worked != 5 || r.p.Current != "x.pdf" || r.p.Converted != 5 {
		t.Errorf("worked %d, %+v", r.worked, r.p)
	}
	seen = nil
	_, last, err := Run(context.Background(), RunOptions{Options: Options{Root: root}}, fakePDFA(false), (&bin{}).originals(), func(p Progress) { seen = append(seen, p) })
	if err != nil || last.Current != "" || last.EtaMs != 0 || last.Converted != 3 {
		t.Errorf("%+v %v", last, err)
	}
	for _, f := range []string{"a.pdf", "b.pdf", "c.pdf"} {
		if !slices.ContainsFunc(seen, func(p Progress) bool { return p.Current == f }) {
			t.Errorf("%s was never the current file", f)
		}
	}
	if _, _, err := Run(context.Background(), RunOptions{Options: Options{Root: filepath.Join(root, "gone")}}, fakePDFA(false), (&bin{}).originals(), nil); !errors.Is(err, errUnreachable) {
		t.Errorf("a folder that isn't there: %v", err)
	}
	if s := Summarize(Options{Root: root}, nil, func(string) (string, bool) { return "X:", true }); len(s.NoRecycleBin) != 0 {
		t.Errorf("a drive without files to delete: %+v", s)
	}
}

// TestOutputCantBeWritten: whatever goes wrong with the output, the original stays.
func TestOutputCantBeWritten(t *testing.T) {
	defer func() { flush = fsutil.Sync }()
	root, out := tree(t, map[string]string{"sub/a.pdf": ""}), t.TempDir()
	o := RunOptions{Options: Options{Root: root, OutDir: out, Subfolders: true}, DeleteOriginals: true}
	os.WriteFile(filepath.Join(out, "sub"), nil, 0o600) // a file where the folder should be
	try := func(what string) {
		t.Helper()
		rows, p, _ := Run(context.Background(), o, fakePDFA(false), (&bin{}).originals(), nil)
		if len(rows) != 1 || rows[0].Outcome != Failed || rows[0].Reason == "" || p.Recycled != 0 {
			t.Errorf("%s: %+v", what, rows)
		}
		eq(t, what, list(t, root), []string{"sub/a.pdf"})
	}
	try("no folder")
	eq(t, "output folder", list(t, out), []string{"sub"})
	os.Remove(filepath.Join(out, "sub"))
	flush = func(string) error { return errors.New("no") }
	try("content not on the drive")
	eq(t, "output folder", list(t, out), []string{})
}

// TestNameTakenMeanwhile: an output that can't get the original's name keeps its own, and the row says so (FP-3).
func TestNameTakenMeanwhile(t *testing.T) {
	root := tree(t, map[string]string{"a.pdf": ""})
	del := (&bin{}).originals()
	recycle := del.Recycle
	del.Recycle = func(p string) error {
		err := recycle(p)
		os.WriteFile(p, []byte("somebody else's"), 0o600)
		return err
	}
	rows, _, err := Run(context.Background(), RunOptions{Options: Options{Root: root}, DeleteOriginals: true}, fakePDFA(false), del, nil)
	if err != nil || rows[0].Output != "a-pdfa.pdf" || len(rows[0].Warnings) != 1 {
		t.Errorf("%+v %v", rows, err)
	}
	eq(t, "files", list(t, root), []string{"a-pdfa.pdf", "a.pdf"})
}
