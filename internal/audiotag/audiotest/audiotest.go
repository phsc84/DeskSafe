// Package audiotest builds small MP3 and FLAC files with given tags, byte
// by byte, for tests (SPEC-audio section 6). The audio is silent MPEG frames
// or arbitrary bytes: the tag code never decodes it. Not used by the exe.
package audiotest

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf16"
)

// Frame is one silent MPEG-1 Layer III frame (128 kbit/s, 44.1 kHz).
func Frame() []byte {
	f := make([]byte, 417)
	copy(f, []byte{0xFF, 0xFB, 0x90, 0x00})
	return f
}

// MP3Audio returns n silent frames with a distinct byte pattern in each
// payload, so that a changed audio region can't go unnoticed.
func MP3Audio(n int) []byte {
	var b []byte
	for i := range n {
		f := Frame()
		for j := 4; j < len(f); j++ {
			f[j] = byte(i + j)
			if f[j] == 0xFF {
				f[j] = 0xFE // no false frame syncs inside the payload
			}
		}
		b = append(b, f...)
	}
	return b
}

func syncsafe(n int) []byte {
	return []byte{byte(n>>21) & 0x7F, byte(n>>14) & 0x7F, byte(n>>7) & 0x7F, byte(n) & 0x7F}
}

// Text is a text frame body in encoding enc (0 Latin-1, 1 UTF-16 with BOM,
// 3 UTF-8), values separated by NUL.
func Text(enc byte, values ...string) []byte {
	b := []byte{enc}
	for i, v := range values {
		if i > 0 {
			b = append(b, term(enc)...)
		}
		b = append(b, encode(enc, v)...)
	}
	return b
}

// TXXX is a TXXX body.
func TXXX(enc byte, desc string, values ...string) []byte {
	b := append([]byte{enc}, encode(enc, desc)...)
	b = append(b, term(enc)...)
	return append(b, Text(enc, values...)[1:]...)
}

// COMM is a COMM (or USLT) body with language lang.
func COMM(enc byte, lang, desc, text string) []byte {
	b := append([]byte{enc}, lang...)
	b = append(b, encode(enc, desc)...)
	b = append(b, term(enc)...)
	return append(b, encode(enc, text)...)
}

// APIC is an APIC body.
func APIC(mime string, typ byte, desc string, data []byte) []byte {
	b := []byte{0}
	b = append(b, mime...)
	b = append(b, 0, typ)
	b = append(b, desc...)
	b = append(b, 0)
	return append(b, data...)
}

func term(enc byte) []byte {
	if enc == 1 || enc == 2 {
		return []byte{0, 0}
	}
	return []byte{0}
}

func encode(enc byte, s string) []byte {
	switch enc {
	case 1:
		u := utf16.Encode([]rune(s))
		b := []byte{0xFF, 0xFE}
		for _, c := range u {
			b = append(b, byte(c), byte(c>>8))
		}
		return b
	case 0:
		var b []byte
		for _, r := range s {
			b = append(b, byte(r))
		}
		return b
	}
	return []byte(s)
}

// ID3Frame is a v2.3 or v2.4 frame (v2.4 sizes syncsafe) with flags.
func ID3Frame(ver int, id string, flags uint16, body []byte) []byte {
	h := make([]byte, 10)
	copy(h, id)
	if ver == 4 {
		copy(h[4:], syncsafe(len(body)))
	} else {
		binary.BigEndian.PutUint32(h[4:], uint32(len(body)))
	}
	binary.BigEndian.PutUint16(h[8:], flags)
	return append(h, body...)
}

// ID3v22Frame is a v2.2 frame.
func ID3v22Frame(id string, body []byte) []byte {
	n := len(body)
	return append([]byte{id[0], id[1], id[2], byte(n >> 16), byte(n >> 8), byte(n)}, body...)
}

// ID3Tag is an ID3v2 tag of version ver with header flags, frames and
// padding. body may be given already unsynchronised by the caller.
func ID3Tag(ver int, flags byte, padding int, frames ...[]byte) []byte {
	body := bytes.Join(frames, nil)
	body = append(body, make([]byte, padding)...)
	h := []byte{'I', 'D', '3', byte(ver), 0, flags}
	return append(append(h, syncsafe(len(body))...), body...)
}

