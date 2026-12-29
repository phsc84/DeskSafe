package pdfa

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/phsc84/desksafe/internal/ghostscript"
	"github.com/phsc84/desksafe/internal/pdf"
)

// TestHiddenStaysHidden: what a layer hides can't be seen in the converted file, and what it shows can (SF-73);
// fields without a look have readable text (SF-74).
func TestHiddenStaysHidden(t *testing.T) {
	drawing := func(layer string) string {
		return "<</Type/XObject/Subtype/Form/BBox[0 0 100 100]" + layer + "/Length 27>>stream\n0 0 1 rg 0 0 100 100 re f  \nendstream"
	}
	marks := "/A Do 1 0 0 1 100 0 cm /B Do 1 0 0 1 100 0 cm /C Do 1 0 0 1 100 0 cm /OC/M BDC 0 0 1 rg 0 0 100 100 re f EMC 1 0 0 1 100 0 cm /D Do"
	in := withObjects(t,
		"<</Type/Catalog/Pages 2 0 R/OCProperties<</OCGs[5 0 R 6 0 R]/D<</OFF[5 0 R]/AS[]>>>>>>",
		"<</Type/Pages/Count 1/Kids[3 0 R]>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 600 100]/Contents 4 0 R/Resources<</Properties<</M 7 0 R>>/XObject<</A 8 0 R/B 9 0 R/C 10 0 R/D 11 0 R>>>>/Annots[12 0 R]>>",
		"<</Length 135>>stream\n"+marks+strings.Repeat(" ", 135-len(marks))+"\nendstream",
		"<</Type/OCG/Name(hidden)>>", "<</Type/OCG/Name(shown)>>", "<</Type/OCMD/OCGs[5 0 R]>>",
		drawing("/OC 5 0 R"), drawing("/OC<</Type/OCMD/VE[/Not 6 0 R]>>"), drawing("/OC 7 0 R"), drawing("/OC 6 0 R"),
		"<</Type/Annot/Subtype/Square/F 4/Rect[500 0 600 100]/OC 7 0 R/AP<</N 13 0 R>>>>", drawing(""))
	a, err := Analyze(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(a.Losses, "layers for printing are missing in the new file") {
		t.Errorf("losses %q", a.Losses)
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "out.pdf")
	if r, err := Convert(t.Context(), in, out, dir); err != nil || len(r.Failed) > 0 {
		t.Fatal(r, err)
	}
	pc, _, err := pdf.Read(t.Context(), out, pdf.Config) // Ghostscript itself always shows notes, other programs don't
	if err != nil {
		t.Fatal(err)
	}
	kept := false
	for _, x := range pc.Table {
		if d, ok := x.Object.(types.Dict); ok && d["Subtype"] == types.Name("Square") {
			layer, err := pc.DereferenceDict(d["OC"])
			kept = err == nil && layer["Type"] == types.Name("OCG")
		}
	}
	if !kept {
		t.Error("the note isn't on a layer")
	}
	if err := ghostscript.Run(t.Context(), ghostscript.Job{Dir: dir, ReadOnly: map[string]string{"in.pdf": out},
		Args: []string{"-sDEVICE=ppmraw", "-r7.2", "-sOutputFile=/work/page.ppm", "/work/in.pdf"}}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "page.ppm"))
	if err != nil || len(b) < 60*10*3 {
		t.Fatal(len(b), err)
	}
	b = b[len(b)-60*10*3:]
	for i, name := range []string{"on a layer", "a condition with not", "a condition", "marked content", "shown"} {
		at := (5*60 + i*10 + 5) * 3
		if blue := b[at] == 0 && b[at+2] == 255; blue != (name == "shown") {
			t.Errorf("%s: %v", name, b[at:at+3])
		}
	}
}

