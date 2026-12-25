package audio

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/phsc84/desksafe/internal/audiotag"
)

// TagOptions are the Tag options shared by the audio tools (AU-8).
type TagOptions struct {
	ID3v2Version int  // 3 or 4
	APE          bool // also write APEv2 to MP3
	ID3v1        bool // also write ID3v1 to MP3
	Padding      audiotag.Padding
}

// DefaultTagOptions are the defaults of AU-8 (SPEC-audio decision 8).
var DefaultTagOptions = TagOptions{ID3v2Version: 4}

// Modes of CL-3.
const (
	APEMerge = "merge" // merge into ID3v2 and remove (default)
	APEKeep  = "keep"  // keep and update
	APEWrite = "write"
)

// CleanOptions are the options of Clean up tags (CL-1 to CL-5).
type CleanOptions struct {
	Trim          bool
	RemoveEmpty   bool
	Dedupe        bool
	StandardNames bool
	SplitNumbers  bool

	RemoveFields       []string
	RemovePictures     bool
	RemoveBinaryFrames bool

	APE            string // APEMerge, APEKeep, APEWrite
	ID3v1          bool   // write ID3v1 (otherwise removed)
	ConvertVersion bool
	Smallest       bool

	Tags TagOptions
}

// DefaultCleanOptions are the defaults of CL-1 to CL-5 for the given tag
// options.
func DefaultCleanOptions(tags TagOptions) CleanOptions {
	ape := APEMerge
	if tags.APE {
		ape = APEWrite
	}
	return CleanOptions{Trim: true, RemoveEmpty: true, Dedupe: true, StandardNames: true, SplitNumbers: true,
		APE: ape, ID3v1: tags.ID3v1, ConvertVersion: true, Tags: tags}
}

// aliases are field names that become the standard names of AT-8 (CL-1).
var aliases = map[string]string{
	"YEAR":           audiotag.FieldDate,
	"TRACKTOTAL":     audiotag.FieldTotalTracks,
	"TRACK TOTAL":    audiotag.FieldTotalTracks,
	"TOTAL TRACKS":   audiotag.FieldTotalTracks,
	"DISCTOTAL":      audiotag.FieldTotalDiscs,
	"DISC TOTAL":     audiotag.FieldTotalDiscs,
	"TOTAL DISCS":    audiotag.FieldTotalDiscs,
	"ALBUMARTIST":    audiotag.FieldAlbumArtist,
	"ALBUM_ARTIST":   audiotag.FieldAlbumArtist,
	"ALBUM ARTIST":   audiotag.FieldAlbumArtist,
	"TRACK":          audiotag.FieldTrack,
	"DISC":           audiotag.FieldDisc,
	"DISCNUMBER":     audiotag.FieldDisc,
	"TRACKNUMBER":    audiotag.FieldTrack,
	"DESCRIPTION":    audiotag.FieldComment,
	"UNSYNCEDLYRICS": audiotag.FieldLyrics,
}

// Cleanup is the outcome of Clean for one file.
type Cleanup struct {
	Plan    audiotag.Plan
	Changed bool
	Changes []string // what changes, for the preview (CL-6)
	Before  int64    // padding now
	After   int64    // padding after
}

// Clean works out what Clean up tags does to file f (CL-1 to CL-6).
func Clean(f *audiotag.File, o CleanOptions) Cleanup {
	m, conflicts := f.Merged()
	c := &cleaner{f: f, o: o, m: m}
	c.fields()
	if o.SplitNumbers && f.Format == audiotag.FLAC {
		c.split(audiotag.FieldTrack, audiotag.FieldTotalTracks)
		c.split(audiotag.FieldDisc, audiotag.FieldTotalDiscs)
	}
	c.remove()

	// CL-3, CL-4: tag types.
	p := f.PlanFor(m)
	p.Padding = o.Tags.Padding
	if f.Format == audiotag.MP3 {
		p.ID3v2Version = targetVersion(f, o)
		p.APE = o.APE == APEWrite || o.APE == APEKeep && f.Has(audiotag.APE)
		p.ID3v1 = o.ID3v1
	}
	c.tagTypes(p)
	c.conflicts(conflicts)
	c.losses(p)

	// CL-5: smallest file.
	padding, unordered := f.Padding(), f.Format == audiotag.FLAC && !f.InOrder()
	if o.Smallest {
		p.Padding = audiotag.PadNone
		if padding > 0 {
			c.note("padding %s → 0", Size(padding))
		}
		if unordered {
			c.note("metadata blocks put in order")
		}
	}
	if f.Matches(p) && !(o.Smallest && (padding > 0 || unordered)) {
		return Cleanup{Plan: p, Before: padding, After: padding}
	}
	if len(c.changes) == 0 {
		c.note("tags rewritten")
	}
	return Cleanup{Plan: p, Changed: true, Changes: c.changes, Before: padding, After: int64(p.PaddingBytes(f))}
}

