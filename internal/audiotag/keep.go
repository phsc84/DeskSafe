package audiotag

import "slices"

// content is what one of the tags at the end of an MP3 gets: its metadata and
// the tag of this kind that the file has already (nil: none), whose untouched
// parts are copied from it (AT-11).
type content struct {
	meta *Metadata
	prev *Tag
}

// PlanKeeping is the plan of a write that keeps the file's tag types (RG-6a,
// ED-9): change is applied to the content of each tag by itself, so that tags
// that don't agree keep their own values. A tag that is new gets the content
// of all the others. For FLAC everything goes into the Vorbis comment (AT-12).
// change is called more than once.
func (f *File) PlanKeeping(change func(*Metadata)) Plan {
	all, _ := f.Merged()
	change(all)
	p := f.PlanFor(all)
	if f.Format == FLAC {
		return p
	}
	of := func(k Kind) content {
		i := slices.IndexFunc(f.Tags, func(t *Tag) bool { return t.Kind == k })
		if i < 0 {
			return content{meta: all}
		}
		m, _ := f.merged(func(t *Tag) bool { return t.Kind == k })
		change(m)
		return content{meta: m, prev: f.Tags[i]}
	}
	p.Meta = of(ID3v2).meta
	p.ape, p.id3v1 = of(APE), of(ID3v1)
	for _, t := range f.Tags {
		if t.Kind == Lyrics3 {
			p.lyrics3 = append(p.lyrics3, t.raw)
		}
	}
	return p
}

// PlanFor is a plan that gives the file the metadata m. Of its first ID3v2 tag, the frames of fields that m
// doesn't change are copied as they are, if the version stays the same (AT-11).
func (f *File) PlanFor(m *Metadata) Plan {
	p := Plan{Meta: m}
	if i := slices.IndexFunc(f.Tags, func(t *Tag) bool { return t.Kind == ID3v2 }); i >= 0 {
		p.id3v2 = f.Tags[i]
	}
	return p
}

// version is the ID3v2 version that p writes.
func (p Plan) version() int {
	if p.ID3v2Version == 3 {
		return 3
	}
	return 4
}

// encodedAPE and encodedID3v1 are the tags that p gives.
func (p Plan) encodedAPE() []byte {
	if p.ape.meta == nil {
		return encodeAPE(p.Meta, nil)
	}
	return encodeAPE(p.ape.meta, p.ape.prev)
}

func (p Plan) encodedID3v1() []byte {
	if p.id3v1.meta == nil {
		return encodeID3v1(p.Meta, nil)
	}
	return encodeID3v1(p.id3v1.meta, p.id3v1.prev)
}

// Loss is something of a plan's metadata that its main tag can't hold as it
// is: a field that is read back differently, or a frame or an item (After is
// nil then).
type Loss struct {
	Name          string
	Before, After []string
}

// Losses returns what of p.Meta a file of the format won't have after the
// write (CL-6).
func (p Plan) Losses(format Format) []Loss {
	want, err := expected(p, format)
	if err != nil { // the write fails with it
		return nil
	}
	got := &Metadata{}
	hasAPE := false
	for _, w := range want {
		if w.kind == ID3v2 || w.kind == Vorbis {
			got = w.meta
		}
		hasAPE = hasAPE || w.kind == APE
	}
	var out []Loss
	for _, fl := range p.Meta.Fields {
		if now := got.Get(fl.Name); len(fl.Values) > 0 && !slices.Equal(now, fl.Values) {
			out = append(out, Loss{fl.Name, fl.Values, now})
		}
	}
	have := frameKeys(got)
	for _, fr := range p.Meta.Frames {
		if now := (Frame{ID: fr.ID, Data: fr.in(p.version())}); !slices.Contains(have, frameKey(now)) {
			out = append(out, Loss{Name: fr.ID})
		}
		out = append(out, fr.innerLosses(p.version())...)
	}
	if !hasAPE {
		for _, it := range p.Meta.Items {
			out = append(out, Loss{Name: it.Key})
		}
	}
	return out
}
