package audiotag

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"testing"

	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
)

// Tests of the tags other than ID3v2: Vorbis comments and FLAC's blocks, APE, Lyrics3, ID3v1.

func readErr(b []byte) error {
	_, err := Read(bytes.NewReader(b), int64(len(b)))
	return err
}

func TestVorbisOddities(t *testing.T) {
	f := mustRead(t, at.FLAC(at.FLACAudio(50), at.Block{Type: BlockVorbis, Data: at.Vorbis("v", "TITLE=T", "no name", "=empty", "ARTIST=\xff\xfe")}))
	if got := fieldsString(tagOf(f, Vorbis).Meta); got != "TITLE=T; ARTIST=\xff\xfe" {
		t.Errorf("fields %q", got)
	}
	if w := strings.Join(f.Warnings, "|"); len(f.Warnings) != 2 || !strings.Contains(w, "without a name") || !strings.Contains(w, "invalid UTF-8 in Vorbis comment ARTIST") {
		t.Errorf("warnings %q", f.Warnings)
	}
}

func TestDamagedFLAC(t *testing.T) {
	u32 := func(n uint32) []byte { return binary.LittleEndian.AppendUint32(nil, n) }
	pic := at.FLACPicture(3, "image/jpeg", "front", at.JPEG)
	for name, b := range map[string]at.Block{
		"empty comment":            {Type: BlockVorbis},
		"vendor longer":            {Type: BlockVorbis, Data: cat(u32(9), []byte("v"))},
		"no count":                 {Type: BlockVorbis, Data: cat(u32(1), []byte("v"), []byte{1, 0})},
		"count too high":           {Type: BlockVorbis, Data: cat(u32(1), []byte("v"), u32(3), u32(0))},
		"entry longer":             {Type: BlockVorbis, Data: cat(u32(1), []byte("v"), u32(1), u32(9), []byte("A=b"))},
		"picture ends":             {Type: BlockPicture, Data: pic[:len(pic)-1]},
		"picture has a type":       {Type: BlockPicture, Data: pic[:4]},
		"picture has no such type": {Type: BlockPicture, Data: at.FLACPicture(256, "image/jpeg", "", at.JPEG)},
	} {
		if err := readErr(at.FLAC(at.FLACAudio(50), b)); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v", name, err)
		}
	}
	whole := at.FLAC(nil, at.Block{Type: BlockPadding, Data: make([]byte, 4)})
	whole[4+4+34] &^= 0x80 // the padding isn't the last block
	if err := readErr(whole); !errors.Is(err, ErrDamaged) {
		t.Errorf("no last block: %v", err)
	}
}

func TestFLACWriting(t *testing.T) {
	src := at.FLAC(at.FLACAudio(50), at.Block{Type: BlockPicture, Data: at.FLACPicture(3, "image/jpeg", "", at.JPEG)}, at.Block{Type: BlockSeekTable, Data: make([]byte, 18)})
	f := mustRead(t, src)
	if f.InOrder() {
		t.Error("a picture before the seek table counts as in order")
	}
	out := write(t, src, f, Plan{Meta: &Metadata{Fields: []Field{{"MY=FIELD\n", []string{"1"}}}}, Padding: PadNone})
	g := mustRead(t, out)
	if got := fieldsString(tagOf(g, Vorbis).Meta); got != "MY_FIELD_=1" || !g.InOrder() {
		t.Errorf("%s, in order %v", got, g.InOrder())
	}
	big := &Metadata{Pictures: []Picture{{MIME: "image/png", Data: make([]byte, maxBlock)}}}
	if err := Write(&bytes.Buffer{}, bytes.NewReader(src), f, Plan{Meta: big}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a picture of 16 MB: %v", err)
	}
	// Without content no comment block is written, and that is what the check expects.
	none := Plan{Meta: &Metadata{}, Padding: PadNone}
	out = write(t, src, f, none)
	if err := Verify(bytes.NewReader(out), int64(len(out)), FLAC, hash(t, src, f), none); err != nil || len(mustRead(t, out).Tags) != 0 {
		t.Errorf("without tags: %v", err)
	}
}

// ape changes an APE tag (header, items, footer): its version, or the size in both.
func ape(version, size uint32, items ...string) []byte {
	b := at.APE(items...)
	for _, at := range []int{0, len(b) - 32} {
		binary.LittleEndian.PutUint32(b[at+8:], version)
		if size > 0 {
			binary.LittleEndian.PutUint32(b[at+12:], size)
		}
	}
	return b
}

