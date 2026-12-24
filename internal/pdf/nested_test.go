package pdf

import (
	"fmt"
	"strings"
	"testing"
)

func streamObject(dict, data string) string {
	return fmt.Sprintf("<<%s/Length %d>>stream\n%s\nendstream", dict, len(data), data)
}

// TestPicturesInNestedLists: what is drawn on a page has lists of resources of its own, and programs give them
// the same list as all pages. The pictures of a deleted page don't stay in one of these either (PE-2, SF-14).
func TestPicturesInNestedLists(t *testing.T) {
	const lists = "<</Font<</F1 6 0 R>>/XObject<</Im1 21 0 R/Im2 22 0 R>> >>" // of the whole document
	form := func(n int) string {
		return streamObject("/Type/XObject/Subtype/Form/BBox[0 0 200 300]/Resources "+lists, fmt.Sprintf("/Im%d Do", n))
	}
	drawn := map[int]string{
		21: streamObject("/Type/XObject/Subtype/Form/BBox[0 0 9 9]", "% PAGE1 picture"),
		22: streamObject("/Type/XObject/Subtype/Form/BBox[0 0 9 9]", "% PAGE2 picture"),
		24: form(1), 25: form(2),
	}
	font := func(n int) string {
		return fmt.Sprintf("<</Type/Font/Subtype/Type3/FontBBox[0 0 9 9]/FontMatrix[1 0 0 1 0 0]/FirstChar 65/LastChar 65/Widths[9]"+
			"/Encoding<</Type/Encoding/Differences[65/a]>>/CharProcs<</a %d 0 R>>/Resources %s>>", n, lists)
	}
	pattern := func(n int) string {
		return streamObject("/Type/Pattern/PatternType 1/PaintType 1/TilingType 1/BBox[0 0 9 9]/XStep 9/YStep 9/Resources "+lists,
			fmt.Sprintf("/Im%d Do", n))
	}
	mask := func(n int) string { return fmt.Sprintf("<</SMask<</S/Luminosity/G %d 0 R>> >>", n) }
	for name, c := range map[string]struct {
		resources string // of all pages
		one, two  string // the content of the pages 1 and 2
		more      map[int]string
	}{
		"a form": {"/XObject<</Fm1 24 0 R/Fm2 25 0 R>>", "/Fm1 Do", "/Fm2 Do", nil},
		"a form in a form": {"/XObject<</Out1 26 0 R/Out2 25 0 R>>", "/Out1 Do", "/Out2 Do", map[int]string{
			26: streamObject("/Type/XObject/Subtype/Form/BBox[0 0 9 9]/Resources<</XObject<</Fm1 24 0 R/Fm2 25 0 R>> >>", "/Fm1 Do")}},
		"the same name in a form": {"/XObject<</Fm1 24 0 R/Im2 25 0 R>>", "/Fm1 Do", "/Im2 Do", map[int]string{
			24: streamObject("/Type/XObject/Subtype/Form/BBox[0 0 9 9]/Resources<</XObject<</Im2 21 0 R>> >>", "/Im2 Do")}},
		"a pattern": {"/Pattern<</P1 26 0 R/P2 27 0 R>>", "/Pattern cs/P1 scn 0 0 9 9 re f", "/Pattern cs/P2 scn 0 0 9 9 re f",
			map[int]string{26: pattern(1), 27: pattern(2)}},
		"a mask": {"/ExtGState<</G1 " + mask(24) + "/G2 " + mask(25) + ">>", "/G1 gs", "/G2 gs", nil},
		"a font": {"/Font<</T1 26 0 R/T2 27 0 R>>", "BT/T1 9 Tf(A)Tj ET", "BT/T2 9 Tf(A)Tj ET", map[int]string{
			26: font(28), 27: font(29), 28: streamObject("", "9 0 d0/Im1 Do"), 29: streamObject("", "9 0 d0/Im2 Do")}},
		"an annotation": {"", "", "", map[int]string{
			41: "<</Type/Annot/Subtype/Widget/FT/Tx/T(f1)/Rect[0 0 9 9]/P 3 0 R/AP<</N 24 0 R>> >>",
			43: "<</Type/Annot/Subtype/Widget/FT/Tx/T(f2)/Rect[0 0 9 9]/P 4 0 R/AP<</N 25 0 R>> >>"}},
		"an annotation with states": {"", "", "", map[int]string{
			41: "<</Type/Annot/Subtype/Widget/FT/Btn/T(f1)/Rect[0 0 9 9]/P 3 0 R/AS/On/AP<</N<</On 24 0 R>> >> >>"}},
		"the list of the form fields": {"/XObject<</Im1 21 0 R/Im2 22 0 R>>", "/Im1 Do", "/Im2 Do", map[int]string{
			40: "<</Fields[41 0 R 43 0 R 46 0 R]/DA(/F1 0 Tf 0 g)/DR " + lists + ">>"}},
	} {
		objs := map[int]string{
			2:  "<</Type/Pages/Count 3/Kids[3 0 R 4 0 R 5 0 R]/MediaBox[0 0 200 300]/Resources<<" + c.resources + ">> >>",
			11: streamObject("", c.one), 12: streamObject("", c.two), 13: streamObject("", ""),
		}
		for _, more := range []map[int]string{drawn, c.more} {
			for n, o := range more {
				objs[n] = o
			}
		}
		s := text(t, edit(t, documentWith(t, objs), PageEdit{Page: 1}, PageEdit{Page: 3}))
		if strings.Contains(s, "PAGE2 picture") {
			t.Errorf("%s: the picture of the deleted page is still there", name)
		}
		if !strings.Contains(s, "PAGE1 picture") {
			t.Errorf("%s: the picture of the page that stays is missing", name)
		}
	}
}

