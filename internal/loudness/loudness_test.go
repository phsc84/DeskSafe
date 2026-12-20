package loudness

import (
	"math"
	"testing"
)

// part is a stretch of a test signal: a 1 kHz sine at level dBFS (peak
// amplitude) on each channel with a non-zero level, for seconds.
type part struct {
	seconds float64
	levels  []float64 // per channel; math.Inf(-1) is silence
}

func signal(rate int, parts ...part) []float32 {
	var out []float32
	n := 0
	for _, p := range parts {
		frames := int(p.seconds * float64(rate))
		amp := make([]float64, len(p.levels))
		for c, l := range p.levels {
			amp[c] = math.Pow(10, l/20)
		}
		for i := range frames {
			v := math.Sin(2 * math.Pi * 1000 * float64(n+i) / float64(rate))
			for _, a := range amp {
				out = append(out, float32(v*a))
			}
		}
		n += frames
	}
	return out
}

func stereo(l float64) []float64 { return []float64{l, l} }

func measure(t *testing.T, rate int, weights []float64, s []float32) *Meter {
	t.Helper()
	m, err := New(rate, weights)
	if err != nil {
		t.Fatal(err)
	}
	m.Add(s)
	return m
}

// TestTech3341 runs the integrated-loudness cases of EBU Tech 3341 (cases 1
// to 6) at the sample rates DeskSafe meets most: each must read −23.0 LUFS
// (−33.0 for case 2) within ±0.1 LU.
func TestTech3341(t *testing.T) {
	inf := math.Inf(-1)
	cases := []struct {
		name     string
		channels int
		parts    []part
		want     float64
	}{
		{"1: −23 dBFS 20 s", 2, []part{{20, stereo(-23)}}, -23},
		{"2: −33 dBFS 20 s", 2, []part{{20, stereo(-33)}}, -33},
		{"3: relative gate", 2, []part{{10, stereo(-36)}, {60, stereo(-23)}, {10, stereo(-36)}}, -23},
		{"4: absolute and relative gate", 2, []part{{10, stereo(-72)}, {10, stereo(-36)}, {60, stereo(-23)}, {10, stereo(-36)}, {10, stereo(-72)}}, -23},
		{"5: changing level", 2, []part{{20, stereo(-26)}, {20.1, stereo(-20)}, {20, stereo(-26)}}, -23},
		{"6: 5.1, LFE silent", 6, []part{{20, []float64{-28, -28, -24, inf, -30, -30}}}, -23},
	}
	for _, rate := range []int{44100, 48000, 96000} {
		for _, c := range cases {
			m := measure(t, rate, Weights(c.channels), signal(rate, c.parts...))
			if got := m.Loudness(); math.Abs(got-c.want) > 0.1 {
				t.Errorf("%d Hz, case %s: %.3f LUFS, want %.1f", rate, c.name, got, c.want)
			}
		}
	}
}

// TestCoefficients48k: at 48 kHz the filters are BS.1770's published ones.
func TestCoefficients48k(t *testing.T) {
	s, h := kWeighting(48000)
	want := []struct{ got, want float64 }{
		{s.b0, 1.53512485958697}, {s.b1, -2.69169618940638}, {s.b2, 1.19839281085285},
		{s.a1, -1.69065929318241}, {s.a2, 0.73248077421585},
		{h.a1, -1.99004745483398}, {h.a2, 0.99007225036621},
	}
	for i, w := range want {
		if math.Abs(w.got-w.want) > 1e-10 {
			t.Errorf("coefficient %d = %.14f, want %.14f", i, w.got, w.want)
		}
	}
}

// TestMono: a 1 kHz sine at 0 dBFS in one channel reads −3.01 LUFS
// (BS.1770-4), and mono has weight 1.0 (RG-5).
func TestMono(t *testing.T) {
	m := measure(t, 44100, Weights(1), signal(44100, part{10, []float64{0}}))
	if got := m.Loudness(); math.Abs(got+3.01) > 0.05 {
		t.Errorf("mono 0 dBFS: %.3f LUFS, want −3.01", got)
	}
}

func TestPeak(t *testing.T) {
	s := signal(44100, part{5, stereo(-6)})
	s[1001] = -1.25 // MP3 can exceed full scale
	m := measure(t, 44100, Weights(2), s)
	if m.Peak() != float64(float32(1.25)) {
		t.Errorf("peak %v", m.Peak())
	}
	if d := m.Duration(); d != 5 {
		t.Errorf("duration %v", d)
	}
}

// TestChunks: feeding the audio in pieces of any size, including partial
// segments, gives the same result as feeding it at once.
func TestChunks(t *testing.T) {
	s := signal(44100, part{3, stereo(-20)}, part{4, stereo(-30)})
	whole := measure(t, 44100, Weights(2), s)
	m, _ := New(44100, Weights(2))
	for i, size := 0, 1; i < len(s); size = size*3%997 + 2 {
		end := min(len(s), i+size*2)
		m.Add(s[i:end])
		i = end
	}
	if m.Loudness() != whole.Loudness() || m.Peak() != whole.Peak() {
		t.Errorf("chunked %.6f/%v, whole %.6f/%v", m.Loudness(), m.Peak(), whole.Loudness(), whole.Peak())
	}
}

func TestSilenceAndShort(t *testing.T) {
	silent := make([]float32, 44100*2*5)
	if l := measure(t, 44100, Weights(2), silent).Loudness(); !math.IsInf(l, -1) {
		t.Errorf("silence: %v", l)
	}
	short := signal(44100, part{0.3, stereo(-10)}) // shorter than one block
	if l := measure(t, 44100, Weights(2), short).Loudness(); !math.IsInf(l, -1) {
		t.Errorf("300 ms: %v", l)
	}
	if l := measure(t, 44100, Weights(2), signal(44100, part{0.5, stereo(-23)})).Loudness(); math.Abs(l+23) > 0.2 {
		t.Errorf("500 ms: %v", l)
	}
}

// TestLowRates: MPEG-2.5's 8 and 11.025 kHz work (11.025 kHz has no whole
// number of samples in 100 ms).
func TestLowRates(t *testing.T) {
	for _, rate := range []int{8000, 11025, 22050} {
		// 1 kHz is well below Nyquist at every rate; the shelf's gain at
		// 1 kHz differs a little from 48 kHz near Nyquist, hence 0.3 LU.
		m := measure(t, rate, Weights(2), signal(rate, part{20, stereo(-23)}))
		if l := m.Loudness(); math.Abs(l+23) > 0.3 {
			t.Errorf("%d Hz: %.3f", rate, l)
		}
	}
}

func TestNewRefuses(t *testing.T) {
	for _, c := range []struct {
		rate int
		w    []float64
	}{{0, Weights(2)}, {44100, nil}, {44100, make([]float64, 9)}, {1_000_000, Weights(2)}} {
		if _, err := New(c.rate, c.w); err == nil {
			t.Errorf("New(%d, %v) worked", c.rate, c.w)
		}
	}
	if Weights(9) != nil {
		t.Error("Weights(9)")
	}
}

// BenchmarkHour: one hour of stereo at 44.1 kHz (APERF-4).
func BenchmarkHour(b *testing.B) {
	chunk := signal(44100, part{10, stereo(-20)})
	for b.Loop() {
		m, _ := New(44100, Weights(2))
		for range 360 {
			m.Add(chunk)
		}
		_ = m.Loudness()
	}
}
