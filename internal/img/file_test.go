package img

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/phsc84/desksafe/internal/fsutil"
	"github.com/phsc84/desksafe/internal/heif"
)

func pngOf(t *testing.T, im image.Image) []byte {
	t.Helper()
	return encode(t, func(b *bytes.Buffer) error { return png.Encode(b, im) })
}

// profile is an ICC profile as far as it is looked at: its signature and colour space.
func profile(space string) []byte {
	b := make([]byte, 200)
	copy(b[16:], space)
	copy(b[36:], "acsp")
	return b
}

func TestConvertFile(t *testing.T) { // FC-2, FC-4, FC-5
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	toJPEG, toPNG := Options{Tool: Convert, Format: "jpeg", Quality: 90}, Options{Tool: Convert, Format: "png"}
	half := image.NewNRGBA(image.Rect(0, 0, 8, 8)) // see-through
	meta := Meta{ICC: profile("RGB "), Exif: exifBlock(1, 48, 32, 16), XMP: []byte(sampleXMP)}
	big := Meta{Exif: exifBlock(1, 48, 32, 70_000), XMP: bytes.Repeat([]byte("x"), 70_000), ICC: profile("CMYK")}
	for name, c := range map[string]struct {
		in     []byte
		o      Options
		losses []string
	}{
		"JPEG to PNG":     {encodeJPEG(t, quadrants(), meta), toPNG, nil},
		"PNG to JPEG":     {pngWithMeta(pngOf(t, quadrants()), meta), toJPEG, nil},
		"transparent":     {pngOf(t, half), toJPEG, []string{"transparency is not kept"}},
		"large metadata":  {pngWithMeta(pngOf(t, quadrants()), big), toJPEG, []string{"EXIF too large, not kept", "XMP too large, not kept", "colour profile not kept"}},
		"HEIC":            {heicSample(t), toJPEG, nil},
		"TIFF or similar": {encode(t, func(b *bytes.Buffer) error { return gif.Encode(b, quadrants(), nil) }), toPNG, nil},
	} {
		in := writeFile(t, dir, "in", c.in)
		os.WriteFile(out, nil, 0o600)
		got, err := ConvertFile(t.Context(), in, out, c.o, true)
		if err != nil || !slices.Equal(got.Losses, c.losses) {
			t.Errorf("%s: %+v %v", name, got, err)
			continue
		}
		if info, err := Inspect(out); err != nil || !strings.EqualFold(info.Format, c.o.Format) || info.Width == 0 {
			t.Errorf("%s: written: %+v %v", name, info, err)
		}
		// Without the check, only what is known beforehand.
		if got, err = ConvertFile(t.Context(), in, out, c.o, false); err != nil || len(got.Losses) > 1 {
			t.Errorf("%s, not checked: %+v %v", name, got, err)
		}
	}

	var same *SameFormatError
	for format, b := range map[string][]byte{"JPEG": encodeJPEG(t, quadrants(), Meta{}), "PNG": pngOf(t, half)} {
		o := toPNG
		if format == "JPEG" {
			o = toJPEG
		}
		if _, err := ConvertFile(t.Context(), writeFile(t, dir, "wrong.heic", b), out, o, true); !errors.As(err, &same) || err.Error() != "already "+format {
			t.Errorf("%s: %v", format, err)
		}
	}
}

func TestConvertFileErrors(t *testing.T) {
	dir := t.TempDir()
	o := Options{Tool: Convert, Format: "png"}
	good := encodeJPEG(t, quadrants(), Meta{})
	in, out := writeFile(t, dir, "in.jpg", good), filepath.Join(dir, "out")
	if _, err := ConvertFile(t.Context(), filepath.Join(dir, "gone"), out, o, true); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("gone: %v", err)
	}
	if _, err := ConvertFile(t.Context(), writeFile(t, dir, "half.jpg", good[:len(good)/2]), out, o, true); err == nil {
		t.Error("half a picture was converted")
	}
	if _, err := ConvertFile(t.Context(), in, filepath.Join(dir, "no", "out"), o, true); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no folder for the output: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ConvertFile(ctx, in, out, o, true); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
	if _, err := os.Stat(out); !errors.Is(err, fs.ErrNotExist) {
		t.Error("something was written")
	}
}

