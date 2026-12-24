package audiotag

import "bytes"

// in is the content of a frame in a tag of version ver. Chapters and lists of chapters contain frames, and
// these are written differently in v2.3 and v2.4 like all others; of everything else only texts can differ.
func (f Frame) in(ver int) []byte {
	n, inner := f.inner(ver)
	if inner == nil {
		if ver == 3 && f.Version == 4 && !f.Encrypted {
			return f.recoded()
		}
		return f.Data
	}
	frames := encodeFrames(inner, ver, nil)
	return append(bytes.Clone(f.Data[:n]), frames.Bytes()...)
}

// inner is what the frames in a chapter or a list of chapters hold when they have to be converted to version
// ver, and where they begin; nil when f stays as it is.
func (f Frame) inner(ver int) (int, *Metadata) {
	if f.Version == ver || f.Encrypted {
		return 0, nil
	}
	n := chapterHeadLen(f.ID, f.Data)
	if n == 0 {
		return 0, nil
	}
	t := &Tag{Version: f.Version, Meta: &Metadata{}}
	if _, err := parseFrames(t, f.Data, n, false); err != nil {
		return 0, nil
	}
	return n, t.Meta
}

// innerLosses are the losses of the frames in f with version ver (CL-6, SF-24).
func (f Frame) innerLosses(ver int) []Loss {
	_, m := f.inner(ver)
	if m == nil {
		return nil
	}
	losses := Plan{Meta: m, ID3v2Version: ver}.Losses(MP3)
	for i := range losses {
		losses[i].Name = f.ID + " " + losses[i].Name
	}
	return losses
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
