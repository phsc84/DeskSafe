package heif

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"os"
	"reflect"
	"strings"
	"testing"

	ht "github.com/phsc84/desksafe/internal/heif/heiftest"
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

func decode(t *testing.T, m *ht.File) (*Image, *image.RGBA) {
	t.Helper()
	im, err := Parse(m.Bytes())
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
			m := &ht.File{Primary: 1}
			hvcC, data := ht.HEVCItem(readTile(t, name))
			m.Items = []*ht.Item{{ID: 1, Typ: "hvc1", Data: data, Props: []int{-m.AddProp(hvcC), m.AddProp(ht.Ispe(512, 512))}}}
			_, out := decode(t, m)
			if out.Rect.Dx() != 512 || out.Rect.Dy() != 512 {
				t.Fatalf("size %v", out.Rect)
			}
			compare(t, out, out.Rect, readRef(t, name), 0, 0)
		})
	}
}

// TestIlocFirst: the boxes in meta can have any order (SF-80).
func TestIlocFirst(t *testing.T) {
	for version := range 3 {
		m := ht.Photo(readTile(t, "tile8"), 1, 2, 1000, 512)
		m.Iloc = version
		want, err := Parse(m.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		m.IlocFirst = true
		got, err := Parse(m.Bytes())
		if err != nil {
			t.Fatalf("iloc version %d: %v", version, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("iloc version %d: a different picture", version)
		}
	}
}

// TestRange: which range the values have, by the file, by the stream, and
// when neither says it (SF-81).
func TestRange(t *testing.T) {
	none := frame{bits: 8, matrix: 2, primaries: 2, transfr: 2}
	full, bt709 := none, none
	full.fullRange, bt709.matrix = 1, 1
	for name, tt := range map[string]struct {
		nclx *Colour
		fr   frame
		full bool
		kr   float64
	}{
		"nothing said":       {nil, none, false, 0.299},
		"stream: full":       {nil, full, true, 0.299},
		"stream: BT.709":     {nil, bt709, false, 0.2126},
		"file: full":         {&Colour{Matrix: 6, FullRange: true}, bt709, true, 0.299},
		"file: limited":      {&Colour{Matrix: 1}, full, false, 0.2126},
		"file: BT.2020 full": {&Colour{Matrix: 9, FullRange: true}, none, true, 0.2627},
	} {
		if c := colourFor(tt.nclx, &tt.fr); c.fullRange != tt.full || c.kr != tt.kr {
			t.Errorf("%s: %+v", name, c)
		}
	}
}

func TestGridCropRotate(t *testing.T) {
	tile := readTile(t, "tile8")
	ref := readRef(t, "tile8")
	for _, idat := range []bool{false, true} {
		for v := 0; v <= 2; v++ {
			m := ht.Photo(tile, 2, 3, 1400, 1000, ht.Box("irot", []byte{1}))
			m.Idat, m.Iloc = idat, v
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
		_, out := decode(t, ht.Photo(readTile(t, "tile8"), 1, 1, 512, 512, ht.Box("imir", []byte{byte(axis)})))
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
	m := ht.Photo(readTile(t, "tile8"), 1, 1, 512, 512, ht.Nclx(1, 13, 1, false))
	tiff := []byte("MM\x00*\x00\x00\x00\x08\x00\x00\x00\x00\x00\x00")
	icc := ht.Box("colr", []byte("prof"), []byte("fake icc"))
	m.Items[0].Props = append(m.Items[0].Props, m.AddProp(icc))
	m.Items = append(m.Items,
		&ht.Item{ID: 50, Typ: "Exif", Data: ht.ExifItem(tiff)},
		&ht.Item{ID: 51, Typ: "mime", ContentType: "application/rdf+xml", Data: []byte("<x:xmpmeta/>")})
	m.Refs = append(m.Refs, ht.Ref{Typ: "cdsc", From: 50, To: []uint32{1}}, ht.Ref{Typ: "cdsc", From: 51, To: []uint32{1}})
	im, err := Parse(m.Bytes())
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

// TestColourOfParts: the numbers for the colours count, too, when only the parts name them, and the picture a
// profile (SF-87).
func TestColourOfParts(t *testing.T) {
	m := ht.Photo(readTile(t, "tile8"), 1, 1, 512, 512)
	m.Items[0].Props = append(m.Items[0].Props, m.AddProp(ht.Box("colr", []byte("prof"), []byte("fake icc"))))
	number := m.AddProp(ht.Nclx(1, 13, 1, true))
	for _, it := range m.Items[1:] {
		it.Props = append(it.Props, number)
	}
	im, err := Parse(m.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if string(im.ICC) != "fake icc" || im.NCLX == nil || !im.NCLX.FullRange {
		t.Errorf("%q, %+v", im.ICC, im.NCLX)
	}
}

func TestRefused(t *testing.T) {
	tile := readTile(t, "tile8")
	alpha := func() *ht.File {
		m := ht.Photo(tile, 1, 1, 512, 512)
		hvcC, data := ht.HEVCItem(tile)
		aux := ht.Box("auxC", ht.FullBox(0, 0), []byte("urn:mpeg:hevc:2015:auxid:1\x00"))
		m.Items = append(m.Items, &ht.Item{ID: 60, Typ: "hvc1", Data: data, Props: []int{-m.AddProp(hvcC), m.AddProp(aux)}})
		m.Refs = append(m.Refs, ht.Ref{Typ: "auxl", From: 60, To: []uint32{1}})
		return m
	}
	tooMany := func() *ht.File { return ht.Photo(tile, 17, 17, 512*17, 512*17) }
	cases := []struct {
		name string
		data []byte
		want error
	}{
		{"brand", (&ht.File{Brand: "avif", Primary: 1}).Bytes(), ErrUnsupported},
		{"clap", ht.Photo(tile, 1, 1, 512, 512, ht.Box("clap", make([]byte, 32))).Bytes(), ErrUnsupported},
		{"essential unknown", ht.Photo(tile, 1, 1, 512, 512, ht.Box("zzzz", nil)).Bytes(), ErrUnsupported},
		{"alpha", alpha().Bytes(), ErrUnsupported},
		{"too many tiles", tooMany().Bytes(), ErrUnsupported},
		{"grid larger than tiles", ht.Photo(tile, 1, 1, 600, 512).Bytes(), ErrInvalid},
		{"truncated", ht.Photo(tile, 1, 1, 512, 512).Bytes()[:300], ErrInvalid},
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
	if !IsHEIF(ht.Photo(readTile(t, "tile8"), 1, 1, 512, 512).Bytes()) {
		t.Fatal("HEIC not detected")
	}
	if IsHEIF([]byte("\x89PNG\r\n\x1a\n")) {
		t.Fatal("PNG detected as HEIC")
	}
}

func TestCancel(t *testing.T) {
	im, err := Parse(ht.Photo(readTile(t, "tile8"), 2, 2, 1024, 1024).Bytes())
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
	f.Add(ht.Photo(tile, 1, 2, 1000, 512, ht.Box("irot", []byte{3}), ht.Box("imir", []byte{0})).Bytes())
	m := ht.Photo(tile, 1, 1, 512, 512, ht.Nclx(1, 13, 1, false))
	m.Idat, m.Iloc = true, 1
	m.Items = append(m.Items, &ht.Item{ID: 50, Typ: "Exif", Data: ht.ExifItem([]byte("II*\x00\x08\x00\x00\x00\x00\x00"))})
	f.Add(m.Bytes())
	m = ht.Photo(tile, 1, 1, 512, 512)
	m.Iloc = 2
	f.Add(m.Bytes())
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
	im, err := Parse(ht.Photo(readTile(b, "tile8"), 6, 8, 4032, 3024).Bytes())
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
	data := ht.Photo(readTile(b, "tile8"), 6, 8, 4032, 3024).Bytes()
	for b.Loop() {
		if _, err := Parse(data); err != nil {
			b.Fatal(err)
		}
	}
}

// TestTrapIsError checks TP-8: a trap inside the module (a crash in the C
// code) ends as an error for that picture, and the decoder keeps working.
func TestTrapIsError(t *testing.T) {
	m := ht.Photo(readTile(t, "tile8"), 1, 1, 512, 512)
	im, err := Parse(m.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	d := NewDecoder(ht.TrapModule())
	for i := 0; i < 2; i++ { // a fresh instance each time
		_, err := d.Decode(context.Background(), im)
		if err == nil || !errors.Is(err, ErrDecoder) || !strings.Contains(err.Error(), "unreachable") || strings.Contains(err.Error(), "\n") {
			t.Fatalf("run %d: err = %v, want the trap", i+1, err)
		}
	}
}

// IsHEIF looks at files of any kind, before Parse checks anything: a first
// box whose size is 0, 1 or damaged must not end the program.
func TestIsHEIFSizes(t *testing.T) {
	for size, want := range map[uint32]bool{0: true, 1: true, 7: true, 8: false, 12: true, 24: true, 1 << 31: true, 1<<32 - 1: true} {
		b := binary.BigEndian.AppendUint32(nil, size)
		b = append(b, "ftypheic\x00\x00\x00\x00mif1heic"...)
		if got := IsHEIF(b); got != want {
			t.Errorf("size %d: %v, want %v", size, got, want)
		}
	}
}

func FuzzIsHEIF(f *testing.F) {
	f.Add([]byte("\x00\x00\x00\x01ftypheic\x00\x00\x00\x00"))
	f.Fuzz(func(_ *testing.T, b []byte) { IsHEIF(b) })
}

// TestOthers: pictures that stand for themselves beside the primary one are counted (SPEC-folders FC-5, SF-38).
func TestOthers(t *testing.T) {
	m := ht.Photo(readTile(t, "tile8"), 1, 2, 1000, 500)
	add := func(id uint32, typ string, hidden bool, ref string) {
		m.Items = append(m.Items, &ht.Item{ID: id, Typ: typ, Data: []byte{0}, Hidden: hidden})
		if ref != "" {
			m.Refs = append(m.Refs, ht.Ref{Typ: ref, From: id, To: []uint32{1}})
		}
	}
	others := func() int {
		im, err := Parse(m.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		return im.Others
	}
	add(20, "hvc1", false, "thmb")
	add(21, "grid", false, "auxl")
	add(22, "hvc1", true, "")
	add(23, "Exif", false, "cdsc")
	add(24, "tmap", false, "dimg") // the picture with its HDR map
	if n := others(); n != 0 {
		t.Errorf("a photo of an iPhone: %d others", n)
	}
	add(25, "hvc1", false, "")
	add(26, "jpeg", false, "")
	if n := others(); n != 2 {
		t.Errorf("%d others, want 2", n)
	}
}
