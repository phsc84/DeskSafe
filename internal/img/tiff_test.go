package img

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// bitTIFF is a black-and-white picture of 8×2 pixels in one strip.
func bitTIFF(compression, order uint16, strip []byte) []byte {
	le := binary.LittleEndian
	b := append([]byte("II*\x00"), 0, 0, 0, 0)
	b = append(b, strip...)
	le.PutUint32(b[4:], uint32(len(b)))
	entries := [][2]uint32{{256, 8}, {257, 2}, {258, 1}, {259, uint32(compression)}, {262, 1}, {266, uint32(order)},
		{273, 8}, {277, 1}, {278, 2}, {279, uint32(len(strip))}}
	b = le.AppendUint16(b, uint16(len(entries)))
	for _, e := range entries {
		b = le.AppendUint16(b, uint16(e[0]))
		b = le.AppendUint16(b, 3)
		b = le.AppendUint32(le.AppendUint32(b, 1), e[1])
	}
	return append(b, 0, 0, 0, 0)
}

// TestReversedBits: the decoder doesn't look at the order of the bits, except in faxes (SF-82).
func TestReversedBits(t *testing.T) {
	for name, tt := range map[string]struct {
		file    []byte
		refused bool
	}{
		"usual":    {bitTIFF(1, 1, []byte{0x0F, 0x81}), false},
		"unsaid":   {bitTIFF(1, 0, []byte{0x0F, 0x81}), false},
		"reversed": {bitTIFF(1, 2, []byte{0xF0, 0x81}), true},
		"packed":   {bitTIFF(32773, 2, []byte{0x80}), true},
		"fax 3":    {bitTIFF(3, 2, []byte{0}), false}, // the decoder does it
		"fax 4":    {bitTIFF(4, 2, []byte{0}), false},
	} {
		path := filepath.Join(t.TempDir(), "a.tif")
		if err := os.WriteFile(path, tt.file, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Inspect(path); errors.Is(err, errReversed) != tt.refused || !tt.refused && err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := Load(t.Context(), path); errors.Is(err, errReversed) != tt.refused {
			t.Errorf("%s: loaded, %v", name, err)
		}
	}
}

// TestTIFFProfile: the colours of a TIFF are only right with its profile (SF-86).
func TestTIFFProfile(t *testing.T) {
	profile := make([]byte, 200)
	copy(profile[16:], "RGB ")
	copy(profile[36:], "acsp")
	with := func(tag uint16, size uint32) []byte {
		b := bitTIFF(1, 1, append([]byte{0x0F, 0x81}, profile...))
		le := binary.LittleEndian
		at := int(le.Uint32(b[4:])) + 2 + 5*12 // in the place of FillOrder
		es := bytes.Clone(b[at+12 : at+5*12])
		copy(b[at:], es)
		at += len(es)
		le.PutUint32(b[at-4:], 2) // the profile isn't part of the picture
		le.PutUint16(b[at:], tag)
		le.PutUint16(b[at+2:], 7)
		le.PutUint32(b[at+4:], size)
		le.PutUint32(b[at+8:], 10)
		return b
	}
	for name, c := range map[string]struct {
		file []byte
		kept bool
	}{"a profile": {with(0x8773, 200), true}, "something else": {with(0x8774, 200), false}, "beyond the end": {with(0x8773, 1<<31), false}} {
		path := filepath.Join(t.TempDir(), "a.tif")
		if err := os.WriteFile(path, c.file, 0o600); err != nil {
			t.Fatal(err)
		}
		p, err := Load(t.Context(), path)
		if err != nil {
			t.Fatal(name, err)
		}
		for _, format := range []string{"png", "jpeg"} {
			out, err := Process(p, Options{Tool: Convert, Format: format, Quality: 90})
			if err != nil {
				t.Fatal(name, err)
			}
			meta := pngMeta(out.Data)
			if format == "jpeg" {
				meta = jpegMeta(out.Data)
			}
			if kept := bytes.Equal(meta.ICC, profile); kept != c.kept {
				t.Errorf("%s, %s: kept %v", name, format, kept)
			}
		}
	}
	if tiffProfile([]byte("II")) != nil {
		t.Error("a profile in no TIFF")
	}
}
