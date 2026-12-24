package audiotag

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	at "github.com/phsc84/desksafe/internal/audiotag/audiotest"
)

var errFull = errors.New("the disk is full")

// short takes n writes, then fails.
type short struct{ n int }

func (s *short) Write(b []byte) (int, error) {
	if s.n--; s.n < 0 {
		return 0, errFull
	}
	return len(b), nil
}

// TestWriteErrors: an error at any point of a write is reported.
func TestWriteErrors(t *testing.T) {
	src := cat(v23Tag(), at.MP3Audio(3))
	f := mustRead(t, src)
	m, _ := f.Merged()
	p := Plan{Meta: m, ID3v2Version: 4, APE: true, ID3v1: true}
	for n := range 4 { // the head, the audio, APE, ID3v1
		if err := Write(&short{n}, bytes.NewReader(src), f, p); !errors.Is(err, errFull) {
			t.Errorf("after %d writes: %v", n, err)
		}
	}
	if err := Write(&short{4}, bytes.NewReader(src), f, p); err != nil {
		t.Errorf("four writes should be enough: %v", err)
	}
	bad := &flaky{bytes.NewReader(src), 1}
	if _, err := AudioHash(bad, f); !errors.Is(err, errRead) {
		t.Errorf("hash of what can't be read: %v", err)
	}
}

// TestVerifyFinds: each difference from the plan is noticed (AU-5).
func TestVerifyFinds(t *testing.T) {
	audio := at.MP3Audio(5)
	f := mustRead(t, audio)
	h := hash(t, audio, f)
	m := sample()
	m.Items = []APEItem{{"Data", apeBinary, []byte{1}}}
	p := Plan{Meta: m, ID3v2Version: 4, APE: true}
	good := write(t, audio, f, p)
	verify := func(b []byte, format Format, p Plan) error {
		return Verify(bytes.NewReader(b), int64(len(b)), format, h, p)
	}
	if err := verify(good, MP3, p); err != nil {
		t.Fatal(err)
	}
	change := func(change func(m *Metadata)) Plan {
		c := m.Clone()
		change(c)
		return Plan{Meta: c, ID3v2Version: 4, APE: true}
	}
	for name, c := range map[string]struct {
		b      []byte
		format Format
		p      Plan
		text   string
	}{
		"not readable":      {[]byte("nothing"), MP3, p, "can't be read"},
		"another format":    {good, FLAC, p, "is MP3, not FLAC"},
		"another field":     {good, MP3, change(func(m *Metadata) { m.Set(FieldTitle, "x") }), "ID3v2.4 tag"},
		"a picture less":    {good, MP3, change(func(m *Metadata) { m.Pictures = nil }), "ID3v2.4 tag"},
		"a frame more":      {good, MP3, change(func(m *Metadata) { m.Frames = []Frame{{ID: "PRIV", Data: []byte{1}}} }), "ID3v2.4 tag"},
		"another APE item":  {good, MP3, change(func(m *Metadata) { m.Items[0].Value[0] = 2 }), "APE tag"},
		"a tag that is too": {good, MP3, Plan{Meta: m, ID3v2Version: 4}, "instead of"},
	} {
		if err := verify(c.b, c.format, c.p); !errors.Is(err, ErrCheck) || !strings.Contains(err.Error(), c.text) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Reads: the tags, then the audio for the hash. An error in the second part isn't a changed file.
	reads := 0
	for ; ; reads++ {
		r := &flaky{bytes.NewReader(good), reads + 1}
		if _, err := Read(r, int64(len(good))); err == nil && r.n > 0 {
			break
		}
	}
	if err := Verify(&flaky{bytes.NewReader(good), reads + 1}, int64(len(good)), MP3, h, p); !errors.Is(err, errRead) {
		t.Errorf("a read error in the audio: %v", err)
	}
	if !sameContent(nil, nil) || sameContent(m, nil) {
		t.Error("sameContent without content")
	}
}

func TestMatchesFLAC(t *testing.T) {
	comment := func(s string) at.Block { return at.Block{Type: BlockVorbis, Data: at.Vorbis("v", s)} }
	one := mustRead(t, at.FLAC(at.FLACAudio(50), comment("A=b")))
	m, _ := one.Merged()
	if !one.Matches(Plan{Meta: m}) {
		t.Error("an unchanged comment doesn't match")
	}
	two := mustRead(t, at.FLAC(at.FLACAudio(50), comment("A=b"), comment("C=d")))
	m, _ = two.Merged()
	if two.Matches(Plan{Meta: m}) {
		t.Error("two comments match, but a write merges them")
	}
}

func TestPadding(t *testing.T) {
	big := make([]byte, maxKeptPadding+5)
	f := mustRead(t, at.FLAC(at.FLACAudio(50), at.Block{Type: BlockPadding, Data: big}))
	for p, want := range map[Padding]int{PadStandard: standardPadding, PadKeep: maxKeptPadding, PadNone: 0} {
		if got := (Plan{Padding: p}).PaddingBytes(f); got != want {
			t.Errorf("mode %d: %d, not %d", p, got, want)
		}
	}
}

func TestSameValues(t *testing.T) {
	for _, c := range []struct {
		kept, other []string
		truncated   bool
		want        bool
	}{
		{[]string{"a"}, []string{"a"}, false, true},
		{[]string{"A long title that goes on and on"}, []string{"A long title that goes on and "}, true, true},
		{[]string{"A long title that goes on and on"}, []string{"A long title that goes on and "}, false, false},
		{[]string{"a"}, []string{"a", "b"}, true, false},
		{[]string{"b"}, []string{"a"}, true, false},
	} {
		if got := sameValues(c.kept, c.other, c.truncated); got != c.want {
			t.Errorf("%q %q %v: %v", c.kept, c.other, c.truncated, got)
		}
	}
}
