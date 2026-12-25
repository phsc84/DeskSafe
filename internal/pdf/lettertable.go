package pdf

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/filter"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// letterTable is a font's ToUnicode: the text that each code in a page's content stands for. Both are bytes, the
// text in UTF-16BE. Searching and copying rely on it.
type letterTable map[string]string

// maxTable is far more bytes than a table for all codes of two bytes needs, maxCodes more codes.
const (
	maxTable = 16 << 20
	maxCodes = 1 << 17
)

// readTable reads a table. ok is false for one that can't be read or that builds on another one, which is not in the
// file.
func readTable(sd *types.StreamDict) (t letterTable, ok bool) {
	if sd.DecodeWithLimit(maxTable) != nil {
		return nil, false
	}
	t = letterTable{}
	var section string
	var args []string // of the entry being read; hexadecimal strings start with "<"
	codes := 0        // also those that come again
	for _, w := range tableWords(sd.Content) {
		switch w {
		case "usecmap":
			return nil, false
		case "beginbfchar", "beginbfrange":
			section, args = w, nil
			continue
		case "endbfchar", "endbfrange":
			section = ""
		}
		if section == "" {
			continue
		}
		args = append(args, w)
		switch {
		case section == "beginbfchar" && len(args) == 2:
			codes += t.add(args[0], args[0], args[1])
		case section == "beginbfrange" && len(args) == 3 && w != "[":
			codes += t.add(args[0], args[1], args[2])
		case section == "beginbfrange" && w == "]":
			if len(args) > 3 { // else it is damaged (SF-91)
				codes += t.addEach(args[0], args[3:len(args)-1])
			}
		default:
			continue
		}
		args = nil
		if codes > maxCodes {
			return nil, false
		}
	}
	return t, true
}

// tableWords splits a table into its words. Strings in hexadecimal become "<" and their digits.
func tableWords(b []byte) (words []string) {
	const space = " \t\r\n\f\x00"
	for {
		b = bytes.TrimLeft(b, space)
		if len(b) == 0 {
			return words
		}
		n := 1
		switch {
		case b[0] == '%':
			if n = bytes.IndexAny(b, "\r\n"); n < 0 {
				return words
			}
			b = b[n:]
			continue
		case b[0] == '<' && len(b) > 1 && b[1] != '<':
			if n = bytes.IndexByte(b, '>'); n < 0 {
				return words
			}
			words = append(words, "<"+strings.Join(strings.FieldsFunc(string(b[1:n]), func(r rune) bool { return strings.ContainsRune(space, r) }), ""))
			b = b[n+1:]
			continue
		case !bytes.ContainsRune([]byte("<>[](){}"), rune(b[0])):
			if n = bytes.IndexAny(b[1:], space+"<>[](){}/%"); n < 0 {
				n = len(b)
			} else {
				n++
			}
		}
		words = append(words, string(b[:n]))
		b = b[n:]
	}
}

// tableBytes returns the bytes of a word that is a string in hexadecimal.
func tableBytes(w string) (b []byte, ok bool) {
	digits, ok := strings.CutPrefix(w, "<")
	if !ok {
		return nil, false
	}
	if len(digits)%2 == 1 {
		digits += "0"
	}
	b, err := hex.DecodeString(digits)
	return b, err == nil
}

// add adds the codes from first to last and returns how many, up to more than maxCodes. The first one stands for
// text, each further one for the next letter.
func (t letterTable) add(first, last, text string) (n int) {
	from, ok1 := tableBytes(first)
	to, ok2 := tableBytes(last)
	b, ok3 := tableBytes(text)
	if !ok1 || !ok2 || !ok3 || len(from) != len(to) || len(from) == 0 {
		return 0
	}
	if len(b) == 1 {
		b = []byte{0, b[0]}
	}
	for n <= maxCodes {
		t[string(from)] = string(b)
		n++
		if bytes.Compare(from, to) >= 0 {
			break
		}
		next(from)
		next(b)
	}
	return n
}

// addEach adds the codes from first on, each with its own text, and returns how many.
func (t letterTable) addEach(first string, texts []string) (n int) {
	code, ok := tableBytes(first)
	if !ok {
		return 0
	}
	at := "<" + hex.EncodeToString(code)
	for _, text := range texts {
		n += t.add(at, at, text)
		next(code)
		at = "<" + hex.EncodeToString(code)
	}
	return n
}

// next adds 1 to a number.
func next(b []byte) {
	for i := len(b) - 1; i >= 0; i-- {
		if b[i]++; b[i] != 0 {
			return
		}
	}
}

// stream returns the table as an object for a PDF.
func (t letterTable) stream() (*types.StreamDict, error) {
	codes := map[int][]string{} // by their length
	for code := range t {
		codes[len(code)] = append(codes[len(code)], code)
	}
	var b, entries bytes.Buffer
	b.WriteString("/CIDInit /ProcSet findresource begin\n12 dict begin\nbegincmap\n" +
		"/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n" +
		"/CMapName /Adobe-Identity-UCS def\n/CMapType 2 def\n")
	fmt.Fprintf(&b, "%d begincodespacerange\n", len(codes))
	for n := range 5 {
		if codes[n] == nil {
			continue
		}
		fmt.Fprintf(&b, "<%s> <%s>\n", strings.Repeat("00", n), strings.Repeat("FF", n))
		slices.Sort(codes[n])
		for some := range slices.Chunk(codes[n], 100) { // more aren't allowed at once
			fmt.Fprintf(&entries, "%d beginbfchar\n", len(some))
			for _, code := range some {
				fmt.Fprintf(&entries, "<%X> <%X>\n", code, t[code])
			}
			entries.WriteString("endbfchar\n")
		}
	}
	b.WriteString("endcodespacerange\n")
	b.Write(entries.Bytes())
	b.WriteString("endcmap\nCMapName currentdict /CMap defineresource pop\nend\nend\n")
	sd := &types.StreamDict{Dict: types.Dict{"Filter": types.Name(filter.Flate)}, Content: b.Bytes(),
		FilterPipeline: []types.PDFFilter{{Name: filter.Flate}}}
	return sd, sd.Encode()
}
