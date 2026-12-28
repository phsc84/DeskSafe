package pdf

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"path/filepath"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/filter"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

func TestParseLevel(t *testing.T) {
	for s, want := range map[string]Level{"lossless": Lossless, "light": Light, "medium": Medium, "strong": Strong} {
		if l, err := ParseLevel(s); err != nil || l != want {
			t.Errorf("%q: %v %v", s, l, err)
		}
	}
	for _, s := range []string{"extreme", "", "high"} { // high was the old name of strong
		if _, err := ParseLevel(s); err == nil {
			t.Errorf("%q is a level", s)
		}
	}
	last := 101
	for _, l := range []Level{Light, Medium, Strong} {
		q, dim := l.params()
		if q >= last || dim == 0 {
			t.Errorf("%v: quality %d after %d, %d px", l, q, last, dim)
		}
		last = q
	}
}

// picture is a JPEG picture in a PDF, w×h, with some detail; quality 100.
func picture(t *testing.T, w, h int, gray bool) types.StreamDict {
	t.Helper()
	var im image.Image
	at := func(x, y int) uint8 {
		return uint8(128 + 90*math.Sin(float64(x)/9)*math.Cos(float64(y)/7) + float64((x*7+y*13)%16))
	}
	if gray {
		g := image.NewGray(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				g.SetGray(x, y, color.Gray{Y: at(x, y)})
			}
		}
		im = g
	} else {
		c := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				c.SetRGBA(x, y, color.RGBA{at(x, y), at(y, x), 200, 255})
			}
		}
		im = c
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, im, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	return types.StreamDict{Dict: types.Dict{"Subtype": types.Name("Image"), "Width": types.Integer(w), "Height": types.Integer(h), "BitsPerComponent": types.Integer(8)},
		Raw: b.Bytes(), FilterPipeline: []types.PDFFilter{{Name: "DCTDecode"}}}
}

func TestEligible(t *testing.T) { // CP-2
	dct := types.PDFFilter{Name: "DCTDecode"}
	for name, c := range map[string]struct {
		change func(sd *types.StreamDict)
		want   bool
	}{
		"a photo":          {func(*types.StreamDict) {}, true},
		"packed once more": {func(sd *types.StreamDict) { sd.FilterPipeline = []types.PDFFilter{{Name: "FlateDecode"}, dct} }, true},
		"no picture":       {func(sd *types.StreamDict) { sd.Dict["Subtype"] = types.Name("Form") }, false},
		"no filter":        {func(sd *types.StreamDict) { sd.FilterPipeline = nil }, false},
		"no JPEG":          {func(sd *types.StreamDict) { sd.FilterPipeline = []types.PDFFilter{{Name: "FlateDecode"}} }, false},
		"JPEG in JPEG":     {func(sd *types.StreamDict) { sd.FilterPipeline = []types.PDFFilter{dct, dct} }, false},
		"stored as YCbCr": {func(sd *types.StreamDict) {
			sd.FilterPipeline[0].DecodeParms = types.Dict{"ColorTransform": types.Integer(1)}
		}, true},
		"stored as RGB": {func(sd *types.StreamDict) {
			sd.FilterPipeline[0].DecodeParms = types.Dict{"ColorTransform": types.Integer(0)}
		}, false},
		"empty":           {func(sd *types.StreamDict) { sd.Raw = nil }, false},
		"1 bit":           {func(sd *types.StreamDict) { sd.Dict["BitsPerComponent"] = types.Integer(1) }, false},
		"decode array":    {func(sd *types.StreamDict) { sd.Dict["Decode"] = types.Array{types.Integer(1), types.Integer(0)} }, false},
		"image mask":      {func(sd *types.StreamDict) { sd.Dict["ImageMask"] = types.Boolean(true) }, false},
		"colour-key mask": {func(sd *types.StreamDict) { sd.Dict["Mask"] = types.Array{types.Integer(0), types.Integer(5)} }, false},
	} {
		sd := picture(t, 8, 8, true)
		if c.change(&sd); eligible(sd) != c.want {
			t.Errorf("%s: %v", name, !c.want)
		}
	}
}

