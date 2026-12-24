package audiotag

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
)

// chapterHead is a chapter without its frames: name, times, positions.
func chapterHead(name string) []byte {
	return slices.Concat([]byte(name), []byte{0, 0, 0, 0, 1, 0, 0, 0, 2}, bytes.Repeat([]byte{0xFF}, 8))
}

// TestChaptersOfOtherVersion: chapters contain frames, and these are written differently in v2.3 and v2.4,
// too: from 128 bytes on, a size that was only copied gives another one (AT-11, SF-16).
func TestChaptersOfOtherVersion(t *testing.T) {
	long := strings.Repeat("long title – ", 20)
	pic := cat([]byte("\xFF\xD8\xFF"), bytes.Repeat([]byte("p"), 700))
	for _, c := range []struct{ from, to int }{{3, 4}, {4, 3}} {
		inner := func(ver int) []byte {
			enc, p := byte(1), at.APIC("image/jpeg", 0, "", pic)
			if ver == 4 {
				enc, p[0] = 3, 3
			}
			return cat(at.ID3Frame(ver, "TIT2", 0, at.Text(enc, long)), at.ID3Frame(ver, "APIC", 0, p),
				at.ID3Frame(ver, "WXXX", 0, []byte("\x00\x00https://example.com")))
		}
		body := cat(chapterHead("chp0"), inner(c.from))
		list := cat([]byte("toc\x00\x03\x01chp0\x00"), at.ID3Frame(c.from, "TIT2", 0, at.Text(0, strings.Repeat("list ", 40))))
		src := cat(at.ID3Tag(c.from, 0, 0, at.ID3Frame(c.from, "CTOC", 0, list), at.ID3Frame(c.from, "CHAP", 0, body)), at.MP3Audio(5))
		f := mustRead(t, src)
		p := f.PlanKeeping(func(m *Metadata) { m.Set(FieldTitle, "Episode") })
		p.ID3v2Version, p.Padding = c.to, PadNone
		if l := p.Losses(MP3); len(l) != 0 {
			t.Errorf("v2.%d to v2.%d: losses %v", c.from, c.to, l)
		}
		out := write(t, src, f, p)
		if err := Verify(bytes.NewReader(out), int64(len(out)), MP3, hash(t, src, f), p); err != nil {
			t.Error(err)
		}
		got := map[string][]byte{}
		for _, fr := range tagOf(mustRead(t, out), ID3v2).Meta.Frames {
			got[fr.ID] = fr.Data
		}
		if want := cat(chapterHead("chp0"), inner(c.to)); !bytes.Equal(got["CHAP"], want) {
			t.Errorf("v2.%d to v2.%d: the chapter is\n%q, want\n%q", c.from, c.to, got["CHAP"], want)
		}
		if want := cat([]byte("toc\x00\x03\x01chp0\x00"), at.ID3Frame(c.to, "TIT2", 0, at.Text([]byte{3: 0, 4: 3}[c.to], strings.Repeat("list ", 40)))); !bytes.Equal(got["CTOC"], want) {
			t.Errorf("v2.%d to v2.%d: the list of chapters is\n%q, want\n%q", c.from, c.to, got["CTOC"], want)
		}
	}
}

// TestDamagedChapters: what can't be read as a chapter is carried over as it is.
func TestDamagedChapters(t *testing.T) {
	for name, fr := range map[string]Frame{
		"no end of the name":     {ID: "CHAP", Data: []byte("chp0")},
		"no times":               {ID: "CHAP", Data: []byte("chp0\x00\x00\x00")},
		"nothing after the name": {ID: "CTOC", Data: []byte("toc\x00")},
		"fewer chapters":         {ID: "CTOC", Data: []byte("toc\x00\x00\x02a\x00b")},
		"a frame that is longer": {ID: "CHAP", Data: cat(chapterHead("a"), []byte("TIT2\x00\x00\x01\x00\x00\x00abc"))},
		"another frame":          {ID: "PRIV", Data: []byte("owner\x00data")},
		"no frames":              {ID: "CHAP", Data: chapterHead("a")},
	} {
		fr.Version = 3
		if got := fr.in(4); !bytes.Equal(got, fr.Data) {
			t.Errorf("%s: %q became %q", name, fr.Data, got)
		}
	}
}
