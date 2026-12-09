package heif

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"testing"

	"github.com/phsc84/desksafe/third_party/libde265"
)

var testDecoder = NewDecoder(libde265.Wasm)

func readTile(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name + ".hevc")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func readRef(t testing.TB, name string) image.Image {
	t.Helper()
	f, err := os.Open("testdata/" + name + ".png")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	im, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return im
}

// compare checks a region of got against ref (offset ox, oy in ref) with
// the tolerance of two different YCbCr→RGB implementations (ffmpeg's).
func compare(t *testing.T, got *image.RGBA, gr image.Rectangle, ref image.Image, ox, oy int) {
	t.Helper()
	var sum, n, worst, outliers int
	for y := gr.Min.Y; y < gr.Max.Y; y++ {
		for x := gr.Min.X; x < gr.Max.X; x++ {
			r1, g1, b1, _ := got.At(x, y).RGBA()
			r2, g2, b2, _ := ref.At(x-gr.Min.X+ox, y-gr.Min.Y+oy).RGBA()
			for _, d := range []int{int(r1>>8) - int(r2>>8), int(g1>>8) - int(g2>>8), int(b1>>8) - int(b2>>8)} {
				d = max(d, -d)
				sum += d
				worst = max(worst, d)
				if d > 24 {
					outliers++
				}
				n++
			}
		}
	}
	mean := float64(sum) / float64(n)
	// Single pixels at hard chroma edges differ more (chroma upsampling
	// differs from swscale); allow 3 % of values.
	t.Logf("mean %.2f, worst %d, %d outliers", mean, worst, outliers)
	if mean > 1.5 || outliers*33 > n {
		t.Fatalf("differs from reference: mean %.2f, %d of %d values off by more than 24", mean, outliers, n)
	}
}

func decode(t *testing.T, m *muxFile) (*Image, *image.RGBA) {
	t.Helper()
	im, err := Parse(m.bytes())
	if err != nil {
		t.Fatal(err)
	}
	out, err := testDecoder.Decode(context.Background(), im)
	if err != nil {
		t.Fatal(err)
	}
	return im, out
}

func TestSingleTile(t *testing.T) {
	for _, name := range []string{"tile8", "tile10", "tile8full"} {
		t.Run(name, func(t *testing.T) {
			m := &muxFile{primary: 1}
			hvcC, data := hevcItem(readTile(t, name))
			m.items = []*muxItem{{id: 1, typ: "hvc1", data: data, props: []int{-m.addProp(hvcC), m.addProp(ispe(512, 512))}}}
			_, out := decode(t, m)
			if out.Rect.Dx() != 512 || out.Rect.Dy() != 512 {
				t.Fatalf("size %v", out.Rect)
			}
			compare(t, out, out.Rect, readRef(t, name), 0, 0)
		})
	}
}

func TestGridCropRotate(t *testing.T) {
	tile := readTile(t, "tile8")
	ref := readRef(t, "tile8")
	for _, idat := range []bool{false, true} {
		for v := 0; v <= 2; v++ {
			m := photo(tile, 2, 3, 1400, 1000, mkbox("irot", []byte{1}))
			m.idat, m.iloc = idat, v
			if idat && v == 0 {
				continue // construction method needs iloc v1+
			}
			im, out := decode(t, m)
			if w, h := im.DisplaySize(); w != 1000 || h != 1400 {
				t.Fatalf("display size %dx%d", w, h)
			}
			if out.Rect.Dx() != 1000 || out.Rect.Dy() != 1400 {
				t.Fatalf("decoded %v", out.Rect)
			}
			// irot 1 is 90° anticlockwise: canvas (x, y) lands at (y, W-1-x).
			// Top-left tile, its pixel (cx, cy) → out (cy, 1399-cx).
			rot := image.NewRGBA(image.Rect(0, 0, 512, 512))
			for cy := 0; cy < 512; cy++ {
				for cx := 0; cx < 512; cx++ {
					rot.Set(cx, cy, out.At(cy, 1399-cx))
				}
			}
			compare(t, rot, rot.Rect, ref, 0, 0)
		}
	}
}

// imir axis 0 flips left-right, axis 1 top-bottom (ISO/IEC 23008-12).
func TestMirror(t *testing.T) {
	ref := readRef(t, "tile8")
	for axis := 0; axis <= 1; axis++ {
		_, out := decode(t, photo(readTile(t, "tile8"), 1, 1, 512, 512, mkbox("imir", []byte{byte(axis)})))
		flip := image.NewRGBA(out.Rect)
		for y := 0; y < 512; y++ {
			for x := 0; x < 512; x++ {
				if axis == 0 {
					flip.Set(x, y, out.At(511-x, y))
				} else {
					flip.Set(x, y, out.At(x, 511-y))
				}
			}
		}
		compare(t, flip, flip.Rect, ref, 0, 0)
	}
}

