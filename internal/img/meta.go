package img

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"io"
	"sort"
)

// Meta is what travels from a source picture to its output (IM-6, IM-7).
type Meta struct {
	ICC  []byte
	Exif Exif   // TIFF structure, without "Exif\0\0"
	XMP  []byte // the XMP packet

	Resolution Resolution // but what EXIF says
}

var (
	exifHeader = []byte("Exif\x00\x00")
	xmpHeader  = []byte("http://ns.adobe.com/xap/1.0/\x00")
	iccHeader  = []byte("ICC_PROFILE\x00")
)

// jpegMeta reads APP1 (Exif, XMP) and APP2 (ICC, possibly in chunks).
func jpegMeta(b []byte) Meta {
	var m Meta
	if len(b) < 4 || b[0] != 0xFF || b[1] != 0xD8 {
		return m
	}
	var icc [][]byte // beginning with the number of the chunk
	for pos := 2; ; {
		marker, seg, next := jpegSegment(b, pos)
		if next == 0 {
			break
		}
		switch {
		case marker == 0xE0 && m.Resolution == (Resolution{}):
			m.Resolution = jfifResolution(seg)
		case marker == 0xE1 && bytes.HasPrefix(seg, exifHeader) && m.Exif == nil:
			m.Exif = Exif(bytes.Clone(seg[len(exifHeader):]))
		case marker == 0xE1 && bytes.HasPrefix(seg, xmpHeader) && m.XMP == nil:
			m.XMP = bytes.Clone(seg[len(xmpHeader):])
		case marker == 0xE2 && bytes.HasPrefix(seg, iccHeader) && len(seg) > len(iccHeader)+2:
			icc = append(icc, seg[len(iccHeader):])
		}
		pos = next
	}
	sort.SliceStable(icc, func(i, j int) bool { return icc[i][0] < icc[j][0] })
	for _, c := range icc {
		m.ICC = append(m.ICC, c[2:]...) // the number and how many there are
	}
	return m
}

// jpegSegment reads the next segment of a JPEG from pos on. next is where to go on; 0 at the start of the
// scan, which comes after all metadata, and where the file is damaged.
func jpegSegment(b []byte, pos int) (marker byte, data []byte, next int) {
	for pos+4 <= len(b) && b[pos] == 0xFF {
		marker = b[pos+1]
		switch {
		case marker == 0xFF: // a fill byte
			pos++
		case marker == 0xD8 || marker >= 0xD0 && marker <= 0xD7 || marker == 0x01: // no segment
			pos += 2
		case marker == 0xDA || marker == 0xD9: // scan, end
			return 0, nil, 0
		default:
			n := int(binary.BigEndian.Uint16(b[pos+2:]))
			if n < 2 || pos+2+n > len(b) {
				return 0, nil, 0
			}
			return marker, b[pos+4 : pos+2+n], pos + 2 + n
		}
	}
	return 0, nil, 0
}

// pngChunks calls f for each chunk of a PNG before IEND, up to the first damaged one. It returns where the
// picture ends, 0 if it is damaged.
func pngChunks(b []byte, f func(typ string, data []byte)) (end int) {
	if len(b) < 8 || string(b[:8]) != "\x89PNG\r\n\x1a\n" {
		return 0
	}
	for pos := 8; pos+12 <= len(b); {
		n := int(binary.BigEndian.Uint32(b[pos:]))
		typ := string(b[pos+4 : pos+8])
		if n < 0 || pos+12+n > len(b) {
			return 0
		}
		if typ == "IEND" {
			return pos + 12 + n
		}
		f(typ, b[pos+8:pos+8+n])
		pos += 12 + n
	}
	return 0
}

const pngXMP = "XML:com.adobe.xmp"

// pngMeta reads iCCP, eXIf and iTXt (XML:com.adobe.xmp).
func pngMeta(b []byte) Meta {
	var m Meta
	pngChunks(b, func(typ string, data []byte) {
		switch typ {
		case "iCCP":
			if i := bytes.IndexByte(data, 0); i >= 0 && i+2 <= len(data) {
				if icc, ok := inflate(data[i+2:]); ok {
					m.ICC = icc
				}
			}
		case "eXIf":
			m.Exif = Exif(bytes.Clone(data))
		case "pHYs":
			m.Resolution = pngResolution(data)
		case "iTXt":
			if xmp, ok := bytes.CutPrefix(data, []byte(pngXMP+"\x00")); ok {
				m.XMP = pngText(xmp)
			}
		}
	})
	return m
}

// pngText is the text of an iTXt chunk, whose key was cut off; nil if it can't be read.
func pngText(b []byte) []byte {
	// compression flag, method, language tag, translated keyword
	if len(b) < 2 {
		return nil
	}
	compressed := b[0] != 0
	b = b[2:]
	for range 2 {
		if j := bytes.IndexByte(b, 0); j >= 0 {
			b = b[j+1:]
		}
	}
	if compressed {
		b, _ = inflate(b)
		return b
	}
	return bytes.Clone(b)
}

