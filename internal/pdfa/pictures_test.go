package pdfa

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"path/filepath"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/phsc84/desksafe/internal/pdf"
)

const photoSide = 200

// photo is a smooth picture that Ghostscript takes for a photo: its pixels, and as a JPEG.
func photo(t *testing.T) (pixels, jpg []byte) {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, photoSide, photoSide))
	for y := range photoSide {
		for x := range photoSide {
			wave := func(length, phase float64) byte {
				return byte(128 + 90*math.Sin(float64(x)/length+phase)*math.Cos(float64(y)/length) + float64((x*7+y*13)%17))
			}
			c := color.RGBA{wave(37, 0), wave(53, 1), wave(71, 2), 0xFF}
			pixels = append(pixels, c.R, c.G, c.B)
			im.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, im, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return pixels, b.Bytes()
}

// pictureIn converts a document with the pictures given as objects and returns the first one in the new file.
func pictureIn(t *testing.T, pictures ...string) types.StreamDict {
	t.Helper()
	list, marks := "", ""
	for i := range pictures {
		list += fmt.Sprintf("/I%d %d 0 R", i, 5+i)
		marks += fmt.Sprintf("q 100 0 0 100 %d 0 cm /I%d Do Q ", 100*i, i)
	}
	in := withObjects(t, append([]string{"<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Count 1/Kids[3 0 R]>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 100]/Contents 4 0 R/Resources<</XObject<<" + list + ">>>>>>",
		fmt.Sprintf("<</Length %d>>stream\n%s\nendstream", len(marks), marks)}, pictures...)...)
	dir := t.TempDir()
	out := filepath.Join(dir, "out.pdf")
	if r, err := Convert(t.Context(), in, out, dir); err != nil || len(r.Failed) > 0 {
		t.Fatal(r, err)
	}
	pc, _, err := pdf.Read(t.Context(), out, pdf.Config)
	if err != nil {
		t.Fatal(err)
	}
	for nr := range len(pc.Table) {
		if x := pc.Table[nr]; x != nil && !x.Free {
			if sd, ok := x.Object.(types.StreamDict); ok && sd.Subtype() != nil && *sd.Subtype() == "Image" {
				return sd
			}
		}
	}
	t.Fatal("no picture")
	return types.StreamDict{}
}

// TestPicturesWithoutLoss: a picture that was stored without loss isn't made a JPEG, and a JPEG stays as good as it
// was (SF-88).
func TestPicturesWithoutLoss(t *testing.T) {
	pixels, jpg := photo(t)
	object := func(space, filter string, data []byte) string {
		return fmt.Sprintf("<</Type/XObject/Subtype/Image/Width %d/Height %[1]d/BitsPerComponent 8/ColorSpace%s%s/Length %d>>stream\n%s\nendstream",
			photoSide, space, filter, len(data), data)
	}
	const other = "[/CalRGB<</WhitePoint[.9505 1 1.089]/Gamma[2.2 2.2 2.2]/Matrix[.4124 .2126 .0193 .3576 .7152 .1192 .1805 .0722 .9505]>>]"

	plain := pictureIn(t, object("/DeviceRGB", "", pixels))
	if err := plain.DecodeWithLimit(int64(len(pixels))); err != nil || !bytes.Equal(plain.Content, pixels) {
		t.Errorf("not the same pixels: %v, %v", plain.FilterPipeline, err)
	}
	if same := pictureIn(t, object("/DeviceRGB", "/Filter/DCTDecode", jpg)); !bytes.Equal(same.Raw, jpg) {
		t.Errorf("not the same JPEG: %v", same.FilterPipeline)
	}
	if both := pictureIn(t, object(other, "/Filter/DCTDecode", jpg), object("/DeviceRGB", "", pixels)); len(both.FilterPipeline) != 1 || both.FilterPipeline[0].Name != "FlateDecode" {
		t.Errorf("beside a picture without loss: %v", both.FilterPipeline)
	}
	converted := pictureIn(t, object(other, "/Filter/DCTDecode", jpg))
	tables := bytes.Index(converted.Raw, []byte{0xFF, 0xDB})
	if len(converted.FilterPipeline) != 1 || converted.FilterPipeline[0].Name != "DCTDecode" || tables < 0 {
		t.Fatalf("%v", converted.FilterPipeline)
	}
	if coarse := converted.Raw[tables+5]; coarse > 3 { // how much of the brightness is lost
		t.Errorf("compressed with steps of %d", coarse)
	}
	im, err := jpeg.Decode(bytes.NewReader(converted.Raw))
	if err != nil {
		t.Fatal(err)
	}
	if c, ok := im.(*image.YCbCr); !ok || c.SubsampleRatio != image.YCbCrSubsampleRatio444 {
		t.Errorf("fewer colours: %T", im)
	}
}

// TestLossless: when in doubt, a picture counts as one without loss.
func TestLossless(t *testing.T) {
	for name, c := range map[string]struct {
		dict   types.Dict
		filter []string
		want   bool
	}{
		"pixels":        {types.Dict{"BitsPerComponent": types.Integer(8)}, nil, true},
		"packed":        {types.Dict{"BitsPerComponent": types.Integer(8)}, []string{"FlateDecode"}, true},
		"JPEG 2000":     {types.Dict{}, []string{"JPXDecode"}, true},
		"JPEG":          {types.Dict{"BitsPerComponent": types.Integer(8)}, []string{"DCTDecode"}, false},
		"packed JPEG":   {types.Dict{}, []string{"FlateDecode", "DCTDecode"}, false},
		"black, white":  {types.Dict{"BitsPerComponent": types.Integer(1)}, []string{"FlateDecode"}, false},
		"stencil":       {types.Dict{"ImageMask": types.Boolean(true)}, nil, false},
		"not a picture": {types.Dict{"Subtype": types.Name("Form")}, nil, false},
	} {
		if c.dict["Subtype"] == nil {
			c.dict["Subtype"] = types.Name("Image")
		}
		sd := types.StreamDict{Dict: c.dict}
		for _, f := range c.filter {
			sd.FilterPipeline = append(sd.FilterPipeline, types.PDFFilter{Name: f})
		}
		if got := lossless(sd); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
