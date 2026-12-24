package audiotag

import (
	"bytes"
	"compress/zlib"
	"errors"
	"slices"
	"strings"
	"testing"

	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
)

func deflate(b []byte) []byte {
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	zw.Write(b)
	zw.Close()
	return z.Bytes()
}

// metaOf reads the ID3v2 tag in front of some audio.
func metaOf(t *testing.T, tag []byte) *Metadata {
	t.Helper()
	return tagOf(mustRead(t, cat(tag, at.MP3Audio(3))), ID3v2).Meta
}

func TestExtendedHeader(t *testing.T) {
	title := func(ver int) []byte { return at.ID3Frame(ver, "TIT2", 0, at.Text(0, "Title")) }
	// The size leaves itself out in v2.3 and counts itself in v2.4.
	v3 := cat([]byte{0, 0, 0, 6}, make([]byte, 6))
	v4 := []byte{0, 0, 0, 6, 1, 0}
	for name, tag := range map[string][]byte{
		"v2.3": at.ID3Tag(3, 0x40, 0, v3, title(3)),
		"v2.4": at.ID3Tag(4, 0x40, 0, v4, title(4)),
	} {
		if m := metaOf(t, tag); fieldsString(m) != "TITLE=Title" {
			t.Errorf("%s: %s", name, fieldsString(m))
		}
	}
	src := cat(at.ID3Tag(3, 0x40, 0, []byte{0, 0, 9, 0}, title(3)), at.MP3Audio(3))
	if _, err := Read(bytes.NewReader(src), int64(len(src))); !errors.Is(err, ErrDamaged) {
		t.Errorf("longer than its tag: %v", err)
	}
}

func TestOtherVersions(t *testing.T) {
	src := cat(at.ID3Tag(5, 0, 0, at.ID3Frame(4, "TIT2", 0, at.Text(0, "T"))), at.MP3Audio(3))
	if _, err := Read(bytes.NewReader(src), int64(len(src))); !errors.Is(err, ErrDamaged) {
		t.Errorf("v2.5: %v", err)
	}
	// Compression as a whole was never defined for v2.2: a tag without content.
	src = cat(at.ID3Tag(2, 0x40, 0, []byte("whatever it is")), at.MP3Audio(3))
	f := mustRead(t, src)
	if tag := tagOf(f, ID3v2); len(tag.Meta.Fields) != 0 || tag.Padding != 14 || f.AudioStart != 24 {
		t.Errorf("compressed v2.2: %+v, audio at %d", tag, f.AudioStart)
	}
}

