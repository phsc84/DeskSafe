// Package audiotag reads and writes the tags of MP3 and FLAC files
// (SPEC-audio section 3): ID3v1, ID3v2.2 to 2.4, APEv1/v2 and Lyrics3
// (detection only) in MP3, native metadata blocks and Vorbis comments in
// FLAC. It never changes the audio: everything that isn't metadata forms the
// file's audio region (AT-6), which a write copies unchanged and whose hash
// the caller compares before and after (AT-7).
//
// Untrusted input: every size and offset is checked against the file before
// it is read (AT-5), and nothing recurses.
package audiotag

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Format is the container of an audio file.
type Format uint8

const (
	MP3 Format = iota + 1
	FLAC
)

func (f Format) String() string {
	switch f {
	case MP3:
		return "MP3"
	case FLAC:
		return "FLAC"
	}
	return "unknown"
}

// Kind is a tag type.
type Kind uint8

const (
	ID3v2 Kind = iota + 1
	APE
	ID3v1
	Lyrics3
	Vorbis
)

func (k Kind) String() string {
	switch k {
	case ID3v2:
		return "ID3v2"
	case APE:
		return "APE"
	case ID3v1:
		return "ID3v1"
	case Lyrics3:
		return "Lyrics3"
	case Vorbis:
		return "Vorbis"
	}
	return "unknown"
}

// Limits (AT-5).
const (
	maxID3v2 = 256 << 20 // the format's maximum (28-bit size)
	maxAPE   = 16 << 20
	maxMeta  = 512 << 20 // all metadata of one file
	maxTags  = 8         // trailing or leading tags of one kind, guards loops
)

// Errors. A file that returns one of them ends as a failed row.
var (
	ErrNotAudio = errors.New("not an MP3 or FLAC file")
	ErrDamaged  = errors.New("damaged tag")
	ErrTooLarge = errors.New("metadata too large")
)

func damaged(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrDamaged, fmt.Sprintf(format, args...))
}

// Tag is one tag found in a file.
type Tag struct {
	Kind    Kind
	Version int   // ID3v2: 2, 3 or 4; APE: 1 or 2; ID3v1: 0 or 1
	Offset  int64 // where the tag starts in the file
	Size    int64 // bytes, including header, footer and padding
	Padding int64 // ID3v2: padding bytes inside Size
	Meta    *Metadata

	frames   []id3Item // ID3v2: in file order, for byte-identical rewrites (AT-11)
	items    []apeItem // APEv2: the same
	raw      []byte    // ID3v1 and Lyrics3: the same
	warnings []string
}

// Label is the tag type as the lists show it, e.g. "ID3v2.3".
func (t *Tag) Label() string {
	if t.Kind == ID3v2 {
		return fmt.Sprintf("ID3v2.%d", t.Version)
	}
	return t.Kind.String()
}

func (t *Tag) warnf(format string, args ...any) {
	t.warnings = append(t.warnings, fmt.Sprintf(format, args...))
}

// Block is a FLAC metadata block.
type Block struct {
	Type   uint8
	Offset int64  // offset of the block header
	Length int    // body length
	Data   []byte // body; nil for PADDING
}

// FLAC block types.
const (
	BlockStreamInfo  = 0
	BlockPadding     = 1
	BlockApplication = 2
	BlockSeekTable   = 3
	BlockVorbis      = 4
	BlockCueSheet    = 5
	BlockPicture     = 6
)

// File is what Read found in an audio file.
type File struct {
	Format Format
	Size   int64
	// Tags in file order. For FLAC, one Vorbis tag stands for all
	// VORBIS_COMMENT blocks (merged, AT-3) and the PICTURE blocks; it
	// exists when there is at least one of them.
	Tags []*Tag
	// AudioStart and AudioEnd bound the audio region (AT-6). For MP3 it
	// includes the Xing/LAME frame and junk; for FLAC it is the audio
	// frames, and Blocks holds the metadata blocks.
	AudioStart, AudioEnd int64
	Blocks               []Block // FLAC
	// Warnings describe oddities that don't stop processing: duplicate
	// tags, tags not allowed in FLAC, invalid UTF-8.
	Warnings []string
}

// Has reports whether the file has a tag of kind k.
func (f *File) Has(k Kind) bool {
	return slices.ContainsFunc(f.Tags, func(t *Tag) bool { return t.Kind == k })
}

