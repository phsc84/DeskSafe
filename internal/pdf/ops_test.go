package pdf

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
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

	if err := Merge(ctx, []string{fivePages, fivePages}, out("merged.pdf"), false); err != nil {
		t.Fatal(err)
	}
	if n := pages(t, out("merged.pdf")); n != 10 {
		t.Errorf("merge: %d pages, want 10", n)
	}

	if _, err := Rearrange(ctx, fivePages, out("re.pdf"), []PageEdit{{Page: 5}, {Page: 1}, {Page: 3}}); err != nil {
		t.Fatal(err)
	}
	if n := pages(t, out("re.pdf")); n != 3 {
		t.Errorf("rearrange: %d pages, want 3", n)
	}
	for _, bad := range [][]PageEdit{{}, {{Page: 1}, {Page: 1}}, {{Page: 6}}, {{Page: 0}}, {{Page: 1, Rotate: 45}}} {
		if _, err := Rearrange(ctx, fivePages, out("bad.pdf"), bad); err == nil {
			t.Errorf("rearrange %v: expected error", bad)
		}
	}
}

// Merge (unless asked to optimize) and Rearrange must not optimize or
// compress: merging a file with itself keeps both copies of its image, which
// pdfcpu's optimizing would dedupe, and no objects are packed into object
// streams. With optimize, Merge does dedupe.
func TestNoHiddenCompression(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	const photo = "testdata/photo.pdf"
	in, err := os.Stat(photo)
	if err != nil {
		t.Fatal(err)
	}
	size := func(f string) int64 {
		t.Helper()
		st, err := os.Stat(f)
		if err != nil {
			t.Fatal(err)
		}
		return st.Size()
	}
	merged, optimized, re := filepath.Join(dir, "merged.pdf"), filepath.Join(dir, "optimized.pdf"), filepath.Join(dir, "re.pdf")
	if err := Merge(ctx, []string{photo, photo}, merged, false); err != nil {
		t.Fatal(err)
	}
	if err := Merge(ctx, []string{photo, photo}, optimized, true); err != nil {
		t.Fatal(err)
	}
	if _, err := Rearrange(ctx, fivePages, re, []PageEdit{{Page: 2}, {Page: 1}}); err != nil {
		t.Fatal(err)
	}
	if got, min := size(merged), in.Size()*19/10; got < min {
		t.Errorf("merged %d bytes, want at least %d (image deduplicated?)", got, min)
	}
	if got, max := size(optimized), in.Size()*11/10; got > max {
		t.Errorf("optimized merge %d bytes, want at most %d (image not deduplicated?)", got, max)
	}
	if n := pages(t, optimized); n != 2 {
		t.Errorf("optimized merge: %d pages, want 2", n)
	}
	for _, f := range []string{merged, re} {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte("/ObjStm")) {
			t.Errorf("%s: written with object streams", filepath.Base(f))
		}
	}
}

func TestCompress(t *testing.T) {
	for _, lv := range []Level{Lossless, Light, Medium, Strong} {
		o := filepath.Join(t.TempDir(), "c.pdf")
		st, err := Compress(t.Context(), "testdata/photo.pdf", o, lv, nil)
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

func TestOffline(t *testing.T) { // SPEC-gui SEC-1
	if !Config().Offline || !plainConf().Offline {
		t.Error("pdfcpu may open connections")
	}
}

// TestMatte: a picture blended with a colour for its soft mask keeps its size, and so does the mask (CP-2).
func TestMatte(t *testing.T) {
	for _, matte := range []bool{false, true} {
		pc, err := api.ReadContextFile(t.Context(), "testdata/photo.pdf")
		if err != nil {
			t.Fatal(err)
		}
		mask := types.StreamDict{Dict: types.Dict{"Type": types.Name("XObject"), "Subtype": types.Name("Image"), "Width": types.Integer(2),
			"Height": types.Integer(2), "ColorSpace": types.Name("DeviceGray"), "BitsPerComponent": types.Integer(8)}, Content: []byte{0, 90, 180, 255}}
		if matte {
			mask.Dict["Matte"] = types.Array{types.Integer(0), types.Integer(0), types.Integer(0)}
		}
		if err := mask.Encode(); err != nil {
			t.Fatal(err)
		}
		ref, err := pc.IndRefForNewObject(mask)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, e := range pc.Table {
			if sd, ok := e.Object.(types.StreamDict); ok && eligible(sd) {
				sd.Dict["SMask"] = *ref
				n++
			}
		}
		dir := t.TempDir()
		in, out := filepath.Join(dir, "in.pdf"), filepath.Join(dir, "out.pdf")
		if err := api.WriteContextFile(t.Context(), pc, in); err != nil || n != 1 {
			t.Fatal(n, err)
		}
		st, err := Compress(t.Context(), in, out, Strong, nil)
		if err != nil {
			t.Fatal(err)
		}
		if (st.ImagesRewritten == 0) != matte {
			t.Errorf("matte %v: %+v", matte, st)
		}
	}
}
