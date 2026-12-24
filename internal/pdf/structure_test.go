package pdf

import (
	"strings"
	"testing"
)

// TestStructureDestinations: links and bookmarks of a tagged PDF 2.0 can lead to a part of the structure tree,
// which holds texts of all pages (PE-2, SF-25).
func TestStructureDestinations(t *testing.T) {
	in := documentWith(t, map[int]string{
		50: "<</Type/StructTreeRoot/K 53 0 R>>",
		51: "<</Type/StructElem/S/P/P 53 0 R/Pg 3 0 R/K 0/ActualText(struct PAGE1)>>",
		52: "<</Type/StructElem/S/P/P 53 0 R/Pg 4 0 R/K 0/ActualText(struct PAGE2)>>",
		53: "<</Type/StructElem/S/Document/P 50 0 R/K[51 0 R 52 0 R]>>",
		48: "<</Type/Annot/Subtype/Link/Rect[0 0 9 9]/A<</S/GoTo/D[5 0 R/Fit]/SD[51 0 R/Fit]>>>>",
		34: "<</Title(Web)/Parent 30 0 R/Prev 33 0 R/A<</S/GoTo/D[5 0 R/Fit]/SD[51 0 R/Fit]>>>>",
		61: "<</Limits[(dest3)(destPAGE2)]/Names[(dest3)<</D[5 0 R/Fit]/SD[51 0 R/Fit]>>(destPAGE2)<</D[4 0 R/Fit]>>]>>",
	})
	s := text(t, edit(t, in, PageEdit{Page: 1}, PageEdit{Page: 3}))
	if i := strings.Index(s, "PAGE2"); i >= 0 {
		t.Errorf("still there: …%q…", s[max(0, i-60):min(len(s), i+60)])
	}
}
