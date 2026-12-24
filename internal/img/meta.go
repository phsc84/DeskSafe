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

// pngMeta reads iCCP, eXIf and iTXt (XML:com.adobe.xmp).
func pngMeta(b []byte) Meta {
	var m Meta
	if len(b) < 8 || string(b[:8]) != "\x89PNG\r\n\x1a\n" {
		return m
	}
	for pos := 8; pos+12 <= len(b); {
		n := int(binary.BigEndian.Uint32(b[pos:]))
		typ := string(b[pos+4 : pos+8])
		if n < 0 || pos+12+n > len(b) {
			break
		}
		data := b[pos+8 : pos+8+n]
		switch typ {
		case "iCCP":
			if i := bytes.IndexByte(data, 0); i >= 0 && i+2 <= len(data) {
				if zr, err := zlib.NewReader(bytes.NewReader(data[i+2:])); err == nil {
					if icc, err := io.ReadAll(io.LimitReader(zr, 16<<20)); err == nil {
						m.ICC = icc
					}
				}
			}
		case "eXIf":
			m.Exif = Exif(bytes.Clone(data))
		case "iTXt":
			if k := []byte("XML:com.adobe.xmp\x00"); bytes.HasPrefix(data, k) {
				rest := data[len(k):]
				// compression flag, method, language tag, translated keyword
				if len(rest) >= 2 && rest[0] == 0 {
					rest = rest[2:]
					for i := 0; i < 2; i++ {
						if j := bytes.IndexByte(rest, 0); j >= 0 {
							rest = rest[j+1:]
						}
					}
					m.XMP = bytes.Clone(rest)
				}
			}
		case "IEND":
			return m
		}
		pos += 12 + n
	}
	return m
}

// webpMeta reads the ICCP, EXIF and XMP chunks of an extended WebP.
func webpMeta(b []byte) Meta {
	var m Meta
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return m
	}
	for pos := 12; pos+8 <= len(b); {
		typ := string(b[pos : pos+4])
		n := int(binary.LittleEndian.Uint32(b[pos+4:]))
		if n < 0 || pos+8+n > len(b) {
			break
		}
		data := b[pos+8 : pos+8+n]
		switch typ {
		case "ICCP":
			m.ICC = bytes.Clone(data)
		case "EXIF":
			data = bytes.TrimPrefix(data, exifHeader) // some writers include it
			m.Exif = Exif(bytes.Clone(data))
		case "XMP ":
			m.XMP = bytes.Clone(data)
		}
		pos += 8 + n + n&1
	}
	return m
}

// --- writing ---------------------------------------------------------------

const maxSegment = 65533 // JPEG segment payload limit (64 KB minus length field)

// jpegWithMeta inserts APP1 Exif, APP1 XMP and APP2 ICC after SOI of an
// encoded JPEG (IM-6, IM-7). It reports whether EXIF had to be left out
// because it is too large (IM-7c).
func jpegWithMeta(enc []byte, m Meta) ([]byte, bool) {
	if len(enc) < 2 {
		return enc, false
	}
	out := make([]byte, 0, len(enc)+len(m.Exif)+len(m.XMP)+len(m.ICC)+64)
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
	exifDropped := false
	if len(m.Exif) > 0 {
		if len(exifHeader)+len(m.Exif) <= maxSegment {
			seg(0xE1, exifHeader, m.Exif)
		} else {
			exifDropped = true
		}
	}
	if len(m.XMP) > 0 && len(xmpHeader)+len(m.XMP) <= maxSegment {
		seg(0xE1, xmpHeader, m.XMP)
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
	return append(out, enc[2:]...), exifDropped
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
	if len(m.Exif) > 0 {
		chunk("eXIf", m.Exif)
	}
	if len(m.XMP) > 0 {
		chunk("iTXt", append([]byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00"), m.XMP...))
	}
	return append(out, enc[ihdrEnd:]...)
}