func TestFooter(t *testing.T) {
	tag := at.ID3Tag(4, 0x10, 0, at.ID3Frame(4, "TIT2", 0, at.Text(3, "At the end")))
	tag = cat(tag, []byte("3DI"), tag[3:10])
	audio := at.MP3Audio(3)

	f := mustRead(t, cat(audio, tag))
	if got := tagOf(f, ID3v2); got == nil || got.Meta.First(FieldTitle) != "At the end" || got.Size != int64(len(tag)) {
		t.Fatalf("at the end: %+v", got)
	}
	if f.AudioStart != 0 || f.AudioEnd != int64(len(audio)) {
		t.Errorf("audio %d..%d", f.AudioStart, f.AudioEnd)
	}
	if f = mustRead(t, cat(tag, audio)); f.AudioStart != int64(len(tag)) { // the footer isn't audio
		t.Errorf("in front: the audio starts at %d, not %d", f.AudioStart, len(tag))
	}

	noHeader := slices.Clone(tag)
	noHeader[0] = 'X'
	older := slices.Clone(tag)
	older[3] = 9
	for name, src := range map[string][]byte{
		"longer than the file": cat(audio[:417], []byte("3DI\x04\x00\x10\x00\x7F\x7F\x7F")),
		"no header":            cat(audio, noHeader),
		"unknown version":      cat(audio, older),
	} {
		if _, err := Read(bytes.NewReader(src), int64(len(src))); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestFrameFlags(t *testing.T) {
	title := at.Text(0, "Title")
	for name, c := range map[string]struct {
		ver   int
		flags uint16
		data  []byte
	}{
		"v2.3 compressed":             {3, 0x80, cat([]byte{0, 0, 0, 6}, deflate(title))},
		"v2.3 group":                  {3, 0x20, cat([]byte{7}, title)},
		"v2.3 compressed and grouped": {3, 0xA0, cat([]byte{0, 0, 0, 6, 7}, deflate(title))},
		"v2.4 group":                  {4, 0x40, cat([]byte{7}, title)},
		"v2.4 length":                 {4, 0x01, cat([]byte{0, 0, 0, 6}, title)},
		"v2.4 compressed":             {4, 0x09, cat([]byte{0, 0, 0, 6}, deflate(title))},
	} {
		if m := metaOf(t, at.ID3Tag(c.ver, 0, 0, at.ID3Frame(c.ver, "TIT2", c.flags, c.data))); fieldsString(m) != "TITLE=Title" {
			t.Errorf("%s: %s", name, fieldsString(m))
		}
	}
	// Unsynchronisation of one frame in v2.4; the same bytes mean something else without the flag.
	raw := at.Text(1, "ÿ")
	if m := metaOf(t, at.ID3Tag(4, 0, 0, at.ID3Frame(4, "TIT2", 0x02, at.Unsync(raw)))); m.First(FieldTitle) != "ÿ" {
		t.Errorf("unsync: %q", m.First(FieldTitle))
	}

	for name, fr := range map[string][]byte{
		"v2.3 too short":        at.ID3Frame(3, "TIT2", 0x80, []byte{0, 0}),
		"v2.3 not compressed":   at.ID3Frame(3, "TIT2", 0x80, cat([]byte{0, 0, 0, 6}, title)),
		"v2.3 compression ends": at.ID3Frame(3, "TIT2", 0x80, cat([]byte{0, 0, 0, 6}, deflate(title)[:8])),
	} {
		src := cat(at.ID3Tag(3, 0, 0, fr), at.MP3Audio(3))
		if _, err := Read(bytes.NewReader(src), int64(len(src))); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v", name, err)
		}
	}
	src := cat(at.ID3Tag(4, 0, 0, at.ID3Frame(4, "TIT2", 0x01, []byte{0, 0})), at.MP3Audio(3))
	if _, err := Read(bytes.NewReader(src), int64(len(src))); !errors.Is(err, ErrDamaged) {
		t.Errorf("v2.4 too short: %v", err)
	}
}

// TestEncryptedFrames: they can't be read, so they are carried over as they are, or left out in
// another version, where their flags mean something else.
func TestEncryptedFrames(t *testing.T) {
	for _, c := range []struct {
		ver   int
		flags uint16
	}{{3, 0x40}, {4, 0x04}} {
		tag := at.ID3Tag(c.ver, 0, 0, at.ID3Frame(c.ver, "TIT2", c.flags, []byte("\x05secret")), at.ID3Frame(c.ver, "TALB", 0, at.Text(0, "A")))
		src := cat(tag, at.MP3Audio(3))
		f := mustRead(t, src)
		m, _ := f.Merged()
		if len(m.Frames) != 1 || !m.Frames[0].Encrypted || string(m.Frames[0].Data) != "\x05secret" || m.First(FieldTitle) != "" {
			t.Fatalf("v2.%d: %s %+v", c.ver, fieldsString(m), m.Frames)
		}
		if out := write(t, src, f, Plan{Meta: m, ID3v2Version: c.ver, Padding: PadNone}); !bytes.Equal(out, src) {
			t.Errorf("v2.%d: changed by a rewrite", c.ver)
		}
		g := mustRead(t, write(t, src, f, Plan{Meta: m, ID3v2Version: 7 - c.ver, Padding: PadNone}))
		if gm := tagOf(g, ID3v2).Meta; len(gm.Frames) != 0 || gm.First(FieldAlbum) != "A" {
			t.Errorf("v2.%d converted: %s %+v", c.ver, fieldsString(gm), gm.Frames)
		}
	}
}

// TestV24AmbiguousSizes: a size whose bytes are all below 0x80 can be read both ways; what follows decides.
func TestV24AmbiguousSizes(t *testing.T) {
	long := strings.Repeat("x", 0x110-1) // with the encoding byte 0x110: read as syncsafe it is 0x90
	body := at.Text(3, long)
	plain := cat([]byte("TIT2\x00\x00\x01\x10\x00\x00"), body)
	artist := at.ID3Frame(4, "TPE1", 0, at.Text(3, "Artist"))
	for name, tag := range map[string][]byte{
		"plain, then a frame":      at.ID3Tag(4, 0, 0, plain, artist),
		"syncsafe, then a frame":   at.ID3Tag(4, 0, 0, at.ID3Frame(4, "TIT2", 0, body), artist),
		"syncsafe, then padding":   at.ID3Tag(4, 0, 400, artist, at.ID3Frame(4, "TIT2", 0, body)),
		"syncsafe, end of the tag": at.ID3Tag(4, 0, 0, artist, at.ID3Frame(4, "TIT2", 0, body)),
	} {
		if m := metaOf(t, tag); m.First(FieldTitle) != long || m.First(FieldArtist) != "Artist" {
			t.Errorf("%s: %s", name, fieldsString(m))
		}
	}
}

func TestDamagedFrame(t *testing.T) {
	f := mustRead(t, cat(at.ID3Tag(3, 0, 0, at.ID3Frame(3, "TIT2", 0, at.Text(0, "Title")), []byte("tit2 is no name of a frame")), at.MP3Audio(3)))
	if got := fieldsString(tagOf(f, ID3v2).Meta); got != "TITLE=Title" {
		t.Errorf("fields %s", got)
	}
	if len(f.Warnings) != 1 || !strings.Contains(f.Warnings[0], "the rest was ignored") {
		t.Errorf("warnings %q", f.Warnings)
	}
}

// TestOddFrames: what can't be read as a field stays in the file.
func TestOddFrames(t *testing.T) {
	kept := map[string][]byte{
		"TIT2": {},                                   // empty
		"TXXX": at.TXXX(0, "", "value without name"), // no field name
		"TXYZ": at.Text(0, "unknown"),
		"COMM": {0, 'e'},
		"USLT": at.COMM(0, "eng", "described", "text"),
		"APIC": []byte("\x00image/jpeg"),
	}
	for id, body := range kept {
		tag := at.ID3Tag(3, 0, 0, at.ID3Frame(3, id, 0, body))
		m := metaOf(t, tag)
		if len(m.Fields) != 0 || len(m.Pictures) != 0 || len(m.Frames) != 1 || m.Frames[0].ID != id || !bytes.Equal(m.Frames[0].Data, body) {
			t.Errorf("%s: %s %+v", id, fieldsString(m), m.Frames)
		}
	}
	// Empty values are fields for Clean up tags to remove (CL-1).
	m := metaOf(t, at.ID3Tag(3, 0, 0, at.ID3Frame(3, "TIT2", 0, []byte{0}), at.ID3Frame(3, "TXXX", 0, at.TXXX(0, "MOOD"))))
	if len(m.Fields) != 2 || !slices.Equal(m.Get(FieldTitle), []string{""}) || !slices.Equal(m.Get("MOOD"), []string{""}) {
		t.Errorf("empty values: %+v", m.Fields)
	}
}

func TestTextFrames(t *testing.T) {
	m := metaOf(t, at.ID3Tag(3, 0, 0,
		at.ID3Frame(3, "TPOS", 0, at.Text(0, "1/2")),
		at.ID3Frame(3, "TDAT", 0, at.Text(0, "3112")), // before the year
		at.ID3Frame(3, "TYER", 0, at.Text(0, "1999")),
		at.ID3Frame(3, "TORY", 0, at.Text(0, "1970")),
		at.ID3Frame(3, "USLT", 0, at.COMM(1, "eng", "", "La – la")),
	))
	if got, want := fieldsString(m), FieldDisc+"=1; "+FieldTotalDiscs+"=2; DATE=1999-12-31; "+FieldOrigDate+"=1970; "+FieldLyrics+"=La – la"; got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
	if got := dateWithDay("1999", "0000"); got != "1999" {
		t.Errorf("no day: %s", got)
	}
}

func TestDecodePicture(t *testing.T) {
	png := "\x89PNG\r\n\x1a\n"
	for name, c := range map[string]struct {
		ver  int
		data string
		mime string // "": can't be read
	}{
		"JPG":              {2, "\x00JPG\x03\x00data", "image/jpeg"},
		"GIF":              {2, "\x00GIF\x03\x00data", "image/gif"},
		"v2.2 too short":   {2, "\x00JPG", ""},
		"no type":          {3, "\x00image/png\x00", ""},
		"text without end": {3, "\x00image/png\x00\x03text", ""},
		"image/jpg":        {3, "\x00image/jpg\x00\x03\x00" + png, "image/png"},
		"no MIME type":     {3, "\x00\x00\x03\x00\xFF\xD8\xFF\xE0", "image/jpeg"},
		"neither":          {3, "\x00\x00\x03\x00data", ""},
	} {
		p, ok := decodePicture([]byte(c.data), c.ver)
		if p.MIME != c.mime && ok || ok && p.Type != PictureFront || ok != (c.mime != "" || name == "neither") {
			t.Errorf("%s: %q %v", name, p.MIME, ok)
		}
	}
}

// TestFieldsOfVersions writes the fields that differ between v2.3 and v2.4 and reads them again.
func TestFieldsOfVersions(t *testing.T) {
	audio := at.MP3Audio(3)
	f := mustRead(t, audio)
	for name, c := range map[string]struct {
		field, value string
		v3, v4       string
	}{
		"day":               {FieldDate, "1999-12-31", "1999-12-31", "1999-12-31"},
		"month":             {FieldDate, "1999-12", "1999", "1999-12"},
		"no date":           {FieldDate, "summer", "summer", "summer"},
		"original day":      {FieldOrigDate, "1970-01-02", "1970", "1970-01-02"},
		"original, no date": {FieldOrigDate, "long ago", "long ago", "long ago"},
		"lyrics":            {FieldLyrics, "Ωmega\nand more", "Ωmega\nand more", "Ωmega\nand more"},
		"disc":              {FieldDisc, "2", "2", "2"},
	} {
		for ver, want := range map[int]string{3: c.v3, 4: c.v4} {
			g := mustRead(t, write(t, audio, f, Plan{Meta: &Metadata{Fields: []Field{{c.field, []string{c.value}}}}, ID3v2Version: ver}))
			if m := tagOf(g, ID3v2).Meta; len(m.Fields) != 1 || m.First(c.field) != want {
				t.Errorf("%s, v2.%d: %s", name, ver, fieldsString(m))
			}
		}
	}
	// Two fields of one name, as in a Vorbis comment that was put together by hand: the first counts.
	m := &Metadata{Fields: []Field{{"EMPTY", nil}, {FieldComment, []string{"a"}}, {"Comment", []string{"b"}}, {"My field", []string{"c"}}, {"MY FIELD", []string{"d"}},
		{FieldTotalDiscs, []string{"2"}}, {FieldDisc, []string{"1"}}}}
	g := mustRead(t, write(t, audio, f, Plan{Meta: m, ID3v2Version: 4}))
	if got, want := fieldsString(tagOf(g, ID3v2).Meta), "COMMENT=a; My field=c; "+FieldDisc+"=1; "+FieldTotalDiscs+"=2"; got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
}

func TestPictureWithoutType(t *testing.T) {
	m := &Metadata{Pictures: []Picture{{Type: PictureFront, Data: []byte("\x89PNG\r\n\x1a\n...")}}}
	b, err := encodeID3v2(m, 3, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := metaOf(t, b).Pictures; len(got) != 1 || got[0].MIME != "image/png" {
		t.Errorf("%+v", got)
	}
	if _, err := encodeID3v2(m, 3, nil, maxID3v2); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a tag above the limit: %v", err)
	}
}
