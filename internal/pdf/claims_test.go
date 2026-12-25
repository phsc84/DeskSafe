package pdf

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// archived is document, which says that it is PDF/A.
func archived(t *testing.T) string {
	return documentWith(t, map[int]string{70: streamObject("/Type/Metadata/Subtype/XML", `<rdf:Description pdfaid:part="2" pdfaid:conformance="B"/>`)})
}

// TestNoFalseClaims: a new file doesn't say of itself what was true of one that it was made from: that it is
// PDF/A (SF-50), and what a screen reader reads or how the pages are called (SF-53).
func TestNoFalseClaims(t *testing.T) {
	in := archived(t)
	if info := must(Open(t.Context(), in)); !info.Archive || !info.Form || info.Calculates {
		t.Errorf("%+v", info)
	}
	if info := must(Open(t.Context(), fivePages)); info.Archive || info.Form || info.Calculates {
		t.Errorf("%+v", info)
	}
	dir := t.TempDir()
	sorted, smaller := filepath.Join(dir, "sorted.pdf"), filepath.Join(dir, "smaller.pdf")
	must(Rearrange(t.Context(), in, sorted, []PageEdit{{Page: 2}, {Page: 1}, {Page: 3}}))
	must(Compress(t.Context(), in, smaller, Lossless, nil))
	for _, f := range []string{sorted, smaller, merged(t, false, in, fivePages), merged(t, true, in, in)} {
		if info := must(Open(t.Context(), f)); info.Archive || bytes.Contains(must(os.ReadFile(f)), []byte("pdfaid")) {
			t.Errorf("%s says that it is PDF/A", filepath.Base(f))
		}
	}
	root := must(must(api.ReadContextFile(t.Context(), merged(t, false, in, fivePages))).Catalog())
	for _, k := range []string{"StructTreeRoot", "MarkInfo", "PageLabels"} {
		if root[k] != nil {
			t.Errorf("%s of the first file is there", k)
		}
	}
}

// TestLayersOfTheSameName: what is drawn on a hidden layer of one file stays on it when another file has the same
// drawing on a visible one with the same name (SF-51).
func TestLayersOfTheSameName(t *testing.T) {
	in := func(states string) string {
		return documentWith(t, map[int]string{
			1:  "<</Type/Catalog/Pages 2 0 R/OCProperties<</OCGs[74 0 R 75 0 R]/D<<" + states + ">>>>>>",
			3:  "<</Type/Page/Parent 2 0 R/Contents 11 0 R/Resources<</XObject<</X1 21 0 R>>>>>>",
			4:  "<</Type/Page/Parent 2 0 R/Contents 11 0 R/Resources<</XObject<</X1 22 0 R>>>>>>",
			26: "<</Type/OCG/Name(unused)>>",
			21: streamObject("/Type/XObject/Subtype/Form/BBox[0 0 9 9]/OC 74 0 R", "0 0 9 9 re f"),
			22: streamObject("/Type/XObject/Subtype/Form/BBox[0 0 9 9]/OC 75 0 R", "0 0 9 9 re f"),
			74: "<</Type/OCG/Name(Draft)>>",
			75: "<</Type/OCG/Name(Draft)>>",
		})
	}
	hidden := func(f string) (out []int) {
		pc := must(api.ReadContextFile(t.Context(), f))
		props := must(pc.DereferenceDict(must(pc.Catalog())["OCProperties"]))
		off := must(pc.DereferenceArray(must(pc.DereferenceDict(props["D"]))["OFF"]))
		for i := 1; i <= pc.PageCount; i++ {
			d, _, _, err := pc.PageDict(t.Context(), i, false)
			if err != nil {
				t.Fatal(err)
			}
			res := must(pc.DereferenceDict(d["Resources"]))
			drawn := must(pc.DereferenceDict(res["XObject"]))["X1"]
			if drawn == nil {
				continue
			}
			sd, _, err := pc.DereferenceStreamDict(drawn)
			if err != nil {
				t.Fatal(err)
			}
			if slices.Contains(off, sd.Dict["OC"]) {
				out = append(out, i)
			}
			if g := must(pc.DereferenceDict(sd.Dict["OC"])); len(g) != 2 {
				t.Errorf("layer of page %d: %v", i, g)
			}
		}
		return out
	}
	if got := hidden(merged(t, true, in(""), in("/OFF[74 0 R]"))); !slices.Equal(got, []int{4}) {
		t.Errorf("merged: hidden on pages %v, want 4", got)
	}
	out := filepath.Join(t.TempDir(), "smaller.pdf")
	must(Compress(t.Context(), in("/OFF[75 0 R]"), out, Lossless, nil))
	if got := hidden(out); !slices.Equal(got, []int{2}) {
		t.Errorf("smaller: hidden on pages %v, want 2", got)
	}
}