func TestVerifyFile(t *testing.T) {
	dir := t.TempDir()
	good := encodeJPEG(t, quadrants(), Meta{})
	if lost, err := verifyFile(writeFile(t, dir, "good", good), 48, 32, Meta{}); err != nil || len(lost) != 0 {
		t.Errorf("a good file: %v %v", lost, err)
	}
	for name, b := range map[string][]byte{
		"another size": encodeJPEG(t, image.NewNRGBA(image.Rect(0, 0, 32, 48)), Meta{}),
		"incomplete":   good[:len(good)/2],
		"no picture":   []byte("nothing"),
		"empty":        {},
	} {
		if _, err := verifyFile(writeFile(t, dir, "bad", b), 48, 32, Meta{}); err == nil {
			t.Errorf("%s: passed", name)
		}
	}
	if _, err := verifyFile(filepath.Join(dir, "gone"), 48, 32, Meta{}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("gone: %v", err)
	}
}

func TestLosses(t *testing.T) {
	frames := func(n int) []byte {
		g := &gif.GIF{}
		for range n {
			g.Image = append(g.Image, image.NewPaletted(image.Rect(0, 0, 4, 4), color.Palette{color.White, color.Black}))
			g.Delay = append(g.Delay, 1)
		}
		return encode(t, func(b *bytes.Buffer) error { return gif.EncodeAll(b, g) })
	}
	one, two := frames(1), frames(3)
	still := pngOf(t, quadrants())
	moving := slices.Insert(slices.Clone(still), 33, []byte("\x00\x00\x00\x08acTL\x00\x00\x00\x02\x00\x00\x00\x00\x00\x00\x00\x00")...)
	for name, c := range map[string]struct {
		format string
		b      []byte
		lossy  bool
	}{
		"GIF": {GIF, one, false}, "animated GIF": {GIF, two, true}, "PNG": {PNG, still, false}, "animated PNG": {PNG, moving, true},
		"TIFF": {TIFF, nil, true}, "BMP": {BMP, nil, false},
	} {
		if got := losses(c.format, c.b); len(got) != 0 != c.lossy {
			t.Errorf("%s: %q", name, got)
		}
	}
	count := func(b []byte) int { n, _, _ := gifContent(b); return n }
	if count(one[:12]) != 0 || count(one[:len(one)-20]) > 1 {
		t.Error("frames of a GIF that ends early")
	}
	// A descriptor without any width isn't a picture.
	b := slices.Clone(two)
	at := bytes.Index(b, []byte{0x2C, 0, 0, 0, 0, 4, 0, 4, 0})
	b[at+5] = 0
	if count(b) != 0 {
		t.Error("a frame without width counts")
	}
}

// segment is a JPEG segment.
func segment(marker byte, data []byte) []byte {
	return append(binary.BigEndian.AppendUint16([]byte{0xFF, marker}, uint16(len(data)+2)), data...)
}

func TestJPEGMeta(t *testing.T) {
	icc := func(seq, of byte, data string) []byte {
		return segment(0xE2, slices.Concat(iccHeader, []byte{seq, of}, []byte(data)))
	}
	exif := segment(0xE1, append(slices.Clone(exifHeader), "first"...))
	soi, scan := []byte{0xFF, 0xD8}, []byte{0xFF, 0xDA, 0, 2}
	for name, c := range map[string]struct {
		b         []byte
		exif, icc string
	}{
		"chunks in the wrong order": {slices.Concat(soi, icc(2, 2, "world"), icc(1, 2, "hello "), scan), "", "hello world"},
		"only the first counts":     {slices.Concat(soi, exif, segment(0xE1, append(slices.Clone(exifHeader), "second"...)), scan), "first", ""},
		"fill bytes and markers":    {slices.Concat(soi, []byte{0xFF, 0xFF, 0x01, 0xFF, 0xD0}, exif, scan), "first", ""},
		"after the scan":            {slices.Concat(soi, scan, exif), "", ""},
		"after the end":             {slices.Concat(soi, []byte{0xFF, 0xD9}, exif), "", ""},
		"not a marker":              {slices.Concat(soi, []byte{0, 0, 0, 0}, exif), "", ""},
		"longer than the file":      {slices.Concat(soi, exif, []byte{0xFF, 0xE2, 0x7F, 0xFF, 0}), "first", ""},
		"length too small":          {slices.Concat(soi, []byte{0xFF, 0xE0, 0, 1}, exif), "", ""},
		"no JPEG":                   {[]byte("GIF89a"), "", ""},
	} {
		if m := jpegMeta(c.b); string(m.Exif) != c.exif || string(m.ICC) != c.icc {
			t.Errorf("%s: EXIF %q, ICC %q", name, m.Exif, m.ICC)
		}
	}
	if b, dropped := jpegWithMeta([]byte{0xFF}, Meta{}); len(b) != 1 || dropped != nil {
		t.Error("jpegWithMeta of something too short")
	}
}