func TestAPEOddities(t *testing.T) {
	audio := at.MP3Audio(3)
	// Version 1 has no header and Windows-1252 texts.
	v1 := ape(1000, 0, "Title=Gr\xfc\xdfe", "Disc=1/2", "My key=x")[32:]
	f := mustRead(t, cat(audio, v1))
	if got, want := fieldsString(tagOf(f, APE).Meta), "TITLE=Grüße; "+FieldDisc+"=1; "+FieldTotalDiscs+"=2; My key=x"; got != want || f.AudioEnd != int64(len(audio)) {
		t.Errorf("v1:\n got %s\nwant %s (audio to %d)", got, want, f.AudioEnd)
	}
	for name, tag := range map[string][]byte{
		"longer than the file": ape(2000, 9000, "Title=x"),
		"too small":            ape(2000, 31, "Title=x"),
		"too large":            ape(2000, maxAPE+1, "Title=x"),
		"half an item":         ape(2000, 32+8, "Title=x"),
		"longer item":          ape(2000, 32+15, "Title=xxxxxxxxxxxx"),
	} {
		if err := readErr(cat(audio, tag)); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Another version or a header where the footer should be: no tag that is known.
	if _, err := readAPEEndingAt(&reader{r: bytes.NewReader(at.APE("A=b")), size: 32}, 0, 32); err != nil {
		t.Errorf("a header alone: %v", err)
	}
	if f := mustRead(t, cat(audio, ape(3000, 0, "Title=x"))); f.Has(APE) {
		t.Error("version 3 was read")
	}
}

// TestAPERoundTrip has what sample() lacks: a back cover, PNG, discs, items of other programs.
func TestAPERoundTrip(t *testing.T) {
	audio := at.MP3Audio(3)
	m := &Metadata{
		Fields:   []Field{{FieldDisc, []string{"1"}}, {FieldTotalDiscs, []string{"2"}}, {"My key", []string{"a", "b"}}},
		Pictures: []Picture{{Type: PictureBack, MIME: "image/png", Data: []byte("\x89PNG\r\n\x1a\n...")}},
		Items:    []APEItem{{"Link", 2 << 1, []byte("https://example.com")}, {"Data", apeBinary, []byte{1, 2}}, {"Cover Art (Front)", apeBinary, []byte("no name")}},
	}
	p := Plan{Meta: m, ID3v2Version: 4, APE: true, Padding: PadNone}
	src := cat(audio)
	f := mustRead(t, src)
	out := write(t, src, f, p)
	g := mustRead(t, out)
	if got := tagOf(g, APE).Meta; !Equal(got, m) {
		t.Errorf("%s %+v %+v", fieldsString(got), got.Pictures, got.Items)
	}
	if err := Verify(bytes.NewReader(out), int64(len(out)), MP3, hash(t, src, f), p); err != nil {
		t.Error(err)
	}
	if frontCover([]Picture{{Type: PictureBack}, {Type: PictureFront}}).Type != PictureFront || frontCover(nil) != nil {
		t.Error("frontCover")
	}
}

func TestLyrics3(t *testing.T) {
	audio := at.MP3Audio(10)
	v1 := []byte("LYRICSBEGINla la laLYRICSEND")
	v2 := at.Lyrics3v2()
	for name, c := range map[string]struct {
		tail    []byte
		version int
	}{"version 1": {v1, 1}, "version 2": {v2, 2}} {
		f := mustRead(t, cat(audio, c.tail))
		if l := tagOf(f, Lyrics3); l == nil || l.Version != c.version || f.AudioEnd != int64(len(audio)) {
			t.Errorf("%s: %+v, audio to %d", name, l, f.AudioEnd)
		}
	}
	for name, tail := range map[string][]byte{
		"no beginning":    []byte("la la la la la la LYRICSEND"),
		"wrong size":      cat([]byte("xx"), v2[:len(v2)-15], []byte("000009LYRICS200")),
		"before the file": []byte("la la la 999999LYRICS200"),
	} {
		if f := mustRead(t, cat(audio, tail)); f.Has(Lyrics3) {
			t.Errorf("%s: found", name)
		}
	}
}

func TestDuplicateTags(t *testing.T) {
	audio := at.MP3Audio(3)
	id3 := func(s string) []byte { return at.ID3Tag(3, 0, 0, at.ID3Frame(3, "TIT2", 0, at.Text(0, s))) }
	v1 := at.ID3v1("t", "", "", "", "", 0, 255)
	f := mustRead(t, cat(id3("first"), id3("second"), audio, v1, v1))
	if w := strings.Join(f.Warnings, "|"); !strings.Contains(w, "2 ID3v2 tags") || !strings.Contains(w, "2 ID3v1 tags") {
		t.Errorf("warnings %q", f.Warnings)
	}
	if m, _ := f.Merged(); m.First(FieldTitle) != "first" {
		t.Errorf("title %q", m.First(FieldTitle))
	}
}

func TestMetadata(t *testing.T) {
	m := sample()
	m.Frames, m.Items = []Frame{{ID: "PRIV", Data: []byte{1}}}, []APEItem{{"Data", apeBinary, []byte{1}}}
	c := m.Clone()
	if !Equal(c, m) {
		t.Fatal("the copy differs")
	}
	c.Fields[0].Values[0], c.Pictures[0].Data[0], c.Frames[0].Data[0], c.Items[0].Value[0] = "x", 9, 9, 9
	if m.First(FieldTitle) == "x" || m.Pictures[0].Data[0] == 9 || m.Frames[0].Data[0] == 9 || m.Items[0].Value[0] == 9 {
		t.Error("the copy shares data")
	}
	c = m.Clone()
	n := len(c.Fields)
	if c.Delete("title"); c.Get(FieldTitle) != nil || len(c.Fields) != n-1 || c.First(FieldArtist) != "The Beatles" {
		t.Errorf("after Delete: %s", fieldsString(c))
	}
	c.Delete("not there")
	c.add("nothing")
	if len(c.Fields) != n-1 {
		t.Errorf("fields without values: %s", fieldsString(c))
	}
	if names := []string{MP3.String(), FLAC.String(), Format(9).String(), Kind(9).String(), Lyrics3.String()}; !slices.Equal(names, []string{"MP3", "FLAC", "unknown", "unknown", "Lyrics3"}) {
		t.Errorf("names %v", names)
	}
}

func TestReaderLimits(t *testing.T) {
	rd := &reader{r: bytes.NewReader(make([]byte, 10)), size: 10}
	for _, c := range [][2]int64{{-1, 1}, {0, -1}, {11, 0}, {5, 6}} {
		if _, err := rd.read(c[0], c[1]); !errors.Is(err, ErrDamaged) {
			t.Errorf("%v: %v", c, err)
		}
	}
	if b, err := rd.read(5, 5); err != nil || len(b) != 5 {
		t.Errorf("up to the end: %v %v", b, err)
	}
	rd.used = maxMeta
	if _, err := rd.read(0, 1); !errors.Is(err, ErrTooLarge) {
		t.Errorf("above the limit: %v", err)
	}
	if rd.peek(-1, 1) != nil || rd.peek(10, 1) != nil {
		t.Error("peek outside the file")
	}
}

func TestTexts(t *testing.T) {
	utf16BE := cat([]byte{encUTF16BE}, []byte("\x00A\x00\x00\x00B\x00\x00"))
	if got := decodeTextList(utf16BE[1:], encUTF16BE); !slices.Equal(got, []string{"A", "B"}) {
		t.Errorf("UTF-16BE %q", got)
	}
	if got := decodeText([]byte("\xFE\xFF\x00A"), encUTF16); got != "A" { // the BOM decides
		t.Errorf("BOM %q", got)
	}
	if got := decodeText([]byte("\x80 caf\xe9"), encLatin1); got != "€ café" {
		t.Errorf("Windows-1252 %q", got)
	}
	for s, want := range map[string]byte{"café": encLatin1, "€": encUTF16, "\u0085": encUTF16, "\xff": encUTF16} {
		if got := pickEncoding(3, s); got != want {
			t.Errorf("%q in encoding %d", s, got)
		}
	}
	if got := genreName("(CR)"); got != "Cover" {
		t.Errorf("(CR): %s", got)
	}
	if genreIndex("rock") != 17 || genreIndex("no genre") != 255 {
		t.Error("genreIndex")
	}
	if isDigits("") || isDigits("1a") || !isDigits("01") {
		t.Error("isDigits")
	}
}

// TestFrameLen has the examples of every version and layer with their sizes from the standard's formulas.
func TestFrameLen(t *testing.T) {
	for name, c := range map[string]struct {
		h    [4]byte
		want int
	}{
		"MPEG-1 III, 128k 44.1":         {[4]byte{0xFF, 0xFB, 0x90, 0}, 417},
		"MPEG-1 III, 128k 44.1, padded": {[4]byte{0xFF, 0xFB, 0x92, 0}, 418},
		"MPEG-1 II, 192k 48":            {[4]byte{0xFF, 0xFD, 0xA4, 0}, 576},
		"MPEG-1 I, 32k 44.1":            {[4]byte{0xFF, 0xFF, 0x10, 0}, 32},
		"MPEG-2 III, 64k 22.05":         {[4]byte{0xFF, 0xF3, 0x80, 0}, 208},
		"MPEG-2.5 III, 8k 8":            {[4]byte{0xFF, 0xE3, 0x18, 0}, 72},
		"reserved version":              {[4]byte{0xFF, 0xEB, 0x90, 0}, 0},
		"reserved layer":                {[4]byte{0xFF, 0xF9, 0x90, 0}, 0},
		"free format":                   {[4]byte{0xFF, 0xFB, 0x00, 0}, 0},
		"bad bit rate":                  {[4]byte{0xFF, 0xFB, 0xF0, 0}, 0},
		"bad sample rate":               {[4]byte{0xFF, 0xFB, 0x9C, 0}, 0},
		"no sync":                       {[4]byte{0xFF, 0x1B, 0x90, 0}, 0},
	} {
		if got := frameLen(c.h[:]); got != c.want {
			t.Errorf("%s: %d, not %d", name, got, c.want)
		}
	}
	one := at.MP3Audio(1) // its end is the end of the file
	if f := mustRead(t, one); f.Format != MP3 {
		t.Error("a single frame")
	}
	if err := readErr(cat(one, []byte("no frame"))); !errors.Is(err, ErrNotAudio) {
		t.Errorf("a frame followed by something else: %v", err)
	}
}
