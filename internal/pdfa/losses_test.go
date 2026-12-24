package pdfa

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/phsc84/desksafe/internal/pdf"
)

// withAnnotations writes a PDF of one page with these annotations; more is for its catalog.
func withAnnotations(t *testing.T, more string, annotations ...string) string {
	t.Helper()
	objs := []string{
		"<</Type/Catalog/Pages 2 0 R" + more + ">>",
		"<</Type/Pages/Count 1/Kids[3 0 R]>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 300 300]/Annots[" + strings.Join(annotations, "") + "]>>",
		"<</Type/StructTreeRoot/K[5 0 R]>>",
		"<</Type/StructElem/S/P/P 4 0 R/Pg 3 0 R/K 0>>",
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	xref := fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for i, o := range objs {
		xref += fmt.Sprintf("%010d 00000 n \n", b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	at := b.Len()
	fmt.Fprintf(&b, "%strailer<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", xref, len(objs)+1, at)
	f := filepath.Join(t.TempDir(), "in.pdf")
	if err := os.WriteFile(f, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

const (
	note    = "<</Type/Annot/Subtype/Text/Rect[10 10 30 30]/F 4/Contents(kept)>>"
	link    = "<</Type/Annot/Subtype/Link/Rect[40 10 60 30]/F 4/A<</S/URI/URI(https://example.com)>>>>"
	popup   = "<</Type/Annot/Subtype/Popup/Rect[40 10 60 30]>>"
	draft   = "<</Type/Annot/Subtype/Text/Rect[10 10 30 30]/Contents(gone)>>"
	webOnly = "<</Type/Annot/Subtype/Link/Rect[40 10 60 30]/A<</S/URI/URI(https://example.com)>>>>"
	hidden  = "<</Type/Annot/Subtype/Text/Rect[10 10 30 30]/F 6/Contents(kept, hidden)>>"
	start   = "<</Type/Annot/Subtype/Link/Rect[40 10 60 30]/F 4/A<</S/Launch/F(a.exe)>>>>"
	screen  = "<</Type/Annot/Subtype/Screen/Rect[40 10 60 30]/F 4/T(gone)>>"
)

// TestRemovedNotesNamed: what Ghostscript leaves out is named, and a folder run keeps the original (FP-5, SF-47).
func TestRemovedNotesNamed(t *testing.T) {
	loss := []string{"notes, links or media are removed"}
	for name, c := range map[string]struct {
		file     string
		losses   []string
		warnings int
	}{
		"allowed ones":          {withAnnotations(t, "", note, link, popup, hidden), nil, 0},
		"a note not to print":   {withAnnotations(t, "", note, draft), loss, 1},
		"a link not to print":   {withAnnotations(t, "", webOnly), loss, 1},
		"a link to a program":   {withAnnotations(t, "", start), loss, 1},
		"a film":                {withAnnotations(t, "", screen), loss, 1},
		"tags":                  {withAnnotations(t, "/StructTreeRoot 4 0 R/MarkInfo<</Marked true>>", note), nil, 1},
		"a tree without a leaf": {withAnnotations(t, "/StructTreeRoot<</Type/StructTreeRoot>>", note), nil, 0},
	} {
		a, err := Analyze(t.Context(), c.file)
		if err != nil {
			t.Fatal(name, err)
		}
		if !slices.Equal(a.Losses, c.losses) || len(a.Warnings) != c.warnings {
			t.Errorf("%s: losses %q, warnings %q", name, a.Losses, a.Warnings)
		}
	}
}

// TestGhostscriptKeepsTheOthers: the analysis names all that goes: what it doesn't is in the output.
func TestGhostscriptKeepsTheOthers(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles and runs Ghostscript")
	}
	out := filepath.Join(t.TempDir(), "out.pdf")
	if _, err := Convert(t.Context(), withAnnotations(t, "", note, link, draft, webOnly, hidden, start, screen), out, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	pc, err := api.ReadAndValidate(t.Context(), f, pdf.Config())
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, e := range pc.Table {
		if d, ok := e.Object.(types.Dict); ok && d["Rect"] != nil {
			kinds = append(kinds, *d.Subtype())
		}
	}
	slices.Sort(kinds)
	if !slices.Equal(kinds, []string{"Link", "Text", "Text"}) {
		t.Errorf("the output has %q", kinds)
	}
}
