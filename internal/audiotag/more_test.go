package audiotag

import (
	"bytes"
	"strings"
	"testing"

	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
)

// TestUnchangedIsIdentical: a plan with what a file has already gives the same bytes: the order of the frames,
// their encoding, and pictures whatever their type (AT-11).
func TestUnchangedIsIdentical(t *testing.T) {
	jpg := "\xFF\xD8\xFFpicture"
	for name, src := range map[string][]byte{
		"picture first, UTF-16 where Latin-1 would do": cat(at.ID3Tag(3, 0, 0,
			at.ID3Frame(3, "APIC", 0, at.APIC("image/jpeg", 3, "d", []byte(jpg))),
			at.ID3Frame(3, "TIT2", 0, at.Text(1, "Title")),
			at.ID3Frame(3, "TMOO", 0, at.Text(1, "calm")),
			at.ID3Frame(3, "PRIV", 0, []byte("x\x00y")),
			at.ID3Frame(3, "TPE1", 0, at.Text(0, "Artist"))), at.MP3Audio(5)),
		"a picture of another kind": cat(at.ID3Tag(4, 0, 0, at.ID3Frame(4, "TIT2", 0, at.Text(3, "T"))), at.MP3Audio(5),
			rawAPE(APEItem{"Cover Art (Artist)", apeBinary, []byte("a.jpg\x00" + jpg)})),
	} {
		f := mustRead(t, src)
		p := f.PlanKeeping(func(*Metadata) {})
		p.ID3v2Version, p.APE, p.Padding = f.Tags[0].Version, f.Has(APE), PadNone
		if out := write(t, src, f, p); !bytes.Equal(out, src) {
			t.Errorf("%s:\n%q\n%q", name, out[:min(300, len(out))], src[:300])
		}
	}
}

// TestSizesOfV23: the sizes of v2.3 are plain numbers, also those that look like the ones of v2.4.
func TestSizesOfV23(t *testing.T) {
	long := strings.Repeat("x", 0x0201)
	src := cat(at.ID3Tag(3, 0, 0, at.ID3Frame(3, "TIT2", 0, at.Text(0, long)), at.ID3Frame(3, "TPE1", 0, at.Text(0, "Artist"))), at.MP3Audio(5))
	m := mustRead(t, src).Tags[0].Meta
	if m.First(FieldTitle) != long || m.First(FieldArtist) != "Artist" {
		t.Errorf("title of %d characters, artist %q", len(m.First(FieldTitle)), m.First(FieldArtist))
	}
}

func TestSmallThings(t *testing.T) {
	if p, ok := apePicture("Cover Art (Back)", []byte("\x00\xFF\xD8\xFFx")); !ok || p.Type != PictureBack || len(p.Data) != 4 {
		t.Errorf("a picture without a file name: %+v %v", p, ok)
	}
	for _, bad := range []string{"Title", "Cover Art (Front)"} {
		if _, ok := apePicture(bad, []byte("no end of a name")); ok {
			t.Errorf("%s is a picture", bad)
		}
	}
	src := cat(at.ID3Tag(4, 0, 0, at.ID3Frame(4, "TIT2", 0, at.Text(3, "One"))), at.MP3Audio(5), at.APE("Title=Two", "Mood=a"), at.ID3v1("Three", "", "", "", "", 0, 255))
	_, c := mustRead(t, src).Merged()
	if len(c) != 2 || c[0].KeptIn != "ID3v2.4" || c[0].DroppedIn != "APE" || c[1].KeptIn != "ID3v2.4" || c[1].DroppedIn != "ID3v1" {
		t.Errorf("%+v", c)
	}
}
