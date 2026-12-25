package img

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"

	"github.com/phsc84/desksafe/internal/heif"
	ht "github.com/phsc84/desksafe/internal/heif/heiftest"
)

// --- sample builders --------------------------------------------------------

// quadrants is an upright 48×32 picture: red, green / blue, white.
func quadrants() *image.NRGBA {
	im := image.NewNRGBA(image.Rect(0, 0, 48, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 48; x++ {
			c := [4]color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 255, 255}}[(y/16)*2+x/24]
			im.SetNRGBA(x, y, c)
		}
	}
	return im
}

// visual maps a stored pixel to its displayed position for an EXIF
// orientation, from the meaning of row 0 and column 0 in the EXIF spec.
func visual(o, sx, sy, sw, sh int) (int, int) {
	switch o {
	case 2:
		return sw - 1 - sx, sy
	case 3:
		return sw - 1 - sx, sh - 1 - sy
	case 4:
		return sx, sh - 1 - sy
	case 5:
		return sy, sx
	case 6:
		return sh - 1 - sy, sx
	case 7:
		return sh - 1 - sy, sw - 1 - sx
	case 8:
		return sy, sw - 1 - sx
	}
	return sx, sy
}

// stored returns what a camera stores for upright u and orientation o.
func stored(u *image.NRGBA, o int) *image.NRGBA {
	sw, sh := u.Rect.Dx(), u.Rect.Dy()
	if o >= 5 {
		sw, sh = sh, sw
	}
	s := image.NewNRGBA(image.Rect(0, 0, sw, sh))
	for sy := 0; sy < sh; sy++ {
		for sx := 0; sx < sw; sx++ {
			vx, vy := visual(o, sx, sy, sw, sh)
			s.Set(sx, sy, u.At(vx, vy))
		}
	}
	return s
}

// exifBlock is a big-endian TIFF with IFD0 (orientation, Exif and GPS
// pointers, a link to IFD1), an Exif IFD (pixel size, a maker note of
// makerNote bytes) and a GPS IFD (latitude).
func exifBlock(orientation, w, h, makerNote int) Exif {
	be := binary.BigEndian
	var b []byte
	u16 := func(v int) { b = be.AppendUint16(b, uint16(v)) }
	u32 := func(v int) { b = be.AppendUint32(b, uint32(v)) }
	entry := func(tag, typ, count, val int) {
		u16(tag)
		u16(typ)
		u32(count)
		if typ == 3 && count == 1 {
			u16(val)
			u16(0)
		} else {
			u32(val)
		}
	}
	const ifd0 = 8
	const exifIFD = ifd0 + 2 + 3*12 + 4 // 50
	const gpsIFD = exifIFD + 2 + 3*12 + 4
	const ifd1 = gpsIFD + 2 + 1*12 + 4
	const data = ifd1 + 2 + 0*12 + 4 // maker note, then GPS latitude rationals
	b = append(b, "MM\x00\x2a"...)
	u32(ifd0)
	u16(3)
	entry(tagOrientation, 3, 1, orientation)
	entry(tagExifIFD, 4, 1, exifIFD)
	entry(tagGPSIFD, 4, 1, gpsIFD)
	u32(ifd1)
	u16(3)
	entry(tagPixelX, 4, 1, w)
	entry(tagPixelY, 4, 1, h)
	entry(0x927C, 7, makerNote, data) // MakerNote
	u32(0)
	u16(1)
	entry(0x0002, 5, 3, data+makerNote) // GPSLatitude
	u32(0)
	u16(0) // IFD1 (thumbnail), empty here
	u32(0)
	for i := 0; i < makerNote; i++ {
		b = append(b, byte('A'+i%26))
	}
	for _, v := range []int{47, 1, 8, 1, 30, 1} {
		u32(v)
	}
	return b
}

const sampleXMP = `<x:xmpmeta xmlns:x="adobe:ns:meta/"><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">` +
	`<rdf:Description tiff:Orientation="6" exif:GPSLatitude="47,8.5N" exif:DateTimeOriginal="2026-12-01T10:00:00"/>` +
	`</rdf:RDF></x:xmpmeta>`

