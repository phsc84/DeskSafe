package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/phsc84/desksafe/internal/audio"
	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/gui/view"
)

type tagClean struct {
	audioPage
	opt    audio.CleanOptions
	fields string             // to remove, as typed
	stop   context.CancelFunc // of the preview; nil when there is none
}

func newTagClean(c common) page {
	p := &tagClean{audioPage: audioPage{common: c}}
	p.init()
	p.opt = audio.DefaultCleanOptions(c.a.tagOptions())
	p.listed = func() { p.arrange(); p.preview(0) }
	p.retag = func() { p.opt.Tags = p.a.tagOptions(); p.preview(0) }
	return p
}

func (p *tagClean) options() audio.CleanOptions {
	o := p.opt
	o.Tags, o.RemoveFields = p.a.tagOptions(), nil
	for _, s := range strings.Split(p.fields, ",") {
		if s = strings.TrimSpace(s); s != "" {
			o.RemoveFields = append(o.RemoveFields, s)
		}
	}
	return o
}

// preview works out again what would change (CL-6), after a pause in typing. The rows are out of date at once.
func (p *tagClean) preview(wait time.Duration) {
	if p.stop != nil {
		p.stop()
		p.stop = nil
	}
	for _, f := range p.files {
		f.row, f.ran = nil, false
	}
	files := p.usable()
	if len(files) == 0 {
		return
	}
	ctx, stop := context.WithCancel(p.a.ctx)
	p.stop = stop
	o, in := p.options(), audios(files)
	var r core.AudioResult
	p.a.beside(func() (err error) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
		r, err = p.a.core.PreviewClean(ctx, in, o, func(core.Progress) {})
		return err
	}, func(err error) {
		if ctx.Err() != nil {
			return
		}
		stop()
		p.stop = nil
		if err != nil {
			p.fail("The preview failed.", err)
			return
		}
		for i, f := range files {
			if i < len(r.Rows) && r.Rows[i].Done {
				f.row = &r.Rows[i]
			}
		}
		if p.only {
			p.arrange()
		}
	})
}

// todo are the files that Clean up changes now (CL-7).
func (p *tagClean) todo() []*track {
	return slices.DeleteFunc(p.targets(), func(f *track) bool { return f.ran || f.row == nil || !f.row.Changed })
}

func (p *tagClean) run() {
	files, rows := p.todo(), map[*track]*core.AudioRow{}
	for _, f := range p.files {
		rows[f] = f.row
	}
	o, keep := p.options(), p.keep
	p.change(files, "Cleaning up failed.", func(ctx context.Context, l []*core.Audio, report func(core.Progress)) (core.AudioResult, error) {
		return p.a.core.Clean(ctx, l, o, keep, report)
	}, func(r core.AudioResult, took time.Duration) string {
		return join(" · ", count(r.Changed)+" changed", size(r.Before)+" → "+size(r.After), duration(took))
	}, func() {
		for _, f := range p.files { // the others keep their preview or earlier result
			if f.row == nil {
				f.row = rows[f]
			}
		}
	})
}

func (p *tagClean) result(f *track) view.Cell {
	r := f.row
	switch {
	case f.Error != "":
		return view.Cell{Text: f.Error, Tone: view.Problem}
	case r == nil:
		return view.Cell{}
	case r.Error != "":
		return view.Cell{Text: r.Error, Tone: view.Problem}
	case !r.Changed:
		return view.Cell{Text: "unchanged", Quiet: true}
	case !f.ran:
		return view.Cell{Text: plural(max(len(r.Changes), 1), "change")}
	}
	text := "same size"
	if d := r.After - r.Before; d > 0 {
		text = "+" + size(d)
	} else if d < 0 {
		text = "−" + size(-d)
	}
	return view.Cell{Text: "changed · " + text, Tone: view.OK}
}

