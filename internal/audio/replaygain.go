package audio

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"

	"github.com/phsc84/desksafe/internal/audiodec"
	"github.com/phsc84/desksafe/internal/audiotag"
	"github.com/phsc84/desksafe/internal/loudness"
)

// ReplayGain fields (RG-6) and the older ID3v2 frames Remove deletes (RG-1).
const (
	FieldTrackGain = "REPLAYGAIN_TRACK_GAIN"
	FieldTrackPeak = "REPLAYGAIN_TRACK_PEAK"
	rgPrefix       = "REPLAYGAIN_"
)

var rgFrames = []string{"RVA2", "RGAD"}

// Reference is the loudness ReplayGain 2.0 aims at (RG-4).
const Reference = -18.0

// Errors of a measurement (RG-8).
var (
	ErrMD5Mismatch = errors.New("audio data damaged: MD5 mismatch")
	ErrNoLoudness  = errors.New("silent or shorter than 0.4 s: nothing to measure")
)

// Measurement is the result of measuring one file.
type Measurement struct {
	Loudness float64 // LUFS
	Gain     float64 // dB, Reference − Loudness
	Peak     float64 // sample peak, 1 is full scale
	NoMD5    bool    // a FLAC without an MD5 to check (RG-8)
	Seconds  float64
}

// GainText and PeakText are the values as written (RG-4).
func (m Measurement) GainText() string { return FormatGain(m.Gain) }
func (m Measurement) PeakText() string { return FormatPeak(m.Peak) }

// FormatGain writes a gain with two decimals, as "-7.23 dB" or "2.10 dB".
func FormatGain(g float64) string {
	s := fmt.Sprintf("%.2f dB", g)
	if s == "-0.00 dB" {
		s = "0.00 dB"
	}
	return s
}

// FormatPeak writes a peak with six decimals.
func FormatPeak(p float64) string { return fmt.Sprintf("%.6f", p) }

// Measure decodes the audio of f, read from src, and measures its track
// gain and sample peak (RG-3, RG-4, RG-7). A FLAC whose MD5 doesn't match
// or that has damaged frames fails (RG-8).
func Measure(ctx context.Context, src io.ReaderAt, f *audiotag.File) (Measurement, error) {
	var meter *loudness.Meter
	res, err := audiodec.Decode(ctx, src, f, func(info audiodec.Info, s []float32) error {
		if meter == nil {
			var err error
			if meter, err = loudness.New(info.SampleRate, loudness.Weights(info.Channels)); err != nil {
				return fmt.Errorf("%w: %d channels at %d Hz", audiodec.ErrDecode, info.Channels, info.SampleRate)
			}
		}
		meter.Add(s)
		return nil
	})
	if err != nil {
		return Measurement{}, err
	}
	switch {
	case res.MD5 == audiodec.MD5Mismatch:
		return Measurement{}, ErrMD5Mismatch
	case res.Damaged > 0:
		return Measurement{}, fmt.Errorf("audio data damaged: %d damaged frames", res.Damaged)
	case meter == nil:
		return Measurement{}, ErrNoLoudness
	}
	l := meter.Loudness()
	if math.IsInf(l, -1) {
		return Measurement{}, ErrNoLoudness
	}
	return Measurement{
		Loudness: l,
		Gain:     Reference - l,
		Peak:     meter.Peak(),
		NoMD5:    f.Format == audiotag.FLAC && res.MD5 == audiodec.MD5None,
		Seconds:  meter.Duration(),
	}, nil
}

// Existing returns the track gain and peak the file has now, as written
// ("" when there is none).
func Existing(f *audiotag.File) (gain, peak string) {
	m, _ := f.Merged()
	return strings.TrimSpace(m.First(FieldTrackGain)), strings.TrimSpace(m.First(FieldTrackPeak))
}

// HasGain reports whether the file has a track gain (RG-2's option).
func HasGain(f *audiotag.File) bool {
	g, _ := Existing(f)
	return g != ""
}

