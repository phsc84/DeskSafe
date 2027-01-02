package filecheck

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"

	"github.com/phsc84/desksafe/internal/pdf"
)

// samples are made-up files of the kinds that people have: testdata/letter.pdf and manual.pdf are web pages with
// invented text, printed by Edge; the others are written here.
func samples(t *testing.T) []string {
	t.Helper()
	dir := t.TempDir()
	list := []string{filepath.Join("testdata", "letter.pdf"), filepath.Join("testdata", "manual.pdf")}
	for _, name := range []string{"five-pages.pdf", "photo.pdf", "signed.pdf"} {
		list = append(list, filepath.Join("..", "pdf", "testdata", name))
	}
	put := func(name string, b []byte) string {
		p := filepath.Join(dir, name+".pdf")
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		list = append(list, p)
		return p
	}

	font := "<</Type/Font/Subtype/Type1/BaseFont/Helvetica/Encoding/WinAnsiEncoding>>"
	page := func(more string) string {
		return "<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]/Contents 4 0 R/Resources<</Font<</F 5 0 R>>" + more + ">>>>"
	}
	plain := page("")
	pages := "<</Type/Pages/Count 1/Kids[3 0 R]>>"
	text := "BT/F 24 Tf 60 700 Td(Invoice for M\\374ller, 12 July)Tj ET "
	put("font not embedded", document("", pages, plain, stream("", text), font))
	put("print colours", document("", pages, plain, stream("", "0 1 1 0 k 60 500 200 100 re f 1 0 0 0.2 k 300 500 200 100 re f 0 0 0 1 k "+text), font))
	put("turned", document("", pages, strings.Replace(plain, "/MediaBox", "/Rotate 90/MediaBox", 1), stream("", text), font))
	put("hidden layer", document("/OCProperties<</OCGs[6 0 R 7 0 R]/D<</OFF[6 0 R]/Order[6 0 R 7 0 R]>>>>", pages,
		page("/Properties<</A 6 0 R/B 7 0 R>>"), stream("", text+"/OC/A BDC 1 0 0 rg 60 300 300 100 re f EMC/OC/B BDC 0 0 1 rg 60 150 300 100 re f EMC"), font,
		"<</Type/OCG/Name(hidden)>>", "<</Type/OCG/Name(shown)>>"))
	put("form", document("/AcroForm<</Fields[6 0 R 7 0 R]/DA(/F 12 Tf 0 g)/DR<</Font<</F 5 0 R>>>>>>", pages,
		strings.Replace(plain, "/Contents", "/Annots[6 0 R 7 0 R]/Contents", 1), stream("", text), font,
		"<</Type/Annot/Subtype/Widget/FT/Tx/T(amount)/V(5 \\200 f\\374r \\326l)/DA(/F 12 Tf 0 g)/F 4/Rect[60 600 300 620]/AP<</N 8 0 R>>/P 3 0 R>>",
		"<</Type/Annot/Subtype/Widget/FT/Btn/T(yes)/V/On/AS/On/F 4/Rect[60 560 80 580]/AP<</N<</On 9 0 R/Off 10 0 R>>>>/P 3 0 R>>",
		stream("/Type/XObject/Subtype/Form/BBox[0 0 240 20]/Resources<</Font<</F 5 0 R>>>>", "/Tx BMC BT/F 12 Tf 2 5 Td(5 \\200 f\\374r \\326l)Tj ET EMC"),
		stream("/Type/XObject/Subtype/Form/BBox[0 0 20 20]", "2 w 3 3 m 17 17 l 3 17 m 17 3 l S"),
		stream("/Type/XObject/Subtype/Form/BBox[0 0 20 20]", "")))
	put("attachment", document("/Names<</EmbeddedFiles<</Names[(bill.xml) 6 0 R]>>>>", pages, plain, stream("", text), font,
		"<</Type/Filespec/F(bill.xml)/UF(bill.xml)/EF<</F 7 0 R>>>>", stream("/Type/EmbeddedFile", "<bill/>")))
	put("scan", document("", pages, page("/XObject<</I 6 0 R>>"), stream("", "595 0 0 842 0 0 cm/I Do"), font, scan()))
	put("smoothed picture", document("", pages, page("/XObject<</I 6 0 R>>"), stream("", "123 0 0 103 60 600 cm/I Do"), font, // a logo (SF-145)
		stream("/Type/XObject/Subtype/Image/Width 246/Height 206/BitsPerComponent 8/ColorSpace/DeviceRGB/Interpolate true/SMask 7 0 R", strings.Repeat("\xC0\x20\x40", 246*206)),
		stream("/Type/XObject/Subtype/Image/Width 246/Height 206/BitsPerComponent 8/ColorSpace/DeviceGray", strings.Repeat("\xFF", 246*206))))
	put("notes", document("", pages, strings.Replace(plain, "/Contents", "/Annots[6 0 R 7 0 R 8 0 R]/Contents", 1), stream("", text), font, // SF-146
		"<</Type/Annot/Subtype/Text/F 4/Rect[300 600 324 624]/Contents(no symbol)/P 3 0 R>>",
		"<</Type/Annot/Subtype/Text/F 6/Rect[60 600 300 620]/Contents(hidden)/P 3 0 R>>",
		"<</Type/Annot/Subtype/Link/F 4/Rect[60 690 300 720]/Border[0 0 0]/A<</S/URI/URI(http://a.example)>>/P 3 0 R>>"))
	put("over the edge", overEdge(text, font))
	whole := document("", pages, plain, stream("", text), font)
	put("broken", whole[:len(whole)*2/3])
	put("empty", nil)

	conf := pdf.Config()
	conf.OwnerPW, conf.UserPW = "owner", ""
	protect := func(name string) {
		if err := api.EncryptFile(t.Context(), filepath.Join("..", "pdf", "testdata", "five-pages.pdf"), put(name, nil), conf); err != nil {
			t.Fatal(err)
		}
	}
	protect("printing restricted")
	conf.UserPW = "user"
	protect("needs a password")
	return list
}

