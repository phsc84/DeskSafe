package audio

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/phsc84/desksafe/internal/audiotag"
	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
)

// sineFLAC is a stereo 16-bit FLAC of a 1 kHz sine at level dBFS: its
// loudness is level LUFS (as EBU Tech 3341 case 1), so its track gain is
// −18 − level.
func sineFLAC(level float64, withMD5 bool, blocks ...at.Block) []byte {
	return at.EncodeFLAC(at.Sine(44100, 2, 16, 3, level), 2, 16, 44100, withMD5).File(blocks...)
}

func scan(t *testing.T, path string, o TagOptions, skip bool) (GainResult, Result, error) {
	t.Helper()
	var gr GainResult
	res, err := Apply(context.Background(), path, ScanAndWrite(o, skip, &gr), false, nil)
	return gr, res, err
}

func TestScanAndWriteFLAC(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "sine.flac", sineFLAC(-20, true,
		at.Block{Type: audiotag.BlockVorbis, Data: at.Vorbis("v", "TITLE=Sine", "replaygain_track_gain=+9.99 dB", "REPLAYGAIN_ALBUM_GAIN=-1.00 dB")}))
	gr, res, err := scan(t, p, DefaultTagOptions, false)
	if err != nil {
		t.Fatal(err)
	}
	ms := gr.Measurement
	if !gr.Measured || !res.Changed || math.Abs(ms.Loudness+20) > 0.1 || ms.NoMD5 {
		t.Fatalf("result %+v, %+v", gr, res)
	}
	if ms.GainText() != FormatGain(-18-ms.Loudness) || math.Abs(ms.Gain-2) > 0.1 {
		t.Errorf("gain %q", ms.GainText())
	}
	want := math.Round(math.Pow(10, -1)*32767) / 32768 // the sine's largest sample
	if math.Abs(ms.Peak-want) > 1e-6 {
		t.Errorf("peak %v, want %v", ms.Peak, want)
	}
	_, m, _ := readTag(t, p)
	if g := m.Get(FieldTrackGain); !slices.Equal(g, []string{ms.GainText()}) {
		t.Errorf("gain fields %v", g)
	}
	if m.First(FieldTrackPeak) != ms.PeakText() || m.First("TITLE") != "Sine" || m.First("REPLAYGAIN_ALBUM_GAIN") != "-1.00 dB" {
		t.Errorf("fields %+v", m.Fields)
	}
	for _, fl := range m.Fields {
		if fl.Name == "replaygain_track_gain" {
			t.Error("lower-case spelling kept")
		}
	}
	// A second run measures the same and writes nothing.
	before, _ := os.Stat(p)
	gr, res, err = scan(t, p, DefaultTagOptions, false)
	if err != nil || res.Changed || !gr.Measured {
		t.Fatalf("second run: %+v, %+v, %v", gr, res, err)
	}
	if now, _ := os.Stat(p); !now.ModTime().Equal(before.ModTime()) {
		t.Error("unchanged file was written")
	}
	// Skip files that already have ReplayGain (RG-2).
	gr, res, err = scan(t, p, DefaultTagOptions, true)
	if err != nil || res.Changed || !gr.Skipped || gr.Measured {
		t.Fatalf("skip: %+v, %+v, %v", gr, res, err)
	}
}

func TestScanNoMD5AndDamaged(t *testing.T) {
	dir := t.TempDir()
	p := writeFile(t, dir, "nomd5.flac", sineFLAC(-15, false))
	gr, _, err := scan(t, p, DefaultTagOptions, false)
	if err != nil || !gr.Measurement.NoMD5 {
		t.Fatalf("no MD5: %+v, %v", gr, err)
	}

	e := at.EncodeFLAC(at.Sine(44100, 2, 16, 1, -10), 2, 16, 44100, true)
	e.StreamInfo[25] ^= 1
	b := e.File()
	p = writeFile(t, dir, "md5.flac", b)
	if _, res, err := scan(t, p, DefaultTagOptions, false); !errors.Is(err, ErrMD5Mismatch) || res.Changed {
		t.Fatalf("mismatch: %v", err)
	}
	if got, _ := os.ReadFile(p); !slices.Equal(got, b) {
		t.Error("a damaged file was changed")
	}

	e = at.EncodeFLAC(at.Sine(44100, 2, 16, 1, -10), 2, 16, 44100, false)
	e.Frames[len(e.Frames)/2] ^= 0x55
	p = writeFile(t, dir, "frames.flac", e.File())
	if _, _, err := scan(t, p, DefaultTagOptions, false); err == nil || err.Error() == "" {
		t.Fatalf("damaged frames: %v", err)
	}
}

func TestScanSilence(t *testing.T) {
	dir := t.TempDir()
	var audio []byte
	for range 50 {
		audio = append(audio, at.Frame()...)
	}
	p := writeFile(t, dir, "silence.mp3", audio)
	if _, res, err := scan(t, p, DefaultTagOptions, false); !errors.Is(err, ErrNoLoudness) || res.Changed {
		t.Fatalf("silence: %v", err)
	}
	p = writeFile(t, dir, "silence.flac", at.EncodeFLAC(make([]int32, 44100*2), 2, 16, 44100, true).File())
	if _, _, err := scan(t, p, DefaultTagOptions, false); !errors.Is(err, ErrNoLoudness) {
		t.Fatalf("silent FLAC: %v", err)
	}
}

