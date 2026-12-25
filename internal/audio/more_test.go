package audio

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/gif"
	"image/jpeg"
	"io"
	"os"
	"slices"
	"testing"

	"github.com/phsc84/desksafe/internal/audiotag"
	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
)

// TestApplyChecks: a new file that doesn't hold what was intended never replaces the original (AU-5).
func TestApplyChecks(t *testing.T) {
	flac := at.FLAC(at.FLACAudio(1000), at.Block{Type: audiotag.BlockVorbis, Data: at.Vorbis("v", "TITLE=x")})
	p := writeFile(t, t.TempDir(), "a.flac", flac)
	_, err := Apply(context.Background(), p, func(_ context.Context, _ io.ReaderAt, f *audiotag.File) (audiotag.Plan, bool, error) {
		m, _ := f.Merged()
		m.Set("A=B", "read back as the field A") // no name for a Vorbis comment
		return audiotag.Plan{Meta: m}, true, nil
	}, false, nil)
	if !errors.Is(err, audiotag.ErrCheck) {
		t.Errorf("%v", err)
	}
	if b, _ := os.ReadFile(p); !bytes.Equal(b, flac) {
		t.Error("the original has changed")
	}
	noTemp(t, p)
}

// TestApplySweeps: what a crash of a folder run left in the folder goes, too (DLG-2a).
func TestApplySweeps(t *testing.T) {
	dir := t.TempDir()
	left := writeFile(t, dir, ".desksafe-123.tmp", []byte("x"))
	p := writeFile(t, dir, "a.mp3", mp3("Old"))
	if _, err := Apply(context.Background(), p, setTitle("New"), false, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(left); !os.IsNotExist(err) {
		t.Errorf("%v", err)
	}
}

// TestUndoTrailingTags: tags at the end come back, too (AU-9).
func TestUndoTrailingTags(t *testing.T) {
	src := slices.Concat(mp3("Old"), at.APE("Title=Old", "Mood=calm"), at.ID3v1("Old", "", "", "", "", 0, 255))
	p := writeFile(t, t.TempDir(), "a.mp3", src)
	u := NewUndo(t.TempDir())
	if _, err := Apply(context.Background(), p, setTitle("New"), false, u); err != nil {
		t.Fatal(err)
	}
	if err := restoreOne(t, u); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); !bytes.Equal(b, src) {
		t.Errorf("%d bytes instead of %d, or others", len(b), len(src))
	}
}

func TestCleanNotes(t *testing.T) {
	o := DefaultCleanOptions(DefaultTagOptions)
	flac := parse(t, at.FLAC(at.FLACAudio(300), at.Block{Type: audiotag.BlockVorbis, Data: at.Vorbis("v", "TITLE= x ")}))
	if c := Clean(flac, o); !c.Changed || has(c.Changes, "duplicate") {
		t.Errorf("FLAC: %q", c.Changes)
	}
	// Only a picture in an APE tag: it moves into a new ID3v2 tag.
	picture := parse(t, append(at.MP3Audio(10), apeWith("Cover Art (Front)", 2, "a.jpg\x00\xFF\xD8\xFFx")...))
	c := Clean(picture, o)
	if !has(c.Changes, "ID3v2.4 added") || len(c.Plan.Meta.Pictures) != 1 {
		t.Errorf("picture: %q", c.Changes)
	}
	// Binary items go when the user says so, also from an APE tag that stays.
	o.APE, o.RemoveBinaryFrames = APEKeep, true
	binary := parse(t, append(at.MP3Audio(10), apeWith("Dump", 2, "\x01\x02")...))
	if c := Clean(binary, o); len(c.Plan.Meta.Items) != 0 || !has(c.Changes, "1 binary frame(s) removed") {
		t.Errorf("binary: %q", c.Changes)
	}
	if a, b := standardName(audiotag.MP3, "MusicBrainz Id"), standardName(audiotag.FLAC, "musicbrainz_id"); a != "MusicBrainz Id" || b != "MUSICBRAINZ_ID" {
		t.Errorf("%q %q", a, b)
	}
}

// apeWith is an APEv2 tag with one item of the given flags.
func apeWith(key string, flags byte, value string) []byte {
	b := at.APE(key + "=" + value)
	b[32+4] = flags
	return b
}

func TestKeepsVersion(t *testing.T) {
	tags := DefaultTagOptions
	for _, v := range []int{3, 4} {
		tags.ID3v2Version = 7 - v // the other one
		f := parse(t, append(at.ID3Tag(v, 0, 0, at.ID3Frame(v, "TIT2", 0, at.Text(0, "x"))), at.MP3Audio(5)...))
		if p := keepPlan(f, tags, func(*audiotag.Metadata) {}); p.ID3v2Version != v {
			t.Errorf("v2.%d becomes v2.%d", v, p.ID3v2Version)
		}
	}
	tags.ID3v2Version = 4 // lacks the frames of v2.2 for volume and time, and nothing would say so (SF-45)
	v22 := parse(t, append(at.ID3Tag(2, 0, 0, at.ID3v22Frame("TT2", at.Text(0, "x")), at.ID3v22Frame("TIM", at.Text(0, "1230"))), at.MP3Audio(5)...))
	p := keepPlan(v22, tags, func(*audiotag.Metadata) {})
	if l := p.Losses(audiotag.MP3); p.ID3v2Version != 3 || len(l) > 0 {
		t.Errorf("v2.2 becomes v2.%d and loses %v", p.ID3v2Version, l)
	}
}

func TestCoverFormats(t *testing.T) {
	im := image.NewGray(image.Rect(0, 0, 4, 3))
	var j, g bytes.Buffer
	jpeg.Encode(&j, im, nil) //nolint:errcheck
	gif.Encode(&g, im, nil)  //nolint:errcheck
	if p, err := LoadCover(j.Bytes()); err != nil || p.MIME != "image/jpeg" || p.Depth != 24 {
		t.Errorf("%+v %v", p, err)
	}
	if _, err := LoadCover(g.Bytes()); err == nil {
		t.Error("a GIF is accepted")
	}
}
