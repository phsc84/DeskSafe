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
	return withObjects(t,
		"<</Type/Catalog/Pages 2 0 R"+more+">>",
		"<</Type/Pages/Count 1/Kids[3 0 R]>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 300 300]/Annots["+strings.Join(annotations, "")+"]>>",
		"<</Type/StructTreeRoot/K[5 0 R]>>",
		"<</Type/StructElem/S/P/P 4 0 R/Pg 3 0 R/K 0>>",
	)
}

// withObjects writes a PDF with these objects, the first of which is the catalog.
func withObjects(t *testing.T, objs ...string) string {
	t.Helper()
	return withTrailer(t, "", objs...)
}

// withTrailer is withObjects with more in the trailer.
func withTrailer(t *testing.T, more string, objs ...string) string {
	t.Helper()
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	xref := fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for i, o := range objs {
		xref += fmt.Sprintf("%010d 00000 n \n", b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	at := b.Len()
	fmt.Fprintf(&b, "%strailer<</Size %d/Root 1 0 R%s>>\nstartxref\n%d\n%%%%EOF\n", xref, len(objs)+1, more, at)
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
	hidden  = "<</Type/Annot/Subtype/Text/Rect[10 10 30 30]/F 6/Contents(gone, hidden)>>"
	start   = "<</Type/Annot/Subtype/Link/Rect[40 10 60 30]/F 4/A<</S/Launch/F(a.exe)>>>>"
	screen  = "<</Type/Annot/Subtype/Screen/Rect[40 10 60 30]/F 4/T(gone)>>"
)

// TestRemovedNotesNamed: what Ghostscript leaves out is named, and a folder run keeps the original (FP-5, SF-47).
func TestRemovedNotesNamed(t *testing.T) {
	loss := []string{"notes, links or media are missing in the new file"}
	for name, c := range map[string]struct {
		file     string
		losses   []string
		warnings int
	}{
		"allowed ones":          {withAnnotations(t, "", note, link, popup), nil, 0},
		"a hidden note":         {withAnnotations(t, "", note, hidden), loss, 1},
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
	if !slices.Equal(kinds, []string{"Link", "Text"}) {
		t.Errorf("the output has %q", kinds)
	}
}

// stream is the source of a stream.
func stream(dict, data string) string {
	return fmt.Sprintf("<<%s/Length %d>>stream\n%s\nendstream", dict, len(data), data)
}

// page writes a PDF of one page with this content; x is a picture that it can draw as X.
func page(t *testing.T, content, x string) string {
	t.Helper()
	return withObjects(t, "<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Count 1/Kids[3 0 R]>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 300 300]/Contents 4 0 R/Resources<</XObject<</X 5 0 R>>>>>>", content, x)
}

// TestDamagedContentNamed: Ghostscript leaves out what it can't read and goes on; the result must say so, which
// also keeps the original in a folder run (SF-55).
func TestDamagedContentNamed(t *testing.T) {
	const picture = "/Type/XObject/Subtype/Image/Width 10/Height 10/BitsPerComponent 8/ColorSpace/DeviceGray"
	draw := stream("", "q 50 0 0 50 0 0 cm /X Do Q")
	for name, c := range map[string]struct {
		file   string
		failed int
	}{
		"good":            {page(t, draw, stream(picture, strings.Repeat("x", 100))), 0},
		"page":            {page(t, stream("/Filter/FlateDecode", "damaged"), "null"), 1},
		"picture":         {page(t, draw, stream(picture+"/Filter/FlateDecode", "damaged")), 1},
		"photo":           {page(t, draw, stream(picture+"/Filter/DCTDecode", "damaged")), 1},
		"picture cut off": {page(t, draw, stream(picture, "xxx")), 1},
	} {
		out, work := filepath.Join(t.TempDir(), "out.pdf"), t.TempDir()
		r, err := Convert(t.Context(), c.file, out, work)
		if err != nil {
			t.Fatal(name, err)
		}
		if len(r.Failed) != c.failed {
			t.Errorf("%s: %q", name, r.Failed)
		}
		// Later, the same is found again (SF-133), and nothing stays behind.
		again, err := Recheck(t.Context(), c.file, out, work)
		if left, _ := os.ReadDir(work); err != nil || !slices.Equal(again, r.Failed) || len(left) != 0 {
			t.Errorf("%s: %q later, %v, left %v", name, again, err, left)
		}
	}
}

// TestWhatGhostscriptSays: only what is known to be harmless doesn't count.
func TestWhatGhostscriptSays(t *testing.T) {
	const errors, warnings = "The following errors were encountered at least once while processing this file:\n",
		"The following warnings were encountered at least once while processing this file:\n"
	const end = "\n   **** This file had errors that were repaired or ignored.\n   **** Please notify the author\n"
	for text, want := range map[string]bool{
		"Processing pages 1 through 5.\nPage 1\n":                                                    false,
		errors + "\tcircular reference to indirect object\n" + end:                                   false,
		errors + "\tcircular reference to indirect object\n\terror reading a stream\n" + end:         true,
		warnings + "\t/Length present in Encryption dictionary and /V is neither 2 nor 3\n\n" + end:  false, // SF-143
		warnings + "\tgarbage left on stack\n\n" + errors + "\terror executing PDF token\n" + end:    true,
		warnings + "\tgarbage left on stack\r\n\r\n" + errors + "\tobject lacks an endobj\r\n" + end: false,
		errors + "\t\n" + end: true, // it has no words for some
		end:                   true,
		"   **** Error: Page drawing error occurred.\n               Output may be incorrect.\n":                                    true,
		"Requested glyph not present in source font,\n not permitted in PDF/A or PDF/X, glyph will not be present in output file\n": true,
	} {
		if got := (&said{b: []byte(text)}).incomplete(); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}

// TestEndOfOutput: what Ghostscript says last is kept, however much it says.
func TestEndOfOutput(t *testing.T) {
	e := &said{}
	for range 50_000 {
		if n, err := e.Write([]byte("Page 1\n")); n != 7 || err != nil {
			t.Fatal(n, err)
		}
	}
	fmt.Fprint(e, "last")
	if !bytes.HasSuffix(e.b, []byte("Page 1\nlast")) || len(e.b) > 128<<10+4 {
		t.Errorf("%d bytes, %q", len(e.b), e.b[len(e.b)-20:])
	}
}

// TestClaimOfAnother: a picture that says it comes from a PDF/A file doesn't make the document one (SF-54).
func TestClaimOfAnother(t *testing.T) {
	xmp := stream("/Type/Metadata/Subtype/XML", `<rdf:Description pdfaid:part="2" pdfaid:conformance="B"/>`)
	picture := stream("/Type/XObject/Subtype/Image/Width 1/Height 1/BitsPerComponent 8/ColorSpace/DeviceGray/Metadata 4 0 R", "x")
	for catalog, want := range map[string]bool{"": false, "/Metadata 4 0 R": true} {
		a, err := Analyze(t.Context(), withObjects(t, "<</Type/Catalog/Pages 2 0 R"+catalog+">>", "<</Type/Pages/Count 1/Kids[3 0 R]>>",
			"<</Type/Page/Parent 2 0 R/MediaBox[0 0 300 300]/Resources<</XObject<</X 5 0 R>>>>>>", xmp, picture))
		if err != nil {
			t.Fatal(err)
		}
		if (a.PDFA != nil) != want {
			t.Errorf("%q: %v", catalog, a.PDFA)
		}
	}
}

// TestAttachmentsRemoved: the page says that attachments are removed; the new file then has none, and is no longer
// told as one that failed a check (SF-142).
func TestAttachmentsRemoved(t *testing.T) {
	in := withObjects(t, "<</Type/Catalog/Pages 2 0 R/Names<</EmbeddedFiles<</Names[(a.xml) 4 0 R]>>>>>>",
		"<</Type/Pages/Count 1/Kids[3 0 R]>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 300 300]/Annots[<</Type/Annot/Subtype/FileAttachment/F 4/Rect[9 9 29 29]/FS 4 0 R>>]>>",
		"<</Type/Filespec/F(a.xml)/UF(a.xml)/EF<</F 5 0 R>>>>", stream("/Type/EmbeddedFile", "<attached/>"))
	a, err := Analyze(t.Context(), in)
	if err != nil || !slices.Contains(a.Warnings, "Attachments are removed.") || !slices.Contains(a.Losses, "attachments are missing in the new file") {
		t.Fatalf("%+v, %v", a, err)
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "out.pdf")
	r, err := Convert(t.Context(), in, out, dir)
	if err != nil || len(r.Failed) > 0 {
		t.Fatal(r, err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, left := range []string{"EmbeddedFile", "/EF", "FileAttachment"} {
		if bytes.Contains(b, []byte(left)) {
			t.Errorf("%s is still there", left)
		}
	}
}
