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

func cat(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

func mustRead(t *testing.T, b []byte) *File {
	t.Helper()
	f, err := Read(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return f
}

func write(t *testing.T, src []byte, f *File, p Plan) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := Write(&out, bytes.NewReader(src), f, p); err != nil {
		t.Fatalf("Write: %v", err)
	}
	return out.Bytes()
}

func hash(t *testing.T, b []byte, f *File) [32]byte {
	t.Helper()
	h, err := AudioHash(bytes.NewReader(b), f)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func tagOf(f *File, k Kind) *Tag {
	for _, t := range f.Tags {
		if t.Kind == k {
			return t
		}
	}
	return nil
}

func fieldsString(m *Metadata) string {
	var s []string
	for _, f := range m.Fields {
		s = append(s, f.Name+"="+strings.Join(f.Values, "|"))
	}
	return strings.Join(s, "; ")
}

// sample is metadata that every tag type can carry exactly.
func sample() *Metadata {
	return &Metadata{
		Fields: []Field{
			{FieldTitle, []string{"Grüße – Ωmega"}},
			{FieldArtist, []string{"The Beatles"}},
			{FieldAlbum, []string{"Help!"}},
			{FieldTrack, []string{"3"}},
			{FieldTotalTracks, []string{"14"}},
			{FieldDate, []string{"1965-08-06"}},
			{FieldGenre, []string{"Rock"}},
			{FieldComment, []string{"a comment"}},
			{"REPLAYGAIN_TRACK_GAIN", []string{"-7.23 dB"}},
		},
		Pictures: []Picture{{Type: PictureFront, MIME: "image/jpeg", Description: "", Data: at.JPEG}},
	}
}

func TestMP3RoundTrip(t *testing.T) {
	audio := at.MP3Audio(20)
	f := mustRead(t, audio)
	if f.Format != MP3 || len(f.Tags) != 0 || f.AudioStart != 0 || f.AudioEnd != int64(len(audio)) {
		t.Fatalf("plain MP3: %+v", f)
	}
	for _, ver := range []int{3, 4} {
		m := sample()
		out := write(t, audio, f, Plan{Meta: m, ID3v2Version: ver, APE: true, ID3v1: true})
		g := mustRead(t, out)
		if got := g.Labels(); !slices.Equal(got, []string{"ID3v2." + string(rune('0'+ver)), "APE", "ID3v1"}) {
			t.Fatalf("v2.%d: labels %v", ver, got)
		}
		for _, k := range []Kind{ID3v2, APE} {
			if got := tagOf(g, k).Meta; !Equal(got, m) {
				t.Errorf("v2.%d %s round trip:\n got %s\nwant %s", ver, k, fieldsString(got), fieldsString(m))
			}
		}
		v1 := tagOf(g, ID3v1).Meta
		if v1.First(FieldTitle) != "Grüße – ?mega" || v1.First(FieldTrack) != "3" || v1.First(FieldGenre) != "Rock" {
			t.Errorf("ID3v1: %s", fieldsString(v1))
		}
		if hash(t, out, g) != hash(t, audio, f) {
			t.Errorf("v2.%d: audio region changed", ver)
		}
		if g.Padding() != standardPadding {
			t.Errorf("padding %d", g.Padding())
		}
	}
}

func TestV23MultipleValuesJoined(t *testing.T) {
	audio := at.MP3Audio(5)
	f := mustRead(t, audio)
	m := &Metadata{Fields: []Field{{FieldArtist, []string{"A", "B"}}}}
	g := mustRead(t, write(t, audio, f, Plan{Meta: m, ID3v2Version: 3}))
	if got := tagOf(g, ID3v2).Meta.Get(FieldArtist); !slices.Equal(got, []string{"A; B"}) {
		t.Errorf("v2.3 artist %q", got)
	}
	g = mustRead(t, write(t, audio, f, Plan{Meta: m, ID3v2Version: 4}))
	if got := tagOf(g, ID3v2).Meta.Get(FieldArtist); !slices.Equal(got, []string{"A", "B"}) {
		t.Errorf("v2.4 artist %q", got)
	}
}

// v23Tag is a v2.3 tag as other programs write it.
func v23Tag() []byte {
	return at.ID3Tag(3, 0, 64,
		at.ID3Frame(3, "TIT2", 0, at.Text(0, "Title")),
		at.ID3Frame(3, "TCON", 0, at.Text(0, "(17)")),
		at.ID3Frame(3, "TRCK", 0, at.Text(0, "03/12")),
		at.ID3Frame(3, "TYER", 0, at.Text(0, "1999")),
		at.ID3Frame(3, "TDAT", 0, at.Text(0, "3112")),
		at.ID3Frame(3, "TPE1", 0, at.Text(1, "Björk")),
		at.ID3Frame(3, "COMM", 0, at.COMM(0, "eng", "", "hello")),
		at.ID3Frame(3, "COMM", 0, at.COMM(0, "eng", "iTunNORM", " 0000 0001")),
		at.ID3Frame(3, "TXXX", 0, at.TXXX(0, "MusicBrainz Album Id", "abc")),
		at.ID3Frame(3, "PRIV", 0, []byte("owner\x00\x01\x02")),
		at.ID3Frame(3, "APIC", 0, at.APIC("image/jpeg", 3, "", at.JPEG)),
	)
}

func TestReadV23(t *testing.T) {
	src := cat(v23Tag(), at.MP3Audio(5))
	f := mustRead(t, src)
	m := tagOf(f, ID3v2).Meta
	want := "TITLE=Title; GENRE=Rock; TRACKNUMBER=03; TOTALTRACKS=12; DATE=1999-12-31; ARTIST=Björk; COMMENT=hello; MusicBrainz Album Id=abc"
	if got := fieldsString(m); got != want {
		t.Errorf("fields\n got %s\nwant %s", got, want)
	}
	if len(m.Frames) != 2 || m.Frames[0].ID != "COMM" || m.Frames[1].ID != "PRIV" {
		t.Errorf("frames %+v", m.Frames)
	}
	if len(m.Pictures) != 1 || m.Pictures[0].Type != PictureFront {
		t.Errorf("pictures %+v", m.Pictures)
	}
	if tagOf(f, ID3v2).Padding != 64 || f.AudioStart != int64(len(v23Tag())) {
		t.Errorf("padding %d, audio at %d", tagOf(f, ID3v2).Padding, f.AudioStart)
	}
}

// TestUnchangedFramesKept checks AT-11: rewriting a tag in the same version
// without changes keeps every frame byte for byte.
func TestUnchangedFramesKept(t *testing.T) {
	tag := v23Tag()
	src := cat(tag, at.MP3Audio(5))
	f := mustRead(t, src)
	m, _ := f.Merged()
	out := write(t, src, f, Plan{Meta: m, ID3v2Version: 3, Padding: PadKeep})
	if !bytes.Equal(out, src) {
		t.Fatalf("rewrite changed the file:\n got % x\nwant % x", out[:len(tag)], tag)
	}
	// A changed field is rewritten; the others stay.
	m.Set(FieldTitle, "New")
	g := mustRead(t, write(t, src, f, Plan{Meta: m, ID3v2Version: 3}))
	gm := tagOf(g, ID3v2).Meta
	if gm.First(FieldTitle) != "New" || gm.First(FieldGenre) != "Rock" || gm.First(FieldTrack) != "03" {
		t.Errorf("after change: %s", fieldsString(gm))
	}
}

func TestConvertVersion(t *testing.T) {
	src := cat(v23Tag(), at.MP3Audio(5))
	f := mustRead(t, src)
	m, _ := f.Merged()
	v4 := write(t, src, f, Plan{Meta: m, ID3v2Version: 4})
	g := mustRead(t, v4)
	gm := tagOf(g, ID3v2).Meta
	if tagOf(g, ID3v2).Version != 4 || gm.First(FieldDate) != "1999-12-31" || gm.First(FieldArtist) != "Björk" {
		t.Errorf("v2.4: %s", fieldsString(gm))
	}
	// and back: the date keeps day and month through TDAT
	h := mustRead(t, write(t, v4, g, Plan{Meta: gm, ID3v2Version: 3}))
	if got := tagOf(h, ID3v2).Meta.First(FieldDate); got != "1999-12-31" {
		t.Errorf("v2.3 date %q", got)
	}
}

func TestUnsyncAndCompression(t *testing.T) {
	// v2.3 tag-level unsynchronisation: a title with 0xFF bytes in UTF-16.
	frames := at.ID3Frame(3, "TIT2", 0, at.Text(1, "ÿÿ"))
	body := at.Unsync(frames)
	tag := cat([]byte{'I', 'D', '3', 3, 0, 0x80}, syncsafeBytes(len(body)), body)
	f := mustRead(t, cat(tag, at.MP3Audio(3)))
	if got := tagOf(f, ID3v2).Meta.First(FieldTitle); got != "ÿÿ" {
		t.Errorf("unsync title %q", got)
	}

	// v2.4 compressed frame with data length indicator.
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	zw.Write(at.Text(3, "compressed"))
	zw.Close()
	raw := at.Text(3, "compressed")
	data := cat(syncsafeBytes(len(raw)), z.Bytes())
	tag = at.ID3Tag(4, 0, 0, at.ID3Frame(4, "TALB", 0x0009, data))
	f = mustRead(t, cat(tag, at.MP3Audio(3)))
	if got := tagOf(f, ID3v2).Meta.First(FieldAlbum); got != "compressed" {
		t.Errorf("compressed album %q", got)
	}
}

func syncsafeBytes(n int) []byte {
	return []byte{byte(n>>21) & 0x7F, byte(n>>14) & 0x7F, byte(n>>7) & 0x7F, byte(n) & 0x7F}
}

func TestV24PlainSizes(t *testing.T) {
	// iTunes wrote v2.4 frames with plain sizes. 200 bytes differ in both.
	long := strings.Repeat("x", 199)
	fr := func(id, v string) []byte {
		body := at.Text(3, v)
		h := []byte(id)
		h = append(h, 0, 0, byte(len(body)>>8), byte(len(body)))
		return append(append(h, 0, 0), body...)
	}
	tag := at.ID3Tag(4, 0, 10, fr("TIT2", long), fr("TPE1", "Artist"))
	f := mustRead(t, cat(tag, at.MP3Audio(3)))
	m := tagOf(f, ID3v2).Meta
	if m.First(FieldTitle) != long || m.First(FieldArtist) != "Artist" {
		t.Errorf("plain sizes: %s", fieldsString(m))
	}
}

func TestV22(t *testing.T) {
	tag := at.ID3Tag(2, 0, 0,
		at.ID3v22Frame("TT2", at.Text(0, "Old")),
		at.ID3v22Frame("TRK", at.Text(0, "7")),
		at.ID3v22Frame("XYZ", at.Text(0, "?")),
		at.ID3v22Frame("PIC", append([]byte{0, 'P', 'N', 'G', 3, 0}, "\x89PNG\r\n\x1a\n"...)),
	)
	f := mustRead(t, cat(tag, at.MP3Audio(3)))
	m := tagOf(f, ID3v2).Meta
	if m.First(FieldTitle) != "Old" || m.First(FieldTrack) != "7" || len(m.Pictures) != 1 || m.Pictures[0].MIME != "image/png" {
		t.Errorf("v2.2: %s %+v", fieldsString(m), m.Pictures)
	}
	if len(f.Warnings) != 1 || !strings.Contains(f.Warnings[0], "XYZ") {
		t.Errorf("warnings %q", f.Warnings)
	}
}

func TestTrailingTags(t *testing.T) {
	audio := at.MP3Audio(10)
	src := cat(at.ID3Tag(4, 0, 0, at.ID3Frame(4, "TIT2", 0, at.Text(3, "T"))), audio,
		at.APE("Title=APE title", "Artist=APE artist", "Track=2/9"), at.Lyrics3v2(),
		at.ID3v1("v1 title", "v1 artist", "v1 album", "2001", "c", 2, 17))
	f := mustRead(t, src)
	if got := f.Labels(); !slices.Equal(got, []string{"ID3v2.4", "APE", "Lyrics3", "ID3v1"}) {
		t.Fatalf("labels %v", got)
	}
	if f.AudioEnd-f.AudioStart != int64(len(audio)) {
		t.Fatalf("audio region %d..%d", f.AudioStart, f.AudioEnd)
	}
	m, conflicts := f.Merged()
	want := "TITLE=T; ARTIST=APE artist; TRACKNUMBER=2; TOTALTRACKS=9; ALBUM=v1 album; DATE=2001; COMMENT=c; GENRE=Rock"
	if got := fieldsString(m); got != want {
		t.Errorf("merged\n got %s\nwant %s", got, want)
	}
	// TITLE differs in APE and ID3v1; ARTIST differs between APE and ID3v1.
	if len(conflicts) != 3 {
		t.Errorf("conflicts %+v", conflicts)
	}
	out := write(t, src, f, Plan{Meta: m, ID3v2Version: 4})
	g := mustRead(t, out)
	if got := g.Labels(); !slices.Equal(got, []string{"ID3v2.4"}) {
		t.Errorf("after write: %v", got)
	}
	if hash(t, out, g) != hash(t, src, f) {
		t.Error("audio region changed")
	}
}

func TestFLAC(t *testing.T) {
	audio := at.FLACAudio(3000)
	src := cat(
		at.ID3Tag(3, 0, 0, at.ID3Frame(3, "TIT2", 0, at.Text(0, "id3 title")), at.ID3Frame(3, "TCOM", 0, at.Text(0, "Bach"))),
		at.FLAC(audio,
			at.Block{Type: BlockPadding, Data: make([]byte, 100)},
			at.Block{Type: BlockVorbis, Data: at.Vorbis("reference libFLAC 1.4.3", "TITLE=Title", "artist=A", "ARTIST=B")},
			at.Block{Type: BlockApplication, Data: []byte("abcdXYZ")},
			at.Block{Type: BlockVorbis, Data: at.Vorbis("x", "ALBUM=Second block")},
			at.Block{Type: BlockSeekTable, Data: make([]byte, 18)},
			at.Block{Type: BlockPicture, Data: at.FLACPicture(3, "image/jpeg", "front", at.JPEG)},
		),
		at.ID3v1("t", "a", "", "", "", 0, 255),
	)
	f := mustRead(t, src)
	if f.Format != FLAC {
		t.Fatal("not FLAC")
	}
	if got := f.Labels(); !slices.Equal(got, []string{"ID3v2.3", "Vorbis", "ID3v1"}) {
		t.Fatalf("labels %v", got)
	}
	if f.Padding() != 100 || f.AudioEnd-f.AudioStart != int64(len(audio)) {
		t.Errorf("padding %d, audio %d", f.Padding(), f.AudioEnd-f.AudioStart)
	}
	m, _ := f.Merged()
	want := "TITLE=Title; artist=A|B; ALBUM=Second block; COMPOSER=Bach"
	if got := fieldsString(m); got != want || m.Vendor != "reference libFLAC 1.4.3" || len(m.Pictures) != 1 {
		t.Errorf("merged\n got %s\nwant %s (vendor %q)", got, want, m.Vendor)
	}
	out := write(t, src, f, Plan{Meta: m, Padding: PadNone})
	g := mustRead(t, out)
	if got := g.Labels(); !slices.Equal(got, []string{"Vorbis"}) {
		t.Errorf("after write: %v", got)
	}
	var types []uint8
	for _, b := range g.Blocks {
		types = append(types, b.Type)
	}
	if !slices.Equal(types, []uint8{BlockStreamInfo, BlockSeekTable, BlockVorbis, BlockApplication, BlockPicture}) {
		t.Errorf("block order %v", types)
	}
	if !Equal(tagOf(g, Vorbis).Meta, m) {
		t.Errorf("round trip: %s", fieldsString(tagOf(g, Vorbis).Meta))
	}
	if hash(t, out, g) != hash(t, src, f) {
		t.Error("audio region changed")
	}
	if len(f.Warnings) == 0 {
		t.Error("no warning for ID3 in FLAC")
	}
}

func TestDamaged(t *testing.T) {
	audio := at.MP3Audio(3)
	cases := map[string][]byte{
		"ID3v2 longer than file":  cat([]byte("ID3\x03\x00\x00\x00\x00\x7F\x7F"), audio[:100]),
		"frame longer than tag":   cat(at.ID3Tag(3, 0, 0, []byte("TIT2\x00\x00\x01\x00\x00\x00abc")), audio),
		"FLAC without STREAMINFO": cat([]byte("fLaC\x84\x00\x00\x00")),
		"FLAC block beyond file":  cat([]byte("fLaC\x80\x00\x00\x22"), make([]byte, 10)),
		"APE size":                cat(audio, []byte("APETAGEX\xd0\x07\x00\x00\xff\xff\xff\x7f\x01\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00")),
	}
	for name, b := range cases {
		if _, err := Read(bytes.NewReader(b), int64(len(b))); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: err %v", name, err)
		}
	}
	for _, b := range [][]byte{[]byte("hello world, not audio at all"), make([]byte, 5000)} {
		if _, err := Read(bytes.NewReader(b), int64(len(b))); !errors.Is(err, ErrNotAudio) {
			t.Errorf("not audio: err %v", err)
		}
	}
}

func TestGenres(t *testing.T) {
	for in, want := range map[string][]string{
		"(17)":        {"Rock"},
		"17":          {"Rock"},
		"(17)(18)":    {"Rock", "Techno"},
		"(17)Hard":    {"Hard"},
		"(RX)":        {"Remix"},
		"Indie":       {"Indie"},
		"((brackets)": {"((brackets)"},
	} {
		if got := splitGenres(in); !slices.Equal(got, want) {
			t.Errorf("%q: %q", in, got)
		}
	}
	if len(genres) != 192 {
		t.Errorf("%d genres", len(genres))
	}
}

func TestEmptyPlanRemovesTags(t *testing.T) {
	audio := at.MP3Audio(3)
	src := cat(v23Tag(), audio)
	f := mustRead(t, src)
	out := write(t, src, f, Plan{Meta: &Metadata{}, Padding: PadNone})
	if !bytes.Equal(out, audio) {
		t.Error("empty plan should leave only the audio")
	}
}

func FuzzRead(f *testing.F) {
	audio := at.MP3Audio(2)
	f.Add(cat(v23Tag(), audio))
	f.Add(cat(at.ID3Tag(4, 0, 4, at.ID3Frame(4, "TXXX", 0, at.TXXX(3, "A", "b"))), audio, at.APE("Title=x"), at.ID3v1("a", "b", "c", "d", "e", 1, 2)))
	f.Add(at.FLAC(at.FLACAudio(50), at.Block{Type: BlockVorbis, Data: at.Vorbis("v", "A=b")},
		at.Block{Type: BlockPicture, Data: at.FLACPicture(3, "image/png", "", []byte{1})}))
	f.Fuzz(func(t *testing.T, b []byte) {
		fl, err := Read(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return
		}
		if fl.AudioStart < 0 || fl.AudioStart > fl.AudioEnd || fl.AudioEnd > int64(len(b)) {
			t.Fatalf("audio region %d..%d of %d", fl.AudioStart, fl.AudioEnd, len(b))
		}
		m, _ := fl.Merged()
		var out bytes.Buffer
		if err := Write(&out, bytes.NewReader(b), fl, Plan{Meta: m}); err != nil {
			return
		}
		g, err := Read(bytes.NewReader(out.Bytes()), int64(out.Len()))
		if err != nil {
			t.Fatalf("written file can't be read: %v", err)
		}
		h1, _ := AudioHash(bytes.NewReader(b), fl)
		h2, _ := AudioHash(bytes.NewReader(out.Bytes()), g)
		if h1 != h2 {
			t.Fatal("audio region changed")
		}
	})
}

func TestVerify(t *testing.T) {
	src := cat(v23Tag(), at.MP3Audio(5), at.APE("Album=x"))
	f := mustRead(t, src)
	h := hash(t, src, f)
	m, _ := f.Merged()
	m.Set(FieldTitle, "Changed")
	for _, p := range []Plan{
		{Meta: m, ID3v2Version: 3},
		{Meta: m, ID3v2Version: 4, APE: true, ID3v1: true},
		{Meta: &Metadata{}, Padding: PadNone},
	} {
		out := write(t, src, f, p)
		if err := Verify(bytes.NewReader(out), int64(len(out)), MP3, h, p); err != nil {
			t.Errorf("%+v: %v", p, err)
		}
	}
	// A damaged audio region and a missing tag fail.
	p := Plan{Meta: m, ID3v2Version: 4}
	out := write(t, src, f, p)
	bad := slices.Clone(out)
	bad[len(bad)-100] ^= 1
	if err := Verify(bytes.NewReader(bad), int64(len(bad)), MP3, h, p); !errors.Is(err, ErrCheck) {
		t.Errorf("changed audio: %v", err)
	}
	p.APE = true
	if err := Verify(bytes.NewReader(out), int64(len(out)), MP3, h, p); !errors.Is(err, ErrCheck) {
		t.Errorf("missing APE: %v", err)
	}

	flac := at.FLAC(at.FLACAudio(500), at.Block{Type: BlockVorbis, Data: at.Vorbis("v", "A=b")})
	g := mustRead(t, flac)
	gm, _ := g.Merged()
	gm.Set("NEW", "1")
	fp := Plan{Meta: gm}
	fout := write(t, flac, g, fp)
	if err := Verify(bytes.NewReader(fout), int64(len(fout)), FLAC, hash(t, flac, g), fp); err != nil {
		t.Errorf("FLAC: %v", err)
	}
}

func TestMatches(t *testing.T) {
	src := cat(v23Tag(), at.MP3Audio(5))
	f := mustRead(t, src)
	m, _ := f.Merged()
	if !f.Matches(Plan{Meta: m, ID3v2Version: 3}) {
		t.Error("unchanged v2.3 doesn't match")
	}
	if f.Matches(Plan{Meta: m, ID3v2Version: 4}) {
		t.Error("v2.4 plan matches a v2.3 tag")
	}
	if f.Matches(Plan{Meta: m, ID3v2Version: 3, ID3v1: true}) {
		t.Error("plan with ID3v1 matches a file without")
	}
	m.Set(FieldTitle, "x")
	if f.Matches(Plan{Meta: m, ID3v2Version: 3}) {
		t.Error("changed title matches")
	}
}

// flaky fails once, at its nth read.
type flaky struct {
	*bytes.Reader
	n int
}

var errRead = errors.New("the network is gone")

func (f *flaky) ReadAt(b []byte, off int64) (int, error) {
	if f.n--; f.n == 0 {
		return min(5, len(b)/2), errRead
	}
	return f.Reader.ReadAt(b, off)
}

// TestReadError: a read that fails is an error, never a file without that tag (AT-5).
func TestReadError(t *testing.T) {
	id3 := at.ID3Tag(3, 0, 64, at.ID3Frame(3, "TIT2", 0, at.Text(0, "Title")))
	mp3 := cat(id3, at.MP3Audio(10), []byte("LYRICSBEGINabcLYRICSEND"), encodeAPE(sample(), nil), at.ID3v1("T", "", "", "", "", 0, 255))
	flac := at.FLAC(at.FLACAudio(300), at.Block{Type: BlockVorbis, Data: at.Vorbis("x", "TITLE=T")})
	for name, b := range map[string][]byte{"mp3": mp3, "flac": flac} {
		n := 1
		for ; ; n++ {
			f := &flaky{bytes.NewReader(b), n}
			if _, err := Read(f, int64(len(b))); f.n > 0 {
				if err != nil {
					t.Errorf("%s: %v", name, err)
				}
				break
			} else if !errors.Is(err, errRead) {
				t.Errorf("%s: the failed read %d gives %v", name, n, err)
			}
		}
		if n < 5 {
			t.Errorf("%s: only %d reads", name, n)
		}
	}
	if _, err := Read(bytes.NewReader(mp3[:len(mp3)-50]), int64(len(mp3))); !errors.Is(err, ErrDamaged) {
		t.Errorf("a file that has become shorter: %v", err)
	}
}
