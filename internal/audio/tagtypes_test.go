package audio

import (
	"bytes"
	"slices"
	"testing"

	"github.com/phsc84/desksafe/internal/audiotag"
	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
)

// TestTagTypesKeepTheirValues: where the tags of an MP3 don't agree, a
// ReplayGain run and Edit tags change in each only what they are told to
// (RG-6a, ED-9, SF-2).
func TestTagTypesKeepTheirValues(t *testing.T) {
	src := slices.Concat(
		at.ID3Tag(4, 0, 0, at.ID3Frame(4, "TIT2", 0, at.Text(3, "Title")), at.ID3Frame(4, "TPE1", 0, at.Text(3, "Artist"))),
		at.MP3Audio(20),
		at.APE("Title=A longer title", "Mood=calm", "REPLAYGAIN_ALBUM_GAIN=-1.00 dB"),
		at.ID3v1("Old title", "", "", "", "", 0, 255))
	f := parse(t, src)
	gain, _ := GainPlan(f, Measurement{Gain: -3, Peak: 0.5}, DefaultTagOptions)
	noGain, removed := RemovePlan(f, DefaultTagOptions)
	if !slices.Equal(removed, []string{"REPLAYGAIN_ALBUM_GAIN"}) {
		t.Errorf("removed %v", removed)
	}
	edited, _, err := EditPlan(f, Edit{Fields: []FieldEdit{{Name: "ARTIST", Values: []string{"Other"}}}}, DefaultTagOptions)
	if err != nil {
		t.Fatal(err)
	}
	type fields map[string]string
	for name, c := range map[string]struct {
		plan audiotag.Plan
		want map[audiotag.Kind]fields
	}{
		"gain": {gain, map[audiotag.Kind]fields{
			audiotag.ID3v2: {"TITLE": "Title", "ARTIST": "Artist", "MOOD": "", FieldTrackGain: "-3.00 dB"},
			audiotag.APE:   {"TITLE": "A longer title", "ARTIST": "", "MOOD": "calm", FieldTrackGain: "-3.00 dB", "REPLAYGAIN_ALBUM_GAIN": "-1.00 dB"},
			audiotag.ID3v1: {"TITLE": "Old title", "ARTIST": ""},
		}},
		"remove": {noGain, map[audiotag.Kind]fields{
			audiotag.ID3v2: {"TITLE": "Title", "MOOD": ""},
			audiotag.APE:   {"TITLE": "A longer title", "MOOD": "calm", "REPLAYGAIN_ALBUM_GAIN": ""},
			audiotag.ID3v1: {"TITLE": "Old title"},
		}},
		"edit": {edited, map[audiotag.Kind]fields{
			audiotag.ID3v2: {"TITLE": "Title", "ARTIST": "Other", "MOOD": ""},
			audiotag.APE:   {"TITLE": "A longer title", "ARTIST": "Other", "MOOD": "calm"},
			audiotag.ID3v1: {"TITLE": "Old title", "ARTIST": "Other"},
		}},
	} {
		var out bytes.Buffer
		if err := audiotag.Write(&out, bytes.NewReader(src), f, c.plan); err != nil {
			t.Fatal(err)
		}
		hash, err := audiotag.AudioHash(bytes.NewReader(src), f)
		if err != nil {
			t.Fatal(err)
		}
		if err := audiotag.Verify(bytes.NewReader(out.Bytes()), int64(out.Len()), f.Format, hash, c.plan); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		g := parse(t, out.Bytes())
		if len(g.Tags) != 3 {
			t.Errorf("%s: tags %v", name, g.Labels())
		}
		for _, tag := range g.Tags {
			for field, v := range c.want[tag.Kind] {
				if got := tag.Meta.First(field); got != v {
					t.Errorf("%s: %s in %s is %q, want %q", name, field, tag.Label(), got, v)
				}
			}
		}
	}
}