// Labels lists the tag types found, in file order, each once.
func (f *File) Labels() []string {
	var out []string
	for _, t := range f.Tags {
		if l := t.Label(); !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return out
}

// Padding is the padding the file has now: ID3v2 padding for MP3, the
// PADDING blocks for FLAC.
func (f *File) Padding() int64 {
	var n int64
	if f.Format == FLAC {
		for _, b := range f.Blocks {
			if b.Type == BlockPadding {
				n += int64(b.Length)
			}
		}
		return n
	}
	for _, t := range f.Tags {
		if t.Kind == ID3v2 {
			n += t.Padding
		}
	}
	return n
}

func (f *File) warn(format string, args ...any) {
	w := fmt.Sprintf(format, args...)
	if !slices.Contains(f.Warnings, w) {
		f.Warnings = append(f.Warnings, w)
	}
}

// Metadata is the format-neutral content of a tag.
type Metadata struct {
	Fields   []Field
	Pictures []Picture
	// Frames are ID3v2 frames that don't map to a field (PRIV, GEOB, POPM,
	// COMM with a description, …); they are carried over unchanged (AT-11).
	Frames []Frame
	// Items are APE items that aren't text fields or pictures.
	Items []APEItem
	// Vendor is the Vorbis comment's vendor string (AT-10).
	Vendor string
}

// Field is a named field with one or more values. Name keeps the spelling
// found in the file; fields are identified case-insensitively.
type Field struct {
	Name   string
	Values []string
}

// Picture is an embedded picture (FLAC PICTURE, ID3v2 APIC, APE cover art).
type Picture struct {
	Type        uint8 // ID3v2/FLAC picture type; 3 is the front cover
	MIME        string
	Description string
	Data        []byte
	// FLAC only; zero when unknown.
	Width, Height, Depth, Colors uint32
}

// Picture types.
const (
	PictureOther = 0
	PictureFront = 3
	PictureBack  = 4
)

// Frame is an ID3v2 frame kept as it is.
type Frame struct {
	ID      string // four characters (v2.2 IDs are mapped)
	Data    []byte // body without unsynchronisation and compression
	Version int    // ID3v2 version it came from
	// Encrypted frames can't be decoded; Data is the stored body.
	Encrypted bool
	Flags     uint16 // the stored flags, kept for encrypted frames
}

// APEItem is an APE item kept as it is.
type APEItem struct {
	Key   string
	Flags uint32
	Value []byte
}

// Get returns the values of the field named name (case-insensitive).
func (m *Metadata) Get(name string) []string {
	if i := m.index(name); i >= 0 {
		return m.Fields[i].Values
	}
	return nil
}

// First returns the first value of name, or "".
func (m *Metadata) First(name string) string {
	if v := m.Get(name); len(v) > 0 {
		return v[0]
	}
	return ""
}

// Set replaces the values of name, adding the field at the end if it is
// new. No values removes the field.
func (m *Metadata) Set(name string, values ...string) {
	i := m.index(name)
	switch {
	case len(values) == 0 && i >= 0:
		m.Fields = slices.Delete(m.Fields, i, i+1)
	case len(values) == 0:
	case i >= 0:
		m.Fields[i].Values = slices.Clone(values)
	default:
		m.Fields = append(m.Fields, Field{Name: name, Values: slices.Clone(values)})
	}
}

// Delete removes the field name.
func (m *Metadata) Delete(name string) { m.Set(name) }

// add appends values to name, creating it if needed.
func (m *Metadata) add(name string, values ...string) {
	if len(values) == 0 {
		return
	}
	if i := m.index(name); i >= 0 {
		m.Fields[i].Values = append(m.Fields[i].Values, values...)
		return
	}
	m.Fields = append(m.Fields, Field{Name: name, Values: slices.Clone(values)})
}

func (m *Metadata) index(name string) int {
	return slices.IndexFunc(m.Fields, func(f Field) bool { return strings.EqualFold(f.Name, name) })
}

// Clone returns a deep copy.
func (m *Metadata) Clone() *Metadata {
	c := &Metadata{Vendor: m.Vendor}
	for _, f := range m.Fields {
		c.Fields = append(c.Fields, Field{Name: f.Name, Values: slices.Clone(f.Values)})
	}
	for _, p := range m.Pictures {
		p.Data = slices.Clone(p.Data)
		c.Pictures = append(c.Pictures, p)
	}
	for _, fr := range m.Frames {
		fr.Data = slices.Clone(fr.Data)
		c.Frames = append(c.Frames, fr)
	}
	for _, it := range m.Items {
		it.Value = slices.Clone(it.Value)
		c.Items = append(c.Items, it)
	}
	return c
}

// reader reads within the bounds of a file (AT-5).
type reader struct {
	r    io.ReaderAt
	size int64
	used int64 // metadata bytes read so far, against maxMeta
	err  error // the first failure to read; what was parsed after it is worthless
}

func (rd *reader) read(off, n int64) ([]byte, error) {
	if off < 0 || n < 0 || off > rd.size || n > rd.size-off {
		return nil, damaged("data outside the file")
	}
	rd.used += n
	if rd.used > maxMeta {
		return nil, ErrTooLarge
	}
	b := make([]byte, n)
	if rd.fill(b, off) < len(b) {
		return nil, rd.err
	}
	return b, nil
}

// peek reads up to n bytes at off without counting them as metadata; it
// returns fewer bytes near the end of the file and nil outside it, or when
// reading fails: then Read ends with that error.
func (rd *reader) peek(off, n int64) []byte {
	if off < 0 || off >= rd.size {
		return nil
	}
	n = min(n, rd.size-off)
	b := make([]byte, n)
	if rd.fill(b, off) < len(b) {
		return nil
	}
	return b
}

// fill reads all of b, which lies within the file, and keeps an error.
func (rd *reader) fill(b []byte, off int64) int {
	n, err := rd.r.ReadAt(b, off)
	if n < len(b) && rd.err == nil {
		if rd.err = err; err == nil || errors.Is(err, io.EOF) {
			rd.err = damaged("the file has become shorter")
		}
	}
	return n
}

// Read parses the tags of the file r of the given size.
func Read(r io.ReaderAt, size int64) (*File, error) {
	rd := &reader{r: r, size: size}
	f, err := read(rd)
	if rd.err != nil { // no tag found where none could be read says nothing
		return nil, rd.err
	}
	if err != nil {
		return nil, err
	}
	for _, t := range f.Tags {
		for _, w := range t.warnings {
			f.warn("%s", w)
		}
	}
	return f, nil
}

func read(rd *reader) (*File, error) {
	f := &File{Size: rd.size}

	// Leading ID3v2 tags (AT-1), also before fLaC (AT-3).
	pos := int64(0)
	for range maxTags {
		t, err := readID3v2At(rd, pos)
		if err != nil {
			return nil, err
		}
		if t == nil {
			break
		}
		f.Tags = append(f.Tags, t)
		pos += t.Size
	}
	if n := countKind(f.Tags, ID3v2); n > 1 {
		f.warn("duplicate tags: %d ID3v2 tags%s", n, becomeOne)
	}

	end, err := readTrailing(rd, f, pos)
	if err != nil {
		return nil, err
	}

	if string(rd.peek(pos, 4)) == "fLaC" {
		f.Format = FLAC
		if err := readFLAC(rd, f, pos, end); err != nil {
			return nil, err
		}
		for _, t := range f.Tags {
			if t.Kind != Vorbis {
				f.warn("%s tag in a FLAC file (not allowed; removed when the file is written)", t.Label())
			}
		}
		return f, nil
	}

	f.Format = MP3
	f.AudioStart, f.AudioEnd = pos, end
	if !findMPEG(rd, pos, end) {
		return nil, ErrNotAudio
	}
	return f, nil
}

// readTrailing finds the tags at the end of the file, from the end
// backwards, and returns where they start. start is the end of the leading
// tags, which trailing tags may not reach into.
func readTrailing(rd *reader, f *File, start int64) (int64, error) {
	end := rd.size
	var found []*Tag
	for range 4 * maxTags {
		t, err := trailingAt(rd, start, end)
		if err != nil {
			return 0, err
		}
		if t == nil {
			break
		}
		found = append(found, t)
		end = t.Offset
	}
	slices.Reverse(found)
	f.Tags = append(f.Tags, found...)
	for _, k := range []Kind{APE, ID3v1, Lyrics3} {
		if n := countKind(found, k); n > 1 {
			after := becomeOne
			if k == Lyrics3 { // they stay as they are, or all go
				after = ""
			}
			f.warn("duplicate tags: %d %s tags%s", n, k, after)
		}
	}
	return end, nil
}

// becomeOne tells what a write does with several tags of a kind (AT-1).
const becomeOne = "; when the file is written they become one, in which the first counts"

// trailingAt returns the tag that ends at end, if any. ID3v1 comes last: only its beginning tells it, and
// that can be part of another tag, of the APETAGEX in front of an APE tag or of lyrics, while the others say at
// their end what they are (SF-20).
func trailingAt(rd *reader, start, end int64) (*Tag, error) {
	if t, err := readAPEEndingAt(rd, start, end); t != nil || err != nil {
		return t, err
	}
	if t := lyrics3EndingAt(rd, start, end); t != nil {
		return t, nil
	}
	if t, err := id3v2FooterEndingAt(rd, start, end); t != nil || err != nil {
		return t, err
	}
	if end-start >= 128 {
		if b := rd.peek(end-128, 128); len(b) == 128 && string(b[:3]) == "TAG" {
			return readID3v1(b, end-128), nil
		}
	}
	return nil, nil
}

func countKind(tags []*Tag, k Kind) int {
	n := 0
	for _, t := range tags {
		if t.Kind == k {
			n++
		}
	}
	return n
}
