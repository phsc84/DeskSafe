package pdf

import (
	"bytes"
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// document writes a PDF with everything a page can leave traces in. Text that
// belongs to page n alone contains "PAGEn"; "SHARED" belongs to pages 1 and 2.
// Resources, MediaBox and Rotate are inherited from the page tree.
func document(t *testing.T) string { return documentWith(t, nil) }

// documentWith is document with other objects in the place of some.
func documentWith(t *testing.T, other map[int]string) string {
	t.Helper()
	stream := func(dict, data string) string {
		return fmt.Sprintf("<<%s/Length %d>>stream\n%s\nendstream", dict, len(data), data)
	}
	form := func(text string) string {
		return stream("/Type/XObject/Subtype/Form/BBox[0 0 9 9]", "% "+text)
	}
	page := func(n int, more string) string {
		return fmt.Sprintf("<</Type/Page/Parent 2 0 R/Contents %d 0 R/StructParents %d%s>>", 10+n, n, more)
	}
	objs := map[int]string{
		1: "<</Type/Catalog/Pages 2 0 R/Outlines 30 0 R/AcroForm 40 0 R/StructTreeRoot 50 0 R/MarkInfo<</Marked true>>" +
			"/Names<</Dests 60 0 R/EmbeddedFiles<</Names[(file.txt) 62 0 R]>>>>/Dests<</OldPAGE2[4 0 R/Fit]/Old3[5 0 R/Fit]>>" +
			"/PageLabels<</Nums[0<</P(PAGE1)>>]>>/OpenAction[4 0 R/Fit]/Metadata 70 0 R/Threads[71 0 R]>>",
		2:  "<</Type/Pages/Count 3/Kids[3 0 R 4 0 R 5 0 R]/MediaBox[0 0 200 300]/Rotate 90/Resources<</Font<</F1 6 0 R>>/XObject<</X1 21 0 R/X2 22 0 R/X3 23 0 R/X12 24 0 R/In2 25 0 R>>/Properties<</P2 26 0 R>>>>>>",
		3:  page(1, "/Annots[41 0 R 42 0 R 48 0 R]"),
		4:  page(2, "/Annots[43 0 R 44 0 R 47 0 R]/B[72 0 R]"),
		5:  page(3, "/Annots[45 0 R]/Rotate 0"),
		6:  "<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>",
		11: stream("", "BT/F1 12 Tf(PAGE1)Tj ET/X1 Do/X12 Do"),
		12: stream("", "BT/F1 12 Tf(PAGE2)Tj ET/X2 Do/X12 Do/Span/P2 BDC EMC"),
		13: stream("", "BT/F1 12 Tf(PAGE3)Tj ET/X3 Do"),
		21: form("PAGE1 picture"), 22: stream("/Type/XObject/Subtype/Form/BBox[0 0 9 9]", "/In2 Do % PAGE2 picture"),
		23: form("PAGE3 picture"), 24: form("SHARED picture"), 25: form("PAGE2 inner"), 26: "<</ActualText(PAGE2 prop)>>",
		30: "<</Type/Outlines/First 31 0 R/Last 34 0 R/Count 5>>",
		31: "<</Title(Bookmark PAGE1)/Parent 30 0 R/Next 32 0 R/Dest[3 0 R/Fit]>>",
		32: "<</Title(Bookmark PAGE2)/Parent 30 0 R/Prev 31 0 R/Next 33 0 R/A<</S/GoTo/D(destPAGE2)>>>>",
		33: "<</Title(Parent)/Parent 30 0 R/Prev 32 0 R/Next 34 0 R/Dest[4 0 R/Fit]/First 35 0 R/Last 36 0 R/Count 2>>",
		34: "<</Title(Web)/Parent 30 0 R/Prev 33 0 R/A<</S/URI/URI(https://example.com)>>>>",
		35: "<</Title(Child PAGE2)/Parent 33 0 R/Next 36 0 R/Dest/OldPAGE2>>",
		36: "<</Title(Child PAGE3)/Parent 33 0 R/Prev 35 0 R/Dest(dest3)>>",
		40: "<</Fields[41 0 R 43 0 R 46 0 R]/CO[43 0 R 41 0 R]/DA(/F1 0 Tf 0 g)/DR<</Font<</F1 6 0 R>>>>>>",
		41: "<</Type/Annot/Subtype/Widget/FT/Tx/T(f1)/V(value PAGE1)/Rect[0 0 9 9]/P 3 0 R>>",
		42: "<</Type/Annot/Subtype/Link/Rect[0 0 9 9]/Dest[4 0 R/Fit]>>",
		43: "<</Type/Annot/Subtype/Widget/FT/Tx/T(namePAGE2)/V(value PAGE2)/Rect[0 0 9 9]/P 4 0 R>>",
		44: "<</Type/Annot/Subtype/Widget/Parent 46 0 R/Rect[0 0 9 9]/P 4 0 R/MK<</CA(PAGE2)>>>>",
		45: "<</Type/Annot/Subtype/Widget/Parent 46 0 R/Rect[0 0 9 9]/P 5 0 R>>",
		46: "<</FT/Tx/T(both)/V(both)/Kids[44 0 R 45 0 R]>>",
		47: "<</Type/Annot/Subtype/Text/Rect[0 0 9 9]/Contents(note PAGE2)>>",
		48: "<</Type/Annot/Subtype/Link/Rect[0 0 9 9]/A<</S/GoTo/D(dest3)>>>>",
		50: "<</Type/StructTreeRoot/K[51 0 R 52 0 R]>>",
		51: "<</Type/StructElem/S/P/P 50 0 R/Pg 3 0 R/K 0/ActualText(struct PAGE1)>>",
		52: "<</Type/StructElem/S/P/P 50 0 R/Pg 4 0 R/K 0/ActualText(struct PAGE2)>>",
		60: "<</Kids[61 0 R]>>",
		61: "<</Limits[(dest3)(destPAGE2)]/Names[(dest3)[5 0 R/Fit](destPAGE2)<</D[4 0 R/Fit]>>]>>",
		62: "<</Type/Filespec/F(file.txt)/UF(file.txt)/EF<</F 63 0 R>>>>",
		63: stream("/Type/EmbeddedFile", "attached"),
		70: stream("/Type/Metadata/Subtype/XML", "<x:xmpmeta xmlns:x='adobe:ns:meta/'><rdf:RDF xmlns:rdf='http://www.w3.org/1999/02/22-rdf-syntax-ns#'><rdf:Description rdf:about='' xmlns:xmp='http://ns.adobe.com/xap/1.0/'><xmp:Thumbnails>PAGE1 thumbnail</xmp:Thumbnails></rdf:Description></rdf:RDF></x:xmpmeta>"),
		71: "<</Type/Thread/F 72 0 R/I<</Title(thread PAGE2)>>>>",
		72: "<</Type/Bead/T 71 0 R/N 72 0 R/V 72 0 R/P 4 0 R/R[0 0 9 9]>>",
		80: "<</Title(The title)/Author(Someone)>>",
	}
	maps.Copy(objs, other)
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	at := map[int]int{}
	for n := range 81 {
		if o, ok := objs[n]; ok {
			at[n] = b.Len()
			fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, o)
		}
	}
	xref := b.Len()
	b.WriteString("xref\n0 81\n0000000000 65535 f \n")
	for n := 1; n < 81; n++ {
		if at[n] > 0 {
			fmt.Fprintf(&b, "%010d 00000 n \n", at[n])
		} else {
			b.WriteString("0000000000 00000 f \n")
		}
	}
	fmt.Fprintf(&b, "trailer<</Size 81/Root 1 0 R/Info 80 0 R>>\nstartxref\n%d\n%%%%EOF\n", xref)
	p := filepath.Join(t.TempDir(), "document.pdf")
	if err := os.WriteFile(p, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// text returns everything in a PDF that can be read, streams unpacked and
// strings decoded, whether something refers to it or not.
func text(t *testing.T, f string) string {
	t.Helper()
	pc, err := api.ReadContextFile(t.Context(), f)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	var walk func(o types.Object)
	walk = func(o types.Object) {
		switch o := o.(type) {
		case types.Dict:
			for k, v := range o {
				b.WriteString(" /" + k + " ")
				walk(v)
			}
		case types.Array:
			for _, v := range o {
				walk(v)
			}
		case types.StreamDict:
			walk(o.Dict)
			if err := o.DecodeWithLimit(maxDecoded); err == nil {
				b.Write(o.Content)
			}
		case types.StringLiteral, types.HexLiteral:
			s, _ := pc.DereferenceText(o)
			b.WriteString(" " + s + " ")
		case types.Name:
			b.WriteString(" /" + o.Value())
		}
	}
	for _, e := range pc.Table {
		if e != nil && !e.Free {
			walk(e.Object)
		}
	}
	raw, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	return b.String() + string(raw)
}

func titles(bms []pdfcpu.Bookmark) []string {
	var out []string
	for _, b := range bms {
		out = append(out, fmt.Sprint(b.Title, "@", b.PageFrom))
		for _, k := range titles(b.Kids) {
			out = append(out, ">"+k)
		}
	}
	return out
}

func edit(t *testing.T, in string, pages ...PageEdit) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.pdf")
	lost, err := Rearrange(t.Context(), in, out, pages)
	if err != nil || lost != nil {
		t.Fatalf("%v: %v, lost %v", pages, err, lost)
	}
	if err := api.ValidateFile(t.Context(), out, nil, nil); err != nil {
		t.Fatalf("%v: %v", pages, err)
	}
	return out
}

func TestReorderKeepsDocument(t *testing.T) { // PE-1, PE-3
	out := edit(t, document(t), PageEdit{Page: 3}, PageEdit{Page: 1, Rotate: 90}, PageEdit{Page: 2, Rotate: 270})
	s := text(t, out)
	for _, want := range []string{"The title", "attached", "value PAGE1", "value PAGE2", "struct PAGE2", "PAGE1 picture", "PAGE2 inner"} {
		if !strings.Contains(s, want) {
			t.Errorf("%q is missing", want)
		}
	}
	if strings.Contains(s, "PageLabels") {
		t.Error("page labels stayed")
	}
	info, err := Open(t.Context(), out)
	if err != nil {
		t.Fatal(err)
	}
	// Inherited: 200×300 turned by 90. Page 3 isn't turned; 1 and 2 get 180 and 0.
	if want := []Size{{200, 300}, {200, 300}, {200, 300}}; !slices.Equal(info.Pages, want) || !info.Tagged {
		t.Errorf("%+v", info)
	}
	pc, err := api.ReadContextFile(t.Context(), out)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []int{0, 180, 0} {
		d, _, _, err := pc.PageDict(t.Context(), i+1, false)
		if err != nil {
			t.Fatal(err)
		}
		if r := d.IntEntry("Rotate"); r == nil || *r != want {
			t.Errorf("page %d turned by %v, want %d", i+1, d["Rotate"], want)
		}
		if c, _ := pc.PageContent(d, i+1); !strings.Contains(string(c), []string{"PAGE3", "PAGE1", "PAGE2"}[i]) {
			t.Errorf("page %d: %s", i+1, c)
		}
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b, err := api.Bookmarks(t.Context(), f, nil)
	if want := []string{"Bookmark PAGE1@2", "Bookmark PAGE2@3", "Parent@3", ">Child PAGE2@3", ">Child PAGE3@1"}; err != nil || !slices.Equal(titles(b)[:5], want) {
		t.Errorf("bookmarks %q, %v", titles(b), err)
	}
}

// PE-2: nothing of a deleted page may be found in the file, by any means.
func TestDeletedPagesAreGone(t *testing.T) {
	in := document(t)
	for _, c := range []struct {
		pages      []PageEdit
		gone, stay []string
	}{
		{[]PageEdit{{Page: 1}, {Page: 3}}, []string{"PAGE2"},
			[]string{"value PAGE1", "Bookmark PAGE1", "PAGE1 picture", "PAGE3 picture", "SHARED picture", "Parent", "Child PAGE3", "example.com", "dest3", "Old3", "attached", "The title"}},
		{[]PageEdit{{Page: 3}}, []string{"PAGE1", "PAGE2", "SHARED"}, []string{"PAGE3 picture", "Child PAGE3", "both", "attached"}},
		{[]PageEdit{{Page: 2}}, []string{"PAGE1", "PAGE3"}, []string{"value PAGE2", "PAGE2 inner", "PAGE2 prop", "destPAGE2", "OldPAGE2", "Child PAGE2"}},
		{[]PageEdit{{Page: 2}, {Page: 1}}, []string{"PAGE3"}, []string{"value PAGE1", "value PAGE2", "SHARED picture"}},
	} {
		out := edit(t, in, c.pages...)
		s := text(t, out)
		for _, g := range c.gone {
			if i := strings.Index(s, g); i >= 0 {
				t.Errorf("%v: %q is still there: …%q…", c.pages, g, s[max(0, i-60):min(len(s), i+60)])
			}
		}
		for _, w := range c.stay {
			if !strings.Contains(s, w) {
				t.Errorf("%v: %q is missing", c.pages, w)
			}
		}
		if n := len(must(Pages(t.Context(), out))); n != len(c.pages) {
			t.Errorf("%v: %d pages", c.pages, n)
		}
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// PE-4: a page tree that can't be changed is copied, and the page says so.
func TestCopyPages(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.pdf")
	lost, err := copyPages(t.Context(), fivePages, out, 5, []PageEdit{{Page: 5, Rotate: 90}, {Page: 1}})
	if err != nil || !slices.Contains(lost, "bookmarks") {
		t.Fatal(lost, err)
	}
	s := must(Pages(t.Context(), out))
	o := must(Pages(t.Context(), fivePages))
	if len(s) != 2 || s[0] != (Size{o[4].H, o[4].W}) || s[1] != o[0] {
		t.Errorf("%v from %v", s, o)
	}
}

func TestProtectedPages(t *testing.T) {
	p := filepath.Join(t.TempDir(), "protected.pdf")
	if err := api.EncryptFile(t.Context(), document(t), p, model.NewAESConfiguration("", "owner", 256)); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out.pdf")
	lost, err := Rearrange(t.Context(), p, out, []PageEdit{{Page: 1}, {Page: 3}})
	t.Logf("lost %v, %v", lost, err)
	if err == nil {
		if n := len(must(Pages(t.Context(), out))); n != 2 {
			t.Errorf("%d pages", n)
		}
	}
}

func TestRearrangeCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Rearrange(ctx, fivePages, filepath.Join(t.TempDir(), "x.pdf"), []PageEdit{{Page: 1}}); err == nil {
		t.Error("no error")
	}
}

func TestNames(t *testing.T) {
	for _, c := range []struct {
		content, name string
		want          bool
	}{
		{"/X1 Do", "X1", true}, {"/X12 Do", "X1", false}, {"/X1", "X1", true}, {"q/X1 Do Q", "X1", true},
		{"X1 Do", "X1", false}, {"/A#20B Do", "X1", false}, {"/X#31 Do", "X1", true}, {"/X1 Do", "X#31", true},
		{"/X# /X#z1 Do", "X#z1", true}, {"", "a b", true}, {"[/a/X1]", "X1", true},
	} {
		n := names{}
		if n.add([]byte(c.content)); n.has(c.name) != c.want {
			t.Errorf("%q in %q: %v", c.name, c.content, !c.want)
		}
	}
}
