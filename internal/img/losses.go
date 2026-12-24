package img

import (
	"bytes"
	"encoding/binary"
	"regexp"
	"slices"

	"github.com/phsc84/desksafe/internal/heif"
)

// losses names what Load leaves out of a file (FC-5): GIF, PNG and TIFF
// files can hold more than one picture, TIFF metadata isn't carried over, and
// of JPEG and PNG only EXIF, XMP and the colour profile.
func losses(format string, b []byte) []string {
	lost := unkept(format, b)
	if hasVideo(b) {
		lost = append(lost, "the video in the picture is not kept")
	}
	switch format {
	case GIF:
		if gifFrames(b) > 1 {
			lost = append(lost, "only the first frame of the animation is converted")
		}
	case PNG:
		if i := bytes.Index(b, []byte("acTL")); i >= 0 && i < bytes.Index(b, []byte("IDAT")) {
			lost = append(lost, "only the first frame of the animation is converted")
		}
		if colourNamed(b) {
			lost = append(lost, noProfile)
		}
	case TIFF:
		if tiffHasMore(b) {
			lost = append(lost, "only the first page is converted")
		}
		lost = append(lost, "TIFF metadata not kept")
	}
	return lost
}

const noProfile = "colour profile not kept"

// lossesOfHEIC is losses for a HEIC picture: a colour space that it names by a number only, not with a
// profile, isn't carried over. iPhones write profiles.
func lossesOfHEIC(b []byte, im *heif.Image) []string {
	var lost []string
	if hasVideo(b) {
		lost = append(lost, "the video in the picture is not kept")
	}
	if c := im.NCLX; im.ICC == nil && c != nil && !likeSRGB(int(c.Primaries), int(c.Transfer)) {
		lost = append(lost, noProfile)
	}
	return lost
}

// likeSRGB reports whether numbers for primaries and brightness (ISO/IEC 23091-2) describe the colours that a
// picture without a profile is shown in, or nothing (2).
func likeSRGB(primaries, transfer int) bool {
	const pq, hlg = 16, 18 // HDR
	return primaries >= 1 && primaries <= 7 && transfer != pq && transfer != hlg
}

var videoMark = regexp.MustCompile(`(?:MotionPhoto|MicroVideo)\s*(?:=\s*["']|>)\s*1`)

// hasVideo reports whether an Android phone put the seconds around the picture into its file, too.
func hasVideo(b []byte) bool {
	return bytes.Contains(b, []byte("MotionPhoto_Data")) || // Samsung
		(bytes.Contains(b, []byte("MotionPhoto")) || bytes.Contains(b, []byte("MicroVideo"))) && videoMark.Match(b)
}

// colourNamed reports whether a PNG describes its colours in another way than with a profile, and these
// aren't the usual ones: with numbers (cICP), or with gamma and primaries, which count when nothing else is there.
func colourNamed(b []byte) bool {
	var named, profile, unusual bool
	pngChunks(b, func(typ string, data []byte) {
		switch {
		case typ == "cICP" && len(data) == 4:
			named = !likeSRGB(int(data[0]), int(data[1]))
			profile = true // cICP comes first
		case typ == "iCCP" || typ == "sRGB":
			profile = true
		case typ == "gAMA" && len(data) == 4:
			unusual = unusual || !about(data, 45455)
		case typ == "cHRM" && len(data) == 32:
			unusual = unusual || !about(data, 31270, 32900, 64000, 33000, 30000, 60000, 15000, 6000)
		}
	})
	return named || unusual && !profile
}

// about reports whether the 32-bit numbers in data are want, give or take the rounding of programs.
func about(data []byte, want ...int) bool {
	for i, w := range want {
		if d := int(binary.BigEndian.Uint32(data[4*i:])) - w; d < -1000 || d > 1000 {
			return false
		}
	}
	return true
}

// tiffHasMore reports whether a TIFF has more than one page.
func tiffHasMore(b []byte) bool {
	t, err := parseTIFF(b)
	if err != nil {
		return false
	}
	_, next, ok := t.ifd(t.ifd0())
	if !ok {
		return false
	}
	second, _ := t.u32(next)
	_, _, ok = t.ifd(int(second))
	return ok && second != 0
}

// gifFrames counts a GIF's pictures without decoding them, up to 2.
func gifFrames(b []byte) int {
	if len(b) < 13 {
		return 0
	}
	table := func(flags byte) int { // size of a colour table
		if flags&0x80 == 0 {
			return 0
		}
		return 3 << (flags&7 + 1)
	}
	pos, n := 13+table(b[10]), 0
	blocks := func() { // skip data sub-blocks
		for pos < len(b) && b[pos] != 0 {
			pos += int(b[pos]) + 1
		}
		pos++
	}
	for pos < len(b) && n < 2 {
		switch b[pos] {
		case 0x21: // extension
			pos += 2
			blocks()
		case 0x2C: // picture
			if pos+10 > len(b) || binary.LittleEndian.Uint16(b[pos+5:]) == 0 {
				return n
			}
			n++
			pos += 10 + table(b[pos+9]) + 1 // descriptor, colour table, LZW code size
			blocks()
		default: // trailer or damaged
			return n
		}
	}
	return n
}

// unkept names what of a JPEG's or PNG's metadata Meta doesn't have, so
// that no output gets it (FC-5).
func unkept(format string, b []byte) []string {
	var lost []string
	add := func(s string) {
		if !slices.Contains(lost, s) {
			lost = append(lost, s)
		}
	}
	switch format {
	case PNG:
		pngChunks(b, func(typ string, data []byte) {
			key, _, _ := bytes.Cut(data, []byte{0})
			switch {
			case typ == "iTXt" && string(key) == pngXMP:
				if len(pngMeta(b).XMP) == 0 {
					add("damaged XMP, not kept")
				}
			case (typ == "tEXt" || typ == "zTXt" || typ == "iTXt") && string(key) != "Software": // the program that wrote it
				add("PNG text not kept")
			}
		})
	case JPEG:
		for pos := 2; ; {
			marker, seg, next := jpegSegment(b, pos)
			if next == 0 {
				break
			}
			switch {
			case marker == 0xFE:
				add("JPEG comment not kept")
			case marker == 0xED && bytes.Contains(seg, []byte("8BIM\x04\x04")):
				add("IPTC data not kept")
			case marker == 0xE1 && bytes.HasPrefix(seg, []byte("http://ns.adobe.com/xmp/extension/\x00")):
				add("extended XMP not kept")
			}
			pos = next
		}
	}
	return lost
}
