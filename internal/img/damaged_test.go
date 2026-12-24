package img

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	ht "github.com/phsc84/desksafe/internal/heif/heiftest"
)

// TestDamagedPictureNamed: what can be read of a damaged picture is converted, but the row says that a part is
// missing, and a folder run keeps the original (FC-5, SF-56).
func TestDamagedPictureNamed(t *testing.T) {
	tile, err := os.ReadFile("../heif/testdata/tile8.hevc")
	if err != nil {
		t.Fatal(err)
	}
	gone := slices.Clone(tile)
	clear(gone[len(gone)/2:])
	heic := ht.Photo(gone, 1, 1, 512, 512).Bytes()
	two := ht.Photo(tile, 1, 2, 1024, 512) // only the first of two tiles is damaged
	_, two.Items[1].Data = ht.HEVCItem(gone)
	webp, err := os.ReadFile("testdata/photo.webp")
	if err != nil {
		t.Fatal(err)
	}
	cut := slices.Clone(webp)
	clear(cut[len(cut)/2:])
	dir := t.TempDir()
	for name, c := range map[string]struct {
		b    []byte
		want []string
	}{
		"a.heic": {heic, []string{damaged}}, "b.heic": {ht.Photo(tile, 1, 1, 512, 512).Bytes(), nil},
		"c.heic": {two.Bytes(), []string{damaged}}, "a.webp": {cut, []string{damaged}}, "b.webp": {webp, nil},
	} {
		in := writeFile(t, dir, name, c.b)
		o := Options{Tool: Convert, Format: "jpeg", Quality: 90}
		r, err := ConvertFile(t.Context(), in, writeFile(t, dir, name+".jpg", nil), o, true)
		if err != nil || !slices.Equal(r.Losses, c.want) {
			t.Errorf("%s: %+v %v, want %q", name, r, err, c.want)
		}
		rows, err := Run(t.Context(), []Item{{in, dir}}, o, nil)
		if err != nil || rows[0].Error != "" || rows[0].Note != strings.Join(c.want, " · ") {
			t.Errorf("%s: %+v %v", name, rows, err)
		}
	}
}

// TestHEICPartsNamed: metadata of a HEIC file that can't be read, and data of others in it, don't disappear
// without a word (FC-5, SF-58).
func TestHEICPartsNamed(t *testing.T) {
	const unreadable = "damaged EXIF or XMP, not kept"
	tile, err := os.ReadFile("../heif/testdata/tile8.hevc")
	if err != nil {
		t.Fatal(err)
	}
	exif := ht.ExifItem(exifBlock(1, 512, 512, 16))
	for name, c := range map[string]struct {
		item   *ht.Item
		behind []byte
		want   []string
	}{
		"EXIF":                {item: &ht.Item{Typ: "Exif", Data: exif}},
		"no EXIF":             {},
		"damaged EXIF":        {item: &ht.Item{Typ: "Exif", Data: append([]byte{0, 0, 0, 9}, exif[4:]...)}, want: []string{unreadable}},
		"very short EXIF":     {item: &ht.Item{Typ: "Exif", Data: exif[:3]}, want: []string{unreadable}},
		"EXIF elsewhere":      {item: &ht.Item{Typ: "Exif", Data: exif[:8]}, want: []string{unreadable}},
		"XMP":                 {item: &ht.Item{Typ: "mime", ContentType: "application/rdf+xml", Data: []byte("<x/>")}},
		"notes of a phone":    {item: &ht.Item{Typ: "mime", ContentType: "text/plain", Data: make([]byte, 1000)}},
		"much of a program":   {item: &ht.Item{Typ: "mime", ContentType: "application/x", Data: make([]byte, fewUnknown+1)}, want: []string{noOther}},
		"where it comes from": {behind: ht.Box("uuid", make([]byte, fewBehind+1)), want: []string{noOther}},
		"small box":           {behind: ht.Box("uuid", make([]byte, 100))},
		"filled up":           {behind: ht.Box("free", make([]byte, fewBehind+1))},
	} {
		m := ht.Photo(tile, 1, 1, 512, 512)
		if c.item != nil {
			c.item.ID = 50
			m.Items = append(m.Items, c.item)
		}
		p, err := Load(t.Context(), writeFile(t, t.TempDir(), "a.heic", append(m.Bytes(), c.behind...)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !slices.Equal(p.Losses, c.want) {
			t.Errorf("%s: %q, want %q", name, p.Losses, c.want)
		}
	}
}

// bmp32 is a BMP of 2×1 pixels with 32 bits and a header of version 5, with these values where the
// transparency is.
func bmp32(alpha ...byte) []byte {
	le := binary.LittleEndian
	b := make([]byte, 14+124)
	copy(b, "BM")
	le.PutUint32(b[10:], 138)
	le.PutUint32(b[14:], 124)
	le.PutUint32(b[18:], uint32(len(alpha)))
	le.PutUint32(b[22:], 1)
	le.PutUint16(b[26:], 1)
	le.PutUint16(b[28:], 32)
	for _, a := range alpha {
		b = append(b, 10, 20, 200, a)
	}
	return b
}

// TestUnusedTransparency: a BMP in which every pixel would be invisible is shown as it is meant, not as a white
// picture (IM-8, SF-57).
func TestUnusedTransparency(t *testing.T) {
	for name, c := range map[string]struct {
		alpha []byte
		want  []byte
	}{
		"not used": {[]byte{0, 0}, []byte{255, 255}},
		"used":     {[]byte{0, 128}, []byte{0, 128}},
		"opaque":   {[]byte{255, 255}, []byte{255, 255}},
	} {
		in := writeFile(t, t.TempDir(), "a.bmp", bmp32(c.alpha...))
		p, err := Load(t.Context(), in)
		if err != nil {
			t.Fatal(err)
		}
		got := []byte{p.Image.Pix[3], p.Image.Pix[7]}
		if !bytes.Equal(got, c.want) || p.Opaque != (c.want[0] == 255) {
			t.Errorf("%s: %v, opaque %v, want %v", name, got, p.Opaque, c.want)
		}
		small, err := Thumbnail(t.Context(), in, 100, false)
		if err != nil {
			t.Fatal(err)
		}
		if red := (color.RGBA{200, 20, 10, 255}); c.want[0] == 255 && small.RGBAAt(0, 0) != red {
			t.Errorf("%s: preview shows %v", filepath.Base(name), small.RGBAAt(0, 0))
		}
	}
}

// TestZerosInWebP: many zeros at the end tell of an interrupted copy only in compressed data (SF-56, SF-61).
func TestZerosInWebP(t *testing.T) {
	zeros := make([]byte, 300)
	for name, c := range map[string]struct {
		typ   string
		first byte
		want  bool
	}{
		"picture": {"VP8 ", 0, true}, "lossless": {"VP8L", 0x2F, true}, "compressed transparency": {"ALPH", 1, true},
		"plain transparency": {"ALPH", 0, false}, "plain, filtered": {"ALPH", 0x04, false}, "metadata": {"EXIF", 1, false},
	} {
		data := append([]byte{c.first}, zeros...)
		b := append([]byte("RIFF\x00\x00\x00\x00WEBP"+c.typ), byte(len(data)), byte(len(data)>>8), 0, 0)
		if got := webpEndsEmpty(append(b, data...)); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	if webpEndsEmpty([]byte("RIFF\x00\x00\x00\x00WEBPALPH\x00\x00\x00\x00")) {
		t.Error("an empty part")
	}
}
