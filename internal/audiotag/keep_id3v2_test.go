package audiotag

import (
	"bytes"
	"testing"

	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
)

// TestPlanKeepingID3v2: writing one field leaves every other frame as it was, also where a write from the
// fields alone would give something else (AT-11, SF-8).
func TestPlanKeepingID3v2(t *testing.T) {
	type frame struct {
		id   string
		body []byte
	}
	for name, c := range map[string]struct {
		ver    int
		frames []frame
	}{
		"album artist twice":       {3, []frame{{"TPE2", at.Text(0, "X")}, {"TXXX", at.TXXX(0, "ALBUM ARTIST", "X")}}},
		"album artist twice, v2.4": {4, []frame{{"TXXX", at.TXXX(3, "Album Artist", "X")}, {"TPE2", at.Text(3, "X")}}},
		"two album artists":        {4, []frame{{"TPE2", at.Text(3, "X")}, {"TXXX", at.TXXX(3, "ALBUM ARTIST", "Y")}}},
		"values in v2.3":           {3, []frame{{"TPE1", at.Text(0, "A", "B")}}},
		"genres by number":         {3, []frame{{"TCON", at.Text(0, "(17)(18)")}}},
		"a day without a year":     {3, []frame{{"TDAT", at.Text(0, "1205")}, {"TIT2", at.Text(0, "t")}}},
		"a year of two digits":     {3, []frame{{"TYER", at.Text(0, "99")}, {"TDAT", at.Text(0, "1205")}}},
		"two dates":                {4, []frame{{"TYER", at.Text(3, "2003")}, {"TDRC", at.Text(3, "2003-05")}}},
		"a mood":                   {3, []frame{{"TXXX", at.TXXX(0, "MOOD", "calm")}}},
		"one name twice":           {3, []frame{{"TXXX", at.TXXX(0, "foo", "1")}, {"TXXX", at.TXXX(0, "FOO", "2")}}},
		"the total twice":          {3, []frame{{"TRCK", at.Text(0, "3/12")}, {"TXXX", at.TXXX(0, "TOTALTRACKS", "12")}}},
		"two comments":             {3, []frame{{"COMM", at.COMM(0, "eng", "", "a")}, {"COMM", at.COMM(0, "deu", "", "b")}}},
	} {
		var old [][]byte
		for _, fr := range c.frames {
			old = append(old, at.ID3Frame(c.ver, fr.id, 0, fr.body))
		}
		src := cat(at.ID3Tag(c.ver, 0, 0, old...), at.MP3Audio(5))
		f := mustRead(t, src)
		p := f.PlanKeeping(func(m *Metadata) { m.Set("REPLAYGAIN_TRACK_GAIN", "1") })
		p.ID3v2Version, p.Padding = c.ver, PadNone
		out := write(t, src, f, p)
		if err := Verify(bytes.NewReader(out), int64(len(out)), MP3, hash(t, src, f), p); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		enc := byte(0)
		if c.ver == 4 {
			enc = 3
		}
		gain := at.ID3Frame(c.ver, "TXXX", 0, at.TXXX(enc, "REPLAYGAIN_TRACK_GAIN", "1"))
		if want := cat(at.ID3Tag(c.ver, 0, 0, append(old, gain)...), at.MP3Audio(5)); !bytes.Equal(out, want) {
			t.Errorf("%s:\n got %q\nwant %q", name, out[:len(out)-len(at.MP3Audio(5))], want[:len(want)-len(at.MP3Audio(5))])
		}
	}
}

// TestChangedFieldTwice: a field that two frames had is written once when it changes, and the frame that it
// shares with another field keeps that one.
func TestChangedFieldTwice(t *testing.T) {
	src := cat(at.ID3Tag(4, 0, 0,
		at.ID3Frame(4, "TPE2", 0, at.Text(3, "X")),
		at.ID3Frame(4, "TRCK", 0, at.Text(3, "3/12")),
		at.ID3Frame(4, "TXXX", 0, at.TXXX(3, "ALBUM ARTIST", "X")),
		at.ID3Frame(4, "TXXX", 0, at.TXXX(3, "TOTALTRACKS", "12"))), at.MP3Audio(5))
	f := mustRead(t, src)
	if got := fieldsString(tagOf(f, ID3v2).Meta); got != "ALBUM ARTIST=X; TRACKNUMBER=3; TOTALTRACKS=12" {
		t.Errorf("read %s", got)
	}
	p := f.PlanKeeping(func(m *Metadata) { m.Set(FieldAlbumArtist, "Z"); m.Set(FieldTrack, "4") })
	p.ID3v2Version, p.Padding = 4, PadNone
	want := cat(at.ID3Tag(4, 0, 0,
		at.ID3Frame(4, "TPE2", 0, at.Text(3, "Z")),
		at.ID3Frame(4, "TRCK", 0, at.Text(3, "4/12")),
		at.ID3Frame(4, "TXXX", 0, at.TXXX(3, "TOTALTRACKS", "12"))), at.MP3Audio(5))
	if out := write(t, src, f, p); !bytes.Equal(out, want) {
		t.Errorf("got  %q\nwant %q", out[:200], want[:200])
	}
}
