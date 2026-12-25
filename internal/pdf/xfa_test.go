package pdf

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestXFA: a form in Adobe's format stays as long as the pages do. When they change it goes, as Adobe Reader would
// show it in the place of all pages (SF-71).
func TestXFA(t *testing.T) {
	xfa := map[int]string{
		90: "<</Length 21>>stream\n<xdp>VALUE XFA</xdp>  \nendstream",
	}
	with := func(form, catalog string) string {
		objs := map[int]string{40: form, 70: xfa[90], 1: "<</Type/Catalog/Pages 2 0 R/AcroForm 40 0 R" + catalog + ">>"}
		return documentWith(t, objs)
	}
	const fields = "/Fields[41 0 R 43 0 R 46 0 R]/DA(/F1 0 Tf 0 g)/DR<</Font<</F1 6 0 R>>>>"
	other := document(t)
	for name, c := range map[string]struct {
		in         string
		only, form bool // the form can only be seen in Adobe Reader; fields stay when it goes
	}{
		"both":        {with("<<"+fields+"/XFA 70 0 R>>", ""), false, true},
		"drawn by it": {with("<<"+fields+"/XFA 70 0 R>>", "/NeedsRendering true"), true, true},
		"no fields":   {with("<</Fields[]/XFA 70 0 R>>", "/NeedsRendering true"), true, false},
		"in parts":    {with("<</Fields[]/XFA[(template) 70 0 R]>>", ""), true, false},
	} {
		t.Run(name, func(t *testing.T) {
			if i := must(Open(t.Context(), c.in)); i.OnlyXFA != c.only || i.Damaged {
				t.Errorf("only XFA %v, damaged %v", i.OnlyXFA, i.Damaged)
			}
			dir := t.TempDir()
			check := func(what, out string, stays bool) {
				t.Helper()
				pc, _, err := Read(t.Context(), out, plainConf)
				if err != nil {
					t.Fatal(err)
				}
				root := must(pc.Catalog())
				form, _ := xfaForm(pc, root)
				if (form != nil) != stays || !stays && (root["NeedsRendering"] != nil || strings.Contains(text(t, out), "VALUE XFA")) {
					t.Errorf("%s: form %v, catalog %v", what, form, root)
				}
				if _, has := hasForm(pc); !stays && has != c.form {
					t.Errorf("%s: fields %v", what, has)
				}
			}
			out := filepath.Join(dir, "compressed.pdf")
			if _, err := Compress(t.Context(), c.in, out, Medium, nil); err != nil {
				t.Fatal(err)
			}
			check("compressed", out, true)
			check("turned", edit(t, c.in, PageEdit{1, 90}, PageEdit{2, 0}, PageEdit{3, 0}), true)
			check("moved", edit(t, c.in, PageEdit{2, 0}, PageEdit{1, 0}, PageEdit{3, 0}), false)
			check("deleted", edit(t, c.in, PageEdit{1, 0}, PageEdit{3, 0}), false)
			plain := with("<<>>", "")
			check("merged", merged(t, false, c.in, plain), false)
			check("merged as the second", merged(t, true, plain, c.in), false)
			if strings.Contains(text(t, merged(t, false, other, c.in)), "VALUE XFA") {
				t.Error("in the merged file with another form")
			}
		})
	}
}

// TestLostBookmarks: when one bookmark leads nowhere, pdfcpu removes all of them (SF-70).
func TestLostBookmarks(t *testing.T) {
	for name, c := range map[string]struct {
		other map[int]string
		lost  bool
	}{
		"whole":             {nil, false},
		"none":              {map[int]string{30: "<</Type/Outlines>>"}, false},
		"one is empty":      {map[int]string{33: "<<>>"}, true},
		"one is missing":    {map[int]string{33: "null"}, true},
		"a child is absent": {map[int]string{35: "null"}, true},
	} {
		if i := must(Open(t.Context(), documentWith(t, c.other))); i.Damaged != c.lost {
			t.Errorf("%s: damaged %v", name, i.Damaged)
		}
	}
}
