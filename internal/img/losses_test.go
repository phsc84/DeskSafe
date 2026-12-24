package img

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"

	"github.com/phsc84/desksafe/internal/heif"
)

func numbers(n ...uint32) string {
	var b []byte
	for _, v := range n {
		b = binary.BigEndian.AppendUint32(b, v)
	}
	return string(b)
}

// tiffPages is a TIFF with this many pages without anything on them.
func tiffPages(n int) []byte {
	b := []byte("II*\x00\x08\x00\x00\x00")
	for i := range n {
		next := uint32(0)
		if i < n-1 {
			next = uint32(len(b)) + 6
		}
		b = binary.LittleEndian.AppendUint32(append(b, 0, 0), next)
	}
	return b
}

// TestLossesNamed: what a converted picture lacks is named (FC-5, IU-3, SF-17).
func TestLossesNamed(t *testing.T) {
	still := pngOf(t, quadrants())
	with := func(chunks ...[]byte) []byte {
		return slices.Insert(slices.Clone(still), 33, slices.Concat(chunks...)...)
	}
	jpg := func(xmp, end string) []byte {
		return append(encodeJPEG(t, quadrants(), Meta{XMP: []byte(xmp)}), end...)
	}
	srgb := numbers(31270, 32900, 64000, 33000, 30000, 60000, 15000, 6000)
	const video, page, meta = "the video in the picture is not kept", "only the first page is converted", "TIFF metadata not kept"
	for name, c := range map[string]struct {
		format string
		b      []byte
		want   []string
	}{
		"usual gamma":              {PNG, with(pngChunk("gAMA", numbers(45455)), pngChunk("cHRM", srgb)), nil},
		"rounded":                  {PNG, with(pngChunk("gAMA", numbers(45000)), pngChunk("cHRM", numbers(31269, 32899, 63999, 33001, 30000, 60000, 15000, 5999))), nil},
		"another gamma":            {PNG, with(pngChunk("gAMA", numbers(100000))), []string{noProfile}},
		"other primaries":          {PNG, with(pngChunk("gAMA", numbers(45455)), pngChunk("cHRM", numbers(31270, 32900, 68000, 32000, 26500, 69000, 15000, 6000))), []string{noProfile}},
		"gamma besides sRGB":       {PNG, with(pngChunk("sRGB", "\x00"), pngChunk("gAMA", numbers(100000))), nil},
		"gamma of the wrong size":  {PNG, with(pngChunk("gAMA", "x"), pngChunk("cHRM", "x"), pngChunk("cICP", "x")), nil},
		"Display P3 by number":     {PNG, with(pngChunk("cICP", "\x0C\x0D\x00\x01")), []string{noProfile}},
		"HDR":                      {PNG, with(pngChunk("cICP", "\x09\x10\x00\x01")), []string{noProfile}},
		"sRGB by number":           {PNG, with(pngChunk("cICP", "\x01\x0D\x00\x01"), pngChunk("gAMA", numbers(100000))), nil},
		"one page":                 {TIFF, tiffPages(1), []string{meta}},
		"three pages":              {TIFF, tiffPages(3), []string{page, meta}},
		"no TIFF":                  {TIFF, []byte("II"), []string{meta}},
		"the first page elsewhere": {TIFF, []byte("II*\x00\xFF\x00\x00\x00"), []string{meta}},
		"Google's video":           {JPEG, jpg(`<x GCamera:MotionPhoto="1"/>`, "ftypmp42"), []string{video}},
		"Google's older video":     {JPEG, jpg(`<GCamera:MicroVideo>1</GCamera:MicroVideo>`, "ftypmp42"), []string{video}},
		"a phone that can":         {JPEG, jpg(`<x GCamera:MotionPhoto="0"/>`, ""), nil},
		"Samsung's video":          {JPEG, jpg("", "MotionPhoto_Data...ftypmp42"), []string{video}},
	} {
		if got := losses(c.format, c.b); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	for name, c := range map[string]struct {
		im   heif.Image
		b    string
		want []string
	}{
		"iPhone":               {heif.Image{ICC: []byte("p"), NCLX: &heif.Colour{Primaries: 12, Transfer: 16}}, "", nil},
		"no colours named":     {heif.Image{}, "", nil},
		"sRGB by number":       {heif.Image{NCLX: &heif.Colour{Primaries: 1, Transfer: 13}}, "", nil},
		"unspecified":          {heif.Image{NCLX: &heif.Colour{Primaries: 2, Transfer: 2}}, "", nil},
		"Display P3 by number": {heif.Image{NCLX: &heif.Colour{Primaries: 12, Transfer: 13}}, "", []string{noProfile}},
		"HLG":                  {heif.Image{NCLX: &heif.Colour{Primaries: 1, Transfer: 18}}, "", []string{noProfile}},
		"with a video":         {heif.Image{}, "MotionPhoto_Data", []string{video}},
	} {
		if got := lossesOfHEIC([]byte(c.b), &c.im); !slices.Equal(got, c.want) {
			t.Errorf("HEIC, %s: %q, want %q", name, got, c.want)
		}
	}
}

// TestRowNamesLosses: the row of a file says it, too, once.
func TestRowNamesLosses(t *testing.T) {
	dir := t.TempDir()
	jpg := encodeJPEG(t, quadrants(), Meta{ICC: profile("CMYK")})
	jpg = slices.Insert(jpg, 2, segment(0xFE, []byte("hello"))...)
	items := []Item{
		{writeFile(t, dir, "a.jpg", append(jpg, "MotionPhoto_Data"...)), dir},
		{writeFile(t, dir, "b.png", slices.Insert(pngOf(t, quadrants()), 33, pngChunk("cICP", "\x0C\x0D\x00\x01")...)), dir},
	}
	r, err := Run(t.Context(), items, Options{Tool: Resize, Percent: 50}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := "colour profile not kept · JPEG comment not kept · the video in the picture is not kept"; r[0].Note != want || r[0].Error != "" {
		t.Errorf("%q %s, want %q", r[0].Note, r[0].Error, want)
	}
	if r[1].Note != noProfile {
		t.Errorf("%q %s", r[1].Note, r[1].Error)
	}
}

// TestLocationInUTF16: the location isn't found in XMP that isn't UTF-8, so it goes as a whole (IM-7d).
func TestLocationInUTF16(t *testing.T) {
	dir := t.TempDir()
	wide := []byte(strings.Join(strings.Split(`<x exif:GPSLatitude="47,1N"/>`, ""), "\x00") + "\x00")
	for name, c := range map[string]struct {
		xmp   []byte
		strip bool
		kept  bool
	}{"wide": {wide, true, false}, "wide, location stays": {wide, false, true}, "filled up": {[]byte("<x/>\x00\x00"), true, true}} {
		p, err := Load(t.Context(), writeFile(t, dir, "a.jpg", encodeJPEG(t, quadrants(), Meta{XMP: c.xmp})))
		if err != nil {
			t.Fatal(err)
		}
		out, err := Process(p, Options{Tool: Resize, Percent: 50, StripGPS: c.strip})
		if err != nil {
			t.Fatal(err)
		}
		if kept := len(jpegMeta(out.Data).XMP) > 0; kept != c.kept || (out.Note == "") != c.kept {
			t.Errorf("%s: XMP kept: %v, note %q", name, kept, out.Note)
		}
	}
}
