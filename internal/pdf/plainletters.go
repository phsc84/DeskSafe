package pdf

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// Letters is the text of the placeholders that Plain wrote, one letter for each.
type Letters map[string]string

// fonts returns the fonts of a document, also those that are no objects of their own.
func fonts(pc *model.Context) (all []types.Dict) {
	var walk func(o types.Object, depth int)
	walk = func(o types.Object, depth int) {
		if depth > 50 {
			return
		}
		switch o := o.(type) {
		case types.StreamDict:
			walk(o.Dict, depth+1)
		case types.Array:
			for _, x := range o {
				walk(x, depth+1)
			}
		case types.Dict:
			if kind := o.Subtype(); kind != nil && slices.Contains([]string{"Type0", "Type1", "MMType1", "TrueType", "Type3"}, *kind) {
				all = append(all, o)
			}
			for _, x := range o {
				walk(x, depth+1)
			}
		}
	}
	for _, x := range pc.Table {
		if x != nil && !x.Free {
			walk(x.Object, 0)
		}
	}
	return all
}

// plainTable returns the table of letters that Ghostscript needs for a font, or nil if it does right with what the
// font has (SF-90). It makes another kind of font of every TrueType font, and forgets the encoding that said which
// letters the codes are. And it knows only texts of two bytes, or of four for fonts with many letters: other ones
// are left out or cut, as "ffi" for one glyph.
func plainTable(pc *model.Context, font types.Dict) letterTable {
	var t letterTable
	if o := font["ToUnicode"]; o != nil {
		sd, _, err := pc.DereferenceStreamDict(o)
		if err != nil || sd == nil {
			return nil
		}
		var ok bool
		if t, ok = readTable(sd); !ok {
			return nil
		}
	}
	kind := *font.Subtype()
	changed := false
	if kind == "TrueType" {
		for code, text := range encodedText(pc, font) {
			if _, ok := t[string([]byte{code})]; !ok {
				if t == nil {
					t = letterTable{}
				}
				t[string([]byte{code})], changed = utf16Text(text), true
			}
		}
	}
	for _, text := range t {
		changed = changed || !carried(kind, text)
	}
	if !changed {
		return nil
	}
	return t
}

// carried reports whether Ghostscript keeps this text of a glyph.
func carried(kind, text string) bool { return len(text) == 2 || kind == "Type0" && len(text) == 4 }

func utf16Text(s string) string {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		b = append(b, byte(u>>8), byte(u))
	}
	return string(b)
}

// unreadable reports whether nothing says which letters a font shows: such text can't be found or copied.
func unreadable(font types.Dict) bool {
	if font["ToUnicode"] != nil {
		return false
	}
	kind := *font.Subtype()
	return kind == "Type0" || kind == "TrueType" && font["Encoding"] == nil
}

// plainLetters gives each font such a table. Text that Ghostscript doesn't keep is replaced by a letter for private
// use that the document doesn't have; Restore puts it back.
func plainLetters(pc *model.Context) (Letters, bool, error) {
	tables := map[int]letterTable{}
	all := fonts(pc)
	used := map[string]bool{}
	for i, font := range all {
		if tables[i] = plainTable(pc, font); tables[i] != nil {
			for _, text := range tables[i] {
				used[text] = true
			}
		} else if sd, _, err := pc.DereferenceStreamDict(font["ToUnicode"]); err == nil && sd != nil {
			t, _ := readTable(sd)
			for _, text := range t {
				used[text] = true
			}
		}
	}
	placeholders, private := map[string]string{}, 0xEFFF // downwards: fonts begin with E000 and F000 for their own
	changed := false
	for i, font := range all {
		t := tables[i]
		if t == nil {
			continue
		}
		for _, code := range sortedCodes(t) {
			text := t[code]
			if carried(*font.Subtype(), text) {
				continue
			}
			p := placeholders[text]
			for ; p == "" && private >= 0xE000; private-- {
				if c := string([]byte{byte(private >> 8), byte(private)}); !used[c] {
					p = c
				}
			}
			if p == "" { // thousands of them; the font has nothing better
				continue
			}
			placeholders[text], t[code] = p, p
		}
		sd, err := t.stream()
		if err != nil {
			return nil, false, err
		}
		ref, err := pc.IndRefForNewObject(*sd)
		if err != nil {
			return nil, false, err
		}
		font["ToUnicode"], changed = *ref, true
	}
	back := Letters{}
	for text, p := range placeholders {
		back[p] = text
	}
	return back, changed, nil
}

func sortedCodes(t letterTable) []string {
	codes := make([]string, 0, len(t))
	for code := range t {
		codes = append(codes, code)
	}
	slices.Sort(codes)
	return codes
}

// Restore puts the text of the placeholders into the file that Ghostscript made of Plain's copy. It adds the new
// tables at the end, as PDF allows it, and leaves everything else as Ghostscript wrote it.
func Restore(ctx context.Context, file string, letters Letters) error {
	if len(letters) == 0 {
		return nil
	}
	pc, _, err := Read(ctx, file, Config)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	const start = "startxref"
	from, to := bytes.LastIndex(b, []byte("\ntrailer")), bytes.LastIndex(b, []byte(start))
	if from < 0 || to < from {
		return fmt.Errorf("%s has no trailer", file)
	}
	trailer := strings.TrimSpace(string(b[from+len("\ntrailer") : to]))
	before := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(string(b[to+len(start):])), "%%EOF"))

	out := bytes.NewBuffer(bytes.TrimRight(b, "\r\n"))
	out.WriteByte('\n')
	var list strings.Builder
	done := map[int]bool{}
	for _, font := range fonts(pc) {
		ref := font.IndirectRefEntry("ToUnicode")
		if ref == nil || done[int(ref.ObjectNumber)] {
			continue
		}
		nr := int(ref.ObjectNumber)
		done[nr] = true
		sd, err := restored(pc, *ref, letters)
		if err != nil {
			return err
		}
		if sd == nil {
			continue
		}
		fmt.Fprintf(&list, "%d 1\n%010d %05d n \n", nr, out.Len(), int(ref.GenerationNumber))
		fmt.Fprintf(out, "%d %d obj\n<</Filter/FlateDecode/Length %d>>\nstream\n", nr, int(ref.GenerationNumber), len(sd.Raw))
		out.Write(sd.Raw)
		out.WriteString("\nendstream\nendobj\n")
	}
	if list.Len() == 0 {
		return nil
	}
	at := out.Len()
	fmt.Fprintf(out, "xref\n%strailer\n%s\n/Prev %s\n>>\nstartxref\n%d\n%%%%EOF\n", &list, strings.TrimSuffix(trailer, ">>"), before, at)
	return os.WriteFile(file, out.Bytes(), 0o600)
}

// restored returns the table ref with the text of its placeholders, or nil if it has none.
func restored(pc *model.Context, ref types.IndirectRef, letters Letters) (*types.StreamDict, error) {
	sd, _, err := pc.DereferenceStreamDict(ref)
	if err != nil || sd == nil {
		return nil, err
	}
	t, ok := readTable(sd)
	if !ok {
		return nil, fmt.Errorf("the letters of a font can't be read")
	}
	changed := false
	for code, p := range t {
		if text, ok := letters[p]; ok {
			t[code], changed = text, true
		}
	}
	if !changed {
		return nil, nil
	}
	return t.stream()
}