// TestScanMP3KeepsTags: an MP3 keeps its ID3v2 version and its APE and
// ID3v1 tags (RG-6a), gets TXXX frames in upper case and the same values
// in its APE tag (RG-6).
func TestScanMP3KeepsTags(t *testing.T) {
	sweep, err := os.ReadFile(filepath.Join("..", "audiodec", "testdata", "sweep.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	b := slices.Concat(sweep, at.APE("Title=Sweep"), at.ID3v1("Sweep", "", "", "", "", 0, 255))
	p := writeFile(t, t.TempDir(), "sweep.mp3", b)
	gr, res, err := scan(t, p, DefaultTagOptions, false) // ID3v2.4 by default
	if err != nil || !res.Changed {
		t.Fatalf("%+v, %+v, %v", gr, res, err)
	}
	f, m, _ := readTag(t, p)
	var kinds []string
	for _, tag := range f.Tags {
		kinds = append(kinds, tag.Label())
		if tag.Kind == audiotag.APE && tag.Meta.First(FieldTrackGain) != gr.Measurement.GainText() {
			t.Error("APE has no gain")
		}
	}
	if !slices.Equal(kinds, []string{"ID3v2.3", "APE", "ID3v1"}) {
		t.Errorf("tags %v", kinds)
	}
	if m.First(FieldTrackGain) != gr.Measurement.GainText() || m.First(FieldTrackPeak) != gr.Measurement.PeakText() {
		t.Errorf("fields %+v", m.Fields)
	}
	t.Logf("sweep.mp3: %.2f LUFS, gain %s, peak %s", gr.Measurement.Loudness, gr.Measurement.GainText(), gr.Measurement.PeakText())
}

func TestRemoveGain(t *testing.T) {
	dir := t.TempDir()
	tag := at.ID3Tag(4, 0, 32,
		at.ID3Frame(4, "TIT2", 0, at.Text(3, "Song")),
		at.ID3Frame(4, "TXXX", 0, at.TXXX(3, "replaygain_track_gain", "-3.00 dB")),
		at.ID3Frame(4, "TXXX", 0, at.TXXX(3, "REPLAYGAIN_ALBUM_PEAK", "0.900000")),
		at.ID3Frame(4, "RVA2", 0, []byte("track\x00\x01\x00\x00\x00")),
		at.ID3Frame(4, "TXXX", 0, at.TXXX(3, "iTunNORM", " 0000 0000")),
	)
	p := writeFile(t, dir, "rg.mp3", append(tag, at.MP3Audio(20)...))
	var removed []string
	res, err := Apply(context.Background(), p, RemoveGain(DefaultTagOptions, &removed), false, nil)
	if err != nil || !res.Changed {
		t.Fatal(err)
	}
	slices.Sort(removed)
	if !slices.Equal(removed, []string{"REPLAYGAIN_ALBUM_PEAK", "REPLAYGAIN_TRACK_GAIN", "RVA2"}) {
		t.Errorf("removed %v", removed)
	}
	f, m, _ := readTag(t, p)
	if HasGain(f) || m.Get("REPLAYGAIN_ALBUM_PEAK") != nil || m.First("TITLE") != "Song" || m.First("ITUNNORM") == "" {
		t.Errorf("fields %+v", m.Fields)
	}
	for _, fr := range m.Frames {
		if fr.ID == "RVA2" {
			t.Error("RVA2 kept")
		}
	}
	// Nothing left to remove: not written.
	res, err = Apply(context.Background(), p, RemoveGain(DefaultTagOptions, &removed), false, nil)
	if err != nil || res.Changed || len(removed) != 0 {
		t.Fatalf("again: %+v, %v, %v", res, removed, err)
	}
}

func TestFormat(t *testing.T) {
	for _, c := range []struct {
		g    float64
		want string
	}{{-7.234, "-7.23 dB"}, {2.1, "2.10 dB"}, {-0.001, "0.00 dB"}, {0, "0.00 dB"}, {12.345, "12.35 dB"}} {
		if got := FormatGain(c.g); got != c.want {
			t.Errorf("FormatGain(%v) = %q, want %q", c.g, got, c.want)
		}
	}
	if FormatPeak(1.0123456) != "1.012346" || FormatPeak(0.5) != "0.500000" {
		t.Error("FormatPeak")
	}
}

func TestScanCancel(t *testing.T) {
	b := sineFLAC(-20, true)
	p := writeFile(t, t.TempDir(), "c.flac", b)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var gr GainResult
	if _, err := Apply(ctx, p, ScanAndWrite(DefaultTagOptions, false, &gr), false, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if got, _ := os.ReadFile(p); !slices.Equal(got, b) {
		t.Error("cancelled file changed")
	}
	noTemp(t, p)
}
