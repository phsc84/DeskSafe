package audio

import (
	"testing"

	"github.com/phsc84/desksafe/internal/audiotag"
	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
)

// TestCleanSaysWhatIsLost: the preview names what the new tags can't hold (CL-6, SF-3).
func TestCleanSaysWhatIsLost(t *testing.T) {
	picture := func(s string) []byte { return at.APIC("image/jpeg", 3, "", []byte("\xFF\xD8\xFF"+s)) }
	src := at.ID3Tag(4, 0, 0,
		at.ID3Frame(4, "TDRC", 0, at.Text(3, "2020-05")),
		at.ID3Frame(4, "TIPL", 0, at.Text(3, "producer", "P")),
		at.ID3Frame(4, "APIC", 0, picture("one")))
	src = append(src, at.ID3Tag(4, 0, 0, at.ID3Frame(4, "APIC", 0, picture("two")))...)
	f := parse(t, append(src, at.MP3Audio(10)...))
	tags := DefaultTagOptions
	tags.ID3v2Version = 3
	o := DefaultCleanOptions(tags)
	c := Clean(f, o)
	for _, want := range []string{"TIPL removed", `DATE: "2020-05" → "2020"`, "has another picture than"} {
		if !has(c.Changes, want) {
			t.Errorf("%q isn't in %q", want, c.Changes)
		}
	}
	o.RemovePictures = true
	if c := Clean(f, o); has(c.Changes, "another picture") {
		t.Errorf("a conflict of pictures that are removed: %q", c.Changes)
	}
}

// TestCleanNamesConflictOfRenamedField: the values that tags don't agree on are named, too, when the field gets
// its standard name (CL-3, SF-35).
func TestCleanNamesConflictOfRenamedField(t *testing.T) {
	src := at.FLAC(at.FLACAudio(50), at.Block{Type: audiotag.BlockVorbis, Data: at.Vorbis("v", "ALBUMARTIST=One")})
	f := parse(t, append(src, at.APE("ALBUMARTIST=Two", "Title=")...))
	if c := Clean(f, DefaultCleanOptions(DefaultTagOptions)); !has(c.Changes, `conflict: ALBUMARTIST "One" (Vorbis) vs "Two" (APE)`) {
		t.Errorf("%q", c.Changes)
	}
	o := DefaultCleanOptions(DefaultTagOptions)
	o.StandardNames = false
	if c := Clean(f, o); !has(c.Changes, `vs "Two" (APE)`) {
		t.Errorf("names kept: %q", c.Changes)
	}
	o.RemoveFields = []string{"albumartist"}
	if c := Clean(f, o); has(c.Changes, "conflict") {
		t.Errorf("a conflict of a field that goes: %q", c.Changes)
	}
}
