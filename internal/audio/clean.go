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
	ID3v2Version int              `json:"id3v2Version"` // 3 or 4
	APE          bool             `json:"ape"`          // also write APEv2 to MP3
	ID3v1        bool             `json:"id3v1"`        // also write ID3v1 to MP3
	Padding      audiotag.Padding `json:"padding"`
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
	Trim          bool `json:"trim"`
	RemoveEmpty   bool `json:"removeEmpty"`
	Dedupe        bool `json:"dedupe"`
	StandardNames bool `json:"standardNames"`
	SplitNumbers  bool `json:"splitNumbers"`

	RemoveFields       []string `json:"removeFields"`
	RemovePictures     bool     `json:"removePictures"`
	RemoveBinaryFrames bool     `json:"removeBinaryFrames"`

	APE            string `json:"ape"`   // APEMerge, APEKeep, APEWrite
	ID3v1          bool   `json:"id3v1"` // write ID3v1 (otherwise removed)
	ConvertVersion bool   `json:"convertVersion"`
	Smallest       bool   `json:"smallest"`

	Tags TagOptions `json:"tags"`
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
	var changes []string
	note := func(format string, args ...any) { changes = append(changes, fmt.Sprintf(format, args...)) }

	// CL-1: rules on every field.
	var fields []audiotag.Field
	for _, fl := range m.Fields {
		values := slices.Clone(fl.Values)
		if o.Trim {
			for i, v := range values {
				values[i] = strings.TrimSpace(v)
			}
		}
		if o.RemoveEmpty {
			values = slices.DeleteFunc(values, func(v string) bool { return v == "" })
		}
		if o.Dedupe {
			values = dedupe(values)
		}
		name := fl.Name
		if o.StandardNames {
			name = standardName(f.Format, name)
		}
		if name != fl.Name {
			note("%s renamed to %s", fl.Name, name)
		}
		if len(values) == 0 {
			if o.RemoveEmpty {
				note("%s removed (empty)", fl.Name)
				continue
			}
			values = fl.Values
		}
		if !slices.Equal(values, fl.Values) {
			note("%s: %s → %s", name, quote(fl.Values), quote(values))
		}
		// Merge fields that now have the same name.
		if i := slices.IndexFunc(fields, func(g audiotag.Field) bool { return strings.EqualFold(g.Name, name) }); i >= 0 {
			fields[i].Values = append(fields[i].Values, values...)
			if o.Dedupe {
				fields[i].Values = dedupe(fields[i].Values)
			}
			continue
		}
		fields = append(fields, audiotag.Field{Name: name, Values: values})
	}
	m.Fields = fields
	if o.SplitNumbers && f.Format == audiotag.FLAC {
		split(m, audiotag.FieldTrack, audiotag.FieldTotalTracks, note)
		split(m, audiotag.FieldDisc, audiotag.FieldTotalDiscs, note)
	}

	// CL-2: removals.
	for _, name := range o.RemoveFields {
		name = strings.TrimSpace(name)
		if name != "" && m.Get(name) != nil {
			m.Delete(name)
			note("%s removed", strings.ToUpper(name))
		}
	}
	if o.RemovePictures && len(m.Pictures) > 0 {
		note("%d picture(s) removed", len(m.Pictures))
		m.Pictures = nil
	}
	if o.RemoveBinaryFrames {
		n := len(m.Frames) + len(m.Items)
		m.Frames = slices.DeleteFunc(m.Frames, binaryFrame)
		m.Items = nil
		if k := n - len(m.Frames); k > 0 {
			note("%d binary frame(s) removed", k)
		}
	}

	// CL-3, CL-4: tag types.
	p := audiotag.Plan{Meta: m, Padding: o.Tags.Padding}
	if f.Format == audiotag.MP3 {
		p.ID3v2Version = targetVersion(f, o)
		p.APE = o.APE == APEWrite || o.APE == APEKeep && f.Has(audiotag.APE)
		p.ID3v1 = o.ID3v1
	}
	tagChanges(f, p, conflicts, note)

	// CL-5: smallest file.
	c := Cleanup{Before: f.Padding()}
	if o.Smallest {
		p.Padding = audiotag.PadNone
		if f.Padding() > 0 {
			note("padding %s → 0", Size(f.Padding()))
		}
		if f.Format == audiotag.FLAC && !f.InOrder() {
			note("metadata blocks put in order")
		}
	}
	c.Plan = p
	c.After = int64(p.PaddingBytes(f))
	c.Changes = changes
	c.Changed = !f.Matches(p) || o.Smallest && (f.Padding() > 0 || f.Format == audiotag.FLAC && !f.InOrder())
	if !c.Changed {
		c.Changes = nil
		c.After = c.Before
	} else if len(c.Changes) == 0 {
		c.Changes = []string{"tags rewritten"}
	}
	return c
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