func TestPNGMeta(t *testing.T) {
	good := pngWithMeta(pngOf(t, quadrants()), Meta{ICC: profile("RGB "), Exif: Exif("exif"), XMP: []byte("xmp")})
	if m := pngMeta(good); string(m.Exif) != "exif" || string(m.XMP) != "xmp" || !bytes.Equal(m.ICC, profile("RGB ")) {
		t.Errorf("%+v", m)
	}
	ends := slices.Clone(good)
	binary.BigEndian.PutUint32(ends[33:], 1<<30) // the first chunk after IHDR, the profile
	if m := pngMeta(ends); m.ICC != nil || m.Exif != nil {
		t.Errorf("behind a chunk that is longer than the file: %+v", m)
	}
	if m := pngMeta([]byte("no PNG at all")); m.Exif != nil {
		t.Error("no PNG")
	}
	if b := pngWithMeta([]byte("short"), Meta{Exif: Exif("exif")}); string(b) != "short" {
		t.Errorf("%q", b)
	}
}

func TestWebPMeta(t *testing.T) {
	chunk := func(typ, data string) []byte {
		b := binary.LittleEndian.AppendUint32([]byte(typ), uint32(len(data)))
		if b = append(b, data...); len(data)%2 != 0 {
			b = append(b, 0)
		}
		return b
	}
	head := []byte("RIFF\x00\x00\x00\x00WEBP")
	b := slices.Concat(head, chunk("ICCP", "odd"), chunk("EXIF", "Exif\x00\x00tiff"), chunk("XMP ", "xmp"))
	if m := webpMeta(b); string(m.ICC) != "odd" || string(m.Exif) != "tiff" || string(m.XMP) != "xmp" {
		t.Errorf("%+v", m)
	}
	long := slices.Concat(head, chunk("EXIF", "tiff"), []byte("XMP \xff\xff\x00\x00xmp"))
	if m := webpMeta(long); string(m.Exif) != "tiff" || m.XMP != nil {
		t.Errorf("a chunk longer than the file: %+v", m)
	}
	if m := webpMeta([]byte("RIFF\x00\x00\x00\x00WAVEEXIF")); m.Exif != nil {
		t.Error("no WebP")
	}
}

func TestOrientationOfOddities(t *testing.T) {
	be := binary.BigEndian
	changed := func(f func(x Exif)) Exif { x := bytes.Clone(exifBlock(6, 1, 1, 0)); f(x); return x }
	const orientation = 8 + 2 // the first entry of IFD0
	for name, x := range map[string]Exif{
		"none":            nil,
		"no TIFF":         Exif("whatever"),
		"IFD0 outside":    changed(func(x Exif) { be.PutUint32(x[4:], 1<<20) }),
		"another type":    changed(func(x Exif) { be.PutUint16(x[orientation+2:], 4) }),
		"no such value":   changed(func(x Exif) { be.PutUint16(x[orientation+8:], 9) }),
		"value 0":         changed(func(x Exif) { be.PutUint16(x[orientation+8:], 0) }),
		"no such entry":   changed(func(x Exif) { be.PutUint16(x[orientation:], 0x0100) }),
		"IFD0 at the end": changed(func(x Exif) { be.PutUint32(x[4:], uint32(len(x)-1)) }),
	} {
		if o := x.Orientation(); o != 1 {
			t.Errorf("%s: %d", name, o)
		}
	}
	if o := exifBlock(6, 1, 1, 0).Orientation(); o != 6 {
		t.Errorf("a good one: %d", o)
	}
	// Little-endian, as most cameras write it.
	if o := Exif("II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00\x08\x00\x00\x00\x00\x00\x00\x00").Orientation(); o != 8 {
		t.Errorf("little-endian: %d", o)
	}
}

