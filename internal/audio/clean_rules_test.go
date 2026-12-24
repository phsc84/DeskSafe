package audio

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/phsc84/desksafe/internal/audiotag"
	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
)

func TestCleanAddsTags(t *testing.T) {
	o := DefaultCleanOptions(TagOptions{ID3v2Version: 3, APE: true, ID3v1: true})
	c := Clean(parse(t, slices.Concat(at.MP3Audio(5), at.Lyrics3v2(), at.ID3v1("Title", "", "", "", "", 0, 255))), o)
	if !c.Plan.APE || !c.Plan.ID3v1 || c.Plan.ID3v2Version != 3 {
		t.Errorf("plan %+v", c.Plan)
	}
	for _, s := range []string{"ID3v2.3 added", "APE added", "Lyrics3 removed"} {
		if !has(c.Changes, s) {
			t.Errorf("missing %q in %q", s, c.Changes)
		}
	}
	if has(c.Changes, "ID3v1") {
		t.Errorf("ID3v1 was there: %q", c.Changes)
	}
	if c = Clean(parse(t, slices.Concat(at.MP3Audio(5), at.APE("Title=x"))), o); !has(c.Changes, "ID3v1 added") || has(c.Changes, "APE added") {
		t.Errorf("with APE: %q", c.Changes)
	}
	o.APE = APEKeep // only where there is one
	if c = Clean(parse(t, at.MP3Audio(5)), o); c.Plan.APE {
		t.Error("APE is written to a file that had none")
	}
}

// TestCleanMergesNames: fields that get the same name become one.
func TestCleanMergesNames(t *testing.T) {
	src := at.FLAC(at.FLACAudio(100), at.Block{Type: audiotag.BlockVorbis, Data: at.Vorbis("v", "DATE=2001", "YEAR=2001", "YEAR=2002", "GENRE=", "MOOD=calm")})
	o := DefaultCleanOptions(DefaultTagOptions)
	if m := Clean(parse(t, src), o).Plan.Meta; !slices.Equal(m.Get("DATE"), []string{"2001", "2002"}) || m.Get("GENRE") != nil || len(m.Fields) != 2 {
		t.Errorf("%+v", m.Fields)
	}
	o.Dedupe, o.RemoveEmpty = false, false
	if m := Clean(parse(t, src), o).Plan.Meta; !slices.Equal(m.Get("DATE"), []string{"2001", "2001", "2002"}) || !slices.Equal(m.Get("GENRE"), []string{""}) {
		t.Errorf("without the rules: %+v", m.Fields)
	}
}

func TestCleanRemovesPictures(t *testing.T) {
	pic := at.Block{Type: audiotag.BlockPicture, Data: at.FLACPicture(3, "image/jpeg", "", at.JPEG)}
	f := parse(t, at.FLAC(at.FLACAudio(100), pic, pic))
	o := DefaultCleanOptions(DefaultTagOptions)
	o.RemovePictures = true
	if c := Clean(f, o); !c.Changed || len(c.Plan.Meta.Pictures) != 0 || !has(c.Changes, "2 picture(s) removed") {
		t.Errorf("%+v", c)
	}
}

func TestCleanDuplicateTags(t *testing.T) {
	id3 := func(title string) []byte { return at.ID3Tag(4, 0, 0, at.ID3Frame(4, "TIT2", 0, at.Text(3, title))) }
	o := DefaultCleanOptions(DefaultTagOptions)
	c := Clean(parse(t, slices.Concat(id3("Title"), id3(" Title"), at.MP3Audio(5))), o)
	if !c.Changed || !has(c.Changes, "duplicate tags merged") {
		t.Errorf("ID3v2: %+v", c)
	}
	if has(c.Changes, "conflict") {
		t.Errorf("only a space differs: %q", c.Changes)
	}
	comment := func(s string) at.Block {
		return at.Block{Type: audiotag.BlockVorbis, Data: at.Vorbis("v", s)}
	}
	if c = Clean(parse(t, at.FLAC(at.FLACAudio(100), comment("A=1"), comment("B=2"))), o); !c.Changed || !has(c.Changes, "duplicate tags merged") {
		t.Errorf("FLAC: %+v", c)
	}
}

