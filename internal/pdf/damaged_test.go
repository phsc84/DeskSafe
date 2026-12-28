package pdf

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// Tests of Rearrange with documents that are damaged or unusual. A structure that can't be followed has to
// be an error: then the pages are copied into a new document (PE-4), and nothing of a deleted page can stay
// in a part that was skipped (PE-2).

// ref is a reference to an object of document.
func ref(n int) types.IndirectRef { return *types.NewIndirectRef(n, 0) }

// editorOf has document open with page 2 deleted, up to the step that a test calls.
func editorOf(t *testing.T) (e *editor, root types.Dict) {
	t.Helper()
	pc, err := api.ReadContextFile(t.Context(), document(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := api.ValidateContext(t.Context(), pc); err != nil {
		t.Fatal(err)
	}
	if root, err = pc.Catalog(); err != nil {
		t.Fatal(err)
	}
	return &editor{Context: pc, gone: map[int]bool{4: true, 43: true, 44: true, 47: true}, dests: map[string]types.Object{}, trimmed: map[int]names{}}, root
}

// add puts an object into the document.
func (e *editor) add(t *testing.T, o types.Object) types.IndirectRef {
	t.Helper()
	r, err := e.IndRefForNewObject(o)
	if err != nil {
		t.Fatal(err)
	}
	return *r
}

func TestDamagedParts(t *testing.T) {
	wrong := types.Integer(1) // where a dictionary or an array should be
	for name, c := range map[string]struct {
		do   func(t *testing.T, e *editor, root types.Dict) error
		text string // in the error
	}{
		"bookmarks are no dictionary": {func(_ *testing.T, e *editor, root types.Dict) error {
			root["Outlines"] = wrong
			return e.bookmarks(root)
		}, ""},
		"bookmarks inside the catalog": {func(_ *testing.T, e *editor, root types.Dict) error {
			root["Outlines"] = types.Dict{"First": ref(31)}
			return e.bookmarks(root)
		}, "no object of their own"},
		"a bookmark follows itself": {func(_ *testing.T, e *editor, root types.Dict) error {
			e.object(32)["Next"] = ref(32)
			return e.bookmarks(root)
		}, "damaged bookmarks"},
		"a bookmark is no reference": {func(_ *testing.T, e *editor, root types.Dict) error {
			e.object(33)["First"] = types.Dict{}
			return e.bookmarks(root)
		}, "damaged bookmarks"},
		"a bookmark is no dictionary": {func(t *testing.T, e *editor, root types.Dict) error {
			e.object(32)["Next"] = e.add(t, wrong)
			return e.bookmarks(root)
		}, ""},
		"bookmarks without end": {func(t *testing.T, e *editor, root types.Dict) error {
			d := e.object(31)
			for range 105 {
				next := types.Dict{"Title": types.StringLiteral("x")}
				d["First"] = e.add(t, next)
				d = next
			}
			return e.bookmarks(root)
		}, "too deeply"},
		"the form is no dictionary": {func(_ *testing.T, e *editor, root types.Dict) error {
			root["AcroForm"] = wrong
			return e.form(root)
		}, ""},
		"the fields are no list": {func(_ *testing.T, e *editor, root types.Dict) error {
			e.object(40)["Fields"] = wrong
			return e.form(root)
		}, ""},
		"the order is no list": {func(_ *testing.T, e *editor, root types.Dict) error {
			e.object(40)["CO"] = wrong
			return e.form(root)
		}, ""},
		"a field is no dictionary": {func(_ *testing.T, e *editor, root types.Dict) error {
			e.object(40)["Fields"] = types.Array{wrong}
			return e.form(root)
		}, ""},
		"the kids of a field are no list": {func(_ *testing.T, e *editor, root types.Dict) error {
			e.object(46)["Kids"] = wrong
			return e.form(root)
		}, ""},
		"a field is its own kid": {func(_ *testing.T, e *editor, root types.Dict) error {
			e.object(46)["Kids"] = types.Array{ref(46)}
			return e.form(root)
		}, "too deeply"},
		"the old destinations are no dictionary": {func(t *testing.T, e *editor, root types.Dict) error {
			root["Dests"] = wrong
			return e.namedDests(t.Context(), root)
		}, ""},
		"a name tree without end": {func(t *testing.T, e *editor, root types.Dict) error {
			n := &model.Node{}
			n.Kids = []*model.Node{n}
			e.Names["Dests"] = n
			return e.dropDests(t.Context(), root)
		}, "too deep"},
		"the resources are no dictionary": {func(_ *testing.T, e *editor, _ types.Dict) error {
			return e.trimResources(&page{d: types.Dict{"Resources": wrong}}, 1)
		}, ""},
		"the pictures are no dictionary": {func(_ *testing.T, e *editor, _ types.Dict) error {
			return e.trimResources(&page{d: types.Dict{"Resources": types.Dict{"XObject": wrong}, "Contents": ref(11)}}, 1)
		}, ""},
		"the properties are no dictionary": {func(_ *testing.T, e *editor, _ types.Dict) error {
			return e.trimResources(&page{d: types.Dict{"Resources": types.Dict{"Properties": wrong}, "Contents": ref(11)}}, 1)
		}, ""},
		"a picture is no stream": {func(_ *testing.T, e *editor, _ types.Dict) error {
			return e.trimResources(&page{d: types.Dict{"Resources": types.Dict{"XObject": types.Dict{"X1": wrong}}, "Contents": ref(11)}}, 1)
		}, ""},
		"a form can't be unpacked": {func(t *testing.T, e *editor, _ types.Dict) error {
			form := e.add(t, types.StreamDict{Dict: types.Dict{"Subtype": types.Name("Form")}, Raw: []byte("not packed"),
				FilterPipeline: []types.PDFFilter{{Name: "FlateDecode"}}})
			return e.trimResources(&page{d: types.Dict{"Resources": types.Dict{"XObject": types.Dict{"X1": form}}, "Contents": ref(11)}}, 1)
		}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			e, root := editorOf(t)
			if err := c.do(t, e, root); err == nil || !strings.Contains(err.Error(), c.text) {
				t.Errorf("error %v, want one with %q", err, c.text)
			}
		})
	}
}

// object returns a dictionary of document.
func (e *editor) object(n int) types.Dict {
	x, ok := e.FindTableEntryLight(n)
	if !ok {
		panic("no such object")
	}
	return x.Object.(types.Dict)
}

// TestNothingLeft: parts of which nothing is left go as a whole.
func TestNothingLeft(t *testing.T) {
	e, root := editorOf(t)
	for n := range 100 {
		e.gone[n] = true
	}
	if err := errors.Join(e.namedDests(t.Context(), root), e.bookmarks(root), e.form(root), e.dropDests(t.Context(), root)); err != nil {
		t.Fatal(err)
	}
	if root["AcroForm"] != nil || e.Form != nil {
		t.Error("the form is still there")
	}
	if e.Names["Dests"] != nil || len(e.oldSty) != 0 {
		t.Error("destinations are still there")
	}
	// Without any of them there is nothing to do.
	e, _ = editorOf(t)
	delete(e.Names, "Dests")
	none := types.Dict{}
	if err := errors.Join(e.namedDests(t.Context(), none), e.bookmarks(none), e.form(none), e.dropDests(t.Context(), none)); err != nil {
		t.Error(err)
	}
}

func TestBookmarksOfDeletedPage(t *testing.T) {
	e, root := editorOf(t)
	top := e.object(30)
	delete(e.object(32), "Next") // the first two are left: "PAGE1" and one to the deleted page 2
	top["Count"] = types.Integer(-2)
	if err := e.namedDests(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if err := e.bookmarks(root); err != nil {
		t.Fatal(err)
	}
	if top["First"] != ref(31) || top["Last"] != ref(31) || top["Count"] != types.Integer(-1) || e.object(31)["Next"] != nil || !e.gone[32] {
		t.Errorf("%v, %v", top, e.object(31))
	}
	e.gone[3] = true
	if err := e.bookmarks(root); err != nil {
		t.Fatal(err)
	}
	if root["Outlines"] != nil {
		t.Errorf("no bookmark is left, but %v", top)
	}

	// A list that ends in an object that isn't there ends before it.
	e, root = editorOf(t)
	e.object(31)["Next"] = ref(99)
	if err := e.bookmarks(root); err != nil || e.object(30)["Last"] != ref(31) {
		t.Errorf("%v, %v", err, e.object(30))
	}
}

func TestToGone(t *testing.T) {
	e, _ := editorOf(t)
	e.dests["there"], e.dests["gone"] = types.Array{ref(3)}, types.Array{ref(4)}
	for name, c := range map[string]struct {
		o     types.Object
		named bool
		want  bool
	}{
		"deleted page":        {types.Array{ref(4), types.Name("Fit")}, false, true},
		"page that stays":     {types.Array{ref(3), types.Name("Fit")}, false, false},
		"empty":               {types.Array{}, false, false},
		"action":              {types.Dict{"S": types.Name("GoTo"), "D": types.Array{ref(4)}}, false, true},
		"another action":      {types.Dict{"S": types.Name("GoToR"), "D": types.Array{ref(4)}}, false, false},
		"without destination": {types.Dict{}, false, false},
		"name":                {types.StringLiteral("gone"), true, true},
		"name that stays":     {types.StringLiteral("there"), true, false},
		"unknown name":        {types.Name("nothing"), true, false},
		"name not looked up":  {types.StringLiteral("gone"), false, false},
		"something else":      {types.Integer(4), true, false},
	} {
		if got := e.toGone(c.o, c.named); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	d := types.Dict{"Annots": types.Array{ref(99), ref(42)}} // the first isn't there
	if e.annotations(d); e.object(42)["Dest"] != nil {
		t.Error("the link to the deleted page is still there")
	}
}

// TestSamePageTwice: changing one would change the other, so the pages are copied (PE-4).
func TestSamePageTwice(t *testing.T) {
	in := documentWith(t, map[int]string{2: "<</Type/Pages/Count 2/Kids[3 0 R 3 0 R]/MediaBox[0 0 200 300]/CropBox[0 0 100 50]/Resources<</Font<</F1 6 0 R>>>>>>"})
	out := filepath.Join(t.TempDir(), "out.pdf")
	for _, c := range []struct {
		pages []PageEdit
		want  []Size
	}{
		{[]PageEdit{{Page: 2}, {Page: 1, Rotate: 90}}, []Size{{100, 50}, {50, 100}}},
		{[]PageEdit{{Page: 1, Rotate: 90}, {Page: 2}}, []Size{{50, 100}, {100, 50}}},
		{[]PageEdit{{Page: 1}}, []Size{{100, 50}}}, // deleting one of the two
	} {
		lost, err := Rearrange(t.Context(), in, out, c.pages)
		if err != nil || !slices.Contains(lost, "bookmarks") {
			t.Errorf("%v: lost %v, %v", c.pages, lost, err)
		}
		if s := must(Pages(t.Context(), out)); !slices.Equal(s, c.want) {
			t.Errorf("%v: %v", c.pages, s)
		}
	}
}

func TestInheritedCropBox(t *testing.T) {
	in := documentWith(t, map[int]string{2: "<</Type/Pages/Count 3/Kids[3 0 R 4 0 R 5 0 R]/MediaBox[0 0 200 300]/CropBox[0 0 100 50]/Resources<</Font<</F1 6 0 R>>>>>>"})
	if s := must(Pages(t.Context(), edit(t, in, PageEdit{Page: 3}))); !slices.Equal(s, []Size{{100, 50}}) {
		t.Errorf("%v", s)
	}
}

func TestUnreadablePDF(t *testing.T) {
	dir := t.TempDir()
	bad, out := filepath.Join(dir, "bad.pdf"), filepath.Join(dir, "out.pdf")
	if err := os.WriteFile(bad, []byte("%PDF-1.7\nnothing more"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(t.Context(), bad); err == nil {
		t.Error("opened")
	}
	if _, err := Rearrange(t.Context(), bad, out, []PageEdit{{Page: 1}}); err == nil {
		t.Error("rearranged")
	}
	if _, err := Compress(t.Context(), bad, out, Strong, nil); err == nil {
		t.Error("compressed")
	}
	if _, err := copyPages(t.Context(), bad, out, 1, []PageEdit{{Page: 1}}); err == nil {
		t.Error("copied")
	}
	if err := Merge(t.Context(), []string{fivePages}, out, false); err == nil {
		t.Error("merged one file")
	}
	if _, err := os.Stat(out); !errors.Is(err, fs.ErrNotExist) {
		t.Error("something was written")
	}
}
