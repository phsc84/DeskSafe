package pdfa

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/phsc84/desksafe/internal/pdf"
)

// TestTextIsFound: the archived file says which letters its fonts show, also for a font that only had an encoding,
// as Word and macOS write it, and for a glyph that stands for several letters. Ghostscript forgets both (SF-90).
func TestTextIsFound(t *testing.T) {
	widths := "[" + strings.Repeat("500 ", 224) + "]"
	stream := func(s string) string { return fmt.Sprintf("<</Length %d>>stream\n%s\nendstream", len(s), s) }
	font := func(more string) string {
		return "<</Type/Font/Subtype/TrueType/BaseFont/ABCDEF+Go/FirstChar 32/LastChar 255/Widths" + widths +
			"/FontDescriptor<</Type/FontDescriptor/FontName/ABCDEF+Go/Flags 32/FontBBox[0 0 1000 1000]/ItalicAngle 0/Ascent 900" +
			"/Descent -200/CapHeight 700/StemV 80/FontFile2 5 0 R>>" + more + ">>"
	}
	catalog := []string{"<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Count 1/Kids[3 0 R]>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 200]/Contents 4 0 R/Resources<</Font<</F 6 0 R>>>>>>",
		stream("BT /F 20 Tf 10 100 Td (Gr\\366\\337e) Tj ET"),
		strings.Replace(stream(string(goregular.TTF)), "<<", fmt.Sprintf("<</Length1 %d", len(goregular.TTF)), 1)}
	const windows = "/Encoding/WinAnsiEncoding"
	for name, c := range map[string]struct {
		more, table string
		want        []string // codes and texts
	}{
		"only an encoding": {windows, "", []string{"47 0047", "72 0072", "F6 00F6", "DF 00DF", "65 0065"}},
		"several letters": {windows + "/ToUnicode 7 0 R", "beginbfchar <47> <006600660069> <72> <D835DC4F> <65> <> endbfchar",
			[]string{"47 006600660069", "72 D835DC4F", "F6 00F6", "DF 00DF", "65 "}},
	} {
		dir := t.TempDir()
		out := filepath.Join(dir, "out.pdf")
		if r, err := Convert(t.Context(), withObjects(t, append(catalog, font(c.more), stream(c.table))...), out, dir); err != nil || len(r.Failed) > 0 {
			t.Fatal(name, r, err)
		}
		pc, _, err := pdf.Read(t.Context(), out, pdf.Config)
		if err != nil {
			t.Fatal(err)
		}
		tables := ""
		for _, x := range pc.Table {
			if d, ok := x.Object.(types.Dict); ok && d["ToUnicode"] != nil {
				sd, _, err := pc.DereferenceStreamDict(d["ToUnicode"])
				if err != nil || sd.DecodeWithLimit(1<<20) != nil {
					t.Fatal(name, err)
				}
				tables += regexp.MustCompile(`[<> ]`).ReplaceAllString(string(sd.Content), "")
			}
		}
		for _, w := range c.want {
			code, text, _ := strings.Cut(w, " ")
			if !regexp.MustCompile("(?mi)^" + code + "(" + code + ")?" + text + "$").MatchString(tables) {
				t.Errorf("%s: %q is missing in\n%s", name, w, tables)
			}
		}
	}
}

// TestUnreadableText: a file whose text can't be searched any more isn't told as a good one (CK-1).
func TestUnreadableText(t *testing.T) {
	font := "<</Type/Font/Subtype/Type0/BaseFont/A/Encoding/Identity-H/DescendantFonts[<</Type/Font/Subtype/CIDFontType2/BaseFont/A" +
		"/CIDSystemInfo<</Registry(Adobe)/Ordering(Identity)/Supplement 0>>/FontDescriptor<</Type/FontDescriptor/FontName/A/Flags 4" +
		"/FontBBox[0 0 1000 1000]/ItalicAngle 0/Ascent 900/Descent -200/CapHeight 700/StemV 80>>>>]>>"
	out := withObjects(t, "<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Count 1/Kids[3 0 R]>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 200]/Resources<</Font<</F 4 0 R>>>>>>", font)
	for name, c := range map[string]struct {
		before *facts
		told   bool
	}{
		"broken before":     {nil, true},
		"readable before":   {&facts{pages: 1}, true},
		"unreadable before": {&facts{pages: 1, looks: pdf.Looks{Unreadable: 1}}, false},
	} {
		r, err := check(t.Context(), c.before, out)
		if err != nil {
			t.Fatal(err)
		}
		if told := strings.Contains(strings.Join(r.Failed, ","), "text that can be searched"); told != c.told {
			t.Errorf("%s: %q", name, r.Failed)
		}
	}
}
