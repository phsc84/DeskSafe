// Package loudness measures the integrated loudness of audio with
// ITU-R BS.1770-4 and the gating of EBU R128, and its sample peak
// (SPEC-audio RG-3, RG-4). Own code (SPEC-audio decision 6): K-weighting
// filters computed for the sample rate, 400 ms blocks with 75 % overlap,
// absolute gate −70 LUFS, relative gate −10 LU.
package loudness

import (
	"errors"
	"math"
)

const (
	absoluteGate = -70.0 // LUFS
	relativeGate = -10.0 // LU below the loudness of the blocks above the absolute gate
	offset       = -0.691
	// Filter state below this is set to zero at the end of each 100 ms
	// segment, before it becomes subnormal (slow on amd64) in silence.
	tiny = 1e-15
)

// ErrFormat is a sample rate or channel count the meter can't use.
var ErrFormat = errors.New("unsupported audio format")

// Weights returns the BS.1770 channel weights for the channel order of FLAC
// and WAVE (also used by MP3, which has at most two channels): 1.0 for
// left, right and centre, 1.41 for the surround channels, 0 for LFE (left
// out). Mono is one channel with weight 1.0 (RG-5).
func Weights(channels int) []float64 {
	const s = 1.41
	switch channels {
	case 1:
		return []float64{1}
	case 2:
		return []float64{1, 1}
	case 3: // L R C
		return []float64{1, 1, 1}
	case 4: // FL FR BL BR
		return []float64{1, 1, s, s}
	case 5: // FL FR C BL BR
		return []float64{1, 1, 1, s, s}
	case 6: // FL FR C LFE BL BR
		return []float64{1, 1, 1, 0, s, s}
	case 7: // FL FR C LFE BC SL SR
		return []float64{1, 1, 1, 0, s, s, s}
	case 8: // FL FR C LFE BL BR SL SR
		return []float64{1, 1, 1, 0, s, s, s, s}
	}
	return nil
}

// biquad is one second-order section in direct form I.
type biquad struct{ b0, b1, b2, a1, a2 float64 }

// kWeighting returns the two stages of BS.1770's K-weighting filter for
// rate: a high shelf (the head) and a high pass (RLB). The analogue
// parameters are those that give BS.1770's published 48 kHz coefficients;
// they are mapped to rate with the bilinear transform.
func kWeighting(rate float64) (shelf, highPass biquad) {
	const (
		f0 = 1681.974450955533
		g  = 3.999843853973347
		q  = 0.7071752369554196
	)
	k := math.Tan(math.Pi * f0 / rate)
	vh := math.Pow(10, g/20)
	vb := math.Pow(vh, 0.4996667741545416)
	a0 := 1 + k/q + k*k
	shelf = biquad{
		b0: (vh + vb*k/q + k*k) / a0,
		b1: 2 * (k*k - vh) / a0,
		b2: (vh - vb*k/q + k*k) / a0,
		a1: 2 * (k*k - 1) / a0,
		a2: (1 - k/q + k*k) / a0,
	}
	const (
		f1 = 38.13547087602444
		q1 = 0.5003270373238773
	)
	k = math.Tan(math.Pi * f1 / rate)
	a0 = 1 + k/q1 + k*k
	highPass = biquad{b0: 1, b1: -2, b2: 1, a1: 2 * (k*k - 1) / a0, a2: (1 - k/q1 + k*k) / a0}
	return shelf, highPass
}

// channel is the filter state of one channel.
type channel struct {
	weight         float64
	x1, x2, y1, y2 float64 // shelf
	z1, z2         float64 // high pass outputs (its inputs are y1, y2)
	sum            float64 // squares in the current segment
}

// Meter measures one stream. Feed it with Add, then read Loudness and Peak.
// It holds one value per 400 ms block, never the audio (APERF-5).
type Meter struct {
	shelf, hp  biquad
	ch         []channel
	segment    int // samples per channel in 100 ms
	inSegment  int
	segments   [4]float64 // weighted energy sums of the last four segments
	nSegments  int
	blocks     []float64 // mean weighted energy of each 400 ms block
	peak       float64
	samples    int64
	sampleRate int
}

