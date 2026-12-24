package pdfa

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"github.com/phsc84/desksafe/internal/pdf"
)

// describe is XMP with these attributes and properties of a description.
func describe(attributes, properties string) string {
	return `<?xpacket begin='' id='W5M0MpCehiHzreSzNTczkc9d'?><x:xmpmeta xmlns:x='adobe:ns:meta/'>` +
		`<rdf:RDF xmlns:rdf='http://www.w3.org/1999/02/22-rdf-syntax-ns#'><rdf:Description rdf:about='' ` +
		`xmlns:dc='http://purl.org/dc/elements/1.1/' xmlns:pdf='http://ns.adobe.com/pdf/1.3/' xmlns:pdfx='http://ns.adobe.com/pdfx/1.3/' ` +
		`xmlns:xmp='http://ns.adobe.com/xap/1.0/' xmlns:mm='http://ns.adobe.com/xap/1.0/mm/' ` + attributes + `>` + properties +
		"</rdf:Description></rdf:RDF></x:xmpmeta>\n   <?xpacket end='w'?>\x00\x00"
}

const (
	dcTitle = "<dc:title><rdf:Alt><rdf:li xml:lang='x-default'>A title</rdf:li></rdf:Alt></dc:title>"
	noTitle = "<dc:title><rdf:Alt><rdf:li xml:lang='x-default'/></rdf:Alt></dc:title>"
	ids     = "<mm:DocumentID>uuid:1</mm:DocumentID><mm:History><rdf:Seq><rdf:li action='saved'/></rdf:Seq></mm:History>"
	rights  = "<dc:rights><rdf:Alt><rdf:li xml:lang='x-default'>(c) me</rdf:li></rdf:Alt></dc:rights>"
)

func TestMoreInXMP(t *testing.T) {
	titled := map[string]string{"Title": "A title", "CreationDate": "D:2001"}
	for name, c := range map[string]struct {
		xmp  string
		info map[string]string
		more bool
		err  bool
	}{
		"none":                    {"", nil, false, false},
		"zeros":                   {"\x00 \n", nil, false, false},
		"usual":                   {describe("pdf:Producer='x' xmp:CreateDate='2001'", dcTitle+ids), titled, false, false},
		"no title at all":         {describe("", noTitle), nil, false, false},
		"only here a title":       {describe("", dcTitle), nil, true, false},
		"only here a date":        {describe("xmp:CreateDate='2001'", ""), nil, true, false},
		"copyright":               {describe("", ids+rights), titled, true, false},
		"rating":                  {describe("xmp:Rating='5'", ""), titled, true, false},
		"link as copyright":       {describe("", "<dc:rights rdf:resource='https://example.com'/>"), titled, true, false},
		"entry of another":        {describe("", "<pdfx:Company>us</pdfx:Company>"), titled, true, false},
		"usual entry":             {describe("", "<pdfx:SourceModified>D:2001</pdfx:SourceModified>"), titled, false, false},
		"no description":          {"<rdf:RDF xmlns:rdf='http://www.w3.org/1999/02/22-rdf-syntax-ns#'><a>b</a></rdf:RDF>", nil, true, false},
		"cut off":                 {describe("", dcTitle)[:500], titled, false, true},
		"cut off in a property":   {strings.Split(describe("", rights), "me</rdf:li>")[0], titled, true, true},
		"something else than XMP": {"hello", nil, false, true},
	} {
		more, err := moreInXMP([]byte(c.xmp), c.info)
		if more != c.more || (err != nil) != c.err {
			t.Errorf("%s: %v, %v", name, more, err)
		}
	}
}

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
		"usual":            {doc("<</Author(me)/Company()/CreationDate(D:20010203040506+01'00')>>", describe("", ids)), false, "D:20010203040506+01'00'"},
		"another entry":    {doc("<</Author(me)/Case(4711)>>", describe("", ids)), true, ""},
		"another kind":     {doc("<</Author(me)/Case 4711>>", describe("", ids)), true, ""},
		"copyright":        {doc("<</Author(me)>>", describe("", rights)), true, ""},
		"damaged metadata": {doc("<</Author(me)>>", "<rdf"), true, ""},
	} {
		a, err := Analyze(t.Context(), c.file)
		if err != nil {
			t.Fatal(name, err)
		}
		if more := slices.Contains(a.Losses, "document properties are removed"); more != c.more || more != (len(a.Warnings) == 1) {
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
	in := doc("<</Author(me)/Keywords(k)/CreationDate(D:20010203040506+01'00')>>", describe("", ids))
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
		"CreationDate": types.StringLiteral("D:20010203040506+01'00'"), "Title": nil} {
		if d[k] != want {
			t.Errorf("%s is %v, want %v", k, d[k], want)
		}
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