// cleaner applies the rules to m, the merged tags of f, and notes what changes.
type cleaner struct {
	f       *audiotag.File
	o       CleanOptions
	m       *audiotag.Metadata
	changes []string
}

func (c *cleaner) note(format string, args ...any) {
	c.changes = append(c.changes, fmt.Sprintf(format, args...))
}

// fields applies the rules for every field (CL-1).
func (c *cleaner) fields() {
	var fields []audiotag.Field
	for _, fl := range c.m.Fields {
		name := fl.Name
		if c.o.StandardNames {
			name = standardName(c.f.Format, name)
		}
		if name != fl.Name {
			c.note("%s renamed to %s", fl.Name, name)
		}
		values := c.values(fl.Values)
		if len(values) == 0 {
			if c.o.RemoveEmpty {
				c.note("%s removed (empty)", fl.Name)
				continue
			}
			values = fl.Values
		}
		if !slices.Equal(values, fl.Values) {
			c.note("%s: %s → %s", name, quote(fl.Values), quote(values))
		}
		// Merge fields that now have the same name.
		if i := slices.IndexFunc(fields, func(g audiotag.Field) bool { return strings.EqualFold(g.Name, name) }); i >= 0 {
			fields[i].Values = append(fields[i].Values, values...)
			if c.o.Dedupe {
				fields[i].Values = dedupe(fields[i].Values)
			}
			continue
		}
		fields = append(fields, audiotag.Field{Name: name, Values: values})
	}
	c.m.Fields = fields
}

// values returns the values of a field as the rules want them.
func (c *cleaner) values(old []string) []string {
	values := slices.Clone(old)
	if c.o.Trim {
		for i, v := range values {
			values[i] = strings.TrimSpace(v)
		}
	}
	if c.o.RemoveEmpty {
		values = slices.DeleteFunc(values, func(v string) bool { return v == "" })
	}
	if c.o.Dedupe {
		values = dedupe(values)
	}
	return values
}

// remove takes out what the user doesn't want to keep (CL-2).
func (c *cleaner) remove() {
	m := c.m
	for _, name := range c.o.RemoveFields {
		name = strings.TrimSpace(name)
		if name != "" && m.Get(name) != nil {
			m.Delete(name)
			c.note("%s removed", strings.ToUpper(name))
		}
	}
	if c.o.RemovePictures && len(m.Pictures) > 0 {
		c.note("%d picture(s) removed", len(m.Pictures))
		m.Pictures = nil
	}
	if c.o.RemoveBinaryFrames {
		n := len(m.Frames) + len(m.Items)
		m.Frames = slices.DeleteFunc(m.Frames, binaryFrame)
		m.Items = nil
		if k := n - len(m.Frames); k > 0 {
			c.note("%d binary frame(s) removed", k)
		}
	}
}

// targetVersion is the ID3v2 version a write uses (CL-4): the chosen one,
// or the file's own if it shouldn't be converted.
func targetVersion(f *audiotag.File, o CleanOptions) int {
	want := o.Tags.ID3v2Version
	if want != 3 {
		want = 4
	}
	if !o.ConvertVersion {
		for _, t := range f.Tags {
			if t.Kind == audiotag.ID3v2 && (t.Version == 3 || t.Version == 4) {
				return t.Version
			}
		}
	}
	return want
}

// tagTypes notes how the tag types change.
func (c *cleaner) tagTypes(p audiotag.Plan) {
	f := c.f
	var id3 []*audiotag.Tag
	for _, t := range f.Tags {
		if t.Kind == audiotag.ID3v2 {
			id3 = append(id3, t)
		}
	}
	if len(id3) > 1 || f.Format == audiotag.FLAC && strings.Contains(strings.Join(f.Warnings, ";"), "Vorbis comment blocks") {
		c.note("duplicate tags merged")
	}
	removed := map[audiotag.Kind]bool{}
	for _, t := range f.Tags {
		if keeps(f.Format, p, t.Kind) {
			if t.Kind == audiotag.ID3v2 && t == id3[0] && t.Version != p.ID3v2Version {
				c.note("ID3v2.%d → ID3v2.%d", t.Version, p.ID3v2Version)
			}
			continue
		}
		if removed[t.Kind] {
			continue
		}
		removed[t.Kind] = true
		if t.Kind == audiotag.Lyrics3 {
			c.note("Lyrics3 removed")
		} else {
			c.note("%s removed (fields merged)", t.Label())
		}
	}
	if f.Format == audiotag.MP3 {
		c.added(p, len(id3) > 0)
	}
}

