package pdf

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

func merged(t *testing.T, optimize bool, in ...string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "merged.pdf")
	if err := Merge(t.Context(), in, out, optimize); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestMergeSameNames: when files have named destinations with the same names, the bookmarks of each lead to its
// own pages (SF-42), and are listed under its name.
func TestMergeSameNames(t *testing.T) {
	a, b := document(t), numbered(t)
	for _, optimize := range []bool{false, true} {
		got := bookmarks(t, merged(t, optimize, a, a, b))
		want := []string{
			"document.pdf@1", ">Bookmark PAGE1@1", ">Bookmark PAGE2@2", ">Parent@2", ">>Child PAGE2@2", ">>Child PAGE3@3",
			"document.pdf@4", ">Bookmark PAGE1@4", ">Bookmark PAGE2@5", ">Parent@5", ">>Child PAGE2@5", ">>Child PAGE3@6",
			"document.pdf@7", ">Bookmark PAGE1@7", ">Bookmark PAGE2@8", ">Bookmark PAGE3@9", ">Named@9",
		}
		if !slices.Equal(got, want) {
			t.Errorf("optimize %v:\n%q, want\n%q", optimize, got, want)
		}
	}
}

// TestMergeOldNames: names of the old kind that stand for something unusual.
func TestMergeOldNames(t *testing.T) {
	in := documentWith(t, map[int]string{
		1:  "<</Type/Catalog/Pages 2 0 R/Outlines 30 0 R/Dests<</OldPAGE2<</D[4 0 R/Fit]>>/Old3 73 0 R>>>>",
		30: "<</Type/Outlines/First 31 0 R/Last 33 0 R/Count 3>>",
		31: "<</Title(Indirect)/Parent 30 0 R/Next 32 0 R/Dest/Old3>>",
		32: "<</Title(Action)/Parent 30 0 R/Prev 31 0 R/Next 33 0 R/A<</S/GoTo/D/OldPAGE2>>>>",
		33: "<</Title(Missing)/Parent 30 0 R/Prev 32 0 R/Dest/Nowhere>>",
		73: "[5 0 R/Fit]",
	})
	first := documentWith(t, map[int]string{
		1: "<</Type/Catalog/Pages 2 0 R/Dests<</Nowhere[4 0 R/Fit]/Old3[3 0 R/Fit]>>>>",
	})
	got := strings.Join(bookmarks(t, merged(t, false, first, in)), "|")
	if !strings.Contains(got, ">Indirect@6|>Action@5") || strings.Contains(got, "Missing@2") {
		t.Error(got)
	}
}

// layered is document with two layers, First and Second, and the states d.
func layered(t *testing.T, first, second, d string) string {
	return documentWith(t, map[int]string{
		1:  "<</Type/Catalog/Pages 2 0 R/OCProperties<</OCGs[74 0 R 75 0 R]/D<<" + d + ">>>>>>",
		26: "<</Type/OCG/Name(unused)>>",
		74: "<</Type/OCG/Name(" + first + ")>>",
		75: "<</Type/OCG/Name(" + second + ")>>",
	})
}

// layers returns the layers of f by the lists that name them, and their base state.
func layers(t *testing.T, f string) map[string][]string {
	t.Helper()
	pc := must(api.ReadContextFile(t.Context(), f))
	root := must(pc.Catalog())
	props := must(pc.DereferenceDict(root["OCProperties"]))
	d := must(pc.DereferenceDict(props["D"]))
	out := map[string][]string{}
	list := func(k string, o types.Object) {
		for _, o := range must(pc.DereferenceArray(o)) {
			if g := must(pc.DereferenceDict(o)); g != nil {
				out[k] = append(out[k], must(pc.DereferenceText(g["Name"])))
			}
		}
	}
	list("OCGs", props["OCGs"])
	for _, k := range []string{"ON", "OFF", "Order", "Locked"} {
		list(k, d[k])
	}
	if s := d.NameEntry("BaseState"); s != nil {
		out["BaseState"] = []string{*s}
	}
	return out
}

