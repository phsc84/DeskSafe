package pdf

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// plainOf is what Plain makes of a file, or nil when nothing has to change.
func plainOf(t *testing.T, in string) (out string, written bool) {
	t.Helper()
	out = filepath.Join(t.TempDir(), "plain.pdf")
	written, _, err := Plain(t.Context(), in, out)
	if err != nil {
		t.Fatal(err)
	}
	return out, written
}

// TestLayersAsPDFA: the settings of the layers have names, all different, and an order lists every layer (SF-141).
func TestLayersAsPDFA(t *testing.T) {
	const fine = "/Name(a)/Order[27 0 R[(group)28 0 R]]"
	for name, c := range map[string]struct {
		state, configs string
		names          []string // nil: nothing has to change
		added          int      // layers at the end of the order
	}{
		"as it should be":   {fine, "", nil, 0},
		"no name":           {"", "", []string{"Layers 1"}, 0},
		"an empty name":     {"/Name()", "", []string{"Layers 1"}, 0},
		"the same name":     {fine, "/Configs[<</Name(b)>><</Name(a)>>]", []string{"a", "b", "Layers 3"}, 0},
		"for the printer":   {fine, "/Configs[<</Name(b)/AS[]>>]", []string{"a", "b"}, 0},
		"one isn't ordered": {"/Name(a)/Order[[(group)28 0 R]]", "", []string{"a"}, 1},
	} {
		in := documentWith(t, map[int]string{
			1:  "<</Type/Catalog/Pages 2 0 R/AcroForm 40 0 R/OCProperties<</OCGs[27 0 R 28 0 R]/D<<" + c.state + ">>" + c.configs + ">>>>",
			26: "<<>>", 27: "<</Type/OCG/Name(first)>>", 28: "<</Type/OCG/Name(second)>>",
		})
		pc, _, err := Read(t.Context(), in, plainConf)
		if err != nil {
			t.Fatal(err)
		}
		if changed := must(plainLayers(t.Context(), pc)); changed != (c.names != nil) {
			t.Errorf("%s: changed %t", name, changed)
		}
		if c.names == nil {
			continue
		}
		out, _ := plainOf(t, in)
		if pc, _, err = Read(t.Context(), out, plainConf); err != nil {
			t.Fatal(err)
		}
		list := must(layersOf(pc))
		var names []string
		for _, o := range append(types.Array{list["D"]}, must(pc.DereferenceArray(list["Configs"]))...) {
			d := must(pc.DereferenceDict(o))
			names = append(names, *must(types.StringOrHexLiteral(must(pc.Dereference(d["Name"])))))
			if d["AS"] != nil {
				t.Errorf("%s: %v", name, d)
			}
		}
		if !slices.Equal(names, c.names) {
			t.Errorf("%s: names %q, want %q", name, names, c.names)
		}
		order := must(pc.DereferenceArray(must(pc.DereferenceDict(list["D"]))["Order"]))
		n := 0
		for _, o := range order {
			if d, err := pc.DereferenceDict(o); err == nil && d.Type() != nil && *d.Type() == "OCG" {
				n++
			}
		}
		if c.added > 0 && n != c.added {
			t.Errorf("%s: %d layers added to %v", name, n, order)
		}
	}
}

// TestPlainAttachments: nothing of an attached file is left, wherever the document has it, and other notes stay
// (SF-142).
func TestPlainAttachments(t *testing.T) {
	const pinned = "<</Type/Annot/Subtype/FileAttachment/Rect[0 0 9 9]/FS 62 0 R/Contents(pinned)>>"
	for name, objs := range map[string]map[int]string{
		"in the list": nil,
		"at a place of a page": {1: "<</Type/Catalog/Pages 2 0 R>>", 41: pinned,
			42: "<</Type/Annot/Subtype/Text/Rect[0 0 9 9]/Contents(other note)>>"},
		"in the page itself": {1: "<</Type/Catalog/Pages 2 0 R>>",
			3: "<</Type/Page/Parent 2 0 R/Contents 11 0 R/Annots[" + pinned + "<</Type/Annot/Subtype/Text/Rect[0 0 9 9]/Contents(other note)>>]>>"},
		"notes in a list of their own": {1: "<</Type/Catalog/Pages 2 0 R>>", 3: "<</Type/Page/Parent 2 0 R/Contents 11 0 R/Annots 64 0 R>>",
			41: pinned, 42: "<</Type/Annot/Subtype/Text/Rect[0 0 9 9]/Contents(other note)>>", 64: "[41 0 R 42 0 R]"},
		"belonging to the document": {1: "<</Type/Catalog/Pages 2 0 R/AF[62 0 R]/Collection<</Type/Collection>>>>"},
	} {
		out, written := plainOf(t, documentWith(t, objs))
		if !written {
			t.Errorf("%s: not changed", name)
			continue
		}
		s := text(t, out)
		for _, left := range []string{"attached", "pinned", "/EF", "EmbeddedFiles", "Collection"} {
			if strings.Contains(s, left) {
				t.Errorf("%s: %q is still there", name, left)
			}
		}
		if name != "in the list" && name != "belonging to the document" && !strings.Contains(s, "other note") {
			t.Errorf("%s: another note is gone", name)
		}
		if !strings.Contains(s, "PAGE1") {
			t.Errorf("%s: the page is gone", name)
		}
	}
}