// added notes the tag types that an MP3 gets.
func (c *cleaner) added(p audiotag.Plan, hasID3v2 bool) {
	if p.APE && !c.f.Has(audiotag.APE) {
		c.note("APE added")
	}
	if p.ID3v1 && !c.f.Has(audiotag.ID3v1) {
		c.note("ID3v1 added")
	}
	if !hasID3v2 && (len(p.Meta.Fields) > 0 || len(p.Meta.Pictures) > 0) {
		c.note("ID3v2.%d added", p.ID3v2Version)
	}
}

// keeps reports whether a file of the format has a tag of this kind after p.
func keeps(format audiotag.Format, p audiotag.Plan, kind audiotag.Kind) bool {
	if format == audiotag.FLAC {
		return kind == audiotag.Vorbis
	}
	return kind == audiotag.ID3v2 || kind == audiotag.APE && p.APE || kind == audiotag.ID3v1 && p.ID3v1
}

// conflicts notes the values that tags of one file didn't agree on.
func (c *cleaner) conflicts(conflicts []audiotag.Conflict) {
	for _, x := range conflicts {
		if x.Picture {
			if !c.o.RemovePictures {
				c.note("conflict: %s has another picture than %s, %s kept", x.DroppedIn, x.KeptIn, x.KeptIn)
			}
			continue
		}
		name := x.Field
		if c.o.StandardNames {
			name = standardName(c.f.Format, name)
		}
		kept := c.m.Get(name) // after the rules
		dropped := make([]string, len(x.Dropped))
		for i, v := range x.Dropped {
			dropped[i] = strings.TrimSpace(v)
		}
		if kept == nil || slices.Equal(kept, dropped) {
			continue
		}
		c.note("conflict: %s %s (%s) vs %s (%s), %s kept", strings.ToUpper(x.Field), quote(kept), x.KeptIn,
			quote(x.Dropped), x.DroppedIn, x.KeptIn)
	}
}

// losses notes what the new tags can't hold as it is.
func (c *cleaner) losses(p audiotag.Plan) {
	for _, l := range p.Losses(c.f.Format) {
		if l.After == nil {
			c.note("%s removed (the new tag can't hold it)", l.Name)
			continue
		}
		c.note("%s: %s → %s (the new tag can't hold it otherwise)", strings.ToUpper(l.Name), quote(l.Before), quote(l.After))
	}
}

// standardName applies CL-1's standard field names: known aliases, and
// upper case for Vorbis comments (ID3v2 TXXX names keep their spelling,
// which programs such as MusicBrainz Picard depend on).
func standardName(format audiotag.Format, name string) string {
	up := strings.ToUpper(name)
	if a, ok := aliases[up]; ok {
		return a
	}
	if format == audiotag.FLAC {
		return up
	}
	return name
}

// split turns "3/12" in a Vorbis number field into number and total (CL-1). A field with more values than that
// stays as it is.
func (c *cleaner) split(nf, tf string) {
	v := c.m.First(nf)
	n, tot, ok := strings.Cut(v, "/")
	if !ok || len(c.m.Get(nf)) > 1 {
		return
	}
	n, tot = strings.TrimSpace(n), strings.TrimSpace(tot)
	c.m.Set(nf, n)
	if tot != "" && c.m.Get(tf) == nil {
		c.m.Set(tf, tot)
		c.note("%s: %q → %s, %s: %s", nf, v, n, tf, tot)
		return
	}
	c.note("%s: %q → %s", nf, v, n)
}

// binaryFrame reports whether an ID3v2 frame holds data of other programs
// rather than text (CL-2): not a text, URL, comment or lyrics frame.
func binaryFrame(f audiotag.Frame) bool {
	return !(f.ID[0] == 'T' || f.ID[0] == 'W' || f.ID == "COMM" || f.ID == "USLT")
}

func dedupe(values []string) []string {
	var out []string
	for _, v := range values {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

func quote(values []string) string {
	q := make([]string, len(values))
	for i, v := range values {
		q[i] = strconv.Quote(v)
	}
	return strings.Join(q, ", ")
}

// Size formats a byte count as KB or MB.
func Size(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%d bytes", n)
}