func writeFile(t *testing.T, dir, name string, b []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func encodeJPEG(t *testing.T, im image.Image, m Meta) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, im, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	out, _ := jpegWithMeta(buf.Bytes(), m)
	return out
}

func encode(t *testing.T, f func(*bytes.Buffer) error) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := f(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func heicSample(t *testing.T) []byte {
	t.Helper()
	tile, err := os.ReadFile("../heif/testdata/tile8.hevc")
	if err != nil {
		t.Fatal(err)
	}
	m := ht.Photo(tile, 2, 2, 1000, 900, ht.Box("irot", []byte{1}))
	m.Items = append(m.Items, &ht.Item{ID: 50, Typ: "Exif", Data: ht.ExifItem(exifBlock(1, 1000, 900, 16))})
	return m.Bytes()
}

// near reports whether two colours are within JPEG tolerance.
func near(a, b color.Color) bool {
	r1, g1, b1, _ := a.RGBA()
	r2, g2, b2, _ := b.RGBA()
	d := func(x, y uint32) bool { return max(x, y)-min(x, y) < 40<<8 }
	return d(r1, r2) && d(g1, g2) && d(b1, b2)
}

// --- tests -----------------------------------------------------------------

func TestDetectAndInspect(t *testing.T) {
	dir := t.TempDir()
	src := quadrants()
	webp, _ := os.ReadFile("testdata/photo.webp")
	cases := map[string][]byte{
		JPEG: encodeJPEG(t, stored(src, 6), Meta{Exif: exifBlock(6, 32, 48, 0)}),
		PNG:  encode(t, func(b *bytes.Buffer) error { return png.Encode(b, src) }),
		GIF:  encode(t, func(b *bytes.Buffer) error { return gif.Encode(b, src, nil) }),
		BMP:  encode(t, func(b *bytes.Buffer) error { return bmp.Encode(b, src) }),
		TIFF: encode(t, func(b *bytes.Buffer) error { return tiff.Encode(b, src, nil) }),
		WebP: webp,
		HEIC: heicSample(t),
	}
	want := map[string][2]int{JPEG: {48, 32}, WebP: {64, 48}, HEIC: {900, 1000}}
	for f, b := range cases {
		if got := Detect(b); got != f {
			t.Errorf("Detect = %q, want %q", got, f)
		}
		info, err := Inspect(writeFile(t, dir, "x-"+f, b))
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		w := want[f]
		if w == [2]int{} {
			w = [2]int{48, 32}
		}
		if info.Format != f || info.Width != w[0] || info.Height != w[1] {
			t.Errorf("%s: Inspect = %+v, want %v", f, info, w)
		}
		p, err := Load(context.Background(), filepath.Join(dir, "x-"+f))
		if err != nil {
			t.Fatalf("%s: Load: %v", f, err)
		}
		if p.Image.Rect.Dx() != w[0] || p.Image.Rect.Dy() != w[1] {
			t.Errorf("%s: Load size %v", f, p.Image.Rect)
		}
	}
	if _, err := Inspect(writeFile(t, dir, "x.txt", []byte("hello"))); !errors.Is(err, ErrUnknownFormat) {
		t.Errorf("text file: %v", err)
	}
}

func TestOrientation(t *testing.T) {
	dir := t.TempDir()
	u := quadrants()
	for o := 1; o <= 8; o++ {
		s := stored(u, o)
		path := writeFile(t, dir, "o.jpg", encodeJPEG(t, s, Meta{Exif: exifBlock(o, s.Rect.Dx(), s.Rect.Dy(), 0)}))
		p, err := Load(context.Background(), path)
		if err != nil {
			t.Fatal(err)
		}
		if p.Image.Rect != u.Rect {
			t.Fatalf("orientation %d: size %v", o, p.Image.Rect)
		}
		for _, pt := range []image.Point{{12, 8}, {36, 8}, {12, 24}, {36, 24}} {
			if !near(p.Image.At(pt.X, pt.Y), u.At(pt.X, pt.Y)) {
				t.Fatalf("orientation %d: pixel %v is %v, want %v", o, pt, p.Image.At(pt.X, pt.Y), u.At(pt.X, pt.Y))
			}
		}
	}
}

func TestMetadataKept(t *testing.T) {
	dir := t.TempDir()
	s := stored(quadrants(), 6)
	path := writeFile(t, dir, "m.jpg", encodeJPEG(t, s, Meta{
		Exif: exifBlock(6, 32, 48, 40), XMP: []byte(sampleXMP), ICC: []byte("fake icc profile"),
	}))
	for _, strip := range []bool{false, true} {
		for _, format := range []string{"jpeg", "png"} {
			p, err := Load(context.Background(), path)
			if err != nil {
				t.Fatal(err)
			}
			out, err := Process(p, Options{Tool: Convert, Format: format, Quality: 90, StripGPS: strip})
			if err != nil {
				t.Fatal(err)
			}
			var m Meta
			if format == "jpeg" {
				m = jpegMeta(out.Data)
			} else {
				m = pngMeta(out.Data)
			}
			if string(m.ICC) != "fake icc profile" {
				t.Errorf("%s: ICC %q", format, m.ICC)
			}
			if m.Exif.Orientation() != 1 {
				t.Errorf("%s: orientation %d", format, m.Exif.Orientation())
			}
			tf, _ := parseTIFF(m.Exif)
			es, next, _ := tf.ifd(tf.ifd0())
			if v, _ := tf.u32(next); v != 0 {
				t.Errorf("%s: IFD1 still linked", format)
			}
			e, _ := find(es, tagExifIFD)
			off, _ := tf.u32(e.at + 8)
			sub, _, _ := tf.ifd(int(off))
			px, _ := find(sub, tagPixelX)
			py, _ := find(sub, tagPixelY)
			if w, _ := tf.u32(px.at + 8); w != 48 {
				t.Errorf("%s: PixelX %d", format, w)
			}
			if h, _ := tf.u32(py.at + 8); h != 32 {
				t.Errorf("%s: PixelY %d", format, h)
			}
			if strip == bytes.Contains(m.Exif, []byte("ABCDEFGHIJKLMNOPQRSTUVWXYZABCDEFGHIJKLMN")) {
				t.Errorf("%s strip=%v: maker note there: %v", format, strip, strip)
			}
			g, _ := find(es, tagGPSIFD)
			goff, _ := tf.u32(g.at + 8)
			gps, _, _ := tf.ifd(int(goff))
			if strip != (len(gps) == 0) {
				t.Errorf("%s strip=%v: %d GPS entries", format, strip, len(gps))
			}
			x := string(m.XMP)
			if !strings.Contains(x, `tiff:Orientation="1"`) || !strings.Contains(x, "DateTimeOriginal") {
				t.Errorf("%s: XMP %s", format, x)
			}
			if strip == strings.Contains(x, "GPSLatitude") {
				t.Errorf("%s strip=%v: XMP %s", format, strip, x)
			}
		}
	}
}

func TestExifTooLarge(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "big.jpg", encodeJPEG(t, quadrants(), Meta{XMP: []byte(sampleXMP)}))
	p, err := Load(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	p.Meta.Exif = exifBlock(1, 48, 32, 70_000) // as from a HEIC with large maker notes
	out, err := Process(p, Options{Tool: Convert, Format: "jpeg", Quality: 90})
	if err != nil {
		t.Fatal(err)
	}
	m := jpegMeta(out.Data)
	if out.Note != "EXIF too large, not kept" || m.Exif != nil || m.XMP == nil {
		t.Fatalf("note %q, exif %d bytes, xmp %d bytes", out.Note, len(m.Exif), len(m.XMP))
	}
}

func TestResizedSize(t *testing.T) {
	for _, c := range []struct{ w, h, pct, ww, wh int }{
		{4032, 3024, 50, 2016, 1512},
		{4032, 3024, 25, 3024, 2268},
		{3, 3, 50, 2, 2},
		{1, 1, 99, 1, 1},
		{1000, 10, 99, 10, 1},
	} {
		if w, h := ResizedSize(c.w, c.h, c.pct); w != c.ww || h != c.wh {
			t.Errorf("ResizedSize(%d, %d, %d) = %d×%d, want %d×%d", c.w, c.h, c.pct, w, h, c.ww, c.wh)
		}
	}
}

func TestTransparency(t *testing.T) {
	dir := t.TempDir()
	im := image.NewNRGBA(image.Rect(0, 0, 20, 20)) // fully transparent
	path := writeFile(t, dir, "t.png", encode(t, func(b *bytes.Buffer) error { return png.Encode(b, im) }))
	p, err := Load(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Process(p, Options{Tool: Convert, Format: "jpeg", Quality: 90})
	if err != nil {
		t.Fatal(err)
	}
	dec, err := jpeg.Decode(bytes.NewReader(out.Data))
	if err != nil {
		t.Fatal(err)
	}
	if !near(dec.At(5, 5), color.White) {
		t.Errorf("not flattened onto white: %v", dec.At(5, 5))
	}
	out, err = Process(p, Options{Tool: Compress, Level: "medium"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Ext != ".png" || out.Note != "PNG kept (transparency)" {
		t.Errorf("compress: %s, %q", out.Ext, out.Note)
	}
	// WebP with alpha resizes to JPEG (RS-4), flattened.
	wp, err := Load(context.Background(), "testdata/alpha.webp")
	if err != nil {
		t.Fatal(err)
	}
	if wp.Opaque {
		t.Error("alpha.webp reported opaque")
	}
	out, err = Process(wp, Options{Tool: Resize, Percent: 50})
	if err != nil {
		t.Fatal(err)
	}
	if out.Ext != ".jpg" || out.Width != 20 || out.Height != 15 {
		t.Errorf("resize webp: %s %d×%d", out.Ext, out.Width, out.Height)
	}
}

func TestTooLarge(t *testing.T) {
	// A PNG header claiming 20000×6000 (120 MP); the guard refuses it
	// before any pixel data is needed.
	var b []byte
	b = append(b, "\x89PNG\r\n\x1a\n"...)
	ihdr := binary.BigEndian.AppendUint32(nil, 20000)
	ihdr = binary.BigEndian.AppendUint32(ihdr, 6000)
	ihdr = append(ihdr, 8, 6, 0, 0, 0)
	b = binary.BigEndian.AppendUint32(b, 13)
	b = append(b, "IHDR"...)
	b = append(b, ihdr...)
	b = binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(append([]byte("IHDR"), ihdr...)))
	path := writeFile(t, t.TempDir(), "huge.png", b)
	_, err := Load(context.Background(), path)
	if err == nil || !strings.Contains(err.Error(), "Too large: 120 MP, limit 100 MP") {
		t.Fatalf("got %v", err)
	}
}

func TestHEIC(t *testing.T) {
	path := writeFile(t, t.TempDir(), "IMG_0001.HEIC", heicSample(t))
	p, err := Load(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if p.Format != HEIC || p.Image.Rect.Dx() != 900 || p.Image.Rect.Dy() != 1000 || !p.Opaque {
		t.Fatalf("format %s, size %v, opaque %v", p.Format, p.Image.Rect, p.Opaque)
	}
	out, err := Process(p, Options{Tool: Convert, Format: "jpeg", Quality: 80})
	if err != nil {
		t.Fatal(err)
	}
	m := jpegMeta(out.Data)
	if m.Exif == nil || m.Exif.Orientation() != 1 {
		t.Fatalf("EXIF not carried over")
	}
}

func TestBatch(t *testing.T) {
	dir := t.TempDir()
	out := t.TempDir()
	good := encodeJPEG(t, quadrants(), Meta{})
	a := writeFile(t, dir, "a.jpg", good)
	bad := writeFile(t, dir, "b.heic", []byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic broken"))
	c := writeFile(t, dir, "c.png", encode(t, func(b *bytes.Buffer) error { return png.Encode(b, quadrants()) }))
	var last Progress
	res, err := Run(context.Background(),
		[]Item{{a, dir}, {bad, dir}, {c, out}},
		Options{Tool: Convert, Format: "jpeg", Quality: 90},
		func(p Progress) { last = p })
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 3 || last.Done != 3 || last.Total != 3 {
		t.Fatalf("%d results, progress %+v", len(res), last)
	}
	// Same name as the original: IM-11 adds " (1)".
	if res[0].Output != "a (1).jpg" || res[0].Error != "" {
		t.Errorf("a: %+v", res[0])
	}
	if res[1].Error == "" || res[1].Output != "" {
		t.Errorf("b should fail: %+v", res[1])
	}
	if res[2].Output != "c.jpg" || filepath.Dir(res[2].Path) != out {
		t.Errorf("c: %+v", res[2])
	}
	if b, _ := os.ReadFile(a); !bytes.Equal(b, good) {
		t.Error("original modified")
	}
	// Second run: the next free name.
	res, _ = Run(context.Background(), []Item{{a, dir}}, Options{Tool: Convert, Format: "jpeg", Quality: 90}, nil)
	if res[0].Output != "a (2).jpg" {
		t.Errorf("second run: %+v", res[0])
	}
	res, _ = Run(context.Background(), []Item{{a, dir}, {a, dir}}, Options{Tool: Resize, Percent: 50}, nil)
	// The same input twice: both get a name; which one is first depends on
	// which worker finishes first.
	names := map[string]bool{res[0].Output: true, res[1].Output: true}
	if !names["a-resized.jpg"] || !names["a-resized (1).jpg"] || res[0].Width != 24 {
		t.Errorf("resize: %+v", res)
	}
	res, _ = Run(context.Background(), []Item{{c, dir}}, Options{Tool: Compress, Level: "strong"}, nil)
	if res[0].Output != "c-compressed.jpg" {
		t.Errorf("compress: %+v", res[0])
	}
	if entries, _ := os.ReadDir(dir); func() bool {
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".tmp") {
				return true
			}
		}
		return false
	}() {
		t.Error("temporary file left behind")
	}
}

func TestBatchCancel(t *testing.T) {
	dir := t.TempDir()
	a := writeFile(t, dir, "a.jpg", encodeJPEG(t, quadrants(), Meta{}))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := Run(ctx, []Item{{a, dir}, {a, dir}}, Options{Tool: Resize, Percent: 10}, nil)
	if !errors.Is(err, context.Canceled) || len(res) != 2 || res[0].Done || res[1].Done {
		t.Fatalf("err %v, %+v", err, res)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("%d files in the folder, want only the original", len(entries))
	}
}

func TestOptionsCheck(t *testing.T) {
	bad := []Options{
		{Tool: "x"},
		{Tool: Convert, Format: "gif"},
		{Tool: Convert, Format: "jpeg", Quality: 50},
		{Tool: Resize, Percent: 0},
		{Tool: Resize, Percent: 100},
		{Tool: Compress, Level: "max"},
	}
	for _, o := range bad {
		if o.Check() == nil {
			t.Errorf("%+v accepted", o)
		}
	}
	if (&Options{Tool: Convert, Format: "png"}).Check() != nil {
		t.Error("PNG without quality refused")
	}
}

func TestPatchXMP(t *testing.T) {
	x := `<rdf:Description><tiff:Orientation>8</tiff:Orientation><exif:GPSLatitude>47,8N</exif:GPSLatitude><exif:GPSAltitude rdf:parseType="Resource"/><a:GPSTime>12
</a:GPSTime><tiff:Make>DJI</tiff:Make></rdf:Description><rdf:Description xmlns:gps="u" drone-dji:GpsLatitude="+47.1" drone-dji:Longitude='9.5' drone-dji:Yaw="3"/>`
	got := string(patchXMP([]byte(x), true))
	if got != `<rdf:Description><tiff:Orientation>1</tiff:Orientation><tiff:Make>DJI</tiff:Make></rdf:Description><rdf:Description xmlns:gps="u" drone-dji:Yaw="3"/>` {
		t.Errorf("got %s", got)
	}
}

// TestPlacesGone: Lightroom writes the address of the location, as attributes, elements or lists (SF-79).
func TestPlacesGone(t *testing.T) {
	x := `<rdf:Description photoshop:City="Thun" photoshop:State='Bern' photoshop:Country="Switzerland" Iptc4xmpCore:CountryCode="CH" photoshop:Credit="me">
<Iptc4xmpCore:Location>Seestrasse</Iptc4xmpCore:Location><photoshop:City>Thun</photoshop:City><Iptc4xmpExt:LocationShown/>
<Iptc4xmpExt:LocationCreated><rdf:Bag><rdf:li rdf:parseType="Resource"><Iptc4xmpExt:City>Thun</Iptc4xmpExt:City>
<Iptc4xmpExt:LocationName><rdf:Alt><rdf:li>Castle</rdf:li></rdf:Alt></Iptc4xmpExt:LocationName></rdf:li></rdf:Bag></Iptc4xmpExt:LocationCreated>
<Iptc4xmpCore:CreatorContactInfo Iptc4xmpCore:CiAdrCity="Bern"/><dc:title>City walk</dc:title></rdf:Description>`
	want := `<rdf:Description photoshop:Credit="me">` + "\n\n\n" + `<Iptc4xmpCore:CreatorContactInfo Iptc4xmpCore:CiAdrCity="Bern"/><dc:title>City walk</dc:title></rdf:Description>`
	if got := string(patchXMP([]byte(x), true)); got != want {
		t.Errorf("got %s", got)
	}
	if got := string(patchXMP([]byte(x), false)); got != x {
		t.Errorf("without the option: %s", got)
	}
}

// TestBatchTrap checks TP-8 at batch level: a trap in the HEIC decoder ends
// as a failed row, and the rest of the batch goes on (IM-12).
func TestBatchTrap(t *testing.T) {
	old := decoder
	decoder = heif.NewDecoder(ht.TrapModule())
	defer func() { decoder = old }()

	dir := t.TempDir()
	h := writeFile(t, dir, "IMG_0001.HEIC", heicSample(t))
	j := writeFile(t, dir, "a.jpg", encodeJPEG(t, quadrants(), Meta{}))
	res, err := Run(context.Background(), []Item{{h, dir}, {j, dir}}, Options{Tool: Convert, Format: "png"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res[0].Error == "" || res[0].Output != "" {
		t.Errorf("HEIC should fail: %+v", res[0])
	}
	if res[1].Error != "" || res[1].Output != "a.png" {
		t.Errorf("JPEG should convert: %+v", res[1])
	}
	if res[0].Error != "HEIC decoder failed (libde265 error)" {
		t.Errorf("row text = %q", res[0].Error)
	}
}

// TestLocationGone: where the location can't be removed from a damaged EXIF block, the block is left out
// (IM-7d).
func TestLocationGone(t *testing.T) {
	be := binary.BigEndian
	latitude := []byte{0, 0, 0, 47, 0, 0, 0, 1, 0, 0, 0, 8, 0, 0, 0, 1, 0, 0, 0, 30, 0, 0, 0, 1}
	good := exifBlock(6, 32, 48, 40)
	const gpsPointer, gpsIFD = 8 + 2 + 2*12, 50 + 2 + 3*12 + 4
	if be.Uint32(good[gpsPointer+8:]) != gpsIFD || !bytes.HasSuffix(good, latitude) {
		t.Fatal("exifBlock has changed")
	}
	changed := func(f func(x Exif)) Exif { x := bytes.Clone(good); f(x); return x }
	for name, x := range map[string]Exif{
		"unknown byte order":  changed(func(x Exif) { x[0] = 'X' }),
		"IFD0 outside":        changed(func(x Exif) { be.PutUint32(x[4:], 1<<20) }),
		"GPS IFD outside":     changed(func(x Exif) { be.PutUint32(x[gpsPointer+8:], 1<<20) }),
		"too many entries":    changed(func(x Exif) { be.PutUint16(x[gpsIFD:], 60000) }),
		"unknown type":        changed(func(x Exif) { be.PutUint16(x[gpsIFD+2+2:], 99) }),
		"value outside":       changed(func(x Exif) { be.PutUint32(x[gpsIFD+2+8:], uint32(len(x)-8)) }),
		"no end of the block": changed(func(x Exif) { be.PutUint32(x[4:], uint32(len(x)-6)) }),
	} {
		p := &Picture{Image: quadrants(), Format: JPEG, Opaque: true, Meta: Meta{Exif: x}}
		for _, strip := range []bool{false, true} {
			out, err := Process(p, Options{Tool: Convert, Format: "png", StripGPS: strip})
			if err != nil {
				t.Fatal(err)
			}
			if has := bytes.Contains(out.Data, latitude); has == strip || strip != (out.Note != "") {
				t.Errorf("%s, strip=%v: location there: %v, note %q", name, strip, has, out.Note)
			}
		}
	}
	if x, ok := good.Patch(1, 1, true); !ok || bytes.Contains(x, latitude) {
		t.Error("a good block", ok)
	}
}
