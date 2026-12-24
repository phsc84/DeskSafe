package pdf

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// TestCopiedPagesAreGone: nothing of a deleted page stays when the pages are copied either (PE-2, SF-9).
func TestCopiedPagesAreGone(t *testing.T) {
	in, out := document(t), filepath.Join(t.TempDir(), "out.pdf")
	if _, err := copyPages(t.Context(), in, out, 3, []PageEdit{{Page: 3}, {Page: 1}}); err != nil {
		t.Fatal(err)
	}
	s := text(t, out)
	if i := strings.Index(s, "PAGE2"); i >= 0 {
		t.Errorf("still there: …%q…", s[max(0, i-60):min(len(s), i+60)])
	}
	for _, w := range []string{"PAGE1 picture", "SHARED picture", "PAGE3 picture"} {
		if !strings.Contains(s, w) {
			t.Errorf("%q is missing", w)
		}
	}
	if _, err := copyPages(t.Context(), in, out, 4, []PageEdit{{Page: 1}}); err == nil {
		t.Error("a copy with fewer pages than the document was used")
	}
}

// TestMasksOfDeletedPages: a soft mask is a form that the graphics state names, not the list of forms (PE-2, SF-10).
func TestMasksOfDeletedPages(t *testing.T) {
	stream := func(dict, data string) string {
		return fmt.Sprintf("<<%s/Length %d>>stream\n%s\nendstream", dict, len(data), data)
	}
	mask := func(n int) string { return fmt.Sprintf("<</SMask<</S/Luminosity/G %d 0 R>> >>", n) }
	in := documentWith(t, map[int]string{
		2: "<</Type/Pages/Count 3/Kids[3 0 R 4 0 R 5 0 R]/MediaBox[0 0 200 300]/Resources<</Font<</F1 6 0 R>>" +
			"/ExtGState<</G1 " + mask(21) + "/G2 " + mask(22) + "/Plain<</CA 0.25/SMask/None>> >> >> >>",
		11: stream("", "/G1 gs BT/F1 12 Tf(PAGE1)Tj ET"),
		12: stream("", "/G2 gs BT/F1 12 Tf(PAGE2)Tj ET"),
		13: stream("", "BT/F1 12 Tf(PAGE3)Tj ET"),
		22: stream("/Type/XObject/Subtype/Form/BBox[0 0 9 9]", "% PAGE2 mask"),
	})
	s := text(t, edit(t, in, PageEdit{Page: 1}, PageEdit{Page: 3}))
	if strings.Contains(s, "PAGE2") {
		t.Error("the mask of the deleted page is still there")
	}
	if !strings.Contains(s, "PAGE1 picture") || !strings.Contains(s, "0.25") {
		t.Errorf("the mask of a page that stays, or the plain state, is missing: %s", s)
	}
}
