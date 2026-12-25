package pdf

import (
	"bytes"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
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
		"none, says Ghostscript":  {describe("", strings.Replace(dcTitle, "A title", "'Untitled'", 1)), nil, false, false},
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
		more, err := MoreInXMP([]byte(c.xmp), c.info)
		if more != c.more || (err != nil) != c.err {
			t.Errorf("%s: %v, %v", name, more, err)
		}
	}
}

// TestSameDocument: a document that was made smaller, or whose pages were turned, still says when it was made and
// what its metadata say, except that it is PDF/A (SF-63).
func TestSameDocument(t *testing.T) {
	const claim = "<pdfaid:part xmlns:pdfaid='http://www.aiim.org/pdfa/ns/id/'>2</pdfaid:part>"
	doc := func(info, xmp string) string {
		return documentWith(t, map[int]string{70: streamObject("/Type/Metadata/Subtype/XML", xmp), 80: info})
	}
	const info = "<</Title(T)/Case(4711)/Producer(Word)/CreationDate(D:20010203040506Z)/ModDate(D:20020203040506Z)>>"
	kept := map[string]string{"Title": "T", "Case": "4711", "CreationDate": "D:20010203040506Z"}
	for name, c := range map[string]struct {
		in, xmp string // xmp: what stays of the metadata
		info    map[string]string
		archive bool
	}{
		"all":       {doc(info, describe("", rights)), describe("", rights), kept, false},
		"element":   {doc(info, describe("", rights+claim)), describe("", rights), kept, true},
		"attribute": {doc(info, describe("pdfaid:part='2' pdfaid:conformance = \"B\"", rights)), describe("", rights), kept, true},
		"odd claim": {doc(info, describe("", "<pdfaid:part><b>2</b></pdfaid:part>")), "", kept, true},
		"UTF-16":    {doc(info, "\xFE\xFF\x00<"), "", kept, false},
		"no date":   {doc("<</Title(T)>>", describe("", rights)), describe("", rights), map[string]string{"Title": "T"}, false},
	} {
		if i := must(Open(t.Context(), c.in)); !i.Described || i.Archive != c.archive {
			t.Errorf("%s: %+v", name, i)
		}
		dir := t.TempDir()
		smaller, turned, deleted := filepath.Join(dir, "smaller.pdf"), filepath.Join(dir, "turned.pdf"), filepath.Join(dir, "deleted.pdf")
		must(Compress(t.Context(), c.in, smaller, Lossless, nil))
		must(Rearrange(t.Context(), c.in, turned, []PageEdit{{Page: 1, Rotate: 90}, {Page: 2}, {Page: 3}}))
		must(Rearrange(t.Context(), c.in, deleted, []PageEdit{{Page: 1}}))
		for f, want := range map[string]string{smaller: c.xmp, turned: c.xmp, deleted: ""} {
			pc := must(api.ReadContextFile(t.Context(), f))
			about := must(Properties(pc))
			if about["ModDate"] <= "D:2026" || !strings.HasPrefix(about["Producer"], "pdfcpu ") {
				t.Errorf("%s, %s: changed %s by %s", name, filepath.Base(f), about["ModDate"], about["Producer"])
			}
			delete(about, "ModDate")
			delete(about, "Producer")
			if !maps.Equal(about, c.info) {
				t.Errorf("%s, %s: %v, want %v", name, filepath.Base(f), about, c.info)
			}
			xmp, ok := metadata(pc, must(pc.Catalog()))
			if !ok || string(bytes.TrimSpace(xmp)) != strings.TrimSpace(want) && !sameWords(string(xmp), want) {
				t.Errorf("%s, %s: metadata %q, want %q", name, filepath.Base(f), xmp, want)
			}
			if strings.Contains(text(t, f), pdfaPart) {
				t.Errorf("%s, %s says that it is PDF/A", name, filepath.Base(f))
			}
		}
	}
}

// sameWords compares two texts without the spaces before the end of an element.
func sameWords(a, b string) bool {
	return strings.ReplaceAll(a, " >", ">") == strings.ReplaceAll(b, " >", ">")
}

// TestNoProperties: a document without properties gets none but the date of the change.
func TestNoProperties(t *testing.T) {
	pc := must(api.ReadContextFile(t.Context(), document(t)))
	pc.Info = nil
	out := filepath.Join(t.TempDir(), "out.pdf")
	if err := writeSame(t.Context(), pc, out); err != nil {
		t.Fatal(err)
	}
	pc = must(api.ReadContextFile(t.Context(), out))
	if d := must(pc.DereferenceDict(*pc.Info)); len(d) != 2 || d["ModDate"] == nil || d["Producer"] == nil {
		t.Errorf("%v", d)
	}
}