// Unsync applies unsynchronisation: a 0x00 after every 0xFF.
func Unsync(b []byte) []byte {
	var out []byte
	for i, c := range b {
		out = append(out, c)
		if c == 0xFF && (i+1 == len(b) || b[i+1] == 0 || b[i+1]&0xE0 == 0xE0) {
			out = append(out, 0)
		}
	}
	return out
}

// ID3v1 is an ID3v1.1 tag.
func ID3v1(title, artist, album, year, comment string, track, genre byte) []byte {
	b := make([]byte, 128)
	copy(b, "TAG")
	copy(b[3:33], title)
	copy(b[33:63], artist)
	copy(b[63:93], album)
	copy(b[93:97], year)
	copy(b[97:125], comment)
	b[126] = track
	b[127] = genre
	return b
}

// APE is an APEv2 tag with header and footer; items are "Key=Value"
// text items, values with "\x00" between multiple values.
func APE(items ...string) []byte {
	var body []byte
	for _, it := range items {
		k, v, _ := strings.Cut(it, "=")
		h := make([]byte, 8)
		binary.LittleEndian.PutUint32(h, uint32(len(v)))
		body = append(body, h...)
		body = append(body, k...)
		body = append(body, 0)
		body = append(body, v...)
	}
	head := func(flags uint32) []byte {
		b := make([]byte, 32)
		copy(b, "APETAGEX")
		binary.LittleEndian.PutUint32(b[8:], 2000)
		binary.LittleEndian.PutUint32(b[12:], uint32(len(body)+32))
		binary.LittleEndian.PutUint32(b[16:], uint32(len(items)))
		binary.LittleEndian.PutUint32(b[20:], flags)
		return b
	}
	out := head(1<<31 | 1<<29)
	out = append(out, body...)
	return append(out, head(1<<31)...)
}

// Lyrics3v2 is a minimal Lyrics3 v2 tag.
func Lyrics3v2() []byte {
	body := "LYRICSBEGININD00002" + "10"
	return []byte(body + fmt.Sprintf("%06d", len(body)) + "LYRICS200")
}

// Block is a FLAC metadata block.
type Block struct {
	Type byte
	Data []byte
}

// StreamInfo is a fixed STREAMINFO body (34 bytes).
func StreamInfo() []byte {
	b := make([]byte, 34)
	for i := range b {
		b[i] = byte(i + 1)
	}
	return b
}

// FLAC returns fLaC, STREAMINFO, the blocks and the audio bytes.
func FLAC(audio []byte, blocks ...Block) []byte {
	all := append([]Block{{0, StreamInfo()}}, blocks...)
	out := []byte("fLaC")
	for i, b := range all {
		h := b.Type
		if i == len(all)-1 {
			h |= 0x80
		}
		n := len(b.Data)
		out = append(out, h, byte(n>>16), byte(n>>8), byte(n))
		out = append(out, b.Data...)
	}
	return append(out, audio...)
}

// Vorbis is a VORBIS_COMMENT body with "NAME=value" entries.
func Vorbis(vendor string, entries ...string) []byte {
	var b []byte
	u32 := func(n int) { b = binary.LittleEndian.AppendUint32(b, uint32(n)) }
	u32(len(vendor))
	b = append(b, vendor...)
	u32(len(entries))
	for _, e := range entries {
		u32(len(e))
		b = append(b, e...)
	}
	return b
}

// FLACPicture is a PICTURE body.
func FLACPicture(typ uint32, mime, desc string, data []byte) []byte {
	var b []byte
	u32 := func(n uint32) { b = binary.BigEndian.AppendUint32(b, n) }
	u32(typ)
	u32(uint32(len(mime)))
	b = append(b, mime...)
	u32(uint32(len(desc)))
	b = append(b, desc...)
	u32(1)
	u32(1)
	u32(24)
	u32(0)
	u32(uint32(len(data)))
	return append(b, data...)
}

// FLACAudio is arbitrary audio bytes for FLAC files (never decoded).
func FLACAudio(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*7 + 3)
	}
	copy(b, []byte{0xFF, 0xF8}) // looks like a frame header
	return b
}

// JPEG is a tiny fake JPEG (only its magic bytes matter).
var JPEG = []byte{0xFF, 0xD8, 0xFF, 0xE0, 1, 2, 3, 4, 0xFF, 0xD9}
