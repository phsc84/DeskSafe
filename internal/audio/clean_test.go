package audio

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/phsc84/desksafe/internal/audiotag"
	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
)

func parse(t *testing.T, b []byte) *audiotag.File {
	t.Helper()
	f, err := audiotag.Read(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func has(changes []string, sub string) bool {
	return slices.ContainsFunc(changes, func(c string) bool { return strings.Contains(c, sub) })
}

func TestCleanMP3(t *testing.T) {
	src := slices.Concat(
		at.ID3Tag(3, 0, 64,
			at.ID3Frame(3, "TIT2", 0, at.Text(0, " Title ")),
			at.ID3Frame(3, "TPE1", 0, at.Text(0, "")),
			at.ID3Frame(3, "TXXX", 0, at.TXXX(0, "ALBUMARTIST", "Various")),
			at.ID3Frame(3, "TXXX", 0, at.TXXX(0, "MusicBrainz Album Id", "abc")),
			at.ID3Frame(3, "PRIV", 0, []byte("x\x00y")),
			at.ID3Frame(3, "COMM", 0, at.COMM(0, "eng", "", "remove me")),
		),
		at.MP3Audio(10),
		at.APE("Album=From APE", "Title=Other"),
		at.ID3v1("v1", "", "", "", "", 0, 255),
	)
	f := parse(t, src)
	o := DefaultCleanOptions(DefaultTagOptions)
	o.RemoveFields = []string{"comment"}
	o.RemoveBinaryFrames = true
	o.Smallest = true
	c := Clean(f, o)
	if !c.Changed {
		t.Fatal("not changed")
	}
	m := c.Plan.Meta
	want := map[string]string{"TITLE": "Title", "ALBUM ARTIST": "Various", "MusicBrainz Album Id": "abc", "ALBUM": "From APE"}
	for k, v := range want {
		if m.First(k) != v {
			t.Errorf("%s = %q, want %q", k, m.First(k), v)
		}
	}
	if m.Get("ARTIST") != nil || m.Get("COMMENT") != nil || len(m.Frames) != 0 {
		t.Errorf("not removed: %+v", m)
	}
	if c.Plan.ID3v2Version != 4 || c.Plan.APE || c.Plan.ID3v1 || c.Plan.Padding != audiotag.PadNone {
		t.Errorf("plan %+v", c.Plan)
	}
	for _, s := range []string{`TITLE: " Title " → "Title"`, "ARTIST removed (empty)", "ALBUMARTIST renamed to ALBUM ARTIST",
		"COMMENT removed", "binary frame", "ID3v2.3 → ID3v2.4", "APE removed", "ID3v1 removed", "padding 64 bytes → 0",
		`conflict: TITLE "Title" (ID3v2.3) vs "Other" (APE)`} {
		if !has(c.Changes, s) {
			t.Errorf("missing change %q in\n%s", s, strings.Join(c.Changes, "\n"))
		}
	}

	// Cleaning the cleaned file again changes nothing.
	var out bytes.Buffer
	if err := audiotag.Write(&out, bytes.NewReader(src), f, c.Plan); err != nil {
		t.Fatal(err)
	}
	if again := Clean(parse(t, out.Bytes()), o); again.Changed {
		t.Errorf("second clean changes: %v", again.Changes)
	}
}

func TestCleanKeepsWhatIsFine(t *testing.T) {
	src := slices.Concat(at.ID3Tag(4, 0, 100, at.ID3Frame(4, "TIT2", 0, at.Text(3, "Fine"))), at.MP3Audio(5))
	if c := Clean(parse(t, src), DefaultCleanOptions(DefaultTagOptions)); c.Changed {
		t.Errorf("clean file changed: %v", c.Changes)
	}
	// Without converting, a v2.3 tag stays v2.3.
	src = slices.Concat(at.ID3Tag(3, 0, 0, at.ID3Frame(3, "TIT2", 0, at.Text(0, "Fine"))), at.MP3Audio(5))
	o := DefaultCleanOptions(DefaultTagOptions)
	o.ConvertVersion = false
	if c := Clean(parse(t, src), o); c.Changed {
		t.Errorf("v2.3 file changed without conversion: %v", c.Changes)
	}
	o.ConvertVersion = true
	if c := Clean(parse(t, src), o); !c.Changed || !has(c.Changes, "ID3v2.3 → ID3v2.4") {
		t.Errorf("conversion: %+v", c)
	}
}

func TestCleanFLAC(t *testing.T) {
	src := slices.Concat(
		at.ID3Tag(3, 0, 0, at.ID3Frame(3, "TCOM", 0, at.Text(0, "Bach"))),
		at.FLAC(at.FLACAudio(500),
			at.Block{Type: audiotag.BlockPadding, Data: make([]byte, 4096)},
			at.Block{Type: audiotag.BlockVorbis, Data: at.Vorbis("v", "tracknumber=3/12", "artist=A", "ARTIST=A", "year=2001")},
		))
	f := parse(t, src)
	o := DefaultCleanOptions(DefaultTagOptions)
	o.Smallest = true
	c := Clean(f, o)
	m := c.Plan.Meta
	if m.First("TRACKNUMBER") != "3" || m.First("TOTALTRACKS") != "12" || !slices.Equal(m.Get("ARTIST"), []string{"A"}) ||
		m.First("DATE") != "2001" || m.First("COMPOSER") != "Bach" {
		t.Errorf("fields %+v", m.Fields)
	}
	for _, s := range []string{"tracknumber renamed to TRACKNUMBER", "TOTALTRACKS: 12", "year renamed to DATE",
		"ID3v2.3 removed", "padding 4 KB → 0", "metadata blocks put in order"} {
		if !has(c.Changes, s) {
			t.Errorf("missing change %q in\n%s", s, strings.Join(c.Changes, "\n"))
		}
	}
}