// overEdge is a page with stamps and a field that reach over its edges, by a lot or a little, or end there (SF-144).
func overEdge(text, font string) []byte {
	const mark = "1 0 0 rg 0 0 100 50 re f 1 1 1 rg 20 10 60 30 re f"
	objs := []string{"<</Type/Pages/Count 1/Kids[3 0 R]>>", "", stream("", text), font,
		stream("/Type/XObject/Subtype/Form/BBox[0 0 100 50]", mark),
		stream("/Type/XObject/Subtype/Form/BBox[0 0 100 50]/Matrix[0 1 -1 0 0 0]", mark)}
	notes := ""
	for i, rect := range []string{"100 810 200 860", "250 792.5 350 842.5", "400 791.92 500 841.92", "-50 600 50 650", "540 600 640 650", "495.44 500 595.44 550", "100 -20 200 30", "300 0 400 50", "570 20 620 120"} {
		notes += fmt.Sprintf("<</Type/Annot/Subtype/Stamp/F 4/Rect[%s]/AP<</N %d 0 R>>>>", rect, 6+i/8)
	}
	notes += "<</Type/Annot/Subtype/Widget/FT/Tx/T(a)/V(Paid)/DA(/F 12 Tf 0 g)/F 4/Rect[450 400 600 430]/P 3 0 R>>"
	objs[1] = "<</Type/Page/Parent 2 0 R/MediaBox[0 0 595.44 841.92]/Contents 4 0 R/Resources<</Font<</F 5 0 R>>>>/Annots[" + notes + "]>>"
	return document("/AcroForm<</DA(/F 12 Tf 0 g)/DR<</Font<</F 5 0 R>>>>/Fields[]>>", objs...)
}

// document is a PDF whose catalog has more; the objects begin with number 2, the tree of pages.
func document(more string, objs ...string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	objs = append([]string{"<</Type/Catalog/Pages 2 0 R" + more + ">>"}, objs...)
	xref := fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for i, o := range objs {
		xref += fmt.Sprintf("%010d 00000 n \n", b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	at := b.Len()
	fmt.Fprintf(&b, "%strailer<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", xref, len(objs)+1, at)
	return b.Bytes()
}

func stream(dict, data string) string {
	return fmt.Sprintf("<<%s/Length %d>>stream\n%s\nendstream", dict, len(data), data)
}

// scan is a page of a scanner at 100 dpi: grey paper that is never quite the same, and dark bars for lines of text.
func scan() string {
	const w, h = 827, 1169
	r := rand.New(rand.NewSource(1))
	px := make([]byte, w*h)
	for i := range px {
		px[i] = byte(235 + r.Intn(12))
		if x, y := i%w, i/w; x > 90 && x < 700-y%170 && y%34 < 9 && x%23 > 3 {
			px[i] = byte(40 + r.Intn(20))
		}
	}
	var z bytes.Buffer
	c := zlib.NewWriter(&z)
	c.Write(px) //nolint:errcheck // into memory
	c.Close()
	return stream(fmt.Sprintf("/Type/XObject/Subtype/Image/Width %d/Height %d/BitsPerComponent 8/ColorSpace/DeviceGray/Filter/FlateDecode", w, h), z.String())
}
