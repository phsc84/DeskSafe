package audiotag

import "strings"

// ID3v2.4 has text encodings that v2.3 doesn't know. DeskSafe writes the frames of its fields anew, but others
// that hold text are copied (AT-11), and have to be converted, too (SF-37).

// textParts are the parts of these frames behind the encoding byte: l is a language of three letters, m a name
// in Latin-1, s a text with an end, e the texts up to the end of the frame, d data.
var textParts = map[string]string{"TXXX": "se", "COMM": "lse", "USLT": "lse", "USER": "le", "WXXX": "sd", "GEOB": "mssd"}

// part is one of them: what is copied, or a text in the frame's encoding.
type part struct {
	raw    []byte
	text   string
	isText bool
	ends   bool // with the terminator of its encoding
}

// recoded is the content of a frame of v2.4 for a tag of v2.3. What isn't as it should be stays as it is.
func (f Frame) recoded() []byte {
	if len(f.Data) == 0 || f.Data[0] != encUTF16BE && f.Data[0] != encUTF8 {
		return f.Data
	}
	parts, ok := f.parts()
	if !ok {
		return f.Data
	}
	var texts []string
	for _, p := range parts {
		texts = append(texts, p.text)
	}
	enc := pickEncoding(3, texts...)
	out := []byte{enc}
	for _, p := range parts {
		if !p.isText {
			out = append(out, p.raw...)
			continue
		}
		out = append(out, encodeText(p.text, enc)...)
		if p.ends {
			out = append(out, terminator(enc)...)
		}
	}
	return out
}

// parts takes a frame with text apart; ok is false for another one and a damaged one.
func (f Frame) parts() (parts []part, ok bool) {
	kinds := textParts[f.ID]
	if kinds == "" && f.ID[0] == 'T' {
		kinds = "e"
	}
	enc, rest := f.Data[0], f.Data[1:]
	for _, kind := range kinds {
		var b []byte
		found := true
		switch kind {
		case 'l':
			if len(rest) < 3 {
				return nil, false
			}
			b, rest = rest[:3], rest[3:]
			parts = append(parts, part{raw: b})
		case 'm':
			b, rest, found = cutString(rest, encLatin1)
			parts = append(parts, part{raw: append([]byte(string(b)), 0)})
		case 's':
			b, rest, found = cutString(rest, enc)
			parts = append(parts, part{text: decodeText(b, enc), isText: true, ends: true})
		case 'e':
			parts = append(parts, part{text: strings.Join(decodeTextList(rest, enc), "; "), isText: true}) // as fields (AT-9)
		case 'd':
			parts = append(parts, part{raw: rest})
		}
		if !found {
			return nil, false
		}
	}
	return parts, kinds != ""
}
