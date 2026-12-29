package pdfa

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/phsc84/desksafe/internal/pdf"
)

// describe is XMP with these properties.
func describe(properties string) string {
	return `<?xpacket begin='' id='W5M0MpCehiHzreSzNTczkc9d'?><x:xmpmeta xmlns:x='adobe:ns:meta/'>` +
		`<rdf:RDF xmlns:rdf='http://www.w3.org/1999/02/22-rdf-syntax-ns#'><rdf:Description rdf:about='' ` +
		`xmlns:dc='http://purl.org/dc/elements/1.1/' xmlns:pdf='http://ns.adobe.com/pdf/1.3/' xmlns:pdfx='http://ns.adobe.com/pdfx/1.3/' ` +
		`xmlns:xmp='http://ns.adobe.com/xap/1.0/' xmlns:mm='http://ns.adobe.com/xap/1.0/mm/' >` + properties +
		"</rdf:Description></rdf:RDF></x:xmpmeta>\n   <?xpacket end='w'?>\x00\x00"
}

const (
	ids    = "<mm:DocumentID>uuid:1</mm:DocumentID>"
	rights = "<dc:rights><rdf:Alt><rdf:li xml:lang='x-default'>(c) me</rdf:li></rdf:Alt></dc:rights>"
)

// TestDocumentProperties: what the output won't have is named, and the rest is in it, with the date of the
// document and without a title that it never had (PA-4, FP-5, SF-60).
func TestDocumentProperties(t *testing.T) {
	doc := func(info, xmp string) string {
		return withTrailer(t, "/Info 5 0 R", "<</Type/Catalog/Pages 2 0 R/Metadata 4 0 R>>", "<</Type/Pages/Count 1/Kids[3 0 R]>>",
			"<</Type/Page/Parent 2 0 R/MediaBox[0 0 300 300]>>", stream("/Type/Metadata/Subtype/XML", xmp), info)
	}
	for name, c := range map[string]struct {
		file string
		more bool
		date string
	}{
		"usual":            {doc("<</Author(me)/Company()/CreationDate(D:20010203040506+01'00')>>", describe(ids)), false, "D:20010203040506+01'00'"},
		"another entry":    {doc("<</Author(me)/Case(4711)>>", describe(ids)), true, ""},
		"another kind":     {doc("<</Author(me)/Case 4711>>", describe(ids)), true, ""},
		"copyright":        {doc("<</Author(me)>>", describe(rights)), true, ""},
		"damaged metadata": {doc("<</Author(me)>>", "<rdf"), true, ""},
	} {
		a, err := Analyze(t.Context(), c.file)
		if err != nil {
			t.Fatal(name, err)
		}
		if more := slices.Contains(a.Losses, "some document properties are missing in the new file"); more != c.more || more != (len(a.Warnings) == 1) {
			t.Errorf("%s: losses %q, warnings %q", name, a.Losses, a.Warnings)
		}
		f, err := read(t.Context(), c.file)
		if err != nil || f.created != c.date {
			t.Errorf("%s: date %q, %v", name, f.created, err)
		}
	}
	if testing.Short() {
		t.Skip("compiles and runs Ghostscript")
	}
	in := doc("<</Author(me)/Keywords(k)/CreationDate(D:20010203040506+01'00')>>", describe(ids))
	out := filepath.Join(t.TempDir(), "out.pdf")
	if r, err := Convert(t.Context(), in, out, t.TempDir()); err != nil || len(r.Failed) > 0 {
		t.Fatal(r, err)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	pc, err := api.ReadContext(t.Context(), f, pdf.Config())
	if err != nil {
		t.Fatal(err)
	}
	d, err := pc.DereferenceDict(*pc.Info)
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]types.Object{"Author": types.StringLiteral("me"), "Keywords": types.StringLiteral("k"),
		"CreationDate": types.StringLiteral("D:20010203040506+01'00'"), "Title": types.StringLiteral("")} {
		if d[k] != want {
			t.Errorf("%s is %v, want %v", k, d[k], want)
		}
	}
	root, err := pc.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	sd, _, err := pc.DereferenceStreamDict(root["Metadata"])
	if err != nil || sd.DecodeWithLimit(maxMetadata) != nil || strings.Contains(string(sd.Content), "Untitled") {
		t.Errorf("the metadata has a title: %v", err)
	}
	if a, err := Analyze(t.Context(), out); err != nil || len(a.Losses) > 0 {
		t.Errorf("converting the output again would lose something: %+v, %v", a, err)
	}
}

func TestDates(t *testing.T) {
	for d, ok := range map[string]bool{"D:2001": true, "D:20010203040506Z": true, "D:20010203040506Z00'00'": true, "D:20010203040506-05'30": true,
		"D:200102030405060708": false, "2001": false, "D:2001) quit (": false, "D:2001\n": false, "yesterday": false} {
		if dateRe.MatchString(d) != ok {
			t.Errorf("%q: %v", d, !ok)
		}
	}
}

// TestDamagedNamed: a damaged file is named, and a folder run keeps it (SF-69).
func TestDamagedNamed(t *testing.T) {
	b, err := os.ReadFile("../pdf/testdata/five-pages.pdf")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, at := range regexp.MustCompile(`(?m)^\d+ 0 obj`).FindAllIndex(b, -1) {
		d := bytes.Clone(b)
		clear(d[at[0]:at[1]])
		in := filepath.Join(t.TempDir(), "a.pdf")
		if err := os.WriteFile(in, d, 0o600); err != nil {
			t.Fatal(err)
		}
		a, err := Analyze(t.Context(), in)
		if err != nil {
			t.Fatal(err)
		}
		if len(a.Losses) == 0 {
			t.Errorf("%q destroyed: nothing said", b[at[0]:at[1]])
		}
		found = found || slices.Contains(a.Losses, "something may be missing: a part of the original is damaged")
	}
	if !found {
		t.Error("no file was named as damaged")
	}
}
