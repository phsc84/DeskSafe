package pdf

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

func tableOf(t *testing.T, content string) (letterTable, bool) {
	t.Helper()
	sd := types.StreamDict{Dict: types.Dict{}, Raw: []byte(content)}
	return readTable(&sd)
}

func TestReadTable(t *testing.T) {
	for name, c := range map[string]struct {
		content string
		want    letterTable // nil: can't be read
	}{
		"single":        {"1 begincodespacerange <00> <FF> endcodespacerange 2 beginbfchar <41> <0042> <4 2><0066\n0069> endbfchar", letterTable{"A": "\x00B", "B": "\x00f\x00i"}},
		"range":         {"beginbfrange <0041><0043><00FE> endbfrange", letterTable{"\x00A": "\x00\xFE", "\x00B": "\x00\xFF", "\x00C": "\x01\x00"}},
		"each":          {"beginbfrange<09><0A>[<0061> <00620063>]<20><20><0020>endbfrange", letterTable{"\x09": "\x00a", "\x0A": "\x00b\x00c", " ": "\x00 "}},
		"a byte only":   {"beginbfchar <41> <62> endbfchar", letterTable{"A": "\x00b"}},
		"odd digits":    {"beginbfchar <41> <006> endbfchar", letterTable{"A": "\x00\x60"}},
		"no text":       {"beginbfchar <41> <> endbfchar", letterTable{"A": ""}},
		"comment":       {"beginbfchar % <41> <0042>\n<43> <0044> endbfchar % end", letterTable{"C": "\x00D"}},
		"wrong entries": {"beginbfchar <41> /a <4Z> <0041> <43> <0044> endbfchar beginbfrange <41> <0042> <0041> endbfrange <45> <0046>", letterTable{"C": "\x00D"}},
		"cut":           {"beginbfchar <41> <0042> <42", letterTable{"A": "\x00B"}},
		"dictionary":    {"/CIDSystemInfo << /Ordering (UCS) >> def beginbfchar <41><0042> endbfchar", letterTable{"A": "\x00B"}},
		"of others":     {"/Adobe-Japan1-UCS2 usecmap beginbfchar <41> <0042> endbfchar", nil},
		"too many":      {"beginbfrange <000000> <FFFFFF> <0042> endbfrange", nil},
		"again":         {"beginbfrange" + strings.Repeat("<0000><FFFF><0042>", 3) + "endbfrange", nil},
		"a stray ]":     {"beginbfrange ] <41>] <41><41><0042> endbfrange", letterTable{"A": "\x00B"}},
	} {
		got, ok := tableOf(t, c.content)
		if ok != (c.want != nil) || ok && !maps.Equal(got, c.want) {
			t.Errorf("%s: %.200s, %v", name, fmt.Sprintf("%q", got), ok)
		}
	}
}

func TestWriteTable(t *testing.T) {
	table := letterTable{"\x00\x01": "\xD8\x35\xDC\x4F", "\x00\x02": ""}
	for i := range 250 {
		table[string([]byte{byte(i)})] = "\x00f\x00i"
	}
	sd, err := table.stream()
	if err != nil {
		t.Fatal(err)
	}
	if s := string(sd.Content); !strings.Contains(s, "2 begincodespacerange\n<00> <FF>\n<0000> <FFFF>\nendcodespacerange") ||
		strings.Count(s, "100 beginbfchar") != 2 || strings.Count(s, "\n50 beginbfchar") != 1 || !strings.Contains(s, "\n2 beginbfchar\n<0001> <D835DC4F>\n") {
		t.Error(s)
	}
	again := types.StreamDict{Dict: sd.Dict, Raw: sd.Raw, FilterPipeline: sd.FilterPipeline}
	if got, ok := readTable(&again); !ok || !maps.Equal(got, table) {
		t.Errorf("%q, %v", got, ok)
	}
}

