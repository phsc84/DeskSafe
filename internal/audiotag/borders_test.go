package audiotag

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
)

// TestTagInsideAnotherTag: the letters of an ID3v1 tag, 128 bytes before the end, can be part of another tag:
// of the APETAGEX in front of an APE tag of 131 bytes, or of lyrics (AT-1, SF-20).
func TestTagInsideAnotherTag(t *testing.T) {
	audio := at.MP3Audio(5)
	v1 := at.ID3v1("Title", "Artist", "", "", "", 0, 255)

	ape := at.APE("Title=" + strings.Repeat("x", 131-32-32-8-len("Title")-1))
	if len(ape) != 131 {
		t.Fatalf("%d bytes", len(ape))
	}
	lyrics := []byte("LYRICSBEGININD00002" + "10" + "LYR00200" + strings.Repeat("GUTEN TAG ", 20))
	for len(lyrics)+15 < 128 || string(append(slices.Clone(lyrics), make([]byte, 15)...)[len(lyrics)+15-128:][:3]) != "TAG" {
		lyrics = append(lyrics, '.')
	}
	lyrics = append(lyrics, []byte(sixDigits(len(lyrics))+"LYRICS200")...)
	footer := at.ID3Tag(4, 0x10, 0, at.ID3Frame(4, "TIT2", 0, at.Text(3, "GUTEN TAG "+strings.Repeat("y", 114))))
	footer = append(footer, append([]byte("3DI"), footer[3:10]...)...)
	for name, c := range map[string]struct {
		tag  []byte
		kind Kind
	}{"APE": {ape, APE}, "Lyrics3": {lyrics, Lyrics3}, "ID3v2 at the end": {footer, ID3v2}} {
		if string(c.tag[len(c.tag)-128:][:3]) != "TAG" {
			t.Fatalf("%s: the test has no TAG there: %q", name, c.tag[len(c.tag)-128:])
		}
		for _, b := range [][]byte{cat(audio, c.tag), cat(audio, c.tag, v1)} {
			f := mustRead(t, b)
			want := []Kind{c.kind}
			if len(b) > len(audio)+len(c.tag) {
				want = append(want, ID3v1)
			}
			var got []Kind
			for _, tag := range f.Tags {
				got = append(got, tag.Kind)
			}
			if !slices.Equal(got, want) || f.AudioEnd != int64(len(audio)) {
				t.Errorf("%s: tags %v instead of %v, audio to %d instead of %d", name, got, want, f.AudioEnd, len(audio))
			}
		}
	}
}

func sixDigits(n int) string {
	s := "000000"
	for i := 5; n > 0; i-- {
		s = s[:i] + string(rune('0'+n%10)) + s[i+1:]
		n /= 10
	}
	return s
}

// TestAPEItemsBeyondTheirNumber: an APE tag that says it has fewer items than it holds is damaged; writing it
// would leave out the others (AT-2, SF-21).
func TestAPEItemsBeyondTheirNumber(t *testing.T) {
	b := at.APE("Title=x", "Artist=y")
	b[len(b)-16] = 1 // in the footer
	if err := readErr(cat(at.MP3Audio(5), b)); !errors.Is(err, ErrDamaged) {
		t.Errorf("%v", err)
	}
}

// TestLyrics3StaysUnlessCleaned: ReplayGain and Edit tags keep the file's tag types (RG-6a, ED-9, SF-22).
func TestLyrics3StaysUnlessCleaned(t *testing.T) {
	l := at.Lyrics3v2()
	src := cat(at.MP3Audio(5), at.APE("Title=T"), l, at.ID3v1("T", "", "", "", "", 0, 255))
	f := mustRead(t, src)
	p := f.PlanKeeping(func(m *Metadata) { m.Set("X", "1") })
	p.APE, p.ID3v1 = true, true
	out := write(t, src, f, p)
	if !bytes.Contains(out, l) {
		t.Error("the lyrics are gone")
	}
	if err := Verify(bytes.NewReader(out), int64(len(out)), MP3, hash(t, src, f), p); err != nil {
		t.Error(err)
	}
	if g := mustRead(t, out); !g.Matches(g.PlanKeeping(func(*Metadata) {}).with(true, true)) {
		t.Error("a file that is as it should be counts as changed")
	}
}

func (p Plan) with(ape, id3v1 bool) Plan { p.APE, p.ID3v1 = ape, id3v1; return p }

// TestUnknownBlocks: FLAC metadata blocks of a type that DeskSafe doesn't know stay (AT-6, SF-23).
func TestUnknownBlocks(t *testing.T) {
	src := at.FLAC(at.FLACAudio(2000), at.Block{Type: 9, Data: []byte("something new")}, at.Block{Type: 4, Data: at.Vorbis("v", "TITLE=Old")})
	f := mustRead(t, src)
	m, _ := f.Merged()
	m.Set(FieldTitle, "New")
	p := f.PlanFor(m)
	out := write(t, src, f, p)
	if !bytes.Contains(out, []byte("something new")) {
		t.Error("the block is gone")
	}
	if err := Verify(bytes.NewReader(out), int64(len(out)), FLAC, hash(t, src, f), p); err != nil {
		t.Error(err)
	}
}

// TestLossesInChapters: what a frame in a chapter loses with another version of ID3v2 is named (CL-6, SF-24).
func TestLossesInChapters(t *testing.T) {
	inner := cat(at.ID3Frame(4, "TIT2", 0, at.Text(3, "One")), at.ID3Frame(4, "TSST", 0, at.Text(3, "Side A")))
	src := cat(at.ID3Tag(4, 0, 0, at.ID3Frame(4, "CHAP", 0, cat(chapterHead("c1"), inner))), at.MP3Audio(5))
	f := mustRead(t, src)
	m, _ := f.Merged()
	p := f.PlanFor(m)
	p.ID3v2Version = 3
	if l := p.Losses(MP3); len(l) != 1 || !strings.Contains(l[0].Name, "TSST") {
		t.Errorf("%+v", l)
	}
	p.ID3v2Version = 4
	if l := p.Losses(MP3); len(l) != 0 {
		t.Errorf("same version: %+v", l)
	}
}

// TestSeveralNumbers: a track number with several values has only its first one read, which is said (SF-24).
func TestSeveralNumbers(t *testing.T) {
	for name, b := range map[string][]byte{
		"ID3v2": cat(at.ID3Tag(4, 0, 0, at.ID3Frame(4, "TRCK", 0, []byte("\x031\x002"))), at.MP3Audio(5)),
		"APE":   cat(at.MP3Audio(5), at.APE("Disc=1\x002")),
	} {
		if f := mustRead(t, b); len(f.Warnings) != 1 || !strings.Contains(f.Warnings[0], "several") {
			t.Errorf("%s: %q", name, f.Warnings)
		}
	}
}
