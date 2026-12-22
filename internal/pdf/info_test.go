package pdf

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func TestOpen(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	photo, err := Open(ctx, "testdata/photo.pdf")
	if err != nil || len(photo.Pages) != 1 || photo.Protected || photo.Signed || len(photo.NotKept) > 0 {
		t.Errorf("photo.pdf: %+v, %v", photo, err)
	}

	// A signature field with a value; the signature itself is a dummy.
	if i, err := Open(ctx, "testdata/signed.pdf"); err != nil || !i.Signed {
		t.Errorf("signed.pdf: %+v, %v", i, err)
	}

	marked := filepath.Join(dir, "marked.pdf")
	in, err := os.Open(fivePages)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.Create(marked)
	if err != nil {
		t.Fatal(err)
	}
	err = api.AddBookmarks(ctx, in, out, []pdfcpu.Bookmark{{Title: "One", PageFrom: 1}, {Title: "Three", PageFrom: 3}}, true, nil)
	out.Close()
	if err != nil {
		t.Fatal(err)
	}
	if i, err := Open(ctx, marked); err != nil || !slices.Contains(i.NotKept, "bookmarks") {
		t.Errorf("with bookmarks: %+v, %v", i, err)
	}
	// NotKept is about Rearrange: when this fails, it keeps bookmarks now, and
	// the note on the page can go.
	re := filepath.Join(dir, "re.pdf")
	if err := Rearrange(ctx, marked, re, []int{1, 2, 3, 4, 5}); err != nil {
		t.Fatal(err)
	}
	if i, err := Open(ctx, re); err != nil || slices.Contains(i.NotKept, "bookmarks") {
		t.Errorf("rearranged: %+v, %v", i, err)
	}

	for name, user := range map[string]string{"locked.pdf": "secret", "protected.pdf": ""} {
		p := filepath.Join(dir, name)
		if err := api.EncryptFile(ctx, fivePages, p, model.NewAESConfiguration(user, "owner", 256)); err != nil {
			t.Fatal(err)
		}
		i, err := Open(ctx, p)
		if user != "" && !errors.Is(err, ErrNeedsPassword) {
			t.Errorf("%s: %v", name, err)
		}
		if user == "" && (err != nil || !i.Protected) {
			t.Errorf("%s: %+v, %v", name, i, err)
		}
	}
}
