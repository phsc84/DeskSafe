package img

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"testing"

	"golang.org/x/image/draw"

	ht "github.com/phsc84/desksafe/internal/heif/heiftest"
)

func tile8(t testing.TB) []byte {
	t.Helper()
	b, err := os.ReadFile("../heif/testdata/tile8.hevc")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func thumbSize(t *testing.T, path string, side int, small bool) image.Point {
	t.Helper()
	im, err := Thumbnail(context.Background(), path, side, small)
	if err != nil {
		t.Fatal(err)
	}
	return im.Rect.Size()
}

func TestThumbnail(t *testing.T) { // PV-2, PI-1
	dir := t.TempDir()
	wide := image.NewNRGBA(image.Rect(0, 0, 1000, 500))
	for i := range wide.Pix {
		wide.Pix[i] = 255
	}
	p := writeFile(t, dir, "wide.png", encode(t, func(b *bytes.Buffer) error { return png.Encode(b, wide) }))
	if s := thumbSize(t, p, 400, true); s != image.Pt(400, 200) {
		t.Errorf("wide: %v", s)
	}
	if s := thumbSize(t, p, 1600, false); s != image.Pt(1000, 500) {
		t.Errorf("never scaled up: %v", s)
	}
	// Orientation: the same picture for every EXIF value.
	for o := 1; o <= 8; o++ {
		j := writeFile(t, dir, "o.jpg", encodeJPEG(t, quadrants(), Meta{Exif: Exif(exifBlock(o, 48, 32, 16))}))
		full, err := Load(context.Background(), j)
		if err != nil {
			t.Fatal(err)
		}
		th, err := Thumbnail(context.Background(), j, 400, true)
		if err != nil {
			t.Fatal(err)
		}
		w, h := full.Image.Rect.Dx(), full.Image.Rect.Dy()
		if th.Rect.Dx() != w || th.Rect.Dy() != h {
			t.Fatalf("orientation %d: %v, want %d×%d", o, th.Rect.Size(), w, h)
		}
		for _, q := range []image.Point{{w / 4, h / 4}, {3 * w / 4, h / 4}, {w / 4, 3 * h / 4}, {3 * w / 4, 3 * h / 4}} {
			if !near(th.At(q.X, q.Y), full.Image.At(q.X, q.Y)) {
				t.Errorf("orientation %d at %v: %v, want %v", o, q, th.At(q.X, q.Y), full.Image.At(q.X, q.Y))
			}
		}
	}
	// Transparent parts are white.
	p = writeFile(t, dir, "clear.png", encode(t, func(b *bytes.Buffer) error { return png.Encode(b, image.NewNRGBA(image.Rect(0, 0, 900, 900))) }))
	if im, _ := Thumbnail(context.Background(), p, 400, true); im.At(200, 200) != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("transparent: %v", im.At(200, 200))
	}
	p = writeFile(t, dir, "x.png", []byte("nonsense"))
	if _, err := Thumbnail(context.Background(), p, 400, true); err == nil {
		t.Error("nonsense has a thumbnail")
	}
}

// TestReduce: averaging first gives the same picture as Catmull-Rom alone,
// for every kind of source.
func TestReduce(t *testing.T) {
	n := image.NewNRGBA(image.Rect(0, 0, 1303, 977)) // no multiple of anything
	for y := range 977 {
		for x := range 1303 {
			n.SetNRGBA(x, y, color.NRGBA{byte(128 + 100*math.Sin(float64(x)/70)), byte(128 + 100*math.Cos(float64(y)/50)), byte(x / 6), 255})
		}
	}
	rgba := image.NewRGBA(n.Rect)
	draw.Draw(rgba, rgba.Rect, n, image.Point{}, draw.Src)
	sources := map[string]image.Image{"nrgba": n, "rgba": rgba, "sub": rgba.SubImage(image.Rect(5, 3, 1300, 970))}
	for name, r := range map[string]image.YCbCrSubsampleRatio{"444": image.YCbCrSubsampleRatio444, "422": image.YCbCrSubsampleRatio422,
		"420": image.YCbCrSubsampleRatio420, "440": image.YCbCrSubsampleRatio440, "411": image.YCbCrSubsampleRatio411} {
		y := image.NewYCbCr(n.Rect, r)
		for yy := range 977 {
			for xx := range 1303 {
				c := n.NRGBAAt(xx, yy)
				Y, cb, cr := color.RGBToYCbCr(c.R, c.G, c.B)
				y.Y[y.YOffset(xx, yy)], y.Cb[y.COffset(xx, yy)], y.Cr[y.COffset(xx, yy)] = Y, cb, cr
			}
		}
		sources[name] = y
	}
	for name, src := range sources {
		got := shrink(src, 100)
		want := image.NewRGBA(got.Rect)
		draw.CatmullRom.Scale(want, want.Rect, src, src.Bounds(), draw.Src, nil)
		worst := 0
		for i := range got.Pix {
			worst = max(worst, max(int(got.Pix[i])-int(want.Pix[i]), int(want.Pix[i])-int(got.Pix[i])))
		}
		if worst > 12 {
			t.Errorf("%s: differs by up to %d", name, worst)
		}
	}
}