const withEmpty = "%PDF-1.7\n1 0 obj\n<</Type/Catalog/Pages 2 0 R/Old 4 0 R>>\nendobj\n2 0 obj\n<</Type/Pages/Count 1/Kids[3 0 R]>>\nendobj\n" +
	"3 0 obj\n<</Type/Page/Parent 2 0 R/MediaBox[0 0 9 9]/Contents 6 0 R>>\nendobj\n4 0 obj\nendobj\n5 0 obj\nendobj\n" +
	"6 0 obj\n<</Length 15>>stream\n5 0 obj\nendobj\n\nendstream\nendobj\n"

// tabled adds the table of objects as Ghostscript writes it.
func tabled(body string, n int) []byte {
	var b bytes.Buffer
	b.WriteString(body)
	b.WriteString("xref\n0 " + string(rune('0'+n)) + "\n0000000000 65535 f \n")
	for nr := 1; nr < n; nr++ {
		at := regexp.MustCompile(`(?m)^` + string(rune('0'+nr)) + ` 0 obj`).FindStringIndex(body)[0]
		s := "0000000000" + types.Integer(at).String()
		b.WriteString(s[len(s)-10:] + " 00000 n \n")
	}
	b.WriteString("trailer\n<</Size " + string(rune('0'+n)) + "/Root 1 0 R>>\nstartxref\n" + types.Integer(len(body)).String() + "\n%%EOF\n")
	return b.Bytes()
}

// TestDropEmpty: objects with nothing in them go, their numbers are free, nothing else moves or changes, not even a
// stream that looks like one (SF-141).
func TestDropEmpty(t *testing.T) {
	f := filepath.Join(t.TempDir(), "a.pdf")
	before := tabled(withEmpty, 7)
	if err := os.WriteFile(f, before, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := DropEmpty(f); err != nil {
		t.Fatal(err)
	}
	after := must(os.ReadFile(f))
	blank := strings.Repeat(" ", len("4 0 obj\nendobj"))
	want := strings.Replace(string(before), "4 0 obj\nendobj\n5 0 obj\nendobj", blank+"\n"+blank, 1)
	at := strings.Index(want, "0000000000 65535 f")
	entries := []byte(want)
	copy(entries[at:], "0000000004 65535 f")
	copy(entries[at+4*20:], "0000000005 00001 f")
	copy(entries[at+5*20:], "0000000000 00001 f")
	if string(after) != string(entries) {
		t.Errorf("got\n%s\nwant\n%s", after, entries)
	}
	if n := pages(t, f); n != 1 {
		t.Errorf("%d pages", n)
	}
	if err := DropEmpty(f); err != nil || !bytes.Equal(must(os.ReadFile(f)), after) { // nothing is left to do
		t.Error("changed again", err)
	}

	whole := string(before)
	for name, bad := range map[string]string{
		"no table":           "%PDF-1.7\n",
		"no number":          "startxref\nx\n%%EOF",
		"beyond the end":     "startxref\n9999\n%%EOF",
		"another form":       strings.Replace(whole, "xref\n0 7", "xref\n1 7", 1),
		"more than there is": strings.Replace(whole, "xref\n0 7", "xref\n0 9999", 1),
	} {
		if err := os.WriteFile(f, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := DropEmpty(f); err == nil {
			t.Errorf("%s: no error", name)
		}
		if string(must(os.ReadFile(f))) != bad {
			t.Errorf("%s: changed", name)
		}
	}
	if err := DropEmpty(f + "x"); err == nil {
		t.Error("no file, no error")
	}
}
