package audiotag

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"

	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
)

// plainFrame is a v2.4 frame with a plain size, as iTunes and others wrote it.
func plainFrame(id string, body []byte) []byte {
	return cat([]byte(id), binary.BigEndian.AppendUint32(nil, uint32(len(body))), []byte{0, 0}, body)
}

// TestV24PlainSizeBeforeZero: a zero where a frame would end with the other way of writing its size isn't the
// start of the padding. The rest of the frame and all behind it was lost with a write (SF-31).
func TestV24PlainSizeBeforeZero(t *testing.T) {
	data := append(bytes.Clone(at.JPEG), make([]byte, 0x400)...)
	for i := len(at.JPEG); i < len(data); i++ {
		data[i] = byte(i % 3) // many zeros, never only
	}
	for more := range 3 { // so that one of them has its zero at the wrong end
		picture := at.APIC("image/jpeg", 3, "", append(bytes.Clone(data), make([]byte, more)...))
		picture = append(picture, 1)
		tag := at.ID3Tag(4, 0, 20, plainFrame("APIC", picture), plainFrame("TIT2", at.Text(3, "Title")))
		m := metaOf(t, tag)
		if m.First(FieldTitle) != "Title" || len(m.Pictures) != 1 || len(m.Pictures[0].Data) != len(data)+more+1 {
			t.Errorf("%d: %s, %d pictures", more, fieldsString(m), len(m.Pictures))
		}
	}
}

// TestRestBehindFramesIsNamed: the row says when a tag has more than its frames and padding (SF-31).
func TestRestBehindFramesIsNamed(t *testing.T) {
	src := cat(at.ID3Tag(3, 0, 0, at.ID3Frame(3, "TIT2", 0, at.Text(0, "Title")), make([]byte, 12), []byte("something else")), at.MP3Audio(3))
	if w := mustRead(t, src).Warnings; len(w) != 1 || !strings.Contains(w[0], "goes when the file is written") {
		t.Errorf("%q", w)
	}
}

// TestUnsyncOnlySaid: a tag or frame that says it is unsynchronised but isn't keeps every byte of its picture
// (SF-32).
func TestUnsyncOnlySaid(t *testing.T) {
	data := []byte("\xFF\xD8\xFF\xE0..\xFF\x00..\xFF\x00\x00\xFF\xD9")
	body := at.APIC("image/jpeg", 3, "", data)
	for name, tag := range map[string][]byte{
		"v2.3 tag":   at.ID3Tag(3, 0x80, 0, at.ID3Frame(3, "APIC", 0, body)),
		"v2.4 tag":   at.ID3Tag(4, 0x80, 0, at.ID3Frame(4, "APIC", 0, body)),
		"v2.4 frame": at.ID3Tag(4, 0, 0, at.ID3Frame(4, "APIC", 0x02, body)),
		"done":       at.ID3Tag(4, 0, 0, at.ID3Frame(4, "APIC", 0x02, at.Unsync(body))),
	} {
		if m := metaOf(t, tag); len(m.Pictures) != 1 || !bytes.Equal(m.Pictures[0].Data, data) {
			t.Errorf("%s: %+v", name, m.Pictures)
		}
	}
}

// TestEncryptedInUnsyncTag: the frame says itself how it is stored, as the new tag doesn't.
func TestEncryptedInUnsyncTag(t *testing.T) {
	m := metaOf(t, at.ID3Tag(4, 0x80, 0, at.ID3Frame(4, "PRIV", 0x04, []byte{1, 0xFF, 0, 0xE0})))
	if len(m.Frames) != 1 || m.Frames[0].Flags != 0x06 {
		t.Errorf("%+v", m.Frames)
	}
}

// TestHeaderOnlySaid: a header or footer that a tag has only by its own word is audio, and one that is there
// belongs to the tag (SF-33).
func TestHeaderOnlySaid(t *testing.T) {
	audio := at.MP3Audio(5)
	whole := at.APE("Title=x")
	silent := bytes.Clone(whole) // doesn't say that it has a header
	binary.LittleEndian.PutUint32(silent[len(silent)-12:], 0)
	noFooter := at.ID3Tag(4, 0x10, 0, at.ID3Frame(4, "TIT2", 0, at.Text(3, "x")))
	for name, c := range map[string]struct {
		src        []byte
		start, end int
	}{
		"APE without a header":      {cat(audio, whole[32:]), 0, len(audio)},
		"APE with a header":         {cat(audio, whole), 0, len(audio)},
		"APE with a header, silent": {cat(audio, silent), 0, len(audio)},
		"two APE without headers":   {cat(audio, whole[32:], whole[32:]), 0, len(audio)},
		"ID3v2.4 without a footer":  {cat(noFooter, audio), len(noFooter), len(noFooter) + len(audio)},
	} {
		f := mustRead(t, c.src)
		if f.AudioStart != int64(c.start) || f.AudioEnd != int64(c.end) || f.Tags[0].Meta.First(FieldTitle) != "x" {
			t.Errorf("%s: audio %d..%d, want %d..%d", name, f.AudioStart, f.AudioEnd, c.start, c.end)
		}
	}
}

