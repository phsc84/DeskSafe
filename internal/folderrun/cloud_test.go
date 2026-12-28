package folderrun

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// cloud replaces the cloud service: a folder is known to it after some questions, or never (0).
func cloud(t *testing.T, questions int, wait time.Duration) {
	t.Helper()
	var mu sync.Mutex
	asked := map[string]int{}
	a, b, c, d := inCloud, synced, cloudWait, cloudPoll
	t.Cleanup(func() { inCloud, synced, cloudWait, cloudPoll = a, b, c, d })
	inCloud, cloudWait, cloudPoll = func(string) bool { return true }, wait, time.Millisecond
	synced = func(dir string) bool {
		mu.Lock()
		defer mu.Unlock()
		if f, err := os.ReadDir(dir); err != nil || (asked[dir] < questions && hasFile(f)) {
			t.Error("a file was moved too early, or there is no folder", dir, err)
		}
		asked[dir]++
		return questions > 0 && asked[dir] > questions
	}
}

func hasFile(entries []os.DirEntry) bool {
	for _, e := range entries {
		if !e.IsDir() {
			return true
		}
	}
	return false
}

func dirs(t *testing.T, base string) (out []string) {
	t.Helper()
	filepath.WalkDir(base, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() && p != base {
			rel, _ := filepath.Rel(base, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	return out
}

// Originals wait until the cloud service knows their new folder (SF-122); folders that nothing went to are gone.
func TestMoveCloud(t *testing.T) {
	cloud(t, 3, time.Minute)
	base := tree(t, map[string]string{"in/a.pdf": "", "in/x/y/b.pdf": "", "in/z/form.pdf": "FORM"})
	o := RunOptions{Options: Options{Root: filepath.Join(base, "in"), Subfolders: true}, MoveOriginals: true}
	_, p, err := Run(t.Context(), o, fakePDFA(false), Originals{}, nil)
	if err != nil || p.Moved != 2 || p.Kept != 1 {
		t.Errorf("%+v %v", p, err)
	}
	eq(t, "files", list(t, base), []string{"in-originals/a.pdf", "in-originals/x/y/b.pdf", "in/a.pdf", "in/x/y/b.pdf", "in/z/form-pdfa.pdf", "in/z/form.pdf"})
	eq(t, "folders", dirs(t, base), []string{"in", "in/x", "in/x/y", "in/z", "in-originals", "in-originals/x", "in-originals/x/y"})
}

// A service that is paused or offline: the originals stay, the summary says why, and only one of them waits.
func TestMoveCloudLate(t *testing.T) {
	cloud(t, 0, 300*time.Millisecond)
	files := map[string]string{}
	for _, n := range strings.Split("abcdefghijklmnopqrst", "") {
		files["in/"+n+"/f.pdf"] = ""
	}
	base := tree(t, files)
	start := time.Now()
	rows, p, err := Run(t.Context(), RunOptions{Options: Options{Root: filepath.Join(base, "in"), Subfolders: true}, MoveOriginals: true}, fakePDFA(false), Originals{}, nil)
	if err != nil || p.Moved != 0 || p.Kept != 20 || !strings.Contains(rows[0].Reason, "cloud service") {
		t.Errorf("%+v %+v %v", rows, p, err)
	}
	if took := time.Since(start); took > 20*300*time.Millisecond {
		t.Error("each original waited", took)
	}
	if _, err := os.Lstat(filepath.Join(base, "in-originals")); err == nil {
		t.Error("an empty folder for originals is left")
	}
}

func TestMoveCloudCancel(t *testing.T) {
	cloud(t, 0, time.Minute)
	d := originalsDirs{root: filepath.Join(t.TempDir(), "in-originals")}
	d.prepare([]string{"a.pdf"})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, keep := d.ready(ctx, "a.pdf"); keep != "cancelled before it was moved" {
		t.Error(keep)
	}
}