// TestMergeLayers: what is hidden in one of the files stays hidden (SF-43).
func TestMergeLayers(t *testing.T) {
	const order = "/Order[74 0 R 75 0 R]"
	a := layered(t, "a1", "a2", "/OFF[75 0 R]/Locked[74 0 R]"+order)
	b := layered(t, "b1", "b2", "/BaseState/OFF/ON[74 0 R]"+order)
	c := layered(t, "c1", "c2", "/OFF[74 0 R]/Locked[75 0 R]")
	plain := document(t)
	for _, tt := range []struct {
		name string
		in   []string
		want map[string][]string
	}{
		{"only in the second", []string{plain, a}, map[string][]string{"OCGs": {"a1", "a2"}, "OFF": {"a2"}, "Locked": {"a1"}, "Order": {"a1", "a2"}}},
		{"only in the first", []string{b, plain}, map[string][]string{"BaseState": {"OFF"}, "OCGs": {"b1", "b2"}, "ON": {"b1"}, "Order": {"b1", "b2"}}},
		{"in all", []string{a, b, c}, map[string][]string{"OCGs": {"a1", "a2", "b1", "b2", "c1", "c2"}, "ON": {"b1"}, "OFF": {"a2", "b2", "c1"},
			"Order": {"a1", "a2", "b1", "b2"}, "Locked": {"a1", "c2"}}},
		{"shown unless named, behind one that hides", []string{b, a}, map[string][]string{"OCGs": {"b1", "b2", "a1", "a2"}, "ON": {"b1"}, "OFF": {"b2", "a2"},
			"Order": {"b1", "b2", "a1", "a2"}, "Locked": {"a1"}}},
	} {
		got := layers(t, merged(t, false, tt.in...))
		if len(got) != len(tt.want) {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
		for k, v := range tt.want {
			if !slices.Equal(got[k], v) {
				t.Errorf("%s: %s: %v, want %v", tt.name, k, got[k], v)
			}
		}
	}
}

// TestLayersWithoutStates: a list of layers may lack what says how they show.
func TestLayersWithoutStates(t *testing.T) {
	d, err := namedStates(&model.Context{XRefTable: &model.XRefTable{}}, types.Dict{})
	if err != nil || len(d) != 0 {
		t.Error(d, err)
	}
}

// TestCopyWithLayers: a copy of the pages would show hidden layers, so there is none (SF-43).
func TestCopyWithLayers(t *testing.T) {
	in := documentWith(t, map[int]string{
		1:  "<</Type/Catalog/Pages 2 0 R/OCProperties<</OCGs[74 0 R]/D<</OFF[74 0 R]>>>>>>",
		2:  "<</Type/Pages/Count 2/Kids[3 0 R 3 0 R]/MediaBox[0 0 200 300]>>", // can't be changed
		74: "<</Type/OCG/Name(hidden)>>",
	})
	out := filepath.Join(t.TempDir(), "out.pdf")
	if _, err := Rearrange(t.Context(), in, out, []PageEdit{{Page: 2}, {Page: 1}}); err == nil || !strings.Contains(err.Error(), "hidden layers") {
		t.Error(err)
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("there is a new file")
	}
}

// attached returns the names that the list of attachments has, with what is in each.
func attached(t *testing.T, f string) map[string]string {
	t.Helper()
	pc := must(api.ReadContextFile(t.Context(), f))
	if err := api.ValidateContext(t.Context(), pc); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	err := pc.Names["EmbeddedFiles"].Process(t.Context(), pc.XRefTable, func(_ *model.XRefTable, k string, v *types.Object) error {
		spec := must(pc.DereferenceDict(*v))
		sd, _, err := pc.DereferenceStreamDict(must(pc.DereferenceDict(spec["EF"]))["F"])
		if err != nil {
			return err
		}
		out[k] = must(pc.DereferenceText(spec["UF"])) + ": " + string(sd.Raw)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestMergeAttachments: attachments with the same name all stay, as those of invoices (SF-48).
func TestMergeAttachments(t *testing.T) {
	with := func(name, data string) string {
		return documentWith(t, map[int]string{
			60: "<</Names[(dest3)[5 0 R/Fit](destPAGE2)<</D[4 0 R/Fit]>>]>>",
			62: "<</Type/Filespec/F(" + name + ")/UF(" + name + ")/EF<</F 63 0 R>>>>",
			63: "<</Type/EmbeddedFile/Length " + strconv.Itoa(len(data)) + ">>stream\n" + data + "\nendstream",
		})
	}
	in := []string{with("file.txt", "one"), with("file.txt", "two"), fivePages, with("file.txt", "three")}
	want := map[string]string{"file.txt": "file.txt: one", "file.txt (2)": "file.txt: two", "file.txt (3)": "file.txt: three"}
	for _, optimize := range []bool{false, true} {
		if got := attached(t, merged(t, optimize, in...)); !maps.Equal(got, want) {
			t.Errorf("optimize %v: %q", optimize, got)
		}
	}
}

// TestMergeVersions: a PDF 2.0 can stand at any place; the merged file is one, too (SF-76).
func TestMergeVersions(t *testing.T) {
	b, err := os.ReadFile("testdata/five-pages.pdf")
	if err != nil {
		t.Fatal(err)
	}
	newer := filepath.Join(t.TempDir(), "2.0.pdf")
	if err := os.WriteFile(newer, append([]byte("%PDF-2.0"), b[8:]...), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, in := range [][]string{{newer, "testdata/five-pages.pdf"}, {"testdata/five-pages.pdf", newer}} {
		out := merged(t, false, in...)
		pc, _, err := Read(t.Context(), out, plainConf)
		if err != nil {
			t.Fatal(err)
		}
		if pc.PageCount != 10 || pc.XRefTable.Version() != model.V20 {
			t.Errorf("%d pages, version %v", pc.PageCount, pc.XRefTable.Version())
		}
	}
}
