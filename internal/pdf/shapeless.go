package pdf

import (
	"bytes"
	"encoding/hex"
	"slices"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// shapeless counts the pages and drawings that show a letter which its font doesn't have: number 0 of a composite font,
// an empty box in most of them. PDF/A doesn't allow that, and Ghostscript copies it (SF-147).
func shapeless(pc *model.Context) (n int) {
	for nr, x := range pc.Table {
		if x == nil || x.Free {
			continue
		}
		var fonts map[string]int
		var content []byte
		var err error
		switch o := x.Object.(type) {
		case types.Dict:
			if kind := o.Type(); kind == nil || *kind != "Page" {
				continue
			}
			if fonts = withBox(pc, inherited(pc, o, "Resources")["Resources"]); len(fonts) > 0 {
				content, err = pc.PageContent(o, nr)
			}
		case types.StreamDict:
			if fonts = withBox(pc, o.Dict["Resources"]); len(fonts) > 0 {
				err = o.DecodeWithLimit(maxDecoded)
				content = o.Content
			}
		}
		if err == nil && len(fonts) > 0 && showsBox(content, fonts) {
			n++
		}
	}
	return n
}

// withBox returns the composite fonts in a list of resources that have a width for letter 0, as the others don't show it,
// and how many bytes a letter has in them.
func withBox(pc *model.Context, resources types.Object) map[string]int {
	found := map[string]int{}
	d, err := pc.DereferenceDict(resources)
	if err != nil {
		return nil
	}
	list, err := pc.DereferenceDict(d["Font"])
	if err != nil {
		return nil
	}
	for name, o := range list {
		font, err := pc.DereferenceDict(o)
		if err != nil {
			continue
		}
		long := letterLength(pc, font["Encoding"])
		if long == 0 {
			continue
		}
		below, err := pc.DereferenceArray(font["DescendantFonts"])
		if err != nil || len(below) != 1 {
			continue
		}
		letters, err := pc.DereferenceDict(below[0])
		if err != nil {
			continue
		}
		if widths, err := pc.DereferenceArray(letters["W"]); err == nil && len(widths) > 0 && widths[0] == types.Integer(0) {
			found[plainName(name)] = long
		}
	}
	return found
}

// letterLength is how many bytes a letter has in an encoding that uses its numbers as they are; 0 for another one.
// Ghostscript writes one of its own for form fields that it draws.
func letterLength(pc *model.Context, encoding types.Object) int {
	o, err := pc.Dereference(encoding)
	if err != nil {
		return 0
	}
	if sd, ok := o.(types.StreamDict); ok && sd.Dict["CMapName"] == types.Name("OneByteIdentityH") {
		return 1
	}
	if o == types.Object(types.Name("Identity-H")) || o == types.Object(types.Name("Identity-V")) {
		return 2
	}
	return 0
}

// showsBox reports whether content shows letter 0 in one of the fonts.
func showsBox(content []byte, fonts map[string]int) bool {
	var args [][]byte // what stands in front of an operator
	var outer []string
	font := ""
	for w := range contentWords(content) {
		switch string(w) {
		case "q":
			outer = append(outer, font)
		case "Q":
			if n := len(outer); n > 0 {
				font, outer = outer[n-1], outer[:n-1]
			}
		case "Tf":
			if len(args) >= 2 {
				font = plainName(string(bytes.TrimPrefix(args[len(args)-2], []byte("/"))))
			}
		case "Tj", "TJ", "'", `"`:
			long := fonts[font]
			if long > 0 && slices.ContainsFunc(args, func(w []byte) bool { return hasZero(w, long) }) {
				return true
			}
		default:
			if c := w[0]; c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' { // another operator
				break
			}
			args = append(args, w)
			continue
		}
		args = args[:0]
	}
	return false
}

// hasZero reports whether w is a string with the letter 0, each letter being long bytes.
func hasZero(w []byte, long int) bool {
	if w[0] != '(' {
		return false
	}
	for i := 1; i+long <= len(w); i += long {
		if w[i] == 0 && w[i+long-1] == 0 {
			return true
		}
	}
	return false
}

// contentWords gives the words of a content stream, one after the other; a string is "(" and its bytes. Pictures within
// the content are left out.
func contentWords(b []byte) func(yield func([]byte) bool) {
	const space = " \t\r\n\f\x00"
	return func(yield func([]byte) bool) {
		for {
			b = bytes.TrimLeft(b, space)
			if len(b) == 0 {
				return
			}
			var w []byte
			switch c := b[0]; {
			case c == '%':
				i := bytes.IndexAny(b, "\r\n")
				if i < 0 {
					return
				}
				b = b[i:]
				continue
			case c == '(':
				w, b = literal(b)
			case c == '<' && len(b) > 1 && b[1] != '<':
				i := bytes.IndexByte(b, '>')
				if i < 0 {
					return
				}
				w, b = append([]byte("("), fromHex(b[1:i])...), b[i+1:]
			default:
				n := 1
				if bytes.HasPrefix(b, []byte("<<")) {
					n = 2
				} else if !bytes.ContainsRune([]byte("<>[](){}"), rune(c)) {
					if n = bytes.IndexAny(b[1:], space+"<>[](){}/%") + 1; n == 0 {
						n = len(b)
					}
				}
				w, b = b[:n], b[n:]
			}
			if string(w) == "ID" {
				b = afterPicture(b)
			}
			if !yield(w) {
				return
			}
		}
	}
}

// afterPicture returns what follows the data of a picture within the content.
func afterPicture(b []byte) []byte {
	const space = " \t\r\n\f\x00"
	for from := 0; ; {
		i := bytes.Index(b[from:], []byte("EI"))
		if i < 0 {
			return nil
		}
		i += from
		if i > 0 && bytes.IndexByte([]byte(space), b[i-1]) >= 0 && (i+2 == len(b) || bytes.IndexByte([]byte(space), b[i+2]) >= 0) {
			return b[i+2:]
		}
		from = i + 2
	}
}

func fromHex(digits []byte) []byte {
	digits = bytes.Map(func(r rune) rune {
		if r <= ' ' {
			return -1
		}
		return r
	}, digits)
	if len(digits)%2 == 1 {
		digits = append(digits, '0')
	}
	b, err := hex.DecodeString(string(digits))
	if err != nil {
		return nil
	}
	return b
}

// literal reads the string in brackets at the start of b.
func literal(b []byte) (w, rest []byte) {
	w = []byte("(")
	depth := 0
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch c {
		case '(':
			if depth++; depth == 1 {
				continue
			}
		case ')':
			if depth--; depth == 0 {
				return w, b[i+1:]
			}
		case '\\':
			if i++; i == len(b) {
				return w, nil
			}
			if b[i] >= '0' && b[i] <= '7' {
				v, n := 0, 0
				for ; n < 3 && i+n < len(b) && b[i+n] >= '0' && b[i+n] <= '7'; n++ {
					v = v*8 + int(b[i+n]-'0')
				}
				i += n - 1
				w = append(w, byte(v))
				continue
			}
			if b[i] == '\r' || b[i] == '\n' { // the line goes on
				if b[i] == '\r' && i+1 < len(b) && b[i+1] == '\n' {
					i++
				}
				continue
			}
			if at := bytes.IndexByte([]byte("nrtbf"), b[i]); at >= 0 {
				c = "\n\r\t\b\f"[at]
			} else {
				c = b[i]
			}
		}
		w = append(w, c)
	}
	return w, nil
}
