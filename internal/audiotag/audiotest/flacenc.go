package audiotest

import (
	"crypto/md5"
	"encoding/binary"
	"math"
)

// A minimal FLAC encoder for the decoder and ReplayGain tests: VERBATIM
// subframes only, so the samples a decoder must return are exactly the
// ones written (as in wazero-libflac's tests). Real encoder output is
// covered by the fork's CI (SPEC-audio AS-7).

type bitWriter struct {
	buf  []byte
	acc  uint64
	nacc uint
}

func (w *bitWriter) bits(v uint64, n uint) {
	for i := int(n) - 1; i >= 0; i-- {
		w.acc = w.acc<<1 | (v>>uint(i))&1
		w.nacc++
		if w.nacc == 8 {
			w.buf = append(w.buf, byte(w.acc))
			w.acc, w.nacc = 0, 0
		}
	}
}

func (w *bitWriter) align() {
	if w.nacc > 0 {
		w.bits(0, 8-w.nacc)
	}
}

func crc8(b []byte) byte {
	var c byte
	for _, x := range b {
		c ^= x
		for range 8 {
			if c&0x80 != 0 {
				c = c<<1 ^ 0x07
			} else {
				c <<= 1
			}
		}
	}
	return c
}

func crc16(b []byte) uint16 {
	var c uint16
	for _, x := range b {
		c ^= uint16(x) << 8
		for range 8 {
			if c&0x8000 != 0 {
				c = c<<1 ^ 0x8005
			} else {
				c <<= 1
			}
		}
	}
	return c
}

// utf8Num codes a frame number as FLAC does (UTF-8 style, up to 36 bits).
func utf8Num(n uint64) []byte {
	if n < 0x80 {
		return []byte{byte(n)}
	}
	k := 1 // continuation bytes; the lead byte keeps 6-k bits
	for n >= 1<<uint(5*k+6) {
		k++
	}
	out := []byte{byte(0xFF<<uint(7-k)) | byte(n>>uint(6*k))}
	for i := k - 1; i >= 0; i-- {
		out = append(out, 0x80|byte(n>>uint(6*i))&0x3F)
	}
	return out
}

// EncodedFLAC is a FLAC stream made by EncodeFLAC.
type EncodedFLAC struct {
	StreamInfo []byte // the STREAMINFO body (34 bytes)
	Frames     []byte // the audio frames
}

// File returns a complete FLAC file with the given blocks after STREAMINFO.
func (e EncodedFLAC) File(blocks ...Block) []byte {
	out := []byte("fLaC")
	all := append([]Block{{0, e.StreamInfo}}, blocks...)
	for i, b := range all {
		h := b.Type
		if i == len(all)-1 {
			h |= 0x80
		}
		n := len(b.Data)
		out = append(out, h, byte(n>>16), byte(n>>8), byte(n))
		out = append(out, b.Data...)
	}
	return append(out, e.Frames...)
}

// EncodeFLAC encodes interleaved samples (bps 16 or 24) in blocks of 4096
// samples; withMD5 false leaves the STREAMINFO MD5 zero.
func EncodeFLAC(samples []int32, channels, bps, rate int, withMD5 bool) EncodedFLAC {
	const blockSize = 4096
	frames := len(samples) / channels
	var sum [16]byte
	if withMD5 {
		h := md5.New()
		b := make([]byte, 4)
		for _, s := range samples {
			binary.LittleEndian.PutUint32(b, uint32(s))
			h.Write(b[:bps/8])
		}
		copy(sum[:], h.Sum(nil))
	}
	si := &bitWriter{}
	si.bits(blockSize, 16)
	si.bits(blockSize, 16)
	si.bits(0, 24)
	si.bits(0, 24)
	si.bits(uint64(rate), 20)
	si.bits(uint64(channels-1), 3)
	si.bits(uint64(bps-1), 5)
	si.bits(uint64(frames), 36)
	var enc EncodedFLAC
	enc.StreamInfo = append(si.buf, sum[:]...)
	for f, start := uint64(0), 0; start < frames; f, start = f+1, start+blockSize {
		n := min(blockSize, frames-start)
		w := &bitWriter{}
		w.bits(0xFFF8, 16)            // sync, fixed block size
		w.bits(0x7, 4)                // block size: 16 bits at the end of the header
		w.bits(0, 4)                  // sample rate from STREAMINFO
		w.bits(uint64(channels-1), 4) // independent channels
		w.bits(0, 3)                  // bits per sample from STREAMINFO
		w.bits(0, 1)
		w.buf = append(w.buf, utf8Num(f)...)
		w.bits(uint64(n-1), 16)
		w.buf = append(w.buf, crc8(w.buf))
		for c := range channels {
			w.bits(0x02, 8) // VERBATIM, no wasted bits
			for i := range n {
				w.bits(uint64(uint32(samples[(start+i)*channels+c]))&(1<<bps-1), uint(bps))
			}
		}
		w.align()
		crc := crc16(w.buf)
		w.buf = append(w.buf, byte(crc>>8), byte(crc))
		enc.Frames = append(enc.Frames, w.buf...)
	}
	return enc
}

// Sine returns seconds of a 1 kHz sine at level dBFS (peak) on every
// channel, as interleaved integer samples of bps bits.
func Sine(rate, channels, bps int, seconds, level float64) []int32 {
	full := float64(int64(1) << (bps - 1))
	amp := math.Pow(10, level/20) * (full - 1)
	n := int(seconds * float64(rate))
	out := make([]int32, 0, n*channels)
	for i := range n {
		v := int32(math.Round(amp * math.Sin(2*math.Pi*1000*float64(i)/float64(rate))))
		for range channels {
			out = append(out, v)
		}
	}
	return out
}