func (p *tagClean) show(s *view.Screen) {
	s.Title = "Clean up tags"
	s.Desc = "Tidy the tags of MP3 and FLAC files, choose which tag types they keep and make them smaller. The audio is never changed. Nothing is written until you press Clean up."
	o := &p.opt
	check := func(id, text, tip string, v *bool) view.Item {
		return view.Field{ID: id, Kind: view.Check, Text: text, Tip: tip, Value: view.Checked(*v), Set: func(x string) { *v = x == view.On; p.preview(0) }}
	}
	v1 := "false"
	if o.ID3v1 {
		v1 = "true"
	}
	s.Blocks = []view.Block{view.Form{ID: "rules", Label: 100, Lines: []view.Line{
		{Label: "Rules", Items: []view.Item{check("trim", "&Trim spaces", "", &o.Trim), check("empty", "Remove empt&y fields", "", &o.RemoveEmpty),
			check("dedupe", "Remove re&peated values", "", &o.Dedupe),
			check("names", "Standar&d field names", "YEAR → DATE, ALBUMARTIST → ALBUM ARTIST, …; FLAC field names in upper case", &o.StandardNames),
			check("numbers", "&Split track and disc numbers", "FLAC: TRACKNUMBER 3/12 becomes TRACKNUMBER 3 and TOTALTRACKS 12", &o.SplitNumbers)}},
		{Label: "Remove &fields", Items: []view.Item{view.Field{ID: "fields", Kind: view.Edit, Value: p.fields, Cue: "e.g. COMMENT, ENCODED BY", Width: 230,
			Set: func(v string) { p.fields = v; p.preview(400 * time.Millisecond) }},
			check("pictures", "P&ictures", "", &o.RemovePictures),
			check("binary", "Unknown &binary frames", "PRIV, GEOB, POPM, …: data of other programs, such as play counts", &o.RemoveBinaryFrames)}},
		{Label: "MP3 tag types", Items: []view.Item{view.Label{Text: "AP&Ev2"},
			view.Field{ID: "ape", Kind: view.Choice, Value: o.APE, Width: 200, Set: func(v string) { o.APE = v; p.preview(0) },
				Options: []view.Option{{Value: audio.APEMerge, Text: "Merge into ID3v2 and remove"}, {Value: audio.APEKeep, Text: "Keep (also updated)"}, {Value: audio.APEWrite, Text: "Write"}}},
			view.Label{Text: "ID3v1 ta&g"}, view.Field{ID: "id3v1", Kind: view.Choice, Value: v1, Width: 100, Set: func(v string) { o.ID3v1 = v == "true"; p.preview(0) },
				Options: []view.Option{{Value: "false", Text: "Remove"}, {Value: "true", Text: "Write"}}},
			check("version", "Con&vert ID3v2 to the chosen version", "", &o.ConvertVersion),
			check("smallest", "Sma&llest file", "No padding: the smallest file. Every later tag change then rewrites the whole file; on local disks that takes a moment, on the NAS longer.", &o.Smallest)}}}},
		p.tagOptions("")}
	todo := len(p.todo())
	title, more := "What Clean up changes in ", count(todo)+" to change"
	if l := p.selected(); len(l) > 0 && l[0].ran {
		title = "What was changed in "
	}
	if todo == 0 && slices.ContainsFunc(p.files, func(f *track) bool { return f.ran }) {
		more = ""
	}
	if p.stop != nil {
		more = "working out what changes…"
	}
	main := append([]view.Block{p.table(view.Table{
		Columns: []view.Column{{Title: "#", Width: 40, Right: true}, {Title: "File", Width: 124, Grow: 2}, {Title: "Format", Width: 60}, {Title: "Tags", Width: 118, Grow: 1},
			{Title: "Size", Width: 66, Right: true}, {Title: "Result", Width: 100, Grow: 1}, {Title: "Folder", Width: 60, Grow: 1}},
		Row: func(i int) view.Rec {
			f := p.shown[i]
			return view.Rec{Tip: f.tip(), Cells: []view.Cell{{Text: count(f.pos + 1)}, {Text: f.Name()}, {Text: f.Format}, f.tagsCell(), {Text: size(f.Size)}, p.result(f), {Text: f.Folder(), Quiet: true, Path: true}}}
		}})}, p.changes(title)...)
	s.Blocks = append(s.Blocks, view.Beside{Main: main, Side: p.side(s, "Puts the files of the last clean-up back as they were", p.canUndo())},
		p.bar(s, p.info(join(" · ", more, p.onlySelected())), view.Button{ID: "run", Text: "Clea&n up", Tip: "Ctrl+S; the selected files, or all if none is selected", Primary: true, Do: p.run, Disabled: p.stop != nil || todo == 0}))
}