// keepPlan is the plan of a ReplayGain write (RG-6a): the file keeps its
// tag types, in each its own values except for what change does, and its
// ID3v2 version; the Tag options decide only what a file
// doesn't have yet (the ID3v2 version of an MP3 without ID3v2, an APEv2 or
// ID3v1 tag to add) and the padding (AU-8). Converting tags is the job of
// Clean up tags. v2.2, which nothing writes any more, becomes v2.3: v2.4 lacks
// some of its frames, and this page names no losses (SF-45).
func keepPlan(f *audiotag.File, t TagOptions, change func(*audiotag.Metadata)) audiotag.Plan {
	p := f.PlanKeeping(change)
	p.Padding = t.Padding
	if f.Format != audiotag.MP3 {
		return p
	}
	p.ID3v2Version = t.ID3v2Version
	for _, tag := range f.Tags {
		if tag.Kind == audiotag.ID3v2 {
			p.ID3v2Version = max(tag.Version, 3)
			break
		}
	}
	p.APE = t.APE || f.Has(audiotag.APE)
	p.ID3v1 = t.ID3v1 || f.Has(audiotag.ID3v1)
	return p
}

// GainPlan writes the track gain and peak of m into f's tags (RG-6):
// REPLAYGAIN_TRACK_GAIN and REPLAYGAIN_TRACK_PEAK, in upper case, replacing
// any spelling the file had. Album fields stay as they are. changed is
// false when the file already holds exactly these values.
func GainPlan(f *audiotag.File, ms Measurement, t TagOptions) (audiotag.Plan, bool) {
	p := keepPlan(f, t, func(m *audiotag.Metadata) {
		m.Delete(FieldTrackGain)
		m.Delete(FieldTrackPeak)
		m.Set(FieldTrackGain, ms.GainText())
		m.Set(FieldTrackPeak, ms.PeakText())
	})
	return p, !f.Matches(p)
}

// GainResult is what ScanAndWrite did to one file, for the row (RG-10).
type GainResult struct {
	Skipped     bool // it has ReplayGain and the option skips such files (RG-2)
	Measured    bool
	Measurement Measurement
}

// ScanAndWrite is the Change of Scan and write (RG-1): measure, then write
// the track gain and peak. It fills out; the values are written only after
// the whole file was decoded (RG-10).
func ScanAndWrite(t TagOptions, skipExisting bool, out *GainResult) Change {
	return func(ctx context.Context, src io.ReaderAt, f *audiotag.File) (audiotag.Plan, bool, error) {
		if skipExisting && HasGain(f) {
			out.Skipped = true
			return audiotag.Plan{}, false, nil
		}
		ms, err := Measure(ctx, src, f)
		if err != nil {
			return audiotag.Plan{}, false, err
		}
		out.Measured, out.Measurement = true, ms
		p, changed := GainPlan(f, ms, t)
		return p, changed, nil
	}
}

// RemoveGain is the Change of Remove ReplayGain (RG-1); removed gets what
// was removed.
func RemoveGain(t TagOptions, removed *[]string) Change {
	return func(_ context.Context, _ io.ReaderAt, f *audiotag.File) (audiotag.Plan, bool, error) {
		p, r := RemovePlan(f, t)
		*removed = r
		return p, len(r) > 0, nil
	}
}

// RemovePlan removes all REPLAYGAIN_* fields and the RVA2 and RGAD frames
// (RG-1). It returns what it removes; nothing means the file stays as it
// is. iTunes' iTunNORM comment isn't touched.
func RemovePlan(f *audiotag.File, t TagOptions) (audiotag.Plan, []string) {
	var removed []string
	remove := func(name string) bool {
		if !slices.Contains(removed, name) { // a file has it in several tags
			removed = append(removed, name)
		}
		return true
	}
	p := keepPlan(f, t, func(m *audiotag.Metadata) {
		m.Fields = slices.DeleteFunc(m.Fields, func(fl audiotag.Field) bool {
			name := strings.ToUpper(fl.Name)
			return strings.HasPrefix(name, rgPrefix) && remove(name)
		})
		m.Frames = slices.DeleteFunc(m.Frames, func(fr audiotag.Frame) bool {
			return slices.Contains(rgFrames, fr.ID) && remove(fr.ID)
		})
	})
	return p, removed
}