// TestFieldsWithoutLook: the page says that the text of such fields is drawn anew, or can't be (SF-74).
func TestFieldsWithoutLook(t *testing.T) {
	for v, c := range map[string]struct{ warning, loss string }{
		"(a)":        {"may look different", "form fields may no longer be editable"},
		"<FEFF0391>": {"it will be wrong in the new file", "the text of some form fields is wrong in the new file"},
	} {
		a, err := Analyze(t.Context(), withAnnotations(t, "/AcroForm<</Fields[6 0 R]/DA(/F 9 Tf)>>", "<</Type/Annot/Subtype/Widget/T(f)/FT/Tx/DA(/F 9 Tf)/V"+v+"/Rect[0 0 9 9]/F 4>>"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(a.Warnings, "\n"), c.warning) || !slices.Contains(a.Losses, c.loss) {
			t.Errorf("%s: %q, %q", v, a.Warnings, a.Losses)
		}
	}
}

// TestPagesStayTurned: a page keeps its direction, whichever way its text runs (SF-77).
func TestPagesStayTurned(t *testing.T) {
	text := func(matrix string) string {
		s := "BT /F 20 Tf " + matrix + " Tm (Some text) Tj ET"
		return fmt.Sprintf("<</Length %d>>stream\n%s\nendstream", len(s), s)
	}
	in := withObjects(t, "<</Type/Catalog/Pages 2 0 R>>",
		"<</Type/Pages/Count 3/Kids[3 0 R 4 0 R 5 0 R]/MediaBox[0 0 200 300]/Resources<</Font<</F 6 0 R>>>>>>",
		"<</Type/Page/Parent 2 0 R/Rotate 90/Contents 7 0 R>>", "<</Type/Page/Parent 2 0 R/Contents 8 0 R>>", "<</Type/Page/Parent 2 0 R/Contents 7 0 R>>",
		"<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>", text("1 0 0 1 20 100"), text("0 1 -1 0 100 20"))
	dir := t.TempDir()
	out := filepath.Join(dir, "out.pdf")
	if _, err := Convert(t.Context(), in, out, dir); err != nil {
		t.Fatal(err)
	}
	was, err := pdf.Pages(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	if is, err := pdf.Pages(t.Context(), out); err != nil || !slices.Equal(is, was) {
		t.Errorf("pages of %v, want %v, %v", is, was, err)
	}
}

// TestFieldsKept: fields that aren't marked for printing, and those that don't say their state, are still there (SF-78).
func TestFieldsKept(t *testing.T) {
	const blue = "<</Type/XObject/Subtype/Form/BBox[0 0 100 100]/Length 27>>stream\n0 0 1 rg 0 0 100 100 re f  \nendstream"
	field := func(at int, more string) string {
		return fmt.Sprintf("<</Type/Annot/Rect[%d 0 %d 100]%s>>", at, at+100, more)
	}
	in := withObjects(t, "<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Count 1/Kids[3 0 R]>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 500 100]/Annots[4 0 R 5 0 R 6 0 R 7 0 R]>>",
		field(0, "/Subtype/Widget/T(a)/FT/Tx/V(a)/AP<</N 8 0 R>>"),
		field(100, "/Subtype/Widget/T(b)/FT/Btn/V/Yes/F 4/AP<</N<</Yes 8 0 R>>>>"),
		field(200, "/Subtype/Stamp/F 4/AP<</N<</Off 8 0 R>>>>"),
		field(300, "/Subtype/Widget/T(c)/FT/Tx/V(a)/F 36/AP<</N 8 0 R>>"), blue)
	a, err := Analyze(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(a.Warnings, "\n"), "only seen when printed") {
		t.Errorf("warnings %q", a.Warnings)
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "out.pdf")
	if r, err := Convert(t.Context(), in, out, dir); err != nil || len(r.Failed) > 0 {
		t.Fatal(r, err)
	}
	if err := ghostscript.Run(t.Context(), ghostscript.Job{Dir: dir, ReadOnly: map[string]string{"in.pdf": out},
		Args: []string{"-sDEVICE=ppmraw", "-r7.2", "-sOutputFile=/work/page.ppm", "/work/in.pdf"}}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "page.ppm"))
	if err != nil || len(b) < 50*10*3 {
		t.Fatal(len(b), err)
	}
	b = b[len(b)-50*10*3:]
	for i, name := range []string{"not printed", "its value", "a stamp", "only printed", "nothing"} {
		at := (5*50 + i*10 + 5) * 3
		if there := b[at] == 0 && b[at+2] == 255; there != (name != "nothing") {
			t.Errorf("%s: %v", name, b[at:at+3])
		}
	}
}

// TestPicturesOnLayers: a picture that names its layer itself is seen when the layer is shown, or when the document
// has no list of layers (SF-83).
func TestPicturesOnLayers(t *testing.T) {
	picture := func(layer string) string {
		return "<</Type/XObject/Subtype/Image/Width 1/Height 1/BitsPerComponent 8/ColorSpace/DeviceRGB" + layer + "/Length 3>>stream\n\x00\x00\xff\nendstream"
	}
	const marks = "q 100 0 0 100 0 0 cm /A Do Q q 100 0 0 100 100 0 cm /B Do Q q 100 0 0 100 200 0 cm /C Do Q"
	const look = "<</Type/XObject/Subtype/Form/BBox[0 0 100 100]/Length 27>>stream\n0 0 1 rg 0 0 100 100 re f  \nendstream"
	for name, c := range map[string]struct {
		list string
		seen [5]bool
	}{
		"listed":   {"/OCProperties<</OCGs[5 0 R 6 0 R]/D<</OFF[5 0 R]>>>>", [5]bool{false, true, true, true, true}},
		"unlisted": {"", [5]bool{true, true, true, true, true}},
	} {
		in := withObjects(t,
			"<</Type/Catalog/Pages 2 0 R"+c.list+">>", "<</Type/Pages/Count 1/Kids[3 0 R]>>",
			"<</Type/Page/Parent 2 0 R/MediaBox[0 0 500 100]/Contents 4 0 R/Resources<</XObject<</A 7 0 R/B 8 0 R/C 9 0 R>>>>/Annots[10 0 R 11 0 R]>>",
			fmt.Sprintf("<</Length %d>>stream\n%s\nendstream", len(marks), marks),
			"<</Type/OCG/Name(hidden)>>", "<</Type/OCG/Name(shown)>>",
			picture("/OC 5 0 R"), picture("/OC 6 0 R"), picture(""),
			"<</Type/Annot/Subtype/Square/F 4/Rect[300 0 400 100]/OC 6 0 R/AP<</N 12 0 R>>>>",
			"<</Type/Annot/Subtype/Widget/FT/Btn/T(b)/F 4/Rect[400 0 500 100]/OC 6 0 R/AP<</N 12 0 R>>>>", look)
		dir := t.TempDir()
		out := filepath.Join(dir, "out.pdf")
		if r, err := Convert(t.Context(), in, out, dir); err != nil || len(r.Failed) > 0 {
			t.Fatal(name, r, err)
		}
		if err := ghostscript.Run(t.Context(), ghostscript.Job{Dir: dir, ReadOnly: map[string]string{"in.pdf": out},
			Args: []string{"-sDEVICE=ppmraw", "-r7.2", "-sOutputFile=/work/page.ppm", "/work/in.pdf"}}); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(dir, "page.ppm"))
		if err != nil || len(b) < 50*10*3 {
			t.Fatal(len(b), err)
		}
		b = b[len(b)-50*10*3:]
		for i, seen := range c.seen {
			at := (5*50 + i*10 + 5) * 3
			if blue := b[at] == 0 && b[at+2] == 255; blue != seen {
				t.Errorf("%s, %d: %v", name, i, b[at:at+3])
			}
		}
	}
}

// TestMaskInGrey: a mask that names the colour around its picture in grey can be converted (SF-85).
func TestMaskInGrey(t *testing.T) {
	const marks = "/G gs 1 0 0 rg 0 0 200 200 re f"
	in := withObjects(t, "<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Count 1/Kids[3 0 R]>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 200]/Contents 4 0 R/Resources<</ExtGState<</G<</SMask<</S/Luminosity/G 5 0 R/BC[0]>>>>>>>>>>",
		fmt.Sprintf("<</Length %d>>stream\n%s\nendstream", len(marks), marks),
		"<</Type/XObject/Subtype/Form/BBox[0 0 200 200]/Group<</S/Transparency/CS/DeviceGray>>/Length 25>>stream\n.7 g 50 50 100 100 re f  \nendstream")
	dir := t.TempDir()
	if r, err := Convert(t.Context(), in, filepath.Join(dir, "out.pdf"), dir); err != nil || len(r.Failed) > 0 {
		t.Fatal(r, err)
	}
}
