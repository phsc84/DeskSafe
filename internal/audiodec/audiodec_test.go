package audiodec

import (
	"bytes"
	"context"
	"errors"
	"math"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/phsc84/desksafe/internal/audiotag"
	"github.com/phsc84/desksafe/internal/audiotag/audiotest"
	"github.com/phsc84/desksafe/internal/loudness"
)

// parse reads the tags of an in-memory file, as the tools do.
func parse(t *testing.T, b []byte) (*bytes.Reader, *audiotag.File) {
	t.Helper()
	r := bytes.NewReader(b)
	f, err := audiotag.Read(r, int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	return r, f
}

// collect decodes a file and returns all samples.
func collect(t *testing.T, b []byte) (Result, []float32, error) {
	t.Helper()
	r, f := parse(t, b)
	var all []float32
	res, err := Decode(context.Background(), r, f, func(_ Info, s []float32) error {
		all = append(all, s...)
		return nil
	})
	return res, all, err
}

// tagged puts a Vorbis comment and a picture before the audio, which the
// decoder must never see (RG-9).
func tagged(e audiotest.EncodedFLAC) []byte {
	return e.File(
		audiotest.Block{Type: audiotag.BlockVorbis, Data: audiotest.Vorbis("test", "TITLE=Sine")},
		audiotest.Block{Type: audiotag.BlockPicture, Data: audiotest.FLACPicture(3, "image/jpeg", "", audiotest.JPEG)},
		audiotest.Block{Type: audiotag.BlockPadding, Data: make([]byte, 100)},
	)
}

// TestFLACExact: libFLAC returns exactly the samples written, scaled to
// [−1, 1), and confirms the MD5 (RG-8), for 16 and 24 bit, mono to 5.1.
func TestFLACExact(t *testing.T) {
	for _, c := range []struct{ channels, bps, rate int }{{2, 16, 44100}, {1, 16, 48000}, {6, 24, 96000}, {2, 24, 44100}} {
		in := audiotest.Sine(c.rate, c.channels, c.bps, 1.3, -6)
		res, out, err := collect(t, tagged(audiotest.EncodeFLAC(in, c.channels, c.bps, c.rate, true)))
		if err != nil {
			t.Fatalf("%+v: %v", c, err)
		}
		want := Info{SampleRate: c.rate, Channels: c.channels, BitsPerSample: c.bps, HasMD5: true, Samples: int64(len(in) / c.channels)}
		if res.Info != want || res.MD5 != MD5OK || res.Damaged != 0 || res.Frames != want.Samples {
			t.Fatalf("%+v: result %+v", c, res)
		}
		if len(out) != len(in) {
			t.Fatalf("%+v: %d samples, want %d", c, len(out), len(in))
		}
		scale := float32(1) / float32(int64(1)<<(c.bps-1))
		for i := range in {
			if out[i] != float32(in[i])*scale {
				t.Fatalf("%+v: sample %d = %v, want %v", c, i, out[i], float32(in[i])*scale)
			}
		}
	}
}

func TestFLACMD5(t *testing.T) {
	in := audiotest.Sine(44100, 2, 16, 0.5, -10)
	e := audiotest.EncodeFLAC(in, 2, 16, 44100, true)
	e.StreamInfo[20] ^= 0xFF // an MD5 that doesn't match the audio
	res, _, err := collect(t, e.File())
	if err != nil || res.MD5 != MD5Mismatch {
		t.Fatalf("mismatch: %+v, %v", res, err)
	}
	res, _, err = collect(t, audiotest.EncodeFLAC(in, 2, 16, 44100, false).File())
	if err != nil || res.MD5 != MD5None || res.Info.HasMD5 {
		t.Fatalf("no MD5: %+v, %v", res, err)
	}
}

// TestFLACDamagedFrame: a frame with a broken CRC is reported and skipped.
func TestFLACDamagedFrame(t *testing.T) {
	in := audiotest.Sine(44100, 2, 16, 1, -10)
	e := audiotest.EncodeFLAC(in, 2, 16, 44100, true)
	e.Frames[len(e.Frames)/2] ^= 0x55
	res, _, err := collect(t, e.File())
	if err != nil {
		t.Fatal(err)
	}
	if res.Damaged == 0 || res.MD5 != MD5Mismatch {
		t.Fatalf("result %+v", res)
	}
}

// TestNotDecodable: an audio region without MPEG frames fails with
// mpg123's message (RG-7).
func TestNotDecodable(t *testing.T) {
	junk := bytes.Repeat([]byte{0x12, 0x34, 0x56}, 3000)
	f := &audiotag.File{Format: audiotag.MP3, Size: int64(len(junk)), AudioEnd: int64(len(junk))}
	_, err := Decode(context.Background(), bytes.NewReader(junk), f, func(Info, []float32) error { return nil })
	if !errors.Is(err, ErrDecode) || !strings.Contains(err.Error(), "MPEG") {
		t.Fatalf("err = %v", err)
	}
	// A FLAC without STREAMINFO never reaches the module.
	if _, err := Decode(context.Background(), bytes.NewReader(junk), &audiotag.File{Format: audiotag.FLAC}, nil); !errors.Is(err, ErrDecode) {
		t.Fatalf("err = %v", err)
	}
}

// TestMP3Silence: mpg123 decodes silent frames to silence, 1152 samples
// per frame.
func TestMP3Silence(t *testing.T) {
	var audio []byte
	for range 40 {
		audio = append(audio, audiotest.Frame()...)
	}
	b := append(audiotest.ID3Tag(4, 0, 64, audiotest.ID3Frame(4, "TIT2", 0, audiotest.Text(3, "Silence"))), audio...)
	res, out, err := collect(t, b)
	if err != nil {
		t.Fatal(err)
	}
	if res.Info.SampleRate != 44100 || res.Info.Channels != 2 || res.MD5 != MD5None {
		t.Fatalf("info %+v", res)
	}
	if len(out) != 40*1152*2 {
		t.Fatalf("%d samples", len(out))
	}
	for _, s := range out {
		if s != 0 {
			t.Fatal("not silent")
		}
	}
}

// TestMP3Sweep: a LAME-made MP3 (mpg123's test file) with an ID3v2 tag
// decodes gapless to the length its LAME header gives.
func TestMP3Sweep(t *testing.T) {
	b, err := os.ReadFile("testdata/sweep.mp3")
	if err != nil {
		t.Fatal(err)
	}
	res, out, err := collect(t, b)
	if err != nil {
		t.Fatal(err)
	}
	if res.Info.Samples == 0 || res.Frames != res.Info.Samples || int64(len(out)) != res.Frames*int64(res.Info.Channels) {
		t.Fatalf("result %+v, %d samples", res, len(out))
	}
	m, err := loudness.New(res.Info.SampleRate, loudness.Weights(res.Info.Channels))
	if err != nil {
		t.Fatal(err)
	}
	m.Add(out)
	if m.Peak() < 0.1 || math.IsInf(m.Loudness(), -1) {
		t.Fatalf("peak %v, loudness %v", m.Peak(), m.Loudness())
	}
	t.Logf("sweep.mp3: %+v, %.2f LUFS, peak %.6f", res.Info, m.Loudness(), m.Peak())
}

func TestCancel(t *testing.T) {
	in := audiotest.Sine(44100, 2, 16, 3, -10)
	r, f := parse(t, audiotest.EncodeFLAC(in, 2, 16, 44100, true).File())
	ctx, cancel := context.WithCancel(context.Background())
	blocks := 0
	_, err := Decode(ctx, r, f, func(Info, []float32) error {
		blocks++
		if blocks == 3 {
			cancel()
		}
		return nil
	})
	if !errors.Is(err, context.Canceled) || blocks != 3 {
		t.Fatalf("err = %v after %d blocks", err, blocks)
	}
	// An error from the callback ends the decode too.
	stop := errors.New("stop")
	if _, err := Decode(context.Background(), r, f, func(Info, []float32) error { return stop }); err != stop {
		t.Fatalf("err = %v", err)
	}
}

// TestParallel: instances decoding at the same time each read their own
// stream (ds_read finds it through the call's context).
func TestParallel(t *testing.T) {
	var files [][]byte
	for i := range 6 {
		files = append(files, audiotest.EncodeFLAC(audiotest.Sine(44100, 2, 16, 1, -float64(5+3*i)), 2, 16, 44100, true).File())
	}
	peaks := make([]float64, len(files))
	var wg sync.WaitGroup
	for i, b := range files {
		wg.Go(func() {
			r, f := parse(t, b)
			var peak float64
			res, err := Decode(context.Background(), r, f, func(_ Info, s []float32) error {
				for _, v := range s {
					peak = max(peak, math.Abs(float64(v)))
				}
				return nil
			})
			if err != nil || res.MD5 != MD5OK {
				t.Errorf("file %d: %+v, %v", i, res, err)
			}
			peaks[i] = peak
		})
	}
	wg.Wait()
	for i := 1; i < len(peaks); i++ {
		if peaks[i] >= peaks[i-1] {
			t.Fatalf("peaks %v: streams were mixed up", peaks)
		}
	}
}

// TestTrap: a trap inside a module ends as an error, not a crash (TP-8).
func TestTrap(t *testing.T) {
	mod := newModule("trap", trapModule())
	for i := range 2 {
		_, err := decode(context.Background(), mod, strings.NewReader("x"), func(Info, []float32) error { return nil })
		if err == nil || !strings.Contains(err.Error(), "unreachable") {
			t.Fatalf("run %d: err = %v", i, err)
		}
	}
}

// trapModule is a WASM module whose ds_abi_version returns 1 and whose
// ds_open traps (unreachable).
func trapModule() []byte {
	vec := func(items ...[]byte) []byte {
		out := []byte{byte(len(items))}
		for _, it := range items {
			out = append(out, it...)
		}
		return out
	}
	section := func(id byte, content []byte) []byte { return append([]byte{id, byte(len(content))}, content...) }
	export := func(n string, kind, idx byte) []byte { return append(append([]byte{byte(len(n))}, n...), kind, idx) }
	m := []byte{0, 'a', 's', 'm', 1, 0, 0, 0}
	m = append(m, section(1, vec([]byte{0x60, 0, 1, 0x7f}))...) // type () -> i32
	m = append(m, section(3, vec([]byte{0}, []byte{0}))...)     // two functions
	m = append(m, section(5, vec([]byte{0, 1}))...)             // memory: 1 page
	m = append(m, section(7, vec(export("memory", 2, 0), export("ds_abi_version", 0, 0), export("ds_open", 0, 1)))...)
	m = append(m, section(10, vec(
		[]byte{4, 0, 0x41, 1, 0x0b}, // i32.const 1
		[]byte{3, 0, 0x00, 0x0b},    // unreachable
	))...)
	return m
}

// BenchmarkFLAC: decoding and measuring ten minutes of CD audio in one
// instance (APERF-4).
func BenchmarkFLAC(b *testing.B) {
	data := audiotest.EncodeFLAC(audiotest.Sine(44100, 2, 16, 600, -10), 2, 16, 44100, true).File()
	r := bytes.NewReader(data)
	f, err := audiotag.Read(r, int64(len(data)))
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		m, _ := loudness.New(44100, loudness.Weights(2))
		if _, err := Decode(context.Background(), r, f, func(_ Info, s []float32) error { m.Add(s); return nil }); err != nil {
			b.Fatal(err)
		}
	}
}
