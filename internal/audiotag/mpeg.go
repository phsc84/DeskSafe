package audiotag

// MPEG audio frame headers, only to recognise an MP3 file (AU-1). The audio
// region itself is never parsed or changed.

var bitrates = [2][3][16]int{ // [MPEG-1, MPEG-2/2.5][layer I, II, III][index] kbit/s
	{
		{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448, 0},
		{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384, 0},
		{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0},
	},
	{
		{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256, 0},
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0},
		{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0},
	},
}

var sampleRates = [4][3]int{ // [version bits][index]
	{11025, 12000, 8000},  // MPEG-2.5
	{0, 0, 0},             // reserved
	{22050, 24000, 16000}, // MPEG-2
	{44100, 48000, 32000}, // MPEG-1
}

// frameLen returns the length of the MPEG audio frame whose header is h, or
// 0 if h isn't a valid header. Free-format frames (bitrate index 0) count as
// invalid: their length can't be known from the header.
func frameLen(h []byte) int {
	if len(h) < 4 || h[0] != 0xFF || h[1]&0xE0 != 0xE0 {
		return 0
	}
	ver := (h[1] >> 3) & 3
	layer := (h[1] >> 1) & 3
	bri := h[2] >> 4
	sri := (h[2] >> 2) & 3
	pad := int(h[2]>>1) & 1
	if ver == 1 || layer == 0 || bri == 0 || bri == 15 || sri == 3 {
		return 0
	}
	v := 0
	if ver != 3 {
		v = 1
	}
	l := 3 - int(layer) // layer bits 3 = I, 2 = II, 1 = III
	br := bitrates[v][l][bri] * 1000
	sr := sampleRates[ver][sri]
	switch {
	case l == 0:
		return (12*br/sr + pad) * 4
	case l == 2 && v == 1:
		return 72*br/sr + pad
	default:
		return 144*br/sr + pad
	}
}

// hasMPEG reports whether b holds MPEG audio: a valid header with two more, each where the one before says.
func hasMPEG(b []byte) bool {
	for i := range b {
		next := i
		for range 2 {
			n := frameLen(b[next:])
			if n == 0 || next+n > len(b) {
				next = len(b)
				break
			}
			next += n
		}
		if frameLen(b[next:]) > 0 {
			return true
		}
	}
	return false
}

// findMPEG reports whether an MPEG audio stream starts within the first
// 128 KB of [start, end): a valid header whose next frame also has a valid
// header (or that ends exactly at end).
func findMPEG(rd *reader, start, end int64) bool {
	const window = 128 << 10
	buf := rd.peek(start, min(window+4, end-start))
	for i := 0; i+4 <= len(buf); i++ {
		if buf[i] != 0xFF {
			continue
		}
		n := frameLen(buf[i:])
		if n == 0 {
			continue
		}
		next := start + int64(i) + int64(n)
		if next == end {
			return true
		}
		if next+4 <= end && frameLen(rd.peek(next, 4)) > 0 {
			return true
		}
	}
	return false
}
