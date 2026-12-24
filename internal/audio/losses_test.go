package audio

import (
	"testing"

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