func TestRecompress(t *testing.T) {
	for name, gray := range map[string]bool{"colour": false, "grey": true} {
		sd := picture(t, 300, 200, gray)
		before := len(sd.Raw)
		if !recompressOne(&sd, 55, 100) {
			t.Fatalf("%s: left as it is", name)
		}
		c, err := jpeg.DecodeConfig(bytes.NewReader(sd.Raw))
		if err != nil || c.Width != 100 || c.Height != 66 || (c.ColorModel == color.GrayModel) != gray || len(sd.Raw) >= before {
			t.Errorf("%s: %+v %v, %d bytes of %d", name, c, err, len(sd.Raw), before)
		}
		if *sd.StreamLength != int64(len(sd.Raw)) || sd.Dict["Width"] != types.Integer(100) || sd.Dict["Height"] != types.Integer(66) || sd.Dict["Length"] != types.Integer(len(sd.Raw)) {
			t.Errorf("%s: %v", name, sd.Dict)
		}
		if again := sd; recompressOne(&again, 100, 0) { // would be larger
			t.Errorf("%s: replaced by a larger one", name)
		}
	}

	// Packed once more: unpacked first.
	sd := picture(t, 100, 100, true)
	jpg := sd.Raw
	f, err := filter.NewFilter(filter.Flate, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := f.Encode(bytes.NewReader(jpg))
	if err != nil {
		t.Fatal(err)
	}
	var packed bytes.Buffer
	packed.ReadFrom(r)
	sd.Raw, sd.FilterPipeline = packed.Bytes(), []types.PDFFilter{{Name: "FlateDecode"}, {Name: "DCTDecode"}}
	if got, err := jpegBytes(&sd); err != nil || !bytes.Equal(got, jpg) {
		t.Errorf("unpacked %d of %d bytes, %v", len(got), len(jpg), err)
	}
	if !recompressOne(&sd, 55, 0) || len(sd.FilterPipeline) != 1 {
		t.Error("a packed picture was left as it is")
	}

	huge := picture(t, 8, 8, true)
	sof := bytes.Index(huge.Raw, []byte{0xFF, 0xC0})
	copy(huge.Raw[sof+5:], []byte{0xFF, 0xFF, 0xFF, 0xFF}) // the header says 65535×65535
	broken := picture(t, 100, 100, true)
	broken.Raw = broken.Raw[:len(broken.Raw)/2]
	noFlate := picture(t, 8, 8, true)
	noFlate.FilterPipeline = []types.PDFFilter{{Name: "FlateDecode"}, {Name: "DCTDecode"}}
	for name, sd := range map[string]types.StreamDict{"gigapixels": huge, "half a picture": broken, "wrong filter": noFlate} {
		raw := bytes.Clone(sd.Raw)
		if recompressOne(&sd, 1, 4) || !bytes.Equal(raw, sd.Raw) {
			t.Errorf("%s: changed", name)
		}
	}
}

func TestDownscale(t *testing.T) {
	// Halves: each pixel is the average of four.
	g := image.NewGray(image.Rect(0, 0, 4, 2))
	copy(g.Pix, []uint8{10, 20, 100, 101, 30, 40, 102, 103})
	if got := downscale(g, 2).(*image.Gray); got.Rect.Size() != image.Pt(2, 1) || got.Pix[0] != 25 || got.Pix[1] != 102 {
		t.Errorf("%v %v", got.Rect, got.Pix)
	}
	for _, c := range []struct{ w, h, limit, nw, nh int }{
		{300, 200, 100, 100, 66}, {200, 300, 100, 66, 100}, {100, 100, 100, 100, 100}, {300, 1, 100, 100, 1}, {1, 300, 100, 1, 100}, {50, 60, 0, 50, 60},
	} {
		if s := downscale(image.NewGray(image.Rect(0, 0, c.w, c.h)), c.limit).Bounds().Size(); s != image.Pt(c.nw, c.nh) {
			t.Errorf("%d×%d to %d: %v", c.w, c.h, c.limit, s)
		}
	}
	y := image.NewYCbCr(image.Rect(0, 0, 40, 40), image.YCbCrSubsampleRatio420)
	for i := range y.Y {
		y.Y[i] = 76
	}
	for i := range y.Cb {
		y.Cb[i], y.Cr[i] = 85, 255 // red
	}
	if c := downscale(y, 10).(*image.RGBA).RGBAAt(5, 5); c.R < 250 || c.G > 5 || c.B > 5 || c.A != 255 {
		t.Errorf("red became %v", c)
	}
	if other := image.NewCMYK(image.Rect(0, 0, 9, 9)); downscale(other, 3) != image.Image(other) {
		t.Error("a kind of picture that it doesn't know was changed")
	}
}

func TestCompressProgress(t *testing.T) {
	var steps [][2]int
	out := filepath.Join(t.TempDir(), "out.pdf")
	if _, err := Compress(t.Context(), "testdata/photo.pdf", out, Medium, func(done, total int) { steps = append(steps, [2]int{done, total}) }); err != nil {
		t.Fatal(err)
	}
	if len(steps) != 1 || steps[0] != [2]int{1, 1} {
		t.Errorf("%v", steps)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if _, err := Compress(ctx, "testdata/photo.pdf", out, Medium, func(int, int) { cancel() }); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

// TestPicturesWithColourTable: the values of a JPEG can be numbers of a colour table, and averaging or
// approximating them gives other colours (CP-2, SF-15).
func TestPicturesWithColourTable(t *testing.T) {
	table := types.Array{types.Name("Indexed"), types.Name("DeviceRGB"), types.Integer(255), types.StringLiteral("...")}
	for name, c := range map[string]struct {
		space types.Object
		want  int
	}{
		"a colour table":           {table, 0},
		"a table elsewhere":        {*types.NewIndirectRef(1, 0), 0},
		"grey":                     {types.Name("DeviceGray"), 1},
		"grey with a profile":      {types.Array{types.Name("ICCBased"), *types.NewIndirectRef(3, 0)}, 1},
		"no colour space":          {nil, 1},
		"a reference into nothing": {*types.NewIndirectRef(9, 0), 1},
	} {
		sd := picture(t, 300, 200, true)
		if c.space != nil {
			sd.Dict["ColorSpace"] = c.space
		}
		pc := &model.Context{XRefTable: &model.XRefTable{Table: map[int]*model.XRefTableEntry{1: model.NewXRefTableEntryGen0(table), 2: model.NewXRefTableEntryGen0(sd)}}}
		if st := recompressJPEGs(t.Context(), pc, 55, 100, nil); st.ImagesRewritten != c.want {
			t.Errorf("%s: %d changed, want %d", name, st.ImagesRewritten, c.want)
		}
	}
}

// TestRecompressTwoMarkers: a JPEG that says in two ways how its colours are stored stays as it is (CP-2, SF-30).
func TestRecompressTwoMarkers(t *testing.T) {
	for transform, want := range map[byte]bool{0: false, 1: true} {
		sd := picture(t, 300, 200, false)
		jfif := "\xFF\xE0\x00\x10JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00"
		adobe := "\xFF\xEE\x00\x0EAdobe\x00\x64\x00\x00\x00\x00" + string([]byte{transform})
		sd.Raw = append([]byte("\xFF\xD8"+jfif+adobe), sd.Raw[2:]...)
		if got := recompressOne(&sd, 55, 100); got != want {
			t.Errorf("transform %d: %v", transform, got)
		}
	}
}

// TestSharedResources: a drawing without a list of what it uses takes it from the page (SF-84).
func TestSharedResources(t *testing.T) {
	in := documentWith(t, map[int]string{21: "<</Type/XObject/Subtype/Form/BBox[0 0 9 9]/Length 26>>stream\nBT/F9 12 Tf(PICTURE)Tj ET  \nendstream",
		3: "<</Type/Page/Parent 2 0 R/Contents 11 0 R/Resources<</Font<</F1 6 0 R/F9 6 0 R>>/XObject<</X1 21 0 R/X12 24 0 R>>>>>>"})
	out := filepath.Join(t.TempDir(), "out.pdf")
	if _, err := Compress(t.Context(), in, out, Lossless, nil); err != nil {
		t.Fatal(err)
	}
	pc, _, err := Read(t.Context(), out, plainConf)
	if err != nil {
		t.Fatal(err)
	}
	d, _, _, err := pc.PageDict(t.Context(), 1, false)
	if err != nil {
		t.Fatal(err)
	}
	if fonts := must(pc.DereferenceDict(must(pc.DereferenceDict(d["Resources"]))["Font"])); fonts["F9"] == nil {
		t.Errorf("the font of the drawing is gone: %v", fonts)
	}
}
