package img

import (
	"image"
	"testing"
)

// TestColoursOfWebP: the colours of a lossy WebP are those that Windows and browsers show, not pale ones (SF-68).
// The corners of the photo were drawn in these colours; Windows' own decoder gives the same.
func TestColoursOfWebP(t *testing.T) {
	p, err := Load(t.Context(), "testdata/photo.webp")
	if err != nil {
		t.Fatal(err)
	}
	near := func(a, b uint8) bool { return max(a, b)-min(a, b) <= 3 }
	for at, want := range map[image.Point][3]uint8{{X: 2, Y: 45}: {253, 0, 0}, {X: 60, Y: 45}: {1, 255, 255}} {
		if c := p.Image.NRGBAAt(at.X, at.Y); !near(c.R, want[0]) || !near(c.G, want[1]) || !near(c.B, want[2]) || c.A != 255 {
			t.Errorf("%v is %v, want %v", at, c, want)
		}
	}
	if !p.Opaque {
		t.Error("the photo has no transparency")
	}
}

// TestVideoRange: black and white are the ends of the range, what is outside of it counts as them, and a
// transparent picture keeps its transparency.
func TestVideoRange(t *testing.T) {
	im := image.NewYCbCr(image.Rect(0, 0, 6, 1), image.YCbCrSubsampleRatio420)
	copy(im.Y, []uint8{16, 235, 0, 255, 126, 81})
	for i := range im.Cb {
		im.Cb[i], im.Cr[i] = 128, 128
	}
	im.Cb[2], im.Cr[2] = 90, 240
	got := fromVideoRange(im, func(x, _ int) uint8 { return uint8(x) })
	for x, want := range [][3]uint8{{0, 0, 0}, {255, 255, 255}, {0, 0, 0}, {255, 255, 255}} {
		if c := got.NRGBAAt(x, 0); c.R != want[0] || c.G != want[1] || c.B != want[2] || c.A != uint8(x) {
			t.Errorf("pixel %d is %v, want %v", x, c, want)
		}
	}
	if c := got.NRGBAAt(5, 0); c.R < 253 || c.G > 1 || c.B > 1 {
		t.Errorf("red is %v", c)
	}
	if c := fromVideoRange(im, nil).NRGBAAt(1, 0); c.A != 255 {
		t.Errorf("opaque: %v", c)
	}
}
