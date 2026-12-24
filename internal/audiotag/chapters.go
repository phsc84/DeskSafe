package audiotag

import "bytes"

// in is the content of a frame in a tag of version ver. Chapters and lists of chapters contain frames, and
// these are written differently in v2.3 and v2.4 like all others; everything else is the same.
func (f Frame) in(ver int) []byte {
	if f.Version == ver || f.Encrypted {
		return f.Data
	}
	n := chapterHeadLen(f.ID, f.Data)
	if n == 0 {
		return f.Data
	}
	inner := &Tag{Version: f.Version, Meta: &Metadata{}}
	if _, err := parseFrames(inner, f.Data, n, false); err != nil {
		return f.Data
	}
	frames := encodeFrames(inner.Meta, ver, nil)
	return append(bytes.Clone(f.Data[:n]), frames.Bytes()...)
}

// chapterHeadLen is how long the part of a chapter or a list of chapters before its frames is; 0 for what is
// neither, and for a damaged one.
func chapterHeadLen(id string, data []byte) int {
	n := bytes.IndexByte(data, 0) + 1 // the name
	if n == 0 {
		return 0
	}
	switch id {
	case "CHAP":
		n += 16 // start and end, as times and as positions
	case "CTOC":
		if len(data) < n+2 {
			return 0
		}
		count := int(data[n+1])
		n += 2
		for range count {
			i := bytes.IndexByte(data[n:], 0)
			if i < 0 {
				return 0
			}
			n += i + 1
		}
	default:
		return 0
	}
	if n > len(data) {
		return 0
	}
	return n
}