// New returns a meter for interleaved audio at rate with weights per
// channel (Weights).
func New(rate int, weights []float64) (*Meter, error) {
	if rate < 8000 || rate > 768000 || len(weights) == 0 || len(weights) > 8 {
		return nil, ErrFormat
	}
	m := &Meter{segment: (rate + 5) / 10, sampleRate: rate}
	m.shelf, m.hp = kWeighting(float64(rate))
	m.ch = make([]channel, len(weights))
	for i, w := range weights {
		m.ch[i].weight = w
	}
	return m, nil
}

// Add measures interleaved samples (full scale is ±1). A trailing partial
// frame is ignored.
func (m *Meter) Add(samples []float32) {
	n := len(m.ch)
	s, h := m.shelf, m.hp
	for len(samples) >= n {
		frames := min(len(samples)/n, m.segment-m.inSegment)
		for c := range m.ch {
			ch := &m.ch[c]
			x1, x2, y1, y2, z1, z2, sum := ch.x1, ch.x2, ch.y1, ch.y2, ch.z1, ch.z2, ch.sum
			peak := m.peak
			for i := c; i < frames*n; i += n {
				x := float64(samples[i])
				if a := math.Abs(x); a > peak {
					peak = a
				}
				y := s.b0*x + s.b1*x1 + s.b2*x2 - s.a1*y1 - s.a2*y2
				z := y - 2*y1 + y2 - h.a1*z1 - h.a2*z2 // h.b = 1, -2, 1
				x2, x1 = x1, x
				y2, y1 = y1, y
				z2, z1 = z1, z
				sum += z * z
			}
			ch.x1, ch.x2, ch.y1, ch.y2, ch.z1, ch.z2, ch.sum = x1, x2, y1, y2, z1, z2, sum
			m.peak = peak
		}
		samples = samples[frames*n:]
		m.inSegment += frames
		m.samples += int64(frames)
		if m.inSegment == m.segment {
			m.endSegment()
		}
	}
}

// endSegment closes a 100 ms segment; from the fourth on, each one ends a
// 400 ms block (75 % overlap).
func (m *Meter) endSegment() {
	var e float64
	for c := range m.ch {
		ch := &m.ch[c]
		if ch.weight != 0 {
			e += ch.weight * ch.sum
		}
		ch.sum = 0
		ch.x1, ch.x2, ch.y1, ch.y2 = flush(ch.x1), flush(ch.x2), flush(ch.y1), flush(ch.y2)
		ch.z1, ch.z2 = flush(ch.z1), flush(ch.z2)
	}
	copy(m.segments[:], m.segments[1:])
	m.segments[3] = e
	m.inSegment = 0
	m.nSegments++
	if m.nSegments >= 4 {
		total := m.segments[0] + m.segments[1] + m.segments[2] + m.segments[3]
		m.blocks = append(m.blocks, total/float64(4*m.segment))
	}
}

// Loudness is the integrated loudness in LUFS of what was added so far:
// math.Inf(-1) when no block is above the gates (silence, or shorter than
// 400 ms).
func (m *Meter) Loudness() float64 {
	abs := energy(absoluteGate)
	var sum float64
	n := 0
	for _, b := range m.blocks {
		if b > abs {
			sum += b
			n++
		}
	}
	if n == 0 {
		return math.Inf(-1)
	}
	rel := sum / float64(n) * math.Pow(10, relativeGate/10)
	sum, n = 0, 0
	for _, b := range m.blocks {
		if b > abs && b > rel {
			sum += b
			n++
		}
	}
	if n == 0 {
		return math.Inf(-1)
	}
	return lufs(sum / float64(n))
}

// Peak is the largest absolute sample value added so far, over all
// channels; it can be above 1 (MP3).
func (m *Meter) Peak() float64 { return m.peak }

// Duration is the length of what was added so far, in seconds.
func (m *Meter) Duration() float64 { return float64(m.samples) / float64(m.sampleRate) }

func flush(v float64) float64 {
	if math.Abs(v) < tiny {
		return 0
	}
	return v
}

func energy(l float64) float64 { return math.Pow(10, (l-offset)/10) }
func lufs(e float64) float64   { return offset + 10*math.Log10(e) }
