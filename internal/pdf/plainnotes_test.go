package pdf

import (
	"slices"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// TestPlainNotes: what is hidden isn't printed any more, so that it is left out; what would only be printed is seen, and
// a small note gets a symbol in its colour where programs draw one (SF-146).
func TestPlainNotes(t *testing.T) {
	const look = "/AP<</N 78 0 R>>"
	for name, c := range map[string]struct {
		note  string
		lost  int
		unfit bool
		flags int
		rect  string
		paint string // of the symbol that it gets
	}{
		"right":                 {"/Subtype/Text/F 4" + look, 0, false, 4, "", ""},
		"hidden":                {"/Subtype/Stamp/F 6" + look, 1, true, 2, "", ""},
		"hidden link":           {"/Subtype/Link/F 6", 1, true, 2, "", ""},
		"only printed":          {"/Subtype/Stamp/F 36" + look, 1, true, 4, "", ""},
		"seen when pointed at":  {"/Subtype/Stamp/F 260" + look, 1, true, 4, "", ""},
		"invisible":             {"/Subtype/Stamp/F 5" + look, 1, true, 4, "", ""},
		"locked":                {"/Subtype/Stamp/F 132" + look, 0, false, 132, "", ""},
		"not printed":           {"/Subtype/Stamp" + look, 0, true, 0, "", ""},
		"link":                  {"/Subtype/Link/F 4", 0, false, 4, "", ""},
		"window":                {"/Subtype/Popup", 0, false, 0, "", ""},
		"window, hidden":        {"/Subtype/Popup/F 6", 1, true, 2, "", ""},
		"field":                 {"/Subtype/Widget/F 36" + look, 0, true, 36, "", ""},
		"no symbol":             {"/Subtype/Text/F 4", 1, true, 4, "[10 60 30 80]", "1.000000 0.820000 0.000000 rg"},
		"no symbol, a colour":   {"/Subtype/Text/F 4/C[0 0.5 1]", 1, true, 4, "[10 60 30 80]", "0.000000 0.500000 1.000000 rg"},
		"no symbol, grey":       {"/Subtype/Text/F 4/C[0]/AP<<>>", 1, true, 4, "[10 60 30 80]", "1.000000 0.820000 0.000000 rg"},
		"no symbol, hidden":     {"/Subtype/Text/F 6", 1, true, 2, "", ""},
		"no symbol, print only": {"/Subtype/Text/F 36", 1, true, 4, "[10 60 30 80]", "1.000000 0.820000 0.000000 rg"},
		"a line without look":   {"/Subtype/Line/L[0 0 9 9]/F 4", 0, true, 4, "", ""},
	} {
		pc, _, err := Read(t.Context(), documentWith(t, map[int]string{
			3:  "<</Type/Page/Parent 2 0 R/Contents 11 0 R/Annots[77 0 R]>>",
			77: "<</Type/Annot/Rect[10 20 110 80]" + c.note + ">>", 78: streamObject("/Type/XObject/Subtype/Form/BBox[0 0 9 9]", "0 0 9 9 re"),
		}), plainConf)
		if err != nil {
			t.Fatal(name, err)
		}
		const others = 4 // of the document itself
		lost := LooksOf(pc).Lost - others
		d := pc.Table[77].Object.(types.Dict)
		if lost != c.lost || unfit(pc, d) != c.unfit {
			t.Errorf("%s: lost %d, unfit %t", name, lost, unfit(pc, d))
		}
		changed, err := plainNotes(pc)
		if err != nil || changed != (c.lost > 0) || flags(d) != c.flags {
			t.Errorf("%s: %t, F %d, %v", name, changed, flags(d), err)
		}
		if changed, err := plainNotes(pc); changed || err != nil {
			t.Errorf("%s: changed twice, %v", name, err)
		}
		if c.paint == "" {
			if r := rectOf(pc, d["Rect"]); r.Width() != 100 || r.Height() != 60 {
				t.Errorf("%s: now at %v", name, r)
			}
			continue
		}
		if r := rectOf(pc, d["Rect"]); *r != *rectOf(pc, types.NewNumberArray(10, 60, 30, 80)) {
			t.Errorf("%s: %v", name, r)
		}
		sd, _, err := pc.DereferenceStreamDict(must(pc.DereferenceDict(d["AP"]))["N"])
		if err != nil || sd.DecodeWithLimit(maxDecoded) != nil || !strings.HasPrefix(string(sd.Content), c.paint) {
			t.Errorf("%s: %v %s", name, err, sd.Content)
		}
		if unfit(pc, d) {
			t.Errorf("%s: still not as it should be", name)
		}
	}
}

// TestShapeless: a page or a drawing that shows letter 0 of a composite font is found, and no other (SF-147).
func TestShapeless(t *testing.T) {
	font := func(widths, encoding string) string {
		return "<</Type/Font/Subtype/Type0/BaseFont/A/Encoding" + encoding + "/DescendantFonts[<</Type/Font/Subtype/CIDFontType2/BaseFont/A" +
			"/CIDSystemInfo<</Registry(Adobe)/Ordering(Identity)/Supplement 0>>/FontDescriptor 76 0 R/W" + widths + ">>]>>"
	}
	for name, c := range map[string]struct {
		widths, encoding, content string
		want                      int
	}{
		"shown":            {"[0[500]]", "/Identity-H", "BT/F#31 9 Tf<00410000>Tj ET", 2},
		"in a list":        {"[0[500]]", "/Identity-H", "BT/F1 9 Tf[<0041>-20(\\000\\000)]TJ ET", 2},
		"on a new line":    {"[0[500]]", "/Identity-V", "BT/F1 9 Tf(\\0\\0)' ET", 2},
		"another letter":   {"[0[500]]", "/Identity-H", "BT/F1 9 Tf<00410100 0042>Tj ET", 0},
		"another font":     {"[0[500]]", "/Identity-H", "BT/F1 9 Tf q/F2 9 Tf<0000>Tj Q<0041>Tj ET", 0},
		"the outer font":   {"[0[500]]", "/Identity-H", "BT/F1 9 Tf q/F2 9 Tf<0041>Tj Q<0000>Tj ET", 2},
		"no width":         {"[1[500]]", "/Identity-H", "BT/F1 9 Tf<0000>Tj ET", 0},
		"another encoding": {"[0[500]]", "/UniGB-UCS2-H", "BT/F1 9 Tf<0000>Tj ET", 0},
		"one byte each":    {"[0[500]]", " 74 0 R", "BT/F1 9 Tf<4100>Tj ET", 2},
		"one, not shown":   {"[0[500]]", " 74 0 R", "BT/F1 9 Tf<4142>Tj ET", 0},
		"not as text":      {"[0[500]]", "/Identity-H", "/P<</A<0000>>>BDC BT/F1 9 Tf<0041>Tj ET EMC", 0},
		"in a picture":     {"[0[500]]", "/Identity-H", "BT/F1 9 Tf ET BI/W 9/H 1/BPC 8/CS/G ID EI<0000>Tj\x00EI BT<0041>Tj ET", 0},
	} {
		pc, _, err := Read(t.Context(), documentWith(t, map[int]string{
			3:  "<</Type/Page/Parent 2 0 R/Contents 78 0 R/Resources<</Font<</F1 77 0 R/F2 75 0 R>>/XObject<</X 79 0 R>>>>>>",
			74: streamObject("/Type/CMap/CMapName/OneByteIdentityH/CIDSystemInfo<</Registry(Adobe)/Ordering(Identity)/Supplement 0>>", "x"),
			75: "<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>", 76: "<</Type/FontDescriptor/FontName/A/Flags 4>>",
			77: font(c.widths, c.encoding), 78: streamObject("", c.content+"/X Do"),
			79: streamObject("/Type/XObject/Subtype/Form/BBox[0 0 9 9]/Resources<</Font<</F1 77 0 R/F2 75 0 R>>>>", c.content),
		}), plainConf)
		if err != nil {
			t.Fatal(name, err)
		}
		if got := LooksOf(pc).Shapeless; got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}

func TestContentWords(t *testing.T) {
	for in, want := range map[string][]string{
		"":                            nil,
		"1 0 0 rg%(x)\n/A":            {"1", "0", "0", "rg", "/A"},
		"%to the end":                 nil,
		"(a(b)c)Tj":                   {"(a(b)c", "Tj"},
		`(\)\(\\\101\60\n\r\t\b\f\x)`: {"()(\\A0\n\r\t\b\fx"},
		"(a\\\r\nb\\\nc\\\rd)":        {"(abcd"},
		"(open":                       {"(open"},
		"(open\\":                     {"(open"},
		"<41 4>Tj<zz><open":           {"(A@", "Tj", "("},
		"[<<>>]{}":                    {"[", "<<", ">", ">", "]", "{", "}"},
		"BI/W 1 ID \x00(EI(\nEI Q":    {"BI", "/W", "1", "ID", "Q"},
		"BI ID x":                     {"BI", "ID"},
		"BI ID x EI":                  {"BI", "ID"},
	} {
		var got []string
		for w := range contentWords([]byte(in)) {
			got = append(got, string(w))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	for range contentWords([]byte("a b")) { // the reader may stop
		break
	}
}
