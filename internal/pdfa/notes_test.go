package pdfa

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/phsc84/desksafe/internal/pdf"
)

func withNote(t *testing.T, note string) string {
	t.Helper()
	return withObjects(t, "<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Count 1/Kids[3 0 R]>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 300 300]/Annots[4 0 R]>>", "<</Type/Annot/Rect[10 10 90 90]"+note+">>",
		stream("/Type/XObject/Subtype/Form/BBox[0 0 80 80]", "1 0 0 rg 0 0 80 80 re f"))
}

// TestNotes: the new file has notes only as PDF/A allows them, and what it can't have is told before (SF-146, SF-148).
func TestNotes(t *testing.T) {
	const removed, silent = "notes, links or media are missing in the new file", "comments on marks are missing in the new file"
	const unfit = "notes and links as PDF/A allows them"
	const look = "/AP<</N 5 0 R>>"
	for name, c := range map[string]struct {
		note, lost, failed string
		there              int
	}{
		"a note without a symbol":  {"/Subtype/Text/F 4/Contents(Hello)", "", "", 1},
		"hidden":                   {"/Subtype/Stamp/F 6/Contents(Hello)" + look, removed, "", 0},
		"only printed":             {"/Subtype/Stamp/F 36/Contents(Hello)" + look, "", "", 1},
		"insertion":                {"/Subtype/Caret/F 4/Contents(Hello)" + look, silent, "", 0},
		"insertion, in hex":        {"/Subtype/Caret/F 4/Contents<FEFF0041>" + look, silent, "", 0},
		"insertion, in an object":  {"/Subtype/Caret/F 4/Contents 6 0 R" + look, silent, "", 0},
		"insertion, says nothing":  {"/Subtype/Caret/F 4" + look, "", "", 0},
		"insertion, empty":         {"/Subtype/Caret/F 4/Contents()" + look, "", "", 0},
		"insertion, empty in hex":  {"/Subtype/Caret/F 4/Contents<feff>" + look, "", "", 0},
		"a circle without picture": {"/Subtype/Circle/F 4/Contents(Hello)", "", unfit, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := withNote(t, c.note)
			a, err := Analyze(t.Context(), in)
			if err != nil {
				t.Fatal(err)
			}
			for _, l := range []string{removed, silent} {
				if slices.Contains(a.Losses, l) != (l == c.lost) {
					t.Errorf("said before: %q", a.Losses)
				}
			}
			dir := t.TempDir()
			out := filepath.Join(dir, "out.pdf")
			r, err := Convert(t.Context(), in, out, dir)
			if err != nil {
				t.Fatal(err)
			}
			if want := slices.DeleteFunc([]string{c.failed}, func(s string) bool { return s == "" }); !slices.Equal(r.Failed, want) {
				t.Errorf("failed %q, want %q", r.Failed, want)
			}
			pc, _, err := pdf.Read(t.Context(), out, pdf.Config)
			if err != nil {
				t.Fatal(err)
			}
			n := 0
			for _, x := range pc.Table {
				if d, ok := x.Object.(interface{ Subtype() *string }); ok && !x.Free && d.Subtype() != nil &&
					slices.Contains([]string{"Text", "Stamp", "Caret", "Circle"}, *d.Subtype()) {
					n++
				}
			}
			if n != c.there {
				t.Errorf("%d notes in the new file, want %d", n, c.there)
			}
		})
	}
}

// TestShapeForEveryLetter: a letter that its font doesn't have is named, as the file isn't valid with it (SF-147).
func TestShapeForEveryLetter(t *testing.T) {
	const name = "a shape for every letter"
	out := fivePages
	r, err := check(t.Context(), nil, out)
	if err != nil || slices.Contains(r.Failed, name) {
		t.Fatal(r, err)
	}
	bad := withObjects(t, "<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Count 1/Kids[3 0 R]>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 300 300]/Contents 4 0 R/Resources<</Font<</F 5 0 R>>>>>>", stream("", "BT/F 9 Tf<0000>Tj ET"),
		"<</Type/Font/Subtype/Type0/BaseFont/A/Encoding/Identity-H/DescendantFonts[6 0 R]>>",
		"<</Type/Font/Subtype/CIDFontType2/BaseFont/A/CIDSystemInfo<</Registry(Adobe)/Ordering(Identity)/Supplement 0>>/FontDescriptor 7 0 R/W[0[500]]>>",
		"<</Type/FontDescriptor/FontName/A/Flags 4/FontBBox[0 0 9 9]/ItalicAngle 0/Ascent 9/Descent 0/CapHeight 9/StemV 1>>")
	if r, err = check(t.Context(), nil, bad); err != nil || !slices.Contains(r.Failed, name) {
		t.Fatal(r, err)
	}
}