func TestGlyphText(t *testing.T) {
	for name, want := range map[string]string{"A": "A", "eacute": "é", "fi": "ﬁ", "f_f_i": "ffi", "T_h.liga": "Th", "afii10017": "А",
		"uni0041": "A", "uni00410042": "AB", "uni004": "", "uni00e9": "", "uniD835": "", "u1D44F": "𝑏", "u0041": "A", "u41": "", "u": "u", "uni": "",
		"g12": "", ".notdef": "", "": "", "dalethatafpatah": "\u05D3\u05B2", "space_g12": " "} {
		if got := glyphText(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

func TestEncodedText(t *testing.T) {
	pc := &model.Context{XRefTable: &model.XRefTable{Table: map[int]*model.XRefTableEntry{}}}
	changes := types.Array{types.Integer(65), types.Name("Omega"), types.Name("g12"), types.Integer(300), types.Name("a"), types.Integer(-1), types.Name("b")}
	for name, c := range map[string]struct {
		encoding types.Object
		want     map[byte]string
	}{
		"Windows":        {types.Name("WinAnsiEncoding"), map[byte]string{'\'': "'", 'A': "A", 0x80: "€", 0x81: "", 0xAD: "-", 0xE4: "ä", 0x7F: "", 0x1F: "", ' ': " ", 0xFF: "ÿ"}},
		"Mac":            {types.Name("MacRomanEncoding"), map[byte]string{'A': "A", 0x8A: "ä", 0xDE: "ﬁ", 0xE4: "‰"}},
		"standard":       {types.Name("StandardEncoding"), map[byte]string{'\'': "’", '`': "‘", '~': "~", 0x7F: "", 0xA0: "", 0xA1: "¡", 0xAE: "ﬁ", 0xB0: "", 0xB1: "–", 0xBF: "¿", 0xCF: "ˇ", 0xD0: "—", 0xE1: "Æ", 0xE8: "Ł", 0xF1: "æ", 0xF5: "ı", 0xFB: "ß", 0xFF: ""}},
		"with changes":   {types.Dict{"BaseEncoding": types.Name("WinAnsiEncoding"), "Differences": changes}, map[byte]string{'A': "\u2126", 'B': "", 'C': "C", 0xE4: "ä", 300 - 256: ","}},
		"changes only":   {types.Dict{"Differences": changes}, map[byte]string{'A': "\u2126", 'C': "C", 0xE4: "", 0xE1: "Æ"}},
		"wrong encoding": {types.Dict{"Differences": types.Name("x")}, map[byte]string{'A': "A"}},
	} {
		got := encodedText(pc, types.Dict{"Encoding": c.encoding})
		for code, want := range c.want {
			if got[code] != want {
				t.Errorf("%s: %x is %q, want %q", name, code, got[code], want)
			}
		}
	}
	if got := encodedText(pc, types.Dict{}); len(got) > 0 {
		t.Errorf("without an encoding: %q", got)
	}
}

// withFonts is document whose page 1 has these fonts; the objects 27 and 28 are tables of letters.
func withFonts(t *testing.T, fonts string) string {
	t.Helper()
	table := func(s string) string {
		s = "beginbfchar " + s + " endbfchar"
		return fmt.Sprintf("<</Length %d>>stream\n%s\nendstream", len(s), s)
	}
	return documentWith(t, map[int]string{
		3:  "<</Type/Page/Parent 2 0 R/Contents 11 0 R/Resources<</Font<<" + fonts + ">>>>>>",
		27: table("<41> <006600660069> <42> <EFFF> <43> <>"), 28: table("<41> <0061>")})
}

const simple = "/Type/Font/BaseFont/Helvetica"

func TestLettersNeeded(t *testing.T) { // SF-90
	for name, c := range map[string]struct {
		font             string
		mute, unreadable int
	}{
		"TrueType with an encoding":        {"/F<<" + simple + "/Subtype/TrueType/Encoding/WinAnsiEncoding>>", 1, 0},
		"TrueType with a table for some":   {"/F<<" + simple + "/Subtype/TrueType/Encoding/WinAnsiEncoding/ToUnicode 28 0 R>>", 1, 0},
		"TrueType that has only a table":   {"/F<<" + simple + "/Subtype/TrueType/ToUnicode 28 0 R>>", 0, 0},
		"TrueType without anything":        {"/F<<" + simple + "/Subtype/TrueType>>", 0, 1},
		"Type 1":                           {"/F<<" + simple + "/Subtype/Type1/Encoding/WinAnsiEncoding>>", 0, 0},
		"Type 1 with a table":              {"/F<<" + simple + "/Subtype/Type1/ToUnicode 28 0 R>>", 0, 0},
		"Type 1 with several letters":      {"/F<<" + simple + "/Subtype/Type1/ToUnicode 27 0 R>>", 1, 0},
		"a table that isn't in the file":   {"/F<<" + simple + "/Subtype/Type1/ToUnicode 99 0 R>>", 0, 0},
		"two fonts, one of them an object": {"/F<<" + simple + "/Subtype/TrueType>>/G<<" + simple + "/Subtype/TrueType/Encoding/MacRomanEncoding>>", 1, 1},
	} {
		pc, _, err := Read(t.Context(), withFonts(t, c.font), Config)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if l := LooksOf(pc); l.Mute != c.mute || l.Unreadable != c.unreadable {
			t.Errorf("%s: %+v", name, l)
		}
	}
}

// TestLettersKept: Plain gives a font a table that Ghostscript can keep, and Restore puts the text back.
func TestLettersKept(t *testing.T) {
	in := withFonts(t, "/F<<"+simple+"/Subtype/TrueType/Encoding/WinAnsiEncoding/ToUnicode 27 0 R>>/G<<"+simple+"/Subtype/Type1/ToUnicode 28 0 R>>")
	out := filepath.Join(t.TempDir(), "out.pdf")
	written, letters, err := Plain(t.Context(), in, out)
	if err != nil || !written {
		t.Fatal(written, err)
	}
	if want := (Letters{"\xEF\xFE": "\x00f\x00f\x00i", "\xEF\xFD": ""}); !maps.Equal(letters, want) { // EFFF is taken
		t.Errorf("letters %q", letters)
	}
	check := func(name, a string) {
		t.Helper()
		pc, _, err := Read(t.Context(), out, Config)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, f := range fonts(pc) {
			if f["ToUnicode"] == nil { // the others of the document
				continue
			}
			sd, _, err := pc.DereferenceStreamDict(f["ToUnicode"])
			if err != nil {
				t.Fatal(err)
			}
			table, ok := readTable(sd)
			if !ok {
				t.Fatalf("%s: a table can't be read", name)
			}
			if *f.Subtype() == "Type1" {
				if len(table) != 1 || table["A"] != "\x00a" {
					t.Errorf("%s: the other font has %q", name, table)
				}
				continue
			}
			n++
			if table["A"] != a || table["B"] != "\xEF\xFF" || table["D"] != "\x00D" || table["\xE4"] != "\x00ä"[:1]+"\xE4" {
				t.Errorf("%s: %q", name, table)
			}
		}
		if n != 1 {
			t.Errorf("%s: %d fonts", name, n)
		}
	}
	check("placeholders", "\xEF\xFE")

	before, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := Restore(t.Context(), out, nil); err != nil {
		t.Fatal(err)
	}
	check("nothing to restore", "\xEF\xFE")
	if err := Restore(t.Context(), out, letters); err != nil {
		t.Fatal(err)
	}
	check("restored", "\x00f\x00f\x00i")
	after, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(after), strings.TrimSpace(string(before))) || len(after) == len(before) {
		t.Error("what was there has changed")
	}
	if err := Restore(t.Context(), out, letters); err != nil {
		t.Fatal(err)
	}
	if again, err := os.ReadFile(out); err != nil || len(again) != len(after) {
		t.Errorf("%d bytes became %d, though nothing was left to restore (%v)", len(after), len(again), err)
	}
}
