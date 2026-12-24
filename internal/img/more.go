package img

import (
	"bytes"
	"encoding/binary"
)

// Cameras and programs put data of their own into pictures, in parts that others skip, and behind the end:
// the temperatures of a thermal photo, or a file that somebody hid there. What is as small as the marks that
// phones leave, or a smaller version of the picture, isn't worth keeping an original for (FC-5, SF-46).
const (
	fewUnknown = 64 << 10 // phones write some KB of measurements for their maker
	fewBehind  = 4 << 10
)

// hasMore reports whether a picture has more data that no output gets than phones and cameras usually leave.
func hasMore(format string, b []byte) bool {
	switch format {
	case JPEG:
		return jpegMore(b)
	case PNG:
		end := pngChunks(b, func(string, []byte) {})
		return behind(b, end) > fewBehind
	case GIF:
		_, _, end := gifContent(b)
		return behind(b, end) > fewBehind
	case WebP:
		return webpMore(b)
	}
	return false
}

// behind is how much data there is from end on, without zeros that fill it up; none if end is 0, not known.
func behind(b []byte, end int) int {
	if end == 0 || end > len(b) {
		return 0
	}
	return len(bytes.TrimRight(b[end:], "\x00"))
}

func jpegMore(b []byte) bool {
	unknown, known, valuable := 0, 0, false
	end := jpegSegments(b, func(marker byte, data []byte) {
		switch {
		case marker == 0xE1 && bytes.HasPrefix(data, []byte("FLIR\x00")), // thermal
			marker == 0xEB && len(data) > 8 && string(data[:2]) == "JP": // JUMBF: where the picture comes from, HDR
			valuable = true
		case marker == 0xE2:
			for _, p := range listedPictures(data) {
				if p.smaller() {
					known += int(p.size) + fewUnknown // they begin where it suits the camera
				}
			}
		case marker >= 0xE3 && marker <= 0xEF && marker != 0xED && marker != 0xEE: // not of Photoshop and Adobe
			unknown += len(data)
		}
	})
	return valuable || unknown > fewUnknown || behind(b, end) > fewBehind+known
}

// jpegSegments calls f for each segment of a JPEG, also of those between its scans, and returns where the
// picture ends; 0 if it is damaged.
func jpegSegments(b []byte, f func(marker byte, data []byte)) (end int) {
	pos := 2
	for {
		for { // up to the next scan or the end
			marker, data, next := jpegSegment(b, pos)
			if next == 0 {
				break
			}
			f(marker, data)
			pos = next
		}
		switch pos = nextMarker(b, pos); {
		case pos == len(b):
			return 0
		case b[pos+1] == 0xD9:
			return pos + 2
		case b[pos+1] != 0xDA:
			return 0
		}
		pos = nextMarker(b, pos+2)
	}
}

// nextMarker returns where the next marker is from pos on, or the end of b. FF 00 and the marks for restarting
// belong to the data of a scan.
func nextMarker(b []byte, pos int) int {
	for ; pos+2 <= len(b); pos++ {
		if m := b[pos+1]; b[pos] == 0xFF && m > 0x01 && m != 0xFF && (m < 0xD0 || m > 0xD8) {
			return pos
		}
	}
	return len(b)
}

func webpMore(b []byte) bool {
	unknown := 0
	end := webpChunks(b, func(typ string, data []byte) {
		switch typ {
		case "VP8X", "VP8 ", "VP8L", "ALPH", "ICCP", "EXIF", "XMP ":
		default:
			unknown += len(data)
		}
	})
	return unknown+behind(b, end) > fewBehind
}

// listed is a picture in the list of a JPEG (CIPA DC-007, "MPF").
type listed struct{ attributes, size uint32 }

// smaller reports whether it is a smaller version of the first.
func (p listed) smaller() bool { return p.attributes&0xFFFFFF>>16 == 0x01 }

// listedPictures are the pictures that data, a segment of a JPEG, lists; none if it is another segment.
func listedPictures(data []byte) []listed {
	list, ok := bytes.CutPrefix(data, []byte("MPF\x00"))
	t, err := parseTIFF(list)
	if !ok || err != nil {
		return nil
	}
	const tagEntries = 0xB002
	es, _, _ := t.ifd(t.ifd0())
	e, _ := find(es, tagEntries)
	at, _ := t.u32(e.at + 8)
	var out []listed
	for i := range min(int64(e.count)/16, 256) { // of 16 bytes: attributes, size, position, others that belong to it
		attributes, there := t.u32(int(int64(at) + 16*i))
		size, whole := t.u32(int(int64(at) + 16*i + 4))
		if there && whole {
			out = append(out, listed{attributes, size})
		}
	}
	return out
}

// hasPath reports whether data, a segment of Photoshop, has a path: designers cut a picture out with it.
func hasPath(data []byte) bool {
	for {
		i := bytes.Index(data, []byte("8BIM"))
		if i < 0 || i+6 > len(data) {
			return false
		}
		if id := binary.BigEndian.Uint16(data[i+4:]); id >= 2000 && id <= 2998 {
			return true
		}
		data = data[i+4:]
	}
}