func TestThumbnailHEIC(t *testing.T) { // PI-3
	dir := t.TempDir()
	tile := tile8(t)
	irot := ht.Box("irot", []byte{1})
	size := func(name string, m *ht.File, small bool) image.Point {
		return thumbSize(t, writeFile(t, dir, name, m.Bytes()), 2000, small)
	}
	with := func(w, h int, extra ...[]byte) *ht.File {
		m := ht.Photo(tile, 2, 2, 1000, 900, irot)
		m.AddThumb(60, tile, w, h, extra...)
		return m
	}
	if s := size("with.heic", with(320, 240, irot), true); s != image.Pt(240, 320) {
		t.Errorf("own thumbnail, turned: %v", s)
	}
	if s := size("large.heic", with(320, 240, irot), false); s != image.Pt(900, 1000) {
		t.Errorf("the large view uses the picture itself: %v", s)
	}
	if s := size("none.heic", ht.Photo(tile, 2, 2, 1000, 900, irot), true); s != image.Pt(900, 1000) {
		t.Errorf("no thumbnail: %v", s)
	}
	if s := size("small.heic", with(160, 120, irot), true); s != image.Pt(900, 1000) {
		t.Errorf("thumbnail too small: %v", s)
	}
	if s := size("clap.heic", with(320, 240, ht.Box("clap", make([]byte, 32))), true); s != image.Pt(900, 1000) {
		t.Errorf("unsupported thumbnail: %v", s)
	}
}

func BenchmarkThumbnail(b *testing.B) { // VPERF-3: 12 MP JPEG < 300 ms, HEIC with thumbnail < 100 ms
	dir := b.TempDir()
	im := image.NewNRGBA(image.Rect(0, 0, 4032, 3024))
	for y := range 3024 { // soft shapes with some grain, like a photo
		for x := range 4032 {
			v := 128 + 60*math.Sin(float64(x)/90) + 40*math.Cos(float64(y)/55) + float64((x*7+y*13)%8)
			im.SetNRGBA(x, y, color.NRGBA{byte(v), byte(v * 0.8), byte(200 - v/2), 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, opaqueRGBA(im), &jpeg.Options{Quality: 90}); err != nil {
		b.Fatal(err)
	}
	m := ht.Photo(tile8(b), 6, 8, 4032, 3024)
	write := func(name string, data []byte) string {
		p := dir + "/" + name
		if err := os.WriteFile(p, data, 0o600); err != nil {
			b.Fatal(err)
		}
		return p
	}
	none := write("none.heic", m.Bytes())
	m.AddThumb(60, tile8(b), 320, 240)
	for _, c := range []struct {
		name, path string
		side       int
	}{{"jpeg-12MP", write("a.jpg", buf.Bytes()), 400}, {"heic-thumb", write("b.heic", m.Bytes()), 400},
		{"heic-12MP", none, 400}, {"jpeg-large", dir + "/a.jpg", 1600}} {
		b.Run(c.name, func(b *testing.B) {
			for b.Loop() {
				if _, err := Thumbnail(context.Background(), c.path, c.side, true); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
