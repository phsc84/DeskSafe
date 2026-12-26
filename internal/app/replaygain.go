package app

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/gui/view"
)

type replayGain struct {
	audioPage
	skip     bool
	removing bool // the rows are from Remove ReplayGain
}

const (
	gainCol = 3
	peakCol = 4
)

func newReplayGain(c common) page {
	p := &replayGain{audioPage: audioPage{common: c}}
	p.init()
	value := func(f *track) float64 {
		s := f.Gain
		if p.sortCol == peakCol {
			s = f.Peak
		}
		s, _, _ = strings.Cut(strings.TrimSpace(s), " ")
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return math.NaN()
		}
		return v
	}
	p.isEmpty = func(f *track) bool { return math.IsNaN(value(f)) }
	p.compare = func(a, b *track) int { return cmp.Compare(value(a), value(b)) }
	return p
}

// targets are the files both actions change: the selected ones, or all if none is selected (RG-1a).
func (p *replayGain) targets() []*track {
	if len(p.sel) == 0 {
		return p.usable()
	}
	return slices.DeleteFunc(p.selected(), func(f *track) bool { return f.Error != "" })
}

func (p *replayGain) scan() {
	p.removing = false
	t, skip, keep := p.a.tagOptions(), p.skip, p.keep
	p.change(p.targets(), "Scanning failed.", func(ctx context.Context, l []*core.Audio, report func(core.Progress)) (core.AudioResult, error) {
		return p.a.core.Gain(ctx, l, t, skip, keep, report)
	}, func(r core.AudioResult, took time.Duration) string {
		return count(r.Changed) + " written · " + duration(took)
	}, nil)
}

func (p *replayGain) removeGain() {
	p.removing = true
	t, keep := p.a.tagOptions(), p.keep
	p.change(p.targets(), "Removing ReplayGain failed.", func(ctx context.Context, l []*core.Audio, report func(core.Progress)) (core.AudioResult, error) {
		return p.a.core.RemoveGain(ctx, l, t, keep, report)
	}, func(r core.AudioResult, took time.Duration) string {
		return "ReplayGain removed from " + count(r.Changed) + " · " + duration(took)
	}, nil)
}

func (p *replayGain) result(f *track) view.Cell {
	r := f.row
	switch {
	case f.Error != "":
		return view.Cell{Text: f.Error, Tone: view.Problem}
	case r == nil:
		return view.Cell{}
	case r.Error != "":
		return view.Cell{Text: r.Error, Tone: view.Problem}
	case r.Changed && p.removing:
		return view.Cell{Text: "removed", Tone: view.OK}
	case r.Changed:
		return view.Cell{Text: "written", Tone: view.OK}
	case r.Note != "":
		return view.Cell{Text: r.Note, Quiet: true}
	case r.Gain != "":
		return view.Cell{Text: "unchanged (same values)", Quiet: true}
	}
	return view.Cell{Text: "unchanged", Quiet: true}
}

func (p *replayGain) show(s *view.Screen) {
	s.Title = "ReplayGain"
	s.Desc = "Measure the loudness of each MP3 and FLAC file and write its track gain and peak, so that players can play every song at the same volume. " +
		"Each file is measured on its own; there is no album gain. The audio is never changed."
	none, have := len(p.targets()) == 0, 0
	for _, f := range p.usable() {
		if f.Gain != "" {
			have++
		}
	}
	main := append([]view.Block{p.table(view.Table{
		Columns: []view.Column{{Title: "#", Width: 40, Right: true}, {Title: "File", Width: 116, Grow: 2}, {Title: "Format", Width: 60}, {Title: "Track gain", Width: 84, Right: true, Sort: true},
			{Title: "Track peak", Width: 84, Right: true, Sort: true}, {Title: "Size", Width: 66, Right: true}, {Title: "Result", Width: 100, Grow: 1}, {Title: "Folder", Width: 60, Grow: 1}},
		Row: func(i int) view.Rec {
			f := p.shown[i]
			return view.Rec{Tip: f.tip(), Cells: []view.Cell{{Text: count(f.pos + 1)}, {Text: f.Name()}, {Text: f.Format}, {Text: f.Gain}, {Text: f.Peak}, {Text: size(f.Size)}, p.result(f), {Text: f.Folder(), Quiet: true, Path: true}}}
		}})}, p.changes("ReplayGain of ")...)
	s.Blocks = []view.Block{view.Row{ID: "options", Items: []view.Item{view.Field{ID: "skip", Kind: view.Check, Text: "Skip files that already &have ReplayGain", Value: view.Checked(p.skip), Set: func(v string) { p.skip = v == view.On }}}},
		p.tagOptions(onlyNewTags),
		view.Beside{Main: main, Side: p.side(s, "Puts the files of the last run back as they were", p.canUndo())},
		p.bar(s, p.info(join(" · ", when(have > 0, count(have)+" with ReplayGain"), when(len(p.sel) > 0, "only the "+count(len(p.sel))+" selected"))),
			view.Button{ID: "remove-gain", Text: "Remo&ve ReplayGain", Tip: "Deletes the REPLAYGAIN_* fields and the RVA2 and RGAD frames of the selected files, or of all if none is selected", Do: p.removeGain, Disabled: none},
			view.Button{ID: "run", Text: "Scan and &write", Tip: "Ctrl+S; the selected files, or all if none is selected", Primary: true, Do: p.scan, Disabled: none})}
}