// TestFLACBlocksWithMore: what a comment or picture block has behind its content would go with a write, so the
// file counts as damaged; padding and the mark for the end that comments have in Ogg files don't matter (SF-34).
func TestFLACBlocksWithMore(t *testing.T) {
	comment, picture := at.Vorbis("v", "TITLE=T", "ARTIST=A"), at.FLACPicture(3, "image/jpeg", "", at.JPEG)
	fewer := bytes.Clone(comment)
	fewer[4+1] = 1 // says one of two
	for name, c := range map[string]struct {
		b       at.Block
		damaged bool
	}{
		"fewer comments than there are": {at.Block{Type: BlockVorbis, Data: fewer}, true},
		"behind a picture":              {at.Block{Type: BlockPicture, Data: cat(picture, []byte("x"))}, true},
		"zeros behind comments":         {at.Block{Type: BlockVorbis, Data: cat(comment, make([]byte, 5))}, false},
		"end mark":                      {at.Block{Type: BlockVorbis, Data: cat(comment, []byte{1})}, false},
		"zeros behind a picture":        {at.Block{Type: BlockPicture, Data: cat(picture, make([]byte, 3))}, false},
	} {
		if err := readErr(at.FLAC(at.FLACAudio(50), c.b)); errors.Is(err, ErrDamaged) != c.damaged || err != nil && !c.damaged {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestEmptyFieldDoesntCount: an empty field of the first tag doesn't hide the value that another has (SF-35).
func TestEmptyFieldDoesntCount(t *testing.T) {
	f := mustRead(t, cat(at.ID3Tag(4, 0, 0, at.ID3Frame(4, "TIT2", 0, at.Text(3, " ")), at.ID3Frame(4, "TPE1", 0, at.Text(3, "A"))),
		at.MP3Audio(5), at.APE("Title=Song", "Artist=", "Album=")))
	m, _ := f.Merged()
	if got := fieldsString(m); got != "TITLE=Song; ARTIST=A; ALBUM=" {
		t.Errorf("%s", got)
	}
}

// TestCommentBlocksThatAgree: two comment blocks that say the same give one value (SF-36).
func TestCommentBlocksThatAgree(t *testing.T) {
	f := mustRead(t, at.FLAC(at.FLACAudio(50),
		at.Block{Type: BlockVorbis, Data: at.Vorbis("v", "TITLE=T", "ARTIST=A", "ARTIST=B")},
		at.Block{Type: BlockVorbis, Data: at.Vorbis("w", "title=T", "ARTIST=A", "ARTIST=B", "ALBUM=X", "ALBUM=X")}))
	m := tagOf(f, Vorbis).Meta
	if got := fieldsString(m); got != "TITLE=T; ARTIST=A|B; ALBUM=X|X" || m.Vendor != "v" {
		t.Errorf("%s %q", got, m.Vendor)
	}
}

// TestTextsOfKeptFrames: frames that no field stands for get the encodings of v2.3, too (SF-37).
func TestTextsOfKeptFrames(t *testing.T) {
	frame := func(id string, parts ...string) Frame {
		return Frame{ID: id, Version: 4, Data: []byte(strings.Join(parts, ""))}
	}
	utf16 := func(s string) string { return string(encodeUTF16(s)) }
	for _, c := range []struct {
		f    Frame
		want string
	}{
		{frame("COMM", "\x03eng", "Notiz\x00", "Grüße"), "\x00engNotiz\x00Gr\xFC\xDFe"},
		{frame("COMM", "\x03eng", "日\x00", "x"), "\x01eng" + utf16("日") + "\x00\x00" + utf16("x")},
		{frame("USLT", "\x02deu", "\x00a\x00\x00", "\x00b"), "\x00deua\x00b"},
		{frame("TOFN", "\x03", "a\x00b"), "\x00a; b"},
		{frame("TXXX", "\x03", "\x00", "b"), "\x00\x00b"},
		{frame("USER", "\x03eng", "ok"), "\x00engok"},
		{frame("WXXX", "\x03", "d\x00", "https://x/\xE9"), "\x00d\x00https://x/\xE9"},
		{frame("GEOB", "\x03", "text/plain\x00", "é\x00", "d\x00", "\x00\x01"), "\x00text/plain\x00\xE9\x00d\x00\x00\x01"},
		// what stays: other encodings, other frames, damaged ones
		{frame("COMM", "\x00eng", "d\x00", "x"), "\x00engd\x00x"},
		{frame("PRIV", "\x03", "d\x00", "x"), "\x03d\x00x"},
		{frame("COMM", "\x03en"), "\x03en"},
		{frame("WXXX", "\x03", "no end"), "\x03no end"},
		{frame("TOFN"), ""},
	} {
		if got := string(c.f.in(3)); got != c.want {
			t.Errorf("%s %+q:\n got %+q\nwant %+q", c.f.ID, c.f.Data, got, c.want)
		}
		if got := string(c.f.in(4)); got != string(c.f.Data) {
			t.Errorf("%s in v2.4: %+q", c.f.ID, got)
		}
	}
}

// TestTagSaysTooLarge: a tag whose size reaches into the music isn't written: the music in it would go (SF-44).
func TestTagSaysTooLarge(t *testing.T) {
	title := at.ID3Frame(3, "TIT2", 0, at.Text(0, "Title"))
	for name, front := range map[string][]byte{"behind the frames": nil, "behind padding": make([]byte, 100)} {
		tag := at.ID3Tag(3, 0, 0, title, front)
		copy(tag[6:], appendSyncsafe(nil, len(tag)-10+2000))
		_, err := Read(bytes.NewReader(cat(tag, at.MP3Audio(20))), int64(len(tag)+len(at.MP3Audio(20))))
		if !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
