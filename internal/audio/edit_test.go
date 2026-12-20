package audio

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"slices"
	"testing"

	"github.com/phsc84/desksafe/internal/audiotag"
	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
)

func pngData(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestFieldName(t *testing.T) {
	for in, want := range map[string]string{"title": "TITLE", " Album Artist ": "ALBUM ARTIST", "MY_FIELD 2": "MY_FIELD 2"} {
		if got, err := FieldName(in); got != want || err != nil {
			t.Errorf("FieldName(%q) = %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "A=B", "Ünicode", "x/y", string(make([]byte, 65))} {
		if _, err := FieldName(bad); !errors.Is(err, ErrFieldName) {
			t.Errorf("FieldName(%q) accepted", bad)
		}
	}
}

func TestLoadCover(t *testing.T) {
	p, err := LoadCover(pngData(t, 30, 20))
	if err != nil || p.MIME != "image/png" || p.Width != 30 || p.Height != 20 || p.Type != audiotag.PictureFront {
		t.Fatalf("%+v, %v", p, err)
	}
	if _, err := LoadCover([]byte("GIF89a....")); err == nil {
		t.Error("GIF accepted")
	}
	if _, err := LoadCover(make([]byte, MaxPicture+1)); err == nil {
		t.Error("too large accepted")
	}
}

func TestEditFLAC(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "a.flac", at.FLAC(at.FLACAudio(500),
		at.Block{Type: audiotag.BlockVorbis, Data: at.Vorbis("v", "TITLE=Old", "ARTIST=A", "ARTIST=B", "COMMENT=x", "CUSTOM=keep")},
		at.Block{Type: audiotag.BlockPicture, Data: at.FLACPicture(3, "image/jpeg", "", at.JPEG)},
		at.Block{Type: audiotag.BlockPicture, Data: at.FLACPicture(4, "image/jpeg", "back", at.JPEG)},
	))
	_, _, hash := readTag(t, p)
	cover, err := LoadCover(pngData(t, 8, 8))
	if err != nil {
		t.Fatal(err)
	}
	e := Edit{
		Fields: []FieldEdit{
			{Name: "title", Values: []string{"New"}},
			{Name: "ARTIST", Values: []string{"X", " ", "Y "}},
			{Name: "COMMENT"},                         // removed
			{Name: "My Field", Values: []string{"1"}}, // added (ED-3)
		},
		Cover: cover,
	}
	res, err := Apply(context.Background(), p, EditTags(e, DefaultTagOptions), false, nil)
	if err != nil || !res.Changed {
		t.Fatalf("%+v, %v", res, err)
	}
	_, m, h := readTag(t, p)
	if h != hash {
		t.Error("audio changed")
	}
	if m.First("TITLE") != "New" || !slices.Equal(m.Get("ARTIST"), []string{"X", "Y"}) || m.Get("COMMENT") != nil ||
		m.First("MY FIELD") != "1" || m.First("CUSTOM") != "keep" {
		t.Errorf("fields %+v", m.Fields)
	}
	if len(m.Pictures) != 2 || m.Pictures[0].Type != 3 || m.Pictures[0].MIME != "image/png" || m.Pictures[0].Width != 8 || m.Pictures[1].Type != 4 {
		t.Errorf("pictures %+v", m.Pictures)
	}
	// The same edit again changes nothing.
	if res, err := Apply(context.Background(), p, EditTags(e, DefaultTagOptions), false, nil); err != nil || res.Changed {
		t.Fatalf("again: %+v, %v", res, err)
	}
	// Remove the back cover by type, then all pictures.
	if _, err := Apply(context.Background(), p, EditTags(Edit{RemoveTypes: []uint8{4}}, DefaultTagOptions), false, nil); err != nil {
		t.Fatal(err)
	}
	if _, m, _ := readTag(t, p); len(m.Pictures) != 1 || m.Pictures[0].Type != 3 {
		t.Errorf("after removing the back cover: %+v", m.Pictures)
	}
	if _, err := Apply(context.Background(), p, EditTags(Edit{RemovePictures: true}, DefaultTagOptions), false, nil); err != nil {
		t.Fatal(err)
	}
	if _, m, _ := readTag(t, p); len(m.Pictures) != 0 {
		t.Errorf("pictures left: %d", len(m.Pictures))
	}
}

// TestEditMP3KeepsVersion: an ID3v2.3 file stays ID3v2.3 (ED-9), multiple
// values are joined there (AT-9).
func TestEditMP3KeepsVersion(t *testing.T) {
	p := writeFile(t, t.TempDir(), "a.mp3", mp3("Old"))
	e := Edit{Fields: []FieldEdit{{Name: "TITLE", Values: []string{"New"}}, {Name: "TRACKNUMBER", Values: []string{"3"}},
		{Name: "TOTALTRACKS", Values: []string{"12"}}}}
	if _, err := Apply(context.Background(), p, EditTags(e, DefaultTagOptions), false, nil); err != nil {
		t.Fatal(err)
	}
	f, m, _ := readTag(t, p)
	if l := f.Labels(); !slices.Equal(l, []string{"ID3v2.3"}) {
		t.Errorf("tags %v", l)
	}
	if m.First("TITLE") != "New" || m.First("TRACKNUMBER") != "3" || m.First("TOTALTRACKS") != "12" {
		t.Errorf("fields %+v", m.Fields)
	}
}

func TestEditBadName(t *testing.T) {
	p := writeFile(t, t.TempDir(), "a.mp3", mp3("Old"))
	_, err := Apply(context.Background(), p, EditTags(Edit{Fields: []FieldEdit{{Name: "A=B", Values: []string{"x"}}}}, DefaultTagOptions), false, nil)
	if !errors.Is(err, ErrFieldName) {
		t.Fatalf("err = %v", err)
	}
}
