package pdf

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// withLayers is document with two layers, 90 hidden and 91 shown unless state says something else, and one drawing
// (X12, on pages 1 and 2) and one list of properties (P2) that depend on them.
func withLayers(t *testing.T, state, drawing, properties string) string {
	t.Helper()
	return documentWith(t, map[int]string{
		1:  "<</Type/Catalog/Pages 2 0 R/AcroForm 40 0 R/OCProperties<</OCGs[27 0 R 28 0 R]/D<<" + state + ">>>>>>",
		24: "<</Type/XObject/Subtype/Form/BBox[0 0 9 9]/Matrix[2 0 0 2 0 0]" + drawing + "/Length 16>>stream\n% SHARED picture\nendstream",
		26: properties, 27: "<</Type/OCG/Name(first)/Usage<</View<</ViewState/OFF>>>>>>", 28: "<</Type/OCG/Name(second)>>",
	})
}

// shownBy follows the drawing X12 of a prepared copy to its layer, and reports whether that is shown.
func shownBy(t *testing.T, pc *model.Context, form types.StreamDict) bool {
	t.Helper()
	res := must(pc.DereferenceDict(form.Dict["Resources"]))
	layer, ok := must(pc.DereferenceDict(res["Properties"]))["Layer"].(types.IndirectRef)
	if form.Dict["OC"] != nil || !ok || form.Dict["Matrix"] == nil {
		t.Fatalf("the drawing is still on a layer: %v", form.Dict)
	}
	inner, _, err := pc.DereferenceStreamDict(must(pc.DereferenceDict(res["XObject"]))["Drawing"])
	if err != nil || inner == nil || inner.Dict["OC"] != nil || inner.Dict["Matrix"] != nil {
		t.Fatalf("the drawing in it: %v %v", inner, err)
	}
	if d := must(pc.DereferenceDict(layer)); d.Type() == nil || *d.Type() != "OCG" {
		t.Fatalf("no layer: %v", d)
	}
	list := must(layersOf(pc))
	if !slices.Contains(must(pc.DereferenceArray(list["OCGs"])), types.Object(layer)) {
		t.Error("the layer isn't in the list")
	}
	state := must(pc.DereferenceDict(list["D"]))
	if state["ON"] != nil || state["AS"] != nil {
		t.Errorf("state %v", state)
	}
	return !slices.Contains(must(pc.DereferenceArray(state["OFF"])), types.Object(layer))
}

// TestPlainLayers: what a layer or a condition hides stays hidden, and what it shows stays visible (SF-73).
func TestPlainLayers(t *testing.T) {
	const off, group = "/OFF[27 0 R]", "/OC<</Type/OCMD/OCGs"
	for name, c := range map[string]struct {
		state, drawing string
		shown          bool
	}{
		"hidden":                {off, "/OC 27 0 R", false},
		"shown":                 {off, "/OC 28 0 R", true},
		"all are off":           {"/BaseState/OFF/ON[28 0 R]", "/OC 27 0 R", false},
		"all but one":           {"/BaseState/OFF/ON[28 0 R]", "/OC 28 0 R", true},
		"condition, one":        {off, group + " 27 0 R>>", false},
		"condition, list of 1":  {off, group + "[27 0 R null]/P/AllOn>>", false},
		"any on":                {off, group + "[27 0 R 28 0 R]>>", true},
		"all on":                {off, group + "[27 0 R 28 0 R]/P/AllOn>>", false},
		"all on, are":           {"", group + "[27 0 R 28 0 R]/P/AllOn>>", true},
		"any off":               {off, group + "[27 0 R 28 0 R]/P/AnyOff>>", true},
		"any off, none":         {"", group + "[27 0 R 28 0 R]/P/AnyOff>>", false},
		"all off":               {off, group + "[27 0 R 28 0 R]/P/AllOff>>", false},
		"all off, are":          {off, group + "[27 0 R]/P/AllOff>>", true},
		"no layer":              {off, group + "[]>>", true},
		"not":                   {off, "/OC<</Type/OCMD/VE[/Not 27 0 R]>>", true},
		"not, shown":            {off, "/OC<</Type/OCMD/VE[/Not 28 0 R]>>", false},
		"and":                   {off, "/OC<</Type/OCMD/VE[/And 28 0 R 27 0 R]>>", false},
		"and, nested":           {off, "/OC<</Type/OCMD/VE[/And 28 0 R[/Not 27 0 R]]>>", true},
		"or":                    {off, "/OC<</Type/OCMD/VE[/Or 27 0 R 28 0 R]>>", true},
		"or, none":              {off, "/OC<</Type/OCMD/VE[/Or 27 0 R 27 0 R]>>", false},
		"only printed":          {"/AS[<</Event/View/Category[/View]/OCGs[27 0 R 28 0 R]>>]", "/OC 27 0 R", false},
		"other for the printer": {"/AS[<</Event/Print/Category[/Print]/OCGs[27 0 R]>>]", "/OC 27 0 R", true},
	} {
		t.Run(name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "plain.pdf")
			if written, _, err := Plain(t.Context(), withLayers(t, c.state, c.drawing, "<<>>"), out); err != nil || !written {
				t.Fatal(written, err)
			}
			pc, _, err := Read(t.Context(), out, plainConf)
			if err != nil {
				t.Fatal(err)
			}
			d, _, _, err := pc.PageDict(t.Context(), 1, false)
			if err != nil {
				t.Fatal(err)
			}
			pages := must(pc.DereferenceDict(d["Parent"]))
			drawings := must(pc.DereferenceDict(must(pc.DereferenceDict(pages["Resources"]))["XObject"]))
			form, _, err := pc.DereferenceStreamDict(drawings["X12"])
			if err != nil {
				t.Fatal(err)
			}
			if got := shownBy(t, pc, *form); got != c.shown {
				t.Errorf("shown %v, want %v", got, c.shown)
			}
			if !strings.Contains(text(t, out), "SHARED picture") {
				t.Error("the drawing is gone")
			}
		})
	}
}