// TestFormWithoutList: a form that lists nothing, or not everything that it draws, takes it from the page.
func TestFormWithoutList(t *testing.T) {
	for name, res := range map[string]string{"no list": "", "an empty one": "/Resources<<>>", "an incomplete one": "/Resources<</XObject<</Other 22 0 R>> >>"} {
		in := documentWith(t, map[int]string{
			2:  "<</Type/Pages/Count 3/Kids[3 0 R 4 0 R 5 0 R]/MediaBox[0 0 200 300]/Resources<</XObject<</Fm 24 0 R/I#6d1 21 0 R/Im2 22 0 R>> >> >>",
			11: streamObject("", "/#46m Do"), 12: streamObject("", "/Im2 Do"), 13: streamObject("", ""),
			21: streamObject("/Type/XObject/Subtype/Form/BBox[0 0 9 9]", "% PAGE1 picture"),
			22: streamObject("/Type/XObject/Subtype/Form/BBox[0 0 9 9]", "% PAGE2 picture"),
			24: streamObject("/Type/XObject/Subtype/Form/BBox[0 0 9 9]"+res, "/Im1 Do"),
		})
		s := text(t, edit(t, in, PageEdit{Page: 1}, PageEdit{Page: 3}))
		if strings.Contains(s, "PAGE2 picture") || !strings.Contains(s, "PAGE1 picture") {
			t.Errorf("%s: page 1 has its picture: %v, page 2 its own: %v", name, strings.Contains(s, "PAGE1 picture"), strings.Contains(s, "PAGE2 picture"))
		}
	}
}

// TestDocumentPartsAreGone: the parts of a document for printing (PDF/VT) say who each page is for (PE-2, SF-14).
func TestDocumentPartsAreGone(t *testing.T) {
	in := documentWith(t, map[int]string{
		1: "<</Type/Catalog/Pages 2 0 R/DPartRoot 73 0 R>>",
		3: "<</Type/Page/Parent 2 0 R/Contents 11 0 R/DPart 74 0 R>>", 4: "<</Type/Page/Parent 2 0 R/Contents 12 0 R/DPart 75 0 R>>",
		73: "<</Type/DPartRoot/DPartRootNode 76 0 R>>",
		74: "<</Type/DPart/Parent 76 0 R/Start 3 0 R/DPM<</Name(for PAGE1)>> >>", 75: "<</Type/DPart/Parent 76 0 R/Start 4 0 R/DPM<</Name(for PAGE2)>> >>",
		76: "<</Type/DPart/Parent 73 0 R/DParts[[74 0 R 75 0 R]]>>",
	})
	if s := text(t, edit(t, in, PageEdit{Page: 1}, PageEdit{Page: 3})); strings.Contains(s, "for PAGE2") {
		t.Error("the part with the deleted page is still there")
	}
}
