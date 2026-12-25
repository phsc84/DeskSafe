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
	if len(lost) == 0 && hasMore(format, b) { // else what is there has been named
		lost = append(lost, noOther)
	}
	switch format {
	case BMP:
		// The kind of colour space in a header of version 5: a profile in the file, or the name of one.
		if len(b) >= 74 && b[14] == 124 && (string(b[70:74]) == "DEBM" || string(b[70:74]) == "KNIL") {
			lost = append(lost, noProfile)
		}
	case GIF:
		frames, texts, _ := gifContent(b)
		if frames > 1 {
			lost = append(lost, "only the first frame of the animation is converted")
		}
		if texts {
			lost = append(lost, "GIF comment or XMP not kept")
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
	case WebP:
		if webpEndsEmpty(b) {
			lost = append(lost, damaged)
		}
	}
	return lost
}

const (
	noProfile = "colour profile not kept"
	noOthers  = "only the first of several pictures in the file is converted"
	noOther   = "data of another program not kept"
	damaged   = "the file is damaged: a part of the picture is wrong or missing"
)

// webpEndsEmpty reports whether the data of the picture ends with many zeros, as in a file whose copying was
// interrupted. The decoder goes on with them without an error, and the rest of the picture is grey (SF-56).
// Compressed data doesn't end like that; transparency that isn't compressed can.
func webpEndsEmpty(b []byte) (empty bool) {
	const many = 256
	webpChunks(b, func(typ string, data []byte) {
		if typ == "VP8 " || typ == "VP8L" || typ == "ALPH" && len(data) > 0 && data[0]&3 != 0 {
			empty = empty || len(data)-len(bytes.TrimRight(data, "\x00")) >= many
		}
	})
	return empty
}

// lossesOfHEIC is losses for a HEIC picture: a colour space that it names by a number only, not with a
// profile, isn't carried over. iPhones write profiles.
func lossesOfHEIC(b []byte, im *heif.Image) []string {
	var lost []string
	if hasVideo(b) {
		lost = append(lost, "the video in the picture is not kept")
	}
	if im.Others > 0 {
		lost = append(lost, noOthers)
	}
	if im.Damaged {
		lost = append(lost, damaged)
	}
	if im.Unreadable {
		lost = append(lost, "damaged EXIF or XMP, not kept")
	}
	if len(lost) == 0 && (im.Extra > fewBehind || im.Items > fewUnknown) { // as hasMore
		lost = append(lost, noOther)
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

// gifContent counts a GIF's pictures without decoding them, and tells whether it has a comment or XMP, and where
// it ends (0 if damaged).
func gifContent(b []byte) (frames int, texts bool, end int) {
	if len(b) < 13 {
		return 0, false, 0
	}
	table := func(flags byte) int { // size of a colour table
		if flags&0x80 == 0 {
			return 0
		}
		return 3 << (flags&7 + 1)
	}
	pos := 13 + table(b[10])
	blocks := func() { // skip data sub-blocks
		for pos < len(b) && b[pos] != 0 {
			pos += int(b[pos]) + 1
		}
		pos++
	}
	for pos < len(b) {
		switch b[pos] {
		case 0x21: // extension
			texts = texts || bytes.HasPrefix(b[pos+1:], []byte{0xFE}) || bytes.HasPrefix(b[pos+1:], []byte("\xFF\x0BXMP Data"))
			pos += 2
			blocks()
		case 0x2C: // picture
			if pos+10 > len(b) || binary.LittleEndian.Uint16(b[pos+5:]) == 0 {
				return frames, texts, 0
			}
			frames++
			pos += 10 + table(b[pos+9]) + 1 // descriptor, colour table, LZW code size
			blocks()
		case 0x3B:
			return frames, texts, pos + 1
		default: // damaged
			return frames, texts, 0
		}
	}
	return frames, texts, 0
}

// pngKnown are the chunks that a new file has itself, that say how to show the picture, or that others name.
// Any other can hold what matters, as the layers that Fireworks saves in its PNG files.
var pngKnown = map[string]bool{
	"IHDR": true, "PLTE": true, "IDAT": true, "tRNS": true, "cHRM": true, "gAMA": true, "iCCP": true, "sBIT": true,
	"sRGB": true, "cICP": true, "mDCV": true, "mDCv": true, "cLLI": true, "cLLi": true, "bKGD": true, "hIST": true,
	"pHYs": true, "sPLT": true, "eXIf": true, "tIME": true, "tEXt": true, "zTXt": true, "iTXt": true, "acTL": true,
	"fcTL": true, "fdAT": true, "oFFs": true, "sCAL": true, "vpAg": true, "orNT": true, "iDOT": true, "CgBI": true,
}

// jpegOthers reports whether data, a segment with the list of all pictures in a JPEG (CIPA DC-007, "MPF"), names
// others than the first and smaller versions of it: for the other eye, another angle, a panorama, an HDR map.
func jpegOthers(data []byte) bool {
	const primary = 0x030000
	for i, p := range listedPictures(data) {
		if i > 0 && p.attributes&0xFFFFFF != primary && !p.smaller() {
			return true
		}
	}
	return false
}

// unkept names what of a JPEG's or PNG's metadata Meta doesn't have, so
// that no output gets it (FC-5).
func unkept(format string, b []byte) []string {
	var lost []string
	add := func(s string) {
		if s != "" && !slices.Contains(lost, s) {
			lost = append(lost, s)
		}
	}
	switch format {
	case PNG:
		pngChunks(b, func(typ string, data []byte) { add(unkeptChunk(b, typ, data)) })
	case JPEG:
		for pos := 2; ; {
			marker, seg, next := jpegSegment(b, pos)
			if next == 0 {
				break
			}
			add(unkeptSegment(marker, seg))
			pos = next
		}
	}
	return lost
}

// unkeptChunk is unkept for a chunk of the PNG b, "" when nothing of it is lost.
func unkeptChunk(b []byte, typ string, data []byte) string {
	key, _, _ := bytes.Cut(data, []byte{0})
	switch {
	case typ == "iTXt" && string(key) == pngXMP:
		if len(pngMeta(b).XMP) == 0 {
			return "damaged XMP, not kept"
		}
	case (typ == "tEXt" || typ == "zTXt" || typ == "iTXt") && string(key) != "Software": // the program that wrote it
		return "PNG text not kept"
	case !pngKnown[typ]:
		return noOther
	}
	return ""
}

// unkeptSegment is unkept for a segment of a JPEG, "" when nothing of it is lost.
func unkeptSegment(marker byte, data []byte) string {
	switch {
	case marker >= 0xC0 && marker <= 0xC2 && len(data) > 5 && data[5] == 4: // SF-72: what they look like depends on the printer
		return "print colours (CMYK) are now RGB and may look different"
	case marker == 0xFE:
		return "JPEG comment not kept"
	case marker == 0xED && bytes.Contains(data, []byte("8BIM\x04\x04")):
		return "IPTC data not kept"
	case marker == 0xED && hasPath(data):
		return "path of Photoshop not kept"
	case marker == 0xE1 && bytes.HasPrefix(data, []byte("http://ns.adobe.com/xmp/extension/\x00")):
		return "extended XMP not kept"
	case marker == 0xE2 && jpegOthers(data):
		return noOthers
	}
	return ""
}