// TestUnreadable: everything that opens a picture says so when it can't.
func TestUnreadable(t *testing.T) {
	dir := t.TempDir()
	huge := writeFile(t, dir, "huge.jpg", nil)
	if err := os.Truncate(huge, maxFile+1); err != nil {
		t.Fatal(err)
	}
	heic := []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic broken")
	jpg := encodeJPEG(t, quadrants(), Meta{})
	for name, path := range map[string]string{
		"gone": filepath.Join(dir, "gone"), "larger than the limit": huge, "no picture": writeFile(t, dir, "text", []byte("text")),
		"damaged HEIC": writeFile(t, dir, "x.heic", heic), "damaged head": writeFile(t, dir, "head.jpg", jpg[:12]),
		"HEIC without content": writeFile(t, dir, "y.heic", heic[:24]),
	} {
		if _, err := Inspect(path); err == nil {
			t.Errorf("Inspect, %s", name)
		}
		if _, err := Load(t.Context(), path); err == nil {
			t.Errorf("Load, %s", name)
		}
		if _, err := Thumbnail(t.Context(), path, 100, true); err == nil {
			t.Errorf("Thumbnail, %s", name)
		}
	}
	half := writeFile(t, dir, "half.jpg", jpg[:len(jpg)/2]) // its size can still be read
	if _, err := Load(t.Context(), half); err == nil {
		t.Error("Load, half a file")
	}
	if _, err := Thumbnail(t.Context(), half, 100, true); err == nil {
		t.Error("Thumbnail, half a file")
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for name, b := range map[string][]byte{"a.jpg": jpg, "a.heic": heicSample(t)} {
		path := writeFile(t, dir, name, b)
		if _, err := Load(ctx, path); !errors.Is(err, context.Canceled) {
			t.Errorf("Load of %s, cancelled: %v", name, err)
		}
		if _, err := Thumbnail(ctx, path, 100, false); !errors.Is(err, context.Canceled) {
			t.Errorf("Thumbnail of %s, cancelled: %v", name, err)
		}
	}
	if _, err := decodeConfig("", nil); !errors.Is(err, ErrUnknownFormat) {
		t.Error(err)
	}
	if _, err := decode("", nil); !errors.Is(err, ErrUnknownFormat) {
		t.Error(err)
	}
}

func TestMessage(t *testing.T) {
	for err, want := range map[error]string{
		heif.ErrUnsupported: "HEIC variant not supported (iPhone photos only)",
		heif.ErrInvalid:     "Damaged or invalid HEIC file",
		heif.ErrDecoder:     "HEIC decoder failed (libde265 error)",
		ErrUnknownFormat:    ErrUnknownFormat.Error(),
	} {
		if got := Message(err); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// TestBatchFolderGone: the output folder disappears; the row says so, and nothing is lost.
func TestBatchFolderGone(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "a.jpg", encodeJPEG(t, quadrants(), Meta{}))
	res, err := Run(t.Context(), []Item{{in, filepath.Join(dir, "gone")}}, Options{Tool: Resize, Percent: 50}, nil)
	if err != nil || res[0].Error == "" || res[0].Output != "" || !res[0].Done {
		t.Errorf("%+v %v", res, err)
	}
	if _, err := Run(t.Context(), nil, Options{}, nil); err == nil {
		t.Error("no tool")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := writeNew(ctx, dir, "b.jpg", []byte("x"), &fsutil.Names{}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled while writing: %v", err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("%d files", len(left))
	}
}

func TestSmallPictureNotSmaller(t *testing.T) { // IC-3
	dir := t.TempDir()
	in := writeFile(t, dir, "a.jpg", encode(t, func(b *bytes.Buffer) error { return jpeg.Encode(b, quadrants(), &jpeg.Options{Quality: 5}) }))
	res, err := Run(t.Context(), []Item{{in, dir}}, Options{Tool: Compress, Level: "light"}, nil)
	if err != nil || res[0].Note != "already well optimized" || res[0].After < res[0].Before {
		t.Errorf("%+v %v", res, err)
	}
}
