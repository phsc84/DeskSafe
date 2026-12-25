package pdf

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

// numbered is document with the numbers of pages in its destinations: a bookmark, one with an action, a link, a
// named destination and what opens first; and with links to another file, where the numbers are right.
func numbered(t *testing.T) string {
	return documentWith(t, map[int]string{
		1:  "<</Type/Catalog/Pages 2 0 R/Outlines 30 0 R/Names<</Dests 60 0 R>>/OpenAction[1/Fit]>>",
		30: "<</Type/Outlines/First 31 0 R/Last 34 0 R/Count 4>>",
		31: "<</Title(Bookmark PAGE1)/Parent 30 0 R/Next 32 0 R/Dest[0/Fit]>>",
		32: "<</Title(Bookmark PAGE2)/Parent 30 0 R/Prev 31 0 R/Next 33 0 R/A<</S/GoTo/D[1/XYZ 0 0 0]>>>>",
		33: "<</Title(Bookmark PAGE3)/Parent 30 0 R/Prev 32 0 R/Next 34 0 R/Dest 73 0 R>>",
		34: "<</Title(Named)/Parent 30 0 R/Prev 33 0 R/Dest(dest3)>>",
		42: "<</Type/Annot/Subtype/Link/Rect[0 0 9 9]/Dest[1/Fit]>>",
		48: "<</Type/Annot/Subtype/Link/Rect[0 0 9 9]/A<</S/GoToR/F(other.pdf)/D[1/Fit]>>>>",
		61: "<</Limits[(dest3)(destPAGE2)]/Names[(dest3)[2/Fit](destPAGE2)<</D[1/Fit]>>]>>",
		73: "[2/Fit]",
	})
}

func bookmarks(t *testing.T, f string) []string {
	t.Helper()
	r := must(os.Open(f))
	defer r.Close()
	return titles(must(api.Bookmarks(t.Context(), r, plainConf()))) // with the pages they lead to
}

// TestPageNumbersInDestinations: links and bookmarks that name their page by its number lead to the same page as
// before, and go with it when it is deleted (PE-1, PE-2, SF-40).
func TestPageNumbersInDestinations(t *testing.T) {
	in := numbered(t)
	out := edit(t, in, PageEdit{Page: 3}, PageEdit{Page: 1})
	if s := text(t, out); strings.Contains(s, "PAGE2") {
		t.Error("something of the deleted page is still there")
	} else if !strings.Contains(s, "other.pdf") {
		t.Error("the link to another file is gone")
	}
	if got, want := bookmarks(t, out), []string{"Bookmark PAGE1@2", "Bookmark PAGE3@1", "Named@1"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
	out = edit(t, in, PageEdit{Page: 2}, PageEdit{Page: 3}, PageEdit{Page: 1})
	if got, want := bookmarks(t, out), []string{"Bookmark PAGE1@3", "Bookmark PAGE2@1", "Bookmark PAGE3@2", "Named@2"}; !slices.Equal(got, want) {
		t.Errorf("in another order: %q, want %q", got, want)
	}
}

// TestMergePageNumbers: the same for the files behind the first when files are merged (SF-40).
func TestMergePageNumbers(t *testing.T) {
	in, out := numbered(t), filepath.Join(t.TempDir(), "merged.pdf")
	if err := Merge(t.Context(), []string{document(t), in}, out, false); err != nil {
		t.Fatal(err)
	}
	s := strings.Join(bookmarks(t, out), "|")
	for _, want := range []string{"Bookmark PAGE1@4", "Bookmark PAGE2@5", "Bookmark PAGE3@6"} {
		if !strings.Contains(s, want) {
			t.Errorf("%q isn't in %q", want, s)
		}
	}
}
