package pdfa

import (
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
	if !slices.Contains(a.Losses, "layers for printing are removed") {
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
		"<FEFF0391>": {"it will be wrong in the new file", "the text of form fields is wrong"},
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
