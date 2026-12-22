package server

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func (f *fixture) renameAdd(folders bool, paths ...string) []file {
	f.t.Helper()
	f.dlg.open = append(f.dlg.open, paths)
	w := f.do("POST", "/api/rename/add", map[string]any{"folders": folders})
	if w.Code != 200 {
		f.t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	return decode[struct{ Items []file }](f.t, w).Items
}

// listing returns the relative slash paths under dir, folders with "/".
func listing(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if p != dir && err == nil {
			rel, _ := filepath.Rel(dir, p)
			if d.IsDir() {
				rel += "/"
			}
			out = append(out, filepath.ToSlash(rel))
		}
		return err
	})
	slices.Sort(out)
	return out
}

func TestRenameFlow(t *testing.T) { // RN-1, RN-9, RN-10
	f := newFixture(t)
	root := filepath.Join(f.dir, "work")
	photos := filepath.Join(root, "photos")
	os.MkdirAll(filepath.Join(photos, "sub"), 0o755)
	os.WriteFile(filepath.Join(photos, "a.jpg"), []byte("a"), 0o644)
	os.WriteFile(filepath.Join(photos, "sub", "b.jpg"), []byte("b"), 0o644)

	items := f.renameAdd(true, photos)
	byName := map[string]file{}
	for _, it := range items {
		byName[it.Name] = it
	}
	if len(items) != 4 || !byName["photos"].Dir || byName["photos"].Inner || !byName["a.jpg"].Inner || !byName["sub"].Dir ||
		byName["b.jpg"].Folder != filepath.Join(photos, "sub") || byName["a.jpg"].Modified == 0 || byName["a.jpg"].Created == 0 {
		t.Fatalf("added %+v", items)
	}
	again := f.renameAdd(false, filepath.Join(photos, "a.jpg")) // listed once (RN-1); added directly: not inner
	if len(again) != 1 || again[0].Handle != byName["a.jpg"].Handle || again[0].Inner {
		t.Errorf("added again %+v", again)
	}
	if want := []string{"folders", "any"}; !slices.Equal(f.dlg.kinds, want) {
		t.Errorf("dialogs %v, want %v", f.dlg.kinds, want)
	}

	req := func(pairs ...string) map[string]any {
		var its []map[string]string
		for i := 0; i < len(pairs); i += 2 {
			its = append(its, map[string]string{"handle": byName[pairs[i]].Handle, "name": pairs[i+1]})
		}
		return map[string]any{"items": its}
	}
	w := f.do("POST", "/api/rename", req("photos", "pics", "a.jpg", "A1.jpg", "b.jpg", "b2.jpg", "sub", "sub"))
	if w.Code != 200 {
		t.Fatalf("rename: %d %s", w.Code, w.Body)
	}
	res := decode[renameResult](t, w)
	if res.Renamed != 3 || len(res.Failed) != 0 || !res.Undo || len(res.Items) != 4 {
		t.Errorf("result %+v", res)
	}
	for _, it := range res.Items { // the page learns new names and folders, inner items included
		if it.Name == "sub" && it.Folder != filepath.Join(root, "pics") {
			t.Errorf("sub's folder: %s", it.Folder)
		}
	}
	if got, want := listing(t, root), []string{"pics/", "pics/A1.jpg", "pics/sub/", "pics/sub/b2.jpg"}; !slices.Equal(got, want) {
		t.Errorf("after rename %v, want %v", got, want)
	}

	// Nothing is renamed when one item can't be (RN-9).
	os.WriteFile(filepath.Join(root, "pics", "taken.jpg"), nil, 0o644)
	w = f.do("POST", "/api/rename", req("a.jpg", "taken.jpg", "b.jpg", "b3.jpg"))
	body := decode[struct {
		Error    string
		Problems []problem
	}](t, w)
	if w.Code != 409 || len(body.Problems) != 1 || body.Problems[0].Handle != byName["a.jpg"].Handle ||
		!strings.Contains(body.Problems[0].Error, "already exists") || !strings.Contains(body.Error, "Nothing was renamed") {
		t.Errorf("conflict: %d %+v", w.Code, body)
	}
	for _, bad := range []map[string]any{req("a.jpg", "x/y.jpg"), req("a.jpg", "CON.jpg")} {
		if w := f.do("POST", "/api/rename", bad); w.Code != 409 {
			t.Errorf("%v: %d, want 409", bad, w.Code)
		}
	}
	if got := listing(t, root); !slices.Contains(got, "pics/sub/b2.jpg") {
		t.Errorf("b renamed despite the conflict: %v", got)
	}

	// Only Rename items may be renamed (SEC-6).
	pdfs := f.openFiles(fivePages)
	if w := f.do("POST", "/api/rename", map[string]any{"items": []map[string]string{{"handle": pdfs[0].Handle, "name": "x.pdf"}}}); w.Code != 400 {
		t.Errorf("PDF handle: %d, want 400", w.Code)
	}

	// Undo restores the names, folders included (RN-10), once.
	w = f.do("POST", "/api/rename/undo", nil)
	res = decode[renameResult](t, w)
	if w.Code != 200 || res.Renamed != 3 || res.Undo {
		t.Errorf("undo: %d %+v", w.Code, res)
	}
	if got, want := listing(t, root), []string{"photos/", "photos/a.jpg", "photos/sub/", "photos/sub/b.jpg", "photos/taken.jpg"}; !slices.Equal(got, want) {
		t.Errorf("after undo %v, want %v", got, want)
	}
	if w := f.do("POST", "/api/rename/undo", nil); w.Code != 409 {
		t.Errorf("second undo: %d, want 409", w.Code)
	}
}

// RN-10: an item that couldn't get its old name back can be tried again.
func TestRenameUndoAgain(t *testing.T) {
	f := newFixture(t)
	a := filepath.Join(f.dir, "a.txt")
	os.WriteFile(a, []byte("a"), 0o644)
	f.dlg.open = [][]string{{a}}
	it := decode[struct{ Items []file }](t, f.do("POST", "/api/rename/add", map[string]any{})).Items[0]
	if w := f.do("POST", "/api/rename", map[string]any{"items": []map[string]string{{"handle": it.Handle, "name": "b.txt"}}}); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	os.WriteFile(a, []byte("other"), 0o644) // the old name is in the way
	res := decode[renameResult](t, f.do("POST", "/api/rename/undo", nil))
	if res.Renamed != 0 || len(res.Failed) != 1 || !res.Undo {
		t.Fatalf("%+v", res)
	}
	os.Remove(a)
	res = decode[renameResult](t, f.do("POST", "/api/rename/undo", nil))
	if res.Renamed != 1 || res.Undo {
		t.Fatalf("again: %+v", res)
	}
	if b, _ := os.ReadFile(a); string(b) != "a" {
		t.Errorf("a.txt: %q", b)
	}
}

func TestRenameAddLimitAndCancel(t *testing.T) {
	f := newFixture(t)
	f.dlg.open = append(f.dlg.open, nil)
	w := f.do("POST", "/api/rename/add", map[string]any{"folders": true})
	if w.Code != 200 || !strings.Contains(w.Body.String(), "cancelled") {
		t.Errorf("cancel: %d %s", w.Code, w.Body)
	}
	f.dlg.open = append(f.dlg.open, []string{filepath.Join(f.dir, "missing")})
	if w := f.do("POST", "/api/rename/add", map[string]any{}); w.Code != 400 {
		t.Errorf("missing item: %d, want 400", w.Code)
	}
}