// tagChanges describes how the tag types change.
func tagChanges(f *audiotag.File, p audiotag.Plan, conflicts []audiotag.Conflict, note func(string, ...any)) {
	var id3 []*audiotag.Tag
	for _, t := range f.Tags {
		if t.Kind == audiotag.ID3v2 {
			id3 = append(id3, t)
		}
	}
	if len(id3) > 1 || f.Format == audiotag.FLAC && strings.Contains(strings.Join(f.Warnings, ";"), "Vorbis comment blocks") {
		note("duplicate tags merged")
	}
	removed := map[audiotag.Kind]bool{}
	for _, t := range f.Tags {
		keep := false
		switch {
		case f.Format == audiotag.FLAC:
			keep = t.Kind == audiotag.Vorbis
		case t.Kind == audiotag.ID3v2:
			keep = true
			if t.Version != p.ID3v2Version && t == id3[0] {
				note("ID3v2.%d → ID3v2.%d", t.Version, p.ID3v2Version)
			}
		case t.Kind == audiotag.APE:
			keep = p.APE
		case t.Kind == audiotag.ID3v1:
			keep = p.ID3v1
		}
		if !keep && !removed[t.Kind] {
			removed[t.Kind] = true
			if t.Kind == audiotag.Lyrics3 {
				note("Lyrics3 removed")
			} else {
				note("%s removed (fields merged)", t.Label())
			}
		}
	}
	if f.Format == audiotag.MP3 {
		if p.APE && !f.Has(audiotag.APE) {
			note("APE added")
		}
		if p.ID3v1 && !f.Has(audiotag.ID3v1) {
			note("ID3v1 added")
		}
		if len(id3) == 0 && (len(p.Meta.Fields) > 0 || len(p.Meta.Pictures) > 0) {
			note("ID3v2.%d added", p.ID3v2Version)
		}
	}
	for _, c := range conflicts {
		kept := p.Meta.Get(c.Field) // after the rules
		dropped := make([]string, len(c.Dropped))
		for i, v := range c.Dropped {
			dropped[i] = strings.TrimSpace(v)
		}
		if kept == nil || slices.Equal(kept, dropped) {
			continue
		}
		note("conflict: %s %s (%s) vs %s (%s), %s kept", strings.ToUpper(c.Field), quote(kept), c.KeptIn,
			quote(c.Dropped), c.DroppedIn, c.KeptIn)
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

// split turns "3/12" in a Vorbis number field into number and total (CL-1).
func split(m *audiotag.Metadata, nf, tf string, note func(string, ...any)) {
	v := m.First(nf)
	n, tot, ok := strings.Cut(v, "/")
	if !ok {
		return
	}
	n, tot = strings.TrimSpace(n), strings.TrimSpace(tot)
	m.Set(nf, n)
	if tot != "" && m.Get(tf) == nil {
		m.Set(tf, tot)
		note("%s: %q → %s, %s: %s", nf, v, n, tf, tot)
		return
	}
	note("%s: %q → %s", nf, v, n)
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
