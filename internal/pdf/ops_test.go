package pdf

import (
	"path/filepath"
	"testing"
)

const fivePages = "testdata/five-pages.pdf"

func pages(t *testing.T, f string) int {
	t.Helper()
	n, err := PageCount(t.Context(), f)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestOperations(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	out := func(name string) string { return filepath.Join(dir, name) }

	if err := Merge(ctx, []string{fivePages, fivePages}, out("merged.pdf")); err != nil {
		t.Fatal(err)
	}
	if n := pages(t, out("merged.pdf")); n != 10 {
		t.Errorf("merge: %d pages, want 10", n)
	}

	if err := Rearrange(ctx, fivePages, out("re.pdf"), []int{5, 1, 3}); err != nil {
		t.Fatal(err)
	}
	if n := pages(t, out("re.pdf")); n != 3 {
		t.Errorf("rearrange: %d pages, want 3", n)
	}
	for _, bad := range [][]int{{}, {1, 1}, {6}, {0}} {
		if err := Rearrange(ctx, fivePages, out("bad.pdf"), bad); err == nil {
			t.Errorf("rearrange %v: expected error", bad)
		}
	}
}

func TestCompress(t *testing.T) {
	for _, lv := range []Level{Lossless, Medium, High} {
		o := filepath.Join(t.TempDir(), "c.pdf")
		st, err := Compress(t.Context(), "testdata/photo.pdf", o, lv)
		if err != nil {
			t.Fatalf("level %d: %v", lv, err)
		}
		if lv != Lossless && st.ImagesRewritten != 1 {
			t.Errorf("level %d: %d images rewritten, want 1", lv, st.ImagesRewritten)
		}
		if pages(t, o) != 1 {
			t.Errorf("level %d: page count changed", lv)
		}
	}
}
