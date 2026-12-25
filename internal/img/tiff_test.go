package img

import (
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
