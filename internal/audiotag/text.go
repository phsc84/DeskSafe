package audiotag

import (
	"bytes"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// ID3v2 text encodings.
const (
	encLatin1  = 0 // read as Windows-1252 (AT-4)
	encUTF16   = 1 // with BOM
	encUTF16BE = 2 // v2.4
	encUTF8    = 3 // v2.4
)

// decodeCP1252 decodes "Latin-1" text as Windows-1252, which is what
// Windows programs really wrote (AT-4).
func decodeCP1252(b []byte) string {
	ascii := true
	for _, c := range b {
		if c >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		return string(b)
	}
	s, err := charmap.Windows1252.NewDecoder().Bytes(b)
	if err != nil {
		return string(b)
	}
	return string(s)
}

// encodeCP1252 encodes s for ID3v1, replacing what doesn't fit with "?".
func encodeCP1252(s string) []byte {
	var out []byte
	for _, r := range s {
		if b, ok := charmap.Windows1252.EncodeRune(r); ok {
			out = append(out, b)
		} else {
			out = append(out, '?')
		}
	}
	return out
}

// fitsLatin1 reports whether s can be written as ISO-8859-1 (and is read
// back the same way as Windows-1252): no runes above U+00FF and none of the
// C1 controls U+0080 to U+009F, where the two differ.
func fitsLatin1(s string) bool {
	for _, r := range s {
		if r > 0xFF || (r >= 0x80 && r <= 0x9F) || r == utf8.RuneError {
			return false
		}
	}
	return utf8.ValidString(s)
}

// decodeUTF16 decodes UTF-16 with an optional BOM; without one, bigEndian
// decides.
func decodeUTF16(b []byte, bigEndian bool) string {
	if len(b) >= 2 {
		switch {
		case b[0] == 0xFF && b[1] == 0xFE:
			bigEndian, b = false, b[2:]
		case b[0] == 0xFE && b[1] == 0xFF:
			bigEndian, b = true, b[2:]
		}
	}
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		if bigEndian {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		} else {
			u = append(u, uint16(b[i+1])<<8|uint16(b[i]))
		}
	}
	return string(utf16.Decode(u))
}

// encodeUTF16 encodes s as UTF-16LE with a BOM.
func encodeUTF16(s string) []byte {
	u := utf16.Encode([]rune(s))
	out := make([]byte, 2, 2+2*len(u))
	out[0], out[1] = 0xFF, 0xFE
	for _, c := range u {
		out = append(out, byte(c), byte(c>>8))
	}
	return out
}

// termLen is the length of the string terminator in encoding enc.
func termLen(enc byte) int {
	if enc == encUTF16 || enc == encUTF16BE {
		return 2
	}
	return 1
}

// cutString splits b at the first terminator of encoding enc and returns
// the string before it and the rest after it. Without a terminator, the
// whole of b is the string.
func cutString(b []byte, enc byte) (s, rest []byte, found bool) {
	if termLen(enc) == 1 {
		if i := bytes.IndexByte(b, 0); i >= 0 {
			return b[:i], b[i+1:], true
		}
		return b, nil, false
	}
	for i := 0; i+1 < len(b); i += 2 {
		if b[i] == 0 && b[i+1] == 0 {
			return b[:i], b[i+2:], true
		}
	}
	return b, nil, false
}

// decodeText decodes one string in ID3v2 encoding enc.
func decodeText(b []byte, enc byte) string {
	switch enc {
	case encUTF16:
		return decodeUTF16(b, false)
	case encUTF16BE:
		return decodeUTF16(b, true)
	case encUTF8:
		return string(b)
	default:
		return decodeCP1252(b)
	}
}

// decodeTextList decodes the null-separated strings of a text frame body
// (after the encoding byte). A trailing terminator doesn't add an empty
// value.
func decodeTextList(b []byte, enc byte) []string {
	var out []string
	for len(b) > 0 {
		s, rest, found := cutString(b, enc)
		out = append(out, decodeText(s, enc))
		if !found {
			break
		}
		b = rest
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

// encodeText encodes s in encoding enc, without terminator.
func encodeText(s string, enc byte) []byte {
	switch enc {
	case encUTF16:
		return encodeUTF16(s)
	case encLatin1:
		b := make([]byte, 0, len(s))
		for _, r := range s {
			b = append(b, byte(r))
		}
		return b
	default:
		return []byte(s)
	}
}

// pickEncoding chooses the encoding for strings in an ID3v2 tag of the
// given version (AT-10): UTF-8 in v2.4; in v2.3 ISO-8859-1 where it fits,
// otherwise UTF-16 with BOM.
func pickEncoding(version int, strs ...string) byte {
	if version == 4 {
		return encUTF8
	}
	for _, s := range strs {
		if !fitsLatin1(s) {
			return encUTF16
		}
	}
	return encLatin1
}

func terminator(enc byte) []byte {
	if termLen(enc) == 2 {
		return []byte{0, 0}
	}
	return []byte{0}
}

// trimNul removes trailing NUL bytes and spaces, as ID3v1 pads fields.
func trimNul(b []byte) []byte {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return bytes.TrimRight(b, " ")
}

// upperASCII returns s with ASCII letters in upper case.
func upperASCII(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			return r - 32
		}
		return r
	}, s)
}