// scriptsOf returns the scripts in f that can still run, and how many fields are in the order of calculation.
func scriptsOf(t *testing.T, f string) (out []string, order int) {
	t.Helper()
	pc := must(api.ReadContextFile(t.Context(), f))
	if err := api.ValidateContext(t.Context(), pc); err != nil {
		t.Fatal(err)
	}
	add := func(o types.Object) {
		if d, err := pc.DereferenceDict(o); err == nil && d != nil && d["JS"] != nil {
			if sd, _, err := pc.DereferenceStreamDict(d["JS"]); err == nil && sd != nil {
				if err := sd.DecodeWithLimit(maxDecoded); err != nil {
					t.Fatal(err)
				}
				out = append(out, string(sd.Content))
			} else {
				out = append(out, must(pc.DereferenceText(d["JS"])))
			}
		}
	}
	for _, x := range pc.Table {
		if d, ok := x.Object.(types.Dict); ok && d["Subtype"] == types.Name("Widget") {
			add(d["A"])
			for _, a := range must(pc.DereferenceDict(d["AA"])) {
				add(a)
			}
		}
	}
	if tree := pc.Names["JavaScript"]; tree != nil {
		if err := tree.Process(t.Context(), pc.XRefTable, func(_ *model.XRefTable, _ string, v *types.Object) error {
			add(*v)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(out)
	form := must(pc.DereferenceDict(must(pc.Catalog())["AcroForm"]))
	return out, len(must(pc.DereferenceArray(form["CO"])))
}

// TestMergeCalculations: the fields of the second form get other names, so its scripts must not calculate with
// those of the first (SF-52).
func TestMergeCalculations(t *testing.T) {
	const sum, format = `AFSimple_Calculate("SUM", ["namePAGE2"]);`, "AFNumber_Format(2, 0, 0, 0, '', true);"
	const other, plain = "/* getField */ event.value = 1;", "event.value = 2;"
	text := func(js string) string { return "(" + strings.NewReplacer("(", `\(`, ")", `\)`).Replace(js) + ")" }
	in := func(names string) string {
		return documentWith(t, map[int]string{
			1:  "<</Type/Catalog/Pages 2 0 R/AcroForm 40 0 R/Names<</JavaScript<</Names[" + names + "]>>>>>>",
			41: "<</Type/Annot/Subtype/Widget/FT/Tx/T(total)/V(5)/AA<</C<</S/JavaScript/JS" + text(sum) + ">>/F<</S/JavaScript/JS" + text(format) + ">>>>/Rect[0 0 9 9]/P 3 0 R>>",
			43: "<</Type/Annot/Subtype/Widget/FT/Tx/T(namePAGE2)/V(5)/AA<</C 77 0 R>>/Rect[0 0 9 9]/P 4 0 R>>",
			76: streamObject("", other),
			77: "<</S/JavaScript/JS" + text(plain) + ">>",
			78: "<</S/JavaScript/JS 76 0 R>>",
		})
	}
	form := in("(a)78 0 R(b)77 0 R")
	if info := must(Open(t.Context(), form)); !info.Form || !info.Calculates {
		t.Errorf("%+v", info)
	}
	one := []string{other, format, sum, plain, plain}
	slices.Sort(one)
	two := append([]string{format, plain, plain}, one...)
	slices.Sort(two)
	for _, tt := range []struct {
		name  string
		in    []string
		want  []string
		order int
	}{
		{"one form", []string{fivePages, form}, one, 2},
		{"two forms", []string{form, form}, two, 3},
		{"two forms, one script", []string{in("(b)77 0 R"), in("(a)78 0 R")}, slices.Sorted(slices.Values([]string{sum, format, plain, plain, format, plain})), 3},
	} {
		if got, order := scriptsOf(t, merged(t, false, tt.in...)); !slices.Equal(got, tt.want) || order != tt.order {
			t.Errorf("%s: %q, %d in order; want %q, %d", tt.name, got, order, tt.want, tt.order)
		}
	}
}