// TestEmptyCondition: a condition with an empty list, which pdfcpu lets pass in a page's content, hides nothing (SF-89).
func TestEmptyCondition(t *testing.T) {
	for _, list := range []string{"[]", "[/And 28 0 R[]]"} {
		out := filepath.Join(t.TempDir(), "plain.pdf")
		if _, _, err := Plain(t.Context(), withLayers(t, "/OFF[27 0 R]", "", "<</Type/OCMD/VE"+list+">>"), out); err != nil {
			t.Errorf("%s: %v", list, err)
		}
	}
}

// TestPlainContent: a part of a page's content that depends on a condition names a layer afterwards; what names one
// already stays, and then there is no copy.
func TestPlainContent(t *testing.T) {
	out := filepath.Join(t.TempDir(), "plain.pdf")
	if written, _, err := Plain(t.Context(), withLayers(t, "/OFF[27 0 R]", "", "<</Type/OCMD/OCGs[27 0 R]>>"), out); err != nil || !written {
		t.Fatal(written, err)
	}
	pc, _, err := Read(t.Context(), out, plainConf)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range pc.Table {
		d, _ := x.Object.(types.Dict)
		if res, _ := pc.DereferenceDict(d["Resources"]); res["Properties"] != nil {
			if g := must(pc.DereferenceDict(must(pc.DereferenceDict(res["Properties"]))["P2"])); g.Type() == nil || *g.Type() != "OCG" {
				t.Errorf("the content names %v", g)
			}
		}
	}
	for name, in := range map[string]string{
		"no layers":     documentWith(t, map[int]string{40: "<</Fields[]>>"}),
		"direct layers": withLayers(t, "/Name(a)/OFF[27 0 R]", "", "<</Type/OCG/Name(x)>>"),
	} {
		if name == "no layers" { // the fields of document say no look
			in = "testdata/five-pages.pdf"
		}
		pc, _, err := Read(t.Context(), in, plainConf)
		if err != nil {
			t.Fatal(err)
		}
		if changed, err := plainLayers(t.Context(), pc); changed || err != nil {
			t.Errorf("%s: changed %v, %v", name, changed, err)
		}
		if ScreenOrPrint(pc) {
			t.Errorf("%s: only for the screen", name)
		}
	}
	if written, _, err := Plain(t.Context(), "testdata/five-pages.pdf", out); written || err != nil {
		t.Error("a copy without need", written, err)
	}
}

// TestPlainText: the text of fields without a look is written in the encoding of their fonts (SF-74).
func TestPlainText(t *testing.T) {
	const field = "<</Type/Annot/Subtype/Widget/T(f1)/Rect[0 0 9 9]/P 3 0 R/DA(/F1 9 Tf)"
	for name, c := range map[string]struct {
		more       string
		want       types.Object // nil: stays as it is
		all, wrong int
	}{
		"Unicode":        {"/FT/Tx/V<FEFF004D00FC20AC>", types.HexLiteral("4dfc80"), 1, 0},
		"the Euro":       {"/FT/Tx/V(5 \xa0)", types.HexLiteral("352080"), 1, 0},
		"a choice":       {"/FT/Ch/V(yes)", types.HexLiteral("796573"), 1, 0},
		"damaged":        {"/FT/Tx/V<FEFFD800>", nil, 1, 1},
		"Greek":          {"/FT/Tx/V<FEFF039103B2>", nil, 1, 1},
		"several":        {"/FT/Ch/V[(a)(b)]", nil, 1, 1},
		"empty":          {"/FT/Tx/V<FEFF>", types.HexLiteral(""), 0, 0},
		"nothing":        {"/FT/Tx", nil, 0, 0},
		"a button":       {"/FT/Btn/V/On", nil, 0, 0},
		"it has a look":  {"/FT/Tx/V<FEFF004D>/AP<</N 21 0 R>>", nil, 0, 0},
		"only when down": {"/FT/Tx/V(a)/AP<</D 21 0 R>>", types.HexLiteral("61"), 1, 0},
	} {
		in := documentWith(t, map[int]string{41: field + c.more + ">>", 43: "<<>>", 46: "<<>>", 44: "<<>>", 45: "<<>>", 40: "<</Fields[41 0 R]>>"})
		pc, _, err := Read(t.Context(), in, plainConf)
		if err != nil {
			t.Fatal(name, err)
		}
		if l := LooksOf(pc); l.Undrawn != c.all || l.Wrong != c.wrong {
			t.Errorf("%s: %+v", name, l)
		}
		d := pc.Table[41].Object.(types.Dict)
		before := d["V"]
		if changed := plainText(pc); changed != (c.want != nil) || changed && d["V"] != c.want {
			t.Errorf("%s: %v, %v", name, changed, d["V"])
		} else if !changed && before != nil && d["V"].PDFString() != before.PDFString() {
			t.Errorf("%s: changed to %v", name, d["V"])
		}
	}
	// The value stands in the field above.
	pc, _, err := Read(t.Context(), document(t), plainConf)
	if err != nil {
		t.Fatal(err)
	}
	if l := LooksOf(pc); l.Undrawn != 4 || l.Wrong != 0 {
		t.Errorf("%+v", l)
	}
}