// inflate undoes the compression of a chunk; false if it is damaged or larger than 16 MB.
func inflate(b []byte) ([]byte, bool) {
	zr, err := zlib.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, false
	}
	const limit = 16 << 20
	out, err := io.ReadAll(io.LimitReader(zr, limit+1))
	if err != nil || len(out) > limit {
		return nil, false
	}
	return out, true
}

// webpMeta reads the ICCP, EXIF and XMP chunks of an extended WebP.
func webpMeta(b []byte) Meta {
	var m Meta
	webpChunks(b, func(typ string, data []byte) {
		switch typ {
		case "ICCP":
			m.ICC = bytes.Clone(data)
		case "EXIF":
			data = bytes.TrimPrefix(data, exifHeader) // some writers include it
			m.Exif = Exif(bytes.Clone(data))
		case "XMP ":
			m.XMP = bytes.Clone(data)
		}
	})
	return m
}

// webpChunks calls f for each chunk of a WebP, up to the first damaged one, and returns where that begins. The
// size in the header isn't looked at: metadata behind it is there all the same.
func webpChunks(b []byte, f func(typ string, data []byte)) (end int) {
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return 0
	}
	pos := 12
	for pos+8 <= len(b) {
		n := int(binary.LittleEndian.Uint32(b[pos+4:]))
		if pos+8+n > len(b) {
			break
		}
		f(string(b[pos:pos+4]), b[pos+8:pos+8+n])
		pos += 8 + n + n&1
	}
	return min(pos, len(b))
}

// --- writing ---------------------------------------------------------------

const maxSegment = 65533 // JPEG segment payload limit (64 KB minus length field)

const (
	exifTooLarge = "EXIF too large, not kept"
	xmpTooLarge  = "XMP too large, not kept"
)

// jpegWithMeta inserts APP1 Exif, APP1 XMP and APP2 ICC after SOI of an
// encoded JPEG (IM-6, IM-7). dropped names what had to be left out because
// it is too large (IM-7c).
func jpegWithMeta(enc []byte, m Meta) (out []byte, dropped []string) {
	if len(enc) < 2 {
		return enc, nil
	}
	out = make([]byte, 0, len(enc)+len(m.Exif)+len(m.XMP)+len(m.ICC)+64)
	out = append(out, enc[:2]...)
	seg := func(marker byte, parts ...[]byte) {
		n := 2
		for _, p := range parts {
			n += len(p)
		}
		out = append(out, 0xFF, marker, byte(n>>8), byte(n))
		for _, p := range parts {
			out = append(out, p...)
		}
	}
	if m.Resolution.usable() { // comes first
		seg(0xE0, jfifSegment(m.Resolution))
	}
	if len(m.Exif) > 0 {
		if len(exifHeader)+len(m.Exif) <= maxSegment {
			seg(0xE1, exifHeader, m.Exif)
		} else {
			dropped = append(dropped, exifTooLarge)
		}
	}
	if len(m.XMP) > 0 {
		if len(xmpHeader)+len(m.XMP) <= maxSegment {
			seg(0xE1, xmpHeader, m.XMP)
		} else {
			dropped = append(dropped, xmpTooLarge)
		}
	}
	if len(m.ICC) > 0 {
		const per = maxSegment - 14
		count := (len(m.ICC) + per - 1) / per
		if count <= 255 {
			for i := 0; i < count; i++ {
				part := m.ICC[i*per : min(len(m.ICC), (i+1)*per)]
				seg(0xE2, iccHeader, []byte{byte(i + 1), byte(count)}, part)
			}
		}
	}
	return append(out, enc[2:]...), dropped
}

// pngWithMeta inserts iCCP, eXIf and iTXt (XMP) after IHDR of an encoded
// PNG (IM-6, IM-7).
func pngWithMeta(enc []byte, m Meta) []byte {
	const ihdrEnd = 8 + 8 + 13 + 4
	if len(enc) < ihdrEnd || string(enc[12:16]) != "IHDR" {
		return enc
	}
	out := make([]byte, 0, len(enc)+len(m.Exif)+len(m.XMP)+len(m.ICC)+128)
	out = append(out, enc[:ihdrEnd]...)
	chunk := func(typ string, data []byte) {
		out = binary.BigEndian.AppendUint32(out, uint32(len(data)))
		start := len(out)
		out = append(out, typ...)
		out = append(out, data...)
		out = binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(out[start:]))
	}
	if len(m.ICC) > 0 {
		var z bytes.Buffer
		zw, _ := zlib.NewWriterLevel(&z, zlib.BestCompression)
		zw.Write(m.ICC) //nolint:errcheck // writes to memory
		zw.Close()
		chunk("iCCP", append([]byte("ICC Profile\x00\x00"), z.Bytes()...))
	}
	if m.Resolution.usable() {
		chunk("pHYs", pngResolutionChunk(m.Resolution))
	}
	if len(m.Exif) > 0 {
		chunk("eXIf", m.Exif)
	}
	if len(m.XMP) > 0 {
		chunk("iTXt", append([]byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00"), m.XMP...))
	}
	return append(out, enc[ihdrEnd:]...)
}
