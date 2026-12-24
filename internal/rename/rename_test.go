package rename

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestValidName(t *testing.T) {
	for _, ok := range []string{"a.txt", "CONsole.txt", "COM10", ".gitignore", "Ünïcödé 名前.pdf", "a b", strings.Repeat("x", 255)} {
		if err := ValidName(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", ".", "..", "a/b", `a\b`, "a:b", "a*", "a?", `a"`, "a<", "a>", "a|", "a\x01", "a.", "a ",
		"CON", "con.txt", "Nul", "COM1.log", "lpt9", "AUX .txt", strings.Repeat("x", 256)} {
		if ValidName(bad) == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// tree creates files ("name") and folders ("name/") under a temp dir.
func tree(t *testing.T, items ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, it := range items {
		p := filepath.Join(dir, filepath.FromSlash(strings.TrimSuffix(it, "/")))
		if strings.HasSuffix(it, "/") {
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(p, []byte(it), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// names lists everything under dir as slash paths, files with their content.
func names(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if p == dir || err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			out = append(out, rel+"/")
		} else {
			b, _ := os.ReadFile(p)
			out = append(out, rel+"="+string(b))
		}
		return nil
	})
	slices.Sort(out)
	return out
}

func ops(dir string, pairs ...string) []Op {
	var o []Op
	for i := 0; i < len(pairs); i += 2 {
		o = append(o, Op{filepath.Join(dir, filepath.FromSlash(pairs[i])), filepath.Join(dir, filepath.FromSlash(pairs[i+1]))})
	}
	return o
}

func TestExecute(t *testing.T) {
	cases := []struct {
		name  string
		items []string
		pairs []string
		want  []string
	}{
		{"simple", []string{"a"}, []string{"a", "b"}, []string{"b=a"}},
		{"swap", []string{"a", "b"}, []string{"a", "b", "b", "a"}, []string{"a=b", "b=a"}},
		{"cycle of three", []string{"a", "b", "c"}, []string{"a", "b", "b", "c", "c", "a"}, []string{"a=c", "b=a", "c=b"}},
		{"chain", []string{"a", "b"}, []string{"a", "b", "b", "c"}, []string{"b=a", "c=b"}},
		{"case only", []string{"a.txt"}, []string{"a.txt", "A.TXT"}, []string{"A.TXT=a.txt"}},
		{"folder and contents", []string{"f/", "f/x", "f/g/", "f/g/y"},
			[]string{"f", "F2", "f/x", "f/x2", "f/g", "f/g2", "f/g/y", "f/g/y2"},
			[]string{"F2/", "F2/g2/", "F2/g2/y2=f/g/y", "F2/x2=f/x"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := tree(t, c.items...)
			o := ops(dir, c.pairs...)
			for i, err := range Check(o) {
				if err != nil {
					t.Fatalf("check %v: %v", o[i], err)
				}
			}
			_, errs := Execute(o)
			for i, err := range errs {
				if err != nil {
					t.Errorf("%v: %v", o[i], err)
				}
			}
			if got := names(t, dir); !slices.Equal(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestNeverReplaces(t *testing.T) {
	dir := tree(t, "a", "b", "c")
	o := ops(dir, "a", "b") // b exists and isn't renamed away
	if errs := Check(o); errs[0] == nil || !strings.Contains(errs[0].Error(), "already exists") {
		t.Errorf("check: %v", errs[0])
	}
	_, errs := Execute(append(o, ops(dir, "c", "d")...)) // forced past the check
	if errs[0] == nil || errs[1] != nil {
		t.Errorf("execute: %v", errs)
	}
	if got, want := names(t, dir), []string{"a=a", "b=b", "d=c"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestCheck(t *testing.T) {
	dir := tree(t, "a", "b", "c")
	o := ops(dir, "a", "x", "b", "X", "c", "c?", "gone", "y", "a", "../a")
	errs := Check(o)
	for i, want := range []string{"same name", "same name", `can't contain`, "no longer exists", "same folder"} {
		if errs[i] == nil || !strings.Contains(errs[i].Error(), want) {
			t.Errorf("%v: %v, want %q", o[i], errs[i], want)
		}
	}
}

func TestList(t *testing.T) {
	dir := tree(t, "f/", "f/b", "f/a/", "f/a/z", "f/a/y/", "g", "h/", "h/inside")
	root := filepath.Join(dir, "f")
	if err := os.Symlink(filepath.Join(dir, "g"), filepath.Join(root, "link")); err != nil {
		t.Logf("no symlink (%v); the symlink case is not tested", err)
	}
	if runtime.GOOS == "windows" { // a junction needs no privilege
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(root, "junction"), filepath.Join(dir, "h")).CombinedOutput(); err != nil {
			t.Fatalf("mklink /J: %v %s", err, out)
		}
	}
	got, err := List(root, MaxItems)
	if err != nil {
		t.Fatal(err)
	}
	var rel []string
	for _, e := range got {
		r, _ := filepath.Rel(root, e.Path)
		if e.Dir {
			r += "/"
		}
		rel = append(rel, filepath.ToSlash(r))
		if e.Modified.IsZero() || e.Created.IsZero() {
			t.Errorf("%s: no times", r)
		}
	}
	if want := []string{"a/", "a/y/", "a/z", "b"}; !slices.Equal(rel, want) {
		t.Errorf("got %v, want %v", rel, want)
	}
	if _, err := List(root, 3); err == nil || !strings.Contains(err.Error(), "more than 3 items") {
		t.Errorf("limit: %v", err)
	}
}

// TestSetAside: the names during a swap tell which item is which (RN-9).
func TestSetAside(t *testing.T) {
	long := strings.Repeat("ä", 250)
	for _, c := range []struct {
		name string
		n    int
		want string
	}{
		{"photo.jpg", 1, "photo (renaming).jpg"},
		{"photo.jpg", 3, "photo (renaming 3).jpg"},
		{"folder", 1, "folder (renaming)"},
		{".hidden", 1, ".hidden (renaming)"},
		{long + ".jpg", 1, strings.Repeat("ä", 240) + " (renaming).jpg"},
		{"1. " + long, 1, "1. " + strings.Repeat("ä", 241) + " (renaming)"},
		{strings.Repeat("😀", 127), 1, strings.Repeat("😀", 122) + " (renaming)"},
	} {
		got := asideName(c.name, c.n)
		if got != c.want || ValidName(got) != nil {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}

	dir := tree(t, "a.txt", "b.txt", "a (renaming).txt")
	pause := patience(0)
	wanted := map[string]bool{key(filepath.Join(dir, "A (renaming 2).txt")): true}
	if name, err := pause.setAside(filepath.Join(dir, "a.txt"), wanted); name != "a (renaming 3).txt" || err != nil {
		t.Errorf("%q %v", name, err)
	}
}