// TestPlainLooks: what is on the screen is marked as printed, and says which of its pictures it shows (SF-78).
func TestPlainLooks(t *testing.T) {
	const states = "/AP<</N<</Yes 21 0 R/Off 21 0 R" + ">>" + ">>"
	for name, c := range map[string]struct {
		field       string
		flags       int
		state       types.Object
		lost, print int
	}{
		"marked":               {"/Subtype/Widget/FT/Tx/F 4", 4, nil, 0, 0},
		"not printed":          {"/Subtype/Widget/FT/Tx", 4, nil, 1, 0},
		"locked, not printed":  {"/Subtype/Widget/FT/Tx/F 128", 132, nil, 1, 0},
		"hidden":               {"/Subtype/Widget/FT/Tx/F 2", 2, nil, 0, 0},
		"hidden, printed":      {"/Subtype/Widget/FT/Tx/F 38", 38, nil, 0, 0},
		"only printed":         {"/Subtype/Widget/FT/Tx/F 36", 36, nil, 0, 1},
		"never seen":           {"/Subtype/Widget/FT/Tx/F 32", 32, nil, 0, 0},
		"a note":               {"/Subtype/Stamp/F 128", 128, nil, 0, 0},
		"has a state":          {"/Subtype/Widget/FT/Btn/F 4/V/Yes/AS/Off" + states, 4, types.Name("Off"), 0, 0},
		"its value":            {"/Subtype/Widget/FT/Btn/F 4/V/Yes" + states, 4, types.Name("Yes"), 1, 0},
		"a value without look": {"/Subtype/Widget/FT/Btn/F 4/V/No" + states, 4, types.Name("Off"), 1, 0},
		"no value":             {"/Subtype/Stamp/F 4" + states, 4, types.Name("Off"), 1, 0},
		"one picture":          {"/Subtype/Stamp/F 4/AP<</N 21 0 R>>", 4, nil, 0, 0},
	} {
		in := documentWith(t, map[int]string{41: "<</Type/Annot/T(f1)/DA(/F1 9 Tf)/Rect[0 0 9 9]/P 3 0 R" + c.field + ">>",
			43: "<<>>", 46: "<<>>", 44: "<<>>", 45: "<<>>", 40: "<</Fields[41 0 R]>>"})
		pc, _, err := Read(t.Context(), in, plainConf)
		if err != nil {
			t.Fatal(name, err)
		}
		if l := LooksOf(pc); l.Lost != c.lost || l.PrintedOnly != c.print {
			t.Errorf("%s: %+v", name, l)
		}
		d := pc.Table[41].Object.(types.Dict)
		if changed := plainLooks(pc); changed != (c.lost > 0) || flags(d) != c.flags || d["AS"] != c.state {
			t.Errorf("%s: %v, %d, %v", name, changed, flags(d), d["AS"])
		}
	}
}

// TestIncompleteSignature: a file whose signature lacks what it may lack can be changed (SF-75).
func TestIncompleteSignature(t *testing.T) {
	for _, v := range []string{"/Contents<00>/ByteRange[0 1 2 3]/Filter/Adobe.PPKLite/SubFilter/adbe.pkcs7.detached",
		"/Contents<00>/ByteRange 28 0 R/Type/Sig/Filter/Adobe.PPKLite/SubFilter/adbe.pkcs7.detached"} {
		in := documentWith(t, map[int]string{27: "<<" + v + ">>", 28: "[0 1 2 3]",
			43: "<</Type/Annot/Subtype/Widget/FT/Sig/T(s)/V 27 0 R/Rect[0 0 9 9]/P 4 0 R>>"})
		out := filepath.Join(t.TempDir(), "out.pdf")
		if _, err := Compress(t.Context(), in, out, Lossless, nil); err != nil {
			t.Error("compressed:", err)
		}
		edit(t, in, PageEdit{2, 0}, PageEdit{1, 0}, PageEdit{3, 0})
		merged(t, false, in, "testdata/five-pages.pdf")
	}
}
