package audiotag

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"slices"
)

// ErrCheck means that a written file failed its check (AU-5); the
// original must stay as it is.
var ErrCheck = errors.New("check failed")

func checkFailed(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrCheck, fmt.Sprintf(format, args...))
}

// Verify checks a file written by Write (AU-5): it can be read, it has the
// expected format, its audio region has the original's hash, and its tags
// are exactly those that plan p gives: the tag types, and in each the
// fields, pictures and kept frames (in any order; a rewrite keeps the
// source order).
func Verify(r io.ReaderAt, size int64, format Format, hash [32]byte, p Plan) error {
	g, err := Read(r, size)
	if err != nil {
		return checkFailed("the new file can't be read (%v)", err)
	}
	if g.Format != format {
		return checkFailed("the new file is %s, not %s", g.Format, format)
	}
	h, err := AudioHash(r, g)
	if err != nil {
		return err
	}
	if h != hash {
		return checkFailed("the audio data differs")
	}
	want, err := expected(p, format)
	if err != nil {
		return err
	}
	var kinds []Kind
	for _, t := range g.Tags {
		kinds = append(kinds, t.Kind)
	}
	var wantKinds []Kind
	for _, w := range want {
		wantKinds = append(wantKinds, w.kind)
	}
	if !slices.Equal(kinds, wantKinds) {
		return checkFailed("the new file has the tags %v instead of %v", g.Labels(), wantKinds)
	}
	for i, w := range want {
		if !sameContent(g.Tags[i].Meta, w.meta) {
			return checkFailed("the %s tag doesn't hold what was written", g.Tags[i].Label())
		}
	}
	return nil
}

type wantTag struct {
	kind Kind
	meta *Metadata
}

// expected is what reading the tags of plan p gives: each tag encoded
// and parsed again.
func expected(p Plan, format Format) ([]wantTag, error) {
	m := p.Meta
	if format == FLAC {
		if len(m.Fields) == 0 && m.Vendor == "" && len(m.Pictures) == 0 {
			return nil, nil
		}
		return []wantTag{{Vorbis, &Metadata{Fields: m.Fields, Pictures: m.Pictures, Vendor: m.Vendor}}}, nil
	}
	var out []wantTag
	head, err := encodeID3v2(m, p.version(), p.id3v2, 0)
	if err != nil {
		return nil, err
	}
	if head != nil {
		rd := &reader{r: bytes.NewReader(head), size: int64(len(head))}
		t, err := readID3v2At(rd, 0)
		if err != nil || t == nil {
			return nil, checkFailed("ID3v2 encoding")
		}
		out = append(out, wantTag{ID3v2, t.Meta})
	}
	if p.APE {
		b := p.encodedAPE()
		rd := &reader{r: bytes.NewReader(b), size: int64(len(b))}
		t, err := readAPEEndingAt(rd, 0, int64(len(b)))
		if err != nil || t == nil {
			return nil, checkFailed("APE encoding")
		}
		out = append(out, wantTag{APE, t.Meta})
	}
	for range p.lyrics3 {
		out = append(out, wantTag{Lyrics3, nil})
	}
	if p.ID3v1 {
		out = append(out, wantTag{ID3v1, readID3v1(p.encodedID3v1(), 0).Meta})
	}
	return out, nil
}

// sameContent compares two Metadata ignoring the order of fields,
// pictures, frames and items.
func sameContent(a, b *Metadata) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Vendor == b.Vendor &&
		slices.Equal(fieldKeys(a), fieldKeys(b)) &&
		slices.Equal(pictureKeys(a.Pictures), pictureKeys(b.Pictures)) &&
		slices.Equal(frameKeys(a), frameKeys(b)) &&
		slices.Equal(itemKeys(a), itemKeys(b))
}

func sorted(s []string) []string {
	slices.SortFunc(s, cmp.Compare)
	return s
}

func fieldKeys(m *Metadata) []string {
	var s []string
	for _, f := range m.Fields {
		s = append(s, fmt.Sprintf("%s=%q", upperASCII(f.Name), f.Values))
	}
	return sorted(s)
}

func pictureKeys(ps []Picture) []string {
	var s []string
	for _, p := range ps {
		s = append(s, fmt.Sprintf("%d|%s|%s|%x", p.Type, p.MIME, p.Description, p.Data))
	}
	return sorted(s)
}

func frameKeys(m *Metadata) []string {
	var s []string
	for _, f := range m.Frames {
		s = append(s, frameKey(f))
	}
	return sorted(s)
}

func frameKey(f Frame) string { return f.ID + "|" + string(f.Data) }

func itemKeys(m *Metadata) []string {
	var s []string
	for _, it := range m.Items {
		s = append(s, upperASCII(it.Key)+"|"+string(it.Value))
	}
	return sorted(s)
}

// Matches reports whether the file's tags are already exactly those that
// plan p gives (padding and frame order aside): then writing it would
// change nothing that matters, and it isn't written.
func (f *File) Matches(p Plan) bool {
	want, err := expected(p, f.Format)
	if err != nil || len(want) != len(f.Tags) {
		return false
	}
	if f.Format == FLAC {
		n := 0
		for _, b := range f.Blocks {
			if b.Type == BlockVorbis {
				n++
			}
		}
		if n > 1 {
			return false // duplicate blocks are merged by a write
		}
	}
	for i, w := range want {
		t := f.Tags[i]
		if t.Kind != w.kind || t.Kind == ID3v2 && t.Version != p.version() || !sameContent(t.Meta, w.meta) {
			return false
		}
	}
	return true
}

// InOrder reports whether a FLAC file's metadata blocks are already in the
// order a write produces (AT-10).
func (f *File) InOrder() bool {
	order := []uint8{BlockStreamInfo, BlockSeekTable, BlockVorbis, BlockCueSheet, BlockApplication, BlockPicture, BlockPadding}
	last := 0
	for _, b := range f.Blocks {
		i := slices.Index(order, b.Type)
		if b.Type > BlockPicture { // one that isn't known, behind APPLICATION
			i = slices.Index(order, BlockApplication)
		}
		if i < last {
			return false
		}
		last = i
	}
	return true
}