// TestCleanSaysSomething: a change without a rule of its own is named, too.
func TestCleanSaysSomething(t *testing.T) {
	// Twice the same frame of another program: reading merges it.
	priv := at.ID3Frame(4, "PRIV", 0, []byte("x\x00y"))
	f := parse(t, slices.Concat(at.ID3Tag(4, 0, 0, at.ID3Frame(4, "TIT2", 0, at.Text(3, "T")), priv, priv), at.MP3Audio(5)))
	if c := Clean(f, DefaultCleanOptions(DefaultTagOptions)); !c.Changed || !slices.Equal(c.Changes, []string{"tags rewritten"}) {
		t.Errorf("%v %q", c.Changed, c.Changes)
	}
}

func TestSplit(t *testing.T) {
	for in, want := range map[string][3]string{ // number, total before, total after
		"3/12":  {"3", "", "12"},
		"3/":    {"3", "", ""},
		"3 / 4": {"3", "12", "12"},
		"3":     {"3", "", ""},
	} {
		m := &audiotag.Metadata{Fields: []audiotag.Field{{Name: "TRACKNUMBER", Values: []string{in}}}}
		if want[1] != "" {
			m.Set("TOTALTRACKS", want[1])
		}
		c := &cleaner{m: m}
		c.split("TRACKNUMBER", "TOTALTRACKS")
		if m.First("TRACKNUMBER") != want[0] || m.First("TOTALTRACKS") != want[2] || (len(c.changes) > 0) != (in != "3") {
			t.Errorf("%q: %+v, %q", in, m.Fields, c.changes)
		}
	}
}

// TestSplitSeveral: a field with more values isn't one number, and none of them may go without a word (SF-12).
func TestSplitSeveral(t *testing.T) {
	m := &audiotag.Metadata{Fields: []audiotag.Field{{Name: "TRACKNUMBER", Values: []string{"3/12", "4"}}}}
	c := &cleaner{m: m}
	if c.split("TRACKNUMBER", "TOTALTRACKS"); !slices.Equal(m.Get("TRACKNUMBER"), []string{"3/12", "4"}) || m.Get("TOTALTRACKS") != nil || len(c.changes) > 0 {
		t.Errorf("%+v, %q", m.Fields, c.changes)
	}
}

func TestSize(t *testing.T) {
	for n, want := range map[int64]string{0: "0 bytes", 1023: "1023 bytes", 1024: "1 KB", 1<<20 - 1: "1023 KB", 3 << 19: "1.5 MB"} {
		if got := Size(n); got != want {
			t.Errorf("%d: %s, not %s", n, got, want)
		}
	}
}

func TestScanWithoutSamples(t *testing.T) {
	p := writeFile(t, t.TempDir(), "none.flac", at.EncodeFLAC(nil, 2, 16, 44100, false).File())
	if _, res, err := scan(t, p, DefaultTagOptions, false); err == nil || res.Changed {
		t.Errorf("%+v %v", res, err)
	}
	// A rate that loudness isn't defined for.
	p = writeFile(t, t.TempDir(), "rate.flac", at.EncodeFLAC(at.Sine(4000, 1, 16, 1, -10), 1, 16, 4000, false).File())
	if _, res, err := scan(t, p, DefaultTagOptions, false); err == nil || res.Changed {
		t.Errorf("4 kHz: %+v %v", res, err)
	}
}

func TestListFolders(t *testing.T) {
	if _, err := List(t.Context(), filepath.Join(t.TempDir(), "gone"), MaxFiles); !os.IsNotExist(err) {
		t.Errorf("no such folder: %v", err)
	}
	dir := t.TempDir()
	writeFile(t, dir, "a.mp3", nil)
	if err := os.Symlink(filepath.Join(dir, "a.mp3"), filepath.Join(dir, "link.mp3")); err != nil {
		t.Skip("no links without developer mode:", err)
	}
	if got, err := List(t.Context(), dir, MaxFiles); err != nil || len(got) != 1 {
		t.Errorf("a link is listed: %+v %v", got, err)
	}
}
