package winpdf

import (
	"image"
	"os"
	"path/filepath"
	"testing"
)

func TestPages(t *testing.T) {
	var sizes []image.Point
	if err := Pages(filepath.Join("..", "..", "pdf", "testdata", "five-pages.pdf"), t.TempDir(), 200, func(page int, im image.Image) error {
		sizes = append(sizes, im.Bounds().Size())
		dark := 0
		for y := range im.Bounds().Dy() {
			for x := range im.Bounds().Dx() {
				if r, _, _, _ := im.At(x, y).RGBA(); r < 0x8000 {
					dark++
				}
			}
		}
		if page != len(sizes) || dark == 0 {
			t.Errorf("page %d of %v is empty", page, sizes)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(sizes) != 5 || sizes[0].Y < 200 || sizes[0].Y <= sizes[0].X {
		t.Error(sizes)
	}
	bad := filepath.Join(t.TempDir(), "bad.pdf")
	if err := os.WriteFile(bad, []byte("no"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Pages(bad, t.TempDir(), 200, nil); err == nil {
		t.Error("reads what is no PDF")
	}
}