func TestMetadata(t *testing.T) {
	m := photo(readTile(t, "tile8"), 1, 1, 512, 512, nclx(1, 13, 1, false))
	tiff := []byte("MM\x00*\x00\x00\x00\x08\x00\x00\x00\x00\x00\x00")
	icc := mkbox("colr", []byte("prof"), []byte("fake icc"))
	m.items[0].props = append(m.items[0].props, m.addProp(icc))
	m.items = append(m.items,
		&muxItem{id: 50, typ: "Exif", data: exifItem(tiff)},
		&muxItem{id: 51, typ: "mime", contentType: "application/rdf+xml", data: []byte("<x:xmpmeta/>")})
	m.refs = append(m.refs, muxRef{typ: "cdsc", from: 50, to: []uint32{1}}, muxRef{typ: "cdsc", from: 51, to: []uint32{1}})
	im, err := Parse(m.bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(im.Exif, tiff) {
		t.Errorf("Exif %q", im.Exif)
	}
	if string(im.XMP) != "<x:xmpmeta/>" {
		t.Errorf("XMP %q", im.XMP)
	}
	if string(im.ICC) != "fake icc" {
		t.Errorf("ICC %q", im.ICC)
	}
	if im.NCLX == nil || im.NCLX.Matrix != 1 || im.NCLX.FullRange {
		t.Errorf("NCLX %+v", im.NCLX)
	}
}

func TestRefused(t *testing.T) {
	tile := readTile(t, "tile8")
	alpha := func() *muxFile {
		m := photo(tile, 1, 1, 512, 512)
		hvcC, data := hevcItem(tile)
		aux := mkbox("auxC", full(0, 0), []byte("urn:mpeg:hevc:2015:auxid:1\x00"))
		m.items = append(m.items, &muxItem{id: 60, typ: "hvc1", data: data, props: []int{-m.addProp(hvcC), m.addProp(aux)}})
		m.refs = append(m.refs, muxRef{typ: "auxl", from: 60, to: []uint32{1}})
		return m
	}
	tooMany := func() *muxFile { return photo(tile, 17, 17, 512*17, 512*17) }
	cases := []struct {
		name string
		data []byte
		want error
	}{
		{"brand", (&muxFile{brand: "avif", primary: 1}).bytes(), ErrUnsupported},
		{"clap", photo(tile, 1, 1, 512, 512, mkbox("clap", make([]byte, 32))).bytes(), ErrUnsupported},
		{"essential unknown", photo(tile, 1, 1, 512, 512, mkbox("zzzz", nil)).bytes(), ErrUnsupported},
		{"alpha", alpha().bytes(), ErrUnsupported},
		{"too many tiles", tooMany().bytes(), ErrUnsupported},
		{"grid larger than tiles", photo(tile, 1, 1, 600, 512).bytes(), ErrInvalid},
		{"truncated", photo(tile, 1, 1, 512, 512).bytes()[:300], ErrInvalid},
		{"not heif", []byte("hello world, not a picture"), ErrInvalid},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse(c.data)
			if !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
}

func TestIsHEIF(t *testing.T) {
	if !IsHEIF(photo(readTile(t, "tile8"), 1, 1, 512, 512).bytes()) {
		t.Fatal("HEIC not detected")
	}
	if IsHEIF([]byte("\x89PNG\r\n\x1a\n")) {
		t.Fatal("PNG detected as HEIC")
	}
}

func TestCancel(t *testing.T) {
	im, err := Parse(photo(readTile(t, "tile8"), 2, 2, 1024, 1024).bytes())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := testDecoder.Decode(ctx, im); err == nil {
		t.Fatal("decode of cancelled context succeeded")
	}
}

func FuzzParse(f *testing.F) {
	// A fake tile (parameter sets and one slice, a few bytes each) keeps
	// the seeds small; Parse doesn't decode, and minimising large inputs
	// would stall the fuzzer.
	tile := []byte("\x00\x00\x01\x40\x01\x0c\x00\x00\x01\x42\x01\x01\x00\x00\x01\x44\x01\xc1\x00\x00\x01\x26\x01\xaf")
	f.Add(photo(tile, 1, 2, 1000, 512, mkbox("irot", []byte{3}), mkbox("imir", []byte{0})).bytes())
	m := photo(tile, 1, 1, 512, 512, nclx(1, 13, 1, false))
	m.idat, m.iloc = true, 1
	m.items = append(m.items, &muxItem{id: 50, typ: "Exif", data: exifItem([]byte("II*\x00\x08\x00\x00\x00\x00\x00"))})
	f.Add(m.bytes())
	m = photo(tile, 1, 1, 512, 512)
	m.iloc = 2
	f.Add(m.bytes())
	f.Fuzz(func(t *testing.T, b []byte) {
		im, err := Parse(b)
		if err != nil {
			return
		}
		if len(im.Tiles) != im.Rows*im.Cols || im.Width <= 0 || im.Height <= 0 {
			t.Fatalf("inconsistent image %+v", im)
		}
	})
}

func BenchmarkDecode12MP(b *testing.B) {
	im, err := Parse(photo(readTile(b, "tile8"), 6, 8, 4032, 3024).bytes())
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := testDecoder.Decode(context.Background(), im); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParse(b *testing.B) {
	data := photo(readTile(b, "tile8"), 6, 8, 4032, 3024).bytes()
	for b.Loop() {
		if _, err := Parse(data); err != nil {
			b.Fatal(err)
		}
	}
}
