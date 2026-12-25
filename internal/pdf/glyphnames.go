package pdf

import (
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"golang.org/x/text/encoding/charmap"

	"github.com/phsc84/desksafe/third_party/glyphlist"
)

// glyphNames is the text that the names of glyphs stand for.
var glyphNames = sync.OnceValue(func() map[string]string {
	names := map[string]string{}
	for line := range strings.Lines(glyphlist.Text) {
		name, codes, ok := strings.Cut(strings.TrimSpace(line), ";")
		if !ok || strings.HasPrefix(line, "#") {
			continue
		}
		var s strings.Builder
		for code := range strings.FieldsSeq(codes) {
			if r, err := strconv.ParseUint(code, 16, 32); err == nil {
				s.WriteRune(rune(r))
			}
		}
		names[name] = s.String()
	}
	return names
})

// glyphText returns the text of a glyph by its name, as Adobe's rules for the names say, or "" if the name doesn't
// tell: "f_i.alt" is "fi", "uni00410042" is "AB".
func glyphText(name string) string {
	name, _, _ = strings.Cut(name, ".")
	var s strings.Builder
	for part := range strings.SplitSeq(name, "_") {
		if text := glyphNames()[part]; text != "" {
			s.WriteString(text)
			continue
		}
		digits, ok := strings.CutPrefix(part, "uni")
		size := 4
		if !ok {
			digits, ok = strings.CutPrefix(part, "u")
			size = len(digits)
		}
		if !ok || size < 4 || size > 6 || len(digits) == 0 || len(digits)%size != 0 || strings.ToUpper(digits) != digits {
			continue
		}
		for ; digits != ""; digits = digits[size:] {
			if r, err := strconv.ParseUint(digits[:size], 16, 32); err == nil && utf8.ValidRune(rune(r)) {
				s.WriteRune(rune(r))
			}
		}
	}
	return s.String()
}

// standardEncoding has the letters of PDF's StandardEncoding that aren't those of ASCII, from A1 on; "." has none.
const standardEncoding = "¡¢£⁄¥ƒ§¤'“«‹›ﬁﬂ.–†‡·.¶•‚„”»…‰.¿.`´ˆ˜¯˘˙¨.˚¸.˝˛ˇ—................Æ.ª....ŁØŒº.....æ...ı..łøœß...."

// encodedText returns the text of each code of a simple font as its Encoding says it. Codes without one are missing,
// and all if the font has none: only its own file knows them then.
func encodedText(pc *model.Context, font types.Dict) map[byte]string {
	o, err := pc.Dereference(font["Encoding"])
	if err != nil || o == nil {
		return nil
	}
	base, _ := o.(types.Name)
	d, _ := o.(types.Dict)
	if name := d.NameEntry("BaseEncoding"); name != nil {
		base = types.Name(*name)
	}
	texts := map[byte]string{}
	for i := range 256 - ' ' {
		code := byte(' ' + i)
		var r rune
		switch base {
		case "WinAnsiEncoding":
			if r = charmap.Windows1252.DecodeByte(code); r == 0xAD {
				r = '-' // other programs show it, unlike the soft hyphen of Windows
			}
		case "MacRomanEncoding":
			r = charmap.Macintosh.DecodeByte(code)
		default:
			r = standard(code)
		}
		if r >= ' ' && r != 0x7F && r != utf8.RuneError {
			texts[code] = string(r)
		}
	}
	changes, err := pc.DereferenceArray(d["Differences"])
	if err != nil {
		return texts
	}
	code := 0
	for _, o := range changes {
		if o, err = pc.Dereference(o); err != nil {
			return texts
		}
		switch o := o.(type) {
		case types.Integer:
			code = int(o)
		case types.Name:
			if code >= 0 && code < 256 {
				if text := glyphText(string(o)); text != "" {
					texts[byte(code)] = text
				} else {
					delete(texts, byte(code))
				}
			}
			code++
		}
	}
	return texts
}

func standard(code byte) rune {
	switch {
	case code == '\'':
		return '’'
	case code == '`':
		return '‘'
	case code < 0x7F:
		return rune(code)
	case code > 0xA0:
		if r := standardLetters()[code-0xA1]; r != '.' {
			return r
		}
	}
	return utf8.RuneError
}

var standardLetters = sync.OnceValue(func() []rune { return []rune(standardEncoding) })
