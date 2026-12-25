package audiotag

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"io"
	"slices"
	"strings"
)

// Padding modes (AT-13).
type Padding uint8

const (
	PadStandard Padding = iota // 4 KB
	PadKeep                    // the file's current padding, at most 1 MB
	PadNone                    // smallest file
)

const (
	standardPadding = 4 << 10
	maxKeptPadding  = 1 << 20
)

// Plan says what a write produces.
type Plan struct {
	Meta *Metadata
	// MP3 only (AU-8): the ID3v2 version (3 or 4) and the optional tags.
	ID3v2Version int
	APE, ID3v1   bool
	Padding      Padding
	// What the APEv2 and the ID3v1 tag get when it isn't Meta (PlanKeeping).
	ape, id3v1 content
	lyrics3    [][]byte // the Lyrics3 tags that stay (PlanKeeping)
	id3v2      *Tag     // of the file, for what stays as it is (PlanFor); nil: every frame is written anew
}

// PaddingBytes is the padding plan p gives file f.
func (p Plan) PaddingBytes(f *File) int {
	switch p.Padding {
	case PadNone:
		return 0
	case PadKeep:
		return int(min(f.Padding(), maxKeptPadding))
	}
	return standardPadding
}

// Write writes file f, read from src, with the tags of plan p to w: new
// tags around the unchanged audio region (AT-6, AT-10). For FLAC, ID3 and
// APE tags are left out (AT-12).
func Write(w io.Writer, src io.ReaderAt, f *File, p Plan) error {
	pad := p.PaddingBytes(f)
	var head []byte
	var err error
	if f.Format == FLAC {
		head, err = encodeFLACHead(f, p.Meta, pad)
	} else {
		head, err = encodeID3v2(p.Meta, p.version(), p.id3v2, pad)
	}
	if err != nil {
		return err
	}
	if _, err := w.Write(head); err != nil {
		return err
	}
	if _, err := io.Copy(w, io.NewSectionReader(src, f.AudioStart, f.AudioEnd-f.AudioStart)); err != nil {
		return err
	}
	if f.Format == MP3 {
		if p.APE {
			if _, err := w.Write(p.encodedAPE()); err != nil {
				return err
			}
		}
		for _, l := range p.lyrics3 { // its place is in front of the ID3v1 tag
			if _, err := w.Write(l); err != nil {
				return err
			}
		}
		if p.ID3v1 {
			if _, err := w.Write(p.encodedID3v1()); err != nil {
				return err
			}
		}
	}
	return nil
}

// AudioHash is the SHA-256 of the audio region (AT-7): for FLAC the kept
// metadata blocks followed by the audio frames.
func AudioHash(src io.ReaderAt, f *File) ([32]byte, error) {
	h := sha256.New()
	if f.Format == FLAC {
		for _, b := range f.keptBlocks() {
			h.Write([]byte{b.Type})
			h.Write(b.Data)
		}
	}
	var sum [32]byte
	if _, err := io.Copy(h, io.NewSectionReader(src, f.AudioStart, f.AudioEnd-f.AudioStart)); err != nil {
		return sum, err
	}
	copy(sum[:], h.Sum(nil))
	return sum, nil
}

// Conflict is a field whose values differ between two tags of a file; the
// values of the tag that takes precedence are kept (CL-3).
type Conflict struct {
	Field             string
	Kept, Dropped     []string
	KeptIn, DroppedIn string // tag labels
	// Picture is set for a picture of the dropped tag, when the kept one has
	// another of the same type; Kept and Dropped are empty then.
	Picture bool
}

// precedence orders tag kinds for merging (AT-12, CL-3).
func precedence(format Format, k Kind) int {
	order := []Kind{ID3v2, APE, ID3v1}
	if format == FLAC {
		order = []Kind{Vorbis, ID3v2, APE, ID3v1}
	}
	if i := slices.Index(order, k); i >= 0 {
		return i
	}
	return len(order)
}

// Merged returns the content of all the file's tags as one Metadata, the
// tag with the highest precedence first, and the conflicts found.
func (f *File) Merged() (*Metadata, []Conflict) {
	return f.merged(func(*Tag) bool { return true })
}

// merged is Merged for the tags that which accepts.
func (f *File) merged(which func(*Tag) bool) (*Metadata, []Conflict) {
	tags := slices.DeleteFunc(slices.Clone(f.Tags), func(t *Tag) bool { return !which(t) })
	slices.SortStableFunc(tags, func(a, b *Tag) int {
		return cmp.Compare(precedence(f.Format, a.Kind), precedence(f.Format, b.Kind))
	})
	out := &Metadata{}
	from := map[string]string{}       // field (upper) → label of the tag it came from
	pictureFrom := map[uint8]string{} // picture type → label
	var conflicts []Conflict
	for _, t := range tags {
		if t.Meta == nil {
			continue
		}
		m := t.Meta
		if out.Vendor == "" {
			out.Vendor = m.Vendor
		}
		for _, fl := range m.Fields {
			up := upperASCII(fl.Name)
			have := out.Get(fl.Name)
			if isEmpty(have) && (have == nil || !isEmpty(fl.Values)) { // an empty field says nothing (SF-35)
				out.Set(fl.Name, fl.Values...)
				from[up] = t.Label()
				continue
			}
			if !sameValues(have, fl.Values, t.Kind == ID3v1) {
				conflicts = append(conflicts, Conflict{Field: fl.Name, Kept: have, Dropped: fl.Values,
					KeptIn: from[up], DroppedIn: t.Label()})
			}
		}
		conflicts = append(conflicts, out.mergePictures(t, pictureFrom)...)
		for _, fr := range m.Frames {
			if !slices.ContainsFunc(out.Frames, func(g Frame) bool { return g.ID == fr.ID && string(g.Data) == string(fr.Data) }) {
				out.Frames = append(out.Frames, fr)
			}
		}
		out.Items = append(out.Items, m.Items...)
	}
	return out, conflicts
}

// isEmpty reports whether values has no text.
func isEmpty(values []string) bool {
	return !slices.ContainsFunc(values, func(v string) bool { return strings.TrimSpace(v) != "" })
}

// mergePictures adds the pictures of t whose type no tag before it had; from
// says which tag the types came from.
func (m *Metadata) mergePictures(t *Tag, from map[uint8]string) []Conflict {
	var conflicts []Conflict
	have := slices.Clone(m.Pictures)
	for _, p := range t.Meta.Pictures {
		if slices.ContainsFunc(have, func(q Picture) bool { return bytes.Equal(p.Data, q.Data) }) {
			continue
		}
		if slices.ContainsFunc(have, func(q Picture) bool { return p.Type == q.Type }) {
			conflicts = append(conflicts, Conflict{Picture: true, KeptIn: from[p.Type], DroppedIn: t.Label()})
			continue
		}
		p.Data = slices.Clone(p.Data)
		m.Pictures = append(m.Pictures, p)
		from[p.Type] = t.Label()
	}
	return conflicts
}

// sameValues compares values; for ID3v1, whose fields are truncated to 30
// characters, a kept value that starts with the dropped one counts as the
// same.
func sameValues(kept, other []string, truncated bool) bool {
	if slices.Equal(kept, other) {
		return true
	}
	if !truncated || len(kept) == 0 || len(other) != 1 {
		return false
	}
	k, o := strings.TrimSpace(kept[0]), strings.TrimSpace(other[0])
	return strings.HasPrefix(strings.ToLower(k), strings.ToLower(o))
}
