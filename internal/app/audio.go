package app

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/phsc84/desksafe/internal/audio"
	"github.com/phsc84/desksafe/internal/audiotag"
	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/settings"
)

// track is a file on an audio page.
type track struct {
	*core.Audio
	pos  int            // in the list
	row  *core.AudioRow // of the last preview or run
	tags *core.Tags     // on Edit tags, nil until they are read
	edit *tagEdit       // on Edit tags, what isn't saved yet
}

// audioPage is what the audio pages share (SPEC-audio 5.0): the list, Only problems, the Tag options, runs
// with their summary, and Undo.
type audioPage struct {
	common
	sel      []int // rows of shown
	files    []*track
	shown    []*track
	only     bool // Only problems
	keep     bool // Keep modification date
	optsOpen bool // Tag options are shown
	ran      bool // the rows are from a run, not a preview
	cleared  bool // the list was cleared, which ends Undo (AU-9)

	sortCol int // -1 for the order of the list
	desc    bool

	listed  func()                // files were added, removed or changed
	retag   func()                // the Tag options changed
	compare func(a, b *track) int // for sortCol; nil if the page can't be sorted
	isEmpty func(f *track) bool   // has no value to sort by: it comes last
}

func (p *audioPage) init() {
	p.sortCol = -1
	p.listed, p.retag = p.arrange, func() {}
}

func (p *audioPage) take(files []found) { p.add(pathsOf(files)) }

// add lists files, and those in folders with all their subfolders (AU-2).
func (p *audioPage) add(paths []string) {
	foot, files := p.running("Reading the tags…"), []*core.Audio(nil)
	left := audio.MaxFiles - len(p.files)
	p.a.beside(func() (err error) {
		files, err = core.ListAudio(p.a.ctx, paths, left, func(core.Progress) {})
		return err
	}, func(err error) {
		if p.foot == foot {
			p.clear()
		}
		if err != nil {
			if !cancelled(err) {
				p.fail("The files couldn't be listed.", err)
			}
			return
		}
		known := map[string]bool{}
		for _, f := range p.files {
			known[strings.ToLower(f.Path)] = true
		}
		added := 0
		for _, f := range files {
			if k := strings.ToLower(f.Path); !known[k] {
				known[k] = true
				p.files = append(p.files, &track{Audio: f})
				added++
			}
		}
		switch {
		case len(files) == 0:
			p.error("No MP3 or FLAC files were found there.", "")
		case added == 0:
			p.error("These files are listed already.", "")
		}
		p.ran = false
		p.listed()
	})
}

func (p *audioPage) usable() []*track {
	return slices.DeleteFunc(slices.Clone(p.files), func(f *track) bool { return f.Error != "" })
}

func (p *audioPage) selected() []*track { return pick(p.shown, p.sel) }

// problem: the file counts for Only problems (AU-14).
func (f *track) problem() bool {
	return f.Error != "" || f.row != nil && f.row.Error != "" || len(f.Warnings) > 0
}

// arrange works out the rows and keeps the selection.
func (p *audioPage) arrange() {
	selected := map[*track]bool{}
	for _, f := range p.selected() {
		selected[f] = true
	}
	p.shown, p.sel = nil, nil
	for i, f := range p.files {
		f.pos = i
		if !p.only || f.problem() {
			p.shown = append(p.shown, f)
		}
	}
	if p.sortCol >= 0 && p.compare != nil {
		slices.SortStableFunc(p.shown, func(a, b *track) int {
			x, y := p.isEmpty(a), p.isEmpty(b)
			if x || y { // those without a value come last either way
				return cmp.Compare(btoi(x), btoi(y))
			}
			if p.desc {
				a, b = b, a
			}
			return p.compare(a, b)
		})
	}
	for i, f := range p.shown {
		if selected[f] {
			p.sel = append(p.sel, i)
		}
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// sort sorts by a column; a second click reverses (RG-10).
func (p *audioPage) sort(col int) {
	p.desc = p.sortCol == col && !p.desc
	p.sortCol = col
	p.arrange()
}

func (p *audioPage) remove() {
	gone := map[*track]bool{}
	for _, f := range p.selected() {
		gone[f] = true
	}
	p.files = slices.DeleteFunc(slices.Clone(p.files), func(f *track) bool { return gone[f] })
	p.sel, p.ran = nil, false
	p.listed()
}

func (p *audioPage) empty() {
	p.files, p.sel, p.ran, p.cleared = nil, nil, false, true
	p.clear()
	p.listed()
}

func (p *audioPage) moved(moves core.Moves) {
	for _, f := range p.files {
		if to := moves.Of(f.Path); to != f.Path {
			n := *f.Audio
			n.Path, f.Audio = to, &n
		}
	}
}

// touched reads files again that another audio page has changed.
func (p *audioPage) touched(paths map[string]bool) {
	var old []*track
	var files []*core.Audio
	for _, f := range p.files {
		if paths[strings.ToLower(f.Path)] {
			old, files = append(old, f), append(files, f.Audio)
		}
	}
	if len(old) == 0 {
		return
	}
	var fresh []*core.Audio
	p.a.beside(func() error { fresh = reopen(files); return nil }, func(err error) {
		if err != nil {
			p.fail("The changed files couldn't be read again.", err)
			return
		}
		for i, f := range old {
			f.Audio, f.row, f.tags = fresh[i], nil, nil
		}
		p.ran = false
		p.listed()
	})
}

func reopen(files []*core.Audio) []*core.Audio {
	out := make([]*core.Audio, len(files))
	for i, f := range files {
		out[i] = core.OpenAudio(f.Path)
	}
	return out
}

func audios(files []*track) []*core.Audio {
	out := make([]*core.Audio, len(files))
	for i, f := range files {
		out[i] = f.Audio
	}
	return out
}

func failures(files []*track) string {
	var l []string
	for _, f := range files {
		if f.row != nil && f.row.Error != "" && len(l) < 30 {
			l = append(l, f.Name()+": "+f.row.Error)
		}
	}
	return lines(l)
}

// change runs a job that changes files, and shows the outcome in the rows and the result line (AU-14).
func (p *audioPage) change(files []*track, failed string, run func(ctx context.Context, files []*core.Audio, report func(core.Progress)) (core.AudioResult, error),
	text func(r core.AudioResult, took time.Duration) string, after func()) {
	var r core.AudioResult
	var fresh []*core.Audio
	in := audios(files)
	p.cleared = false
	p.start(job{text: "0 of " + count(len(files)), inPlace: true,
		run: func(ctx context.Context, report func(core.Progress)) (err error) {
			r, err = run(ctx, in, report)
			fresh = reopen(in)
			return err
		},
		done: func(err error, took time.Duration) {
			for _, f := range p.files {
				f.row = nil
			}
			first, paths := "", map[string]bool{}
			for i, f := range files {
				if i < len(fresh) {
					f.Audio = fresh[i]
				}
				if i < len(r.Rows) && r.Rows[i].Done {
					if f.row = &r.Rows[i]; f.row.Changed {
						paths[strings.ToLower(f.Path)] = true
						if first == "" {
							first = f.Path
						}
					}
				}
			}
			p.ran = true
			line := text(r, took) + when(r.Failed > 0, " · "+count(r.Failed)+" failed")
			lost := when(r.Changed > 0 && p.a.core.CanUndo(p.tool.id) == 0, " · Undo isn't available for this run (too much metadata).")
			switch {
			case cancelled(err):
				were := " files were"
				if r.Changed == 1 {
					were = " file was"
				}
				p.error("Cancelled. "+count(r.Changed)+were+" changed before; the others stay as they were."+lost, failures(files))
			case err != nil:
				p.fail(failed, err)
			case r.Changed > 0 || r.Failed == 0:
				p.ok(line+lost, failures(files), first, false)
			default:
				p.error(line, failures(files))
			}
			if after != nil {
				after()
			}
			p.arrange()
			p.a.changed(&p.common, paths)
		}})
}

func (p *audioPage) canUndo() bool { return !p.cleared && p.a.core.CanUndo(p.tool.id) > 0 }

// undo puts the files of the last run back (AU-9). What can't be restored can be tried again.
func (p *audioPage) undo() {
	var out []audio.Restored
	files := audios(p.files)
	var fresh []*core.Audio
	p.start(job{text: "Undoing…", inPlace: true,
		progress: func(g core.Progress) string { return "Undoing: " + count(g.Done) + " of " + count(g.Total) },
		run: func(ctx context.Context, report func(core.Progress)) (err error) {
			out, err = p.a.core.Undo(ctx, p.tool.id, report)
			fresh = reopen(files)
			return err
		},
		done: func(err error, _ time.Duration) {
			good, bad, paths := 0, []string(nil), map[string]bool{}
			for _, r := range out {
				if r.Err != nil {
					bad = append(bad, r.Path+": "+core.Message(r.Err))
				} else {
					good++
					paths[strings.ToLower(r.Path)] = true
				}
			}
			text := plural(good, "file") + " put back as they were."
			if good == 1 {
				text = "1 file put back as it was."
			}
			switch {
			case err != nil && !cancelled(err):
				p.fail("Undo failed.", err)
			case len(bad) > 0:
				p.error(text+" · "+count(len(bad))+" failed", lines(bad))
			default:
				p.ok(text, "", "", false)
			}
			for i, f := range p.files {
				if f.row = nil; i < len(fresh) {
					f.Audio = fresh[i]
				}
				f.tags = nil
			}
			p.ran = false
			p.listed()
			p.a.changed(&p.common, paths)
		}})
}

// --- Tag options (AU-8), shared by the pages ----------------------------------------------------

func (a *App) tagOptions() audio.TagOptions {
	if t := a.env.AudioTags; t != nil {
		return core.CheckTags(audio.TagOptions{ID3v2Version: t.ID3v2Version, APE: t.APE, ID3v1: t.ID3v1, Padding: audiotag.Padding(t.Padding)})
	}
	return audio.DefaultTagOptions
}

func (p *audioPage) setTags(f func(*audio.TagOptions)) {
	t := p.a.tagOptions()
	f(&t)
	s := settings.AudioTags{ID3v2Version: t.ID3v2Version, APE: t.APE, ID3v1: t.ID3v1, Padding: int(t.Padding)}
	p.a.env.AudioTags = &s
	if save := p.a.env.SaveAudioTags; save != nil {
		save(s)
	}
	for _, o := range p.a.pages {
		if x, ok := o.(interface{ tagsChanged() }); ok {
			x.tagsChanged()
		}
	}
}

func (p *audioPage) tagsChanged() { p.retag() }

func (p *audioPage) tagOptions(note string) view.Block {
	t := p.a.tagOptions()
	blocks := []view.Block{view.Row{ID: "tag-opts", Items: []view.Item{view.Label{Text: "MP3 tag version"},
		view.Field{ID: "tag-version", Kind: view.Choice, Value: strconv.Itoa(t.ID3v2Version), Width: 200, Options: []view.Option{{Value: "4", Text: "ID3v2.4"}, {Value: "3", Text: "ID3v2.3 (older car radios)"}},
			Set: func(v string) { p.setTags(func(t *audio.TagOptions) { t.ID3v2Version, _ = strconv.Atoi(v) }) }},
		view.Field{ID: "tag-ape", Kind: view.Check, Text: "Also write APEv2 to MP3", Value: view.Checked(t.APE), Set: func(v string) { p.setTags(func(t *audio.TagOptions) { t.APE = v == view.On }) }},
		view.Field{ID: "tag-v1", Kind: view.Check, Text: "Also write ID3v1 to MP3", Value: view.Checked(t.ID3v1), Set: func(v string) { p.setTags(func(t *audio.TagOptions) { t.ID3v1 = v == view.On }) }},
		view.Label{Text: "Padding"},
		view.Field{ID: "tag-padding", Kind: view.Choice, Value: strconv.Itoa(int(t.Padding)), Width: 140, Options: []view.Option{{Value: "0", Text: "Standard (4 KB)"}, {Value: "1", Text: "Keep"}, {Value: "2", Text: "None"}},
			Set: func(v string) {
				p.setTags(func(t *audio.TagOptions) { n, _ := strconv.Atoi(v); t.Padding = audiotag.Padding(n) })
			}}}}}
	if note != "" {
		blocks = append([]view.Block{view.Text{ID: "tag-note", Text: note, Quiet: true}}, blocks...)
	}
	return view.Fold{ID: "tags", Title: "Tag options", Open: p.optsOpen, Toggle: func() { p.optsOpen = !p.optsOpen }, Blocks: blocks}
}

const onlyNewTags = "Files keep their tag types and ID3v2 version; these apply to tags that have to be added."

// --- parts of the page --------------------------------------------------------------------------

// table completes the list of a page.
func (p *audioPage) table(t view.Table) view.Table {
	t.ID, t.Name, t.Count, t.Selected, t.Select = "list", "Audio files", len(p.shown), p.sel, func(sel []int) { p.sel = sel }
	t.SortCol, t.Desc, t.Empty = p.sortCol, p.desc, "Drop MP3 and FLAC files or folders here, or click Add files…"
	if p.compare != nil {
		t.Sort = p.sort
	}
	return t
}

func (f *track) tip() string {
	why := ""
	if f.row != nil {
		why = f.row.Error
	}
	return join("\n", append([]string{f.Path, f.Error, why}, f.Warnings...)...)
}

// side are the buttons beside the list; more stand before Undo.
func (p *audioPage) side(s *view.Screen, undoTip string, undo bool, more ...view.Button) []view.Block {
	add := view.Button{ID: "add", Text: "&Add files…", Tip: "Ctrl+O", Do: func() {
		p.a.openFiles(&p.common, func(d dialog.Dialogs) ([]string, error) { return d.OpenAudio("Add MP3 and FLAC files") }, p.add)
	}}
	folder := view.Button{ID: "add-folder", Text: "Add f&older…", Do: func() {
		p.a.openFiles(&p.common, func(d dialog.Dialogs) ([]string, error) { return d.OpenFolders("Add folders with MP3 and FLAC files") }, p.add)
	}}
	remove := view.Button{ID: "remove", Text: "Re&move", Tip: "Del", Do: p.remove, Disabled: len(p.sel) == 0}
	rows := [][]view.Button{{add}, {folder}, {}, {remove}, {{ID: "clear", Text: "&Clear", Do: p.empty, Disabled: len(p.files) == 0}}, {}}
	for _, b := range more {
		rows = append(rows, []view.Button{b})
	}
	key(s, "Ctrl+O", add)
	key(s, "Del", remove)
	return []view.Block{view.Buttons{Rows: append(rows, []view.Button{{ID: "undo", Text: "&Undo", Tip: undoTip, Do: p.undo, Disabled: !undo}})}}
}

// bar is the line below the list.
func (p *audioPage) bar(s *view.Screen, info string, buttons ...view.Button) view.Block {
	items := []view.Item{view.Label{ID: "info", Text: info, Tip: info, Quiet: true, Fill: true},
		view.Field{ID: "only", Kind: view.Check, Text: "Only p&roblems", Value: view.Checked(p.only), Set: func(v string) { p.only = v == view.On; p.arrange() }},
		view.Field{ID: "keep", Kind: view.Check, Text: "&Keep modification date", Value: view.Checked(p.keep), Set: func(v string) { p.keep = v == view.On }}}
	for _, b := range buttons {
		if items = append(items, b); b.Primary {
			key(s, "Ctrl+S", b)
		}
	}
	return view.Row{ID: "bar", Items: items}
}

func (p *audioPage) info(more string) string {
	if len(p.files) == 0 {
		return ""
	}
	ok, total := p.usable(), int64(0)
	for _, f := range ok {
		total += f.Size
	}
	return join(" · ", plural(len(ok), "file"), size(total), more, unreadable(len(p.files)-len(ok)))
}

// changes says what the preview or run found in the first selected file (CL-6, RG-10).
func (p *audioPage) changes(title string) []view.Block {
	l := p.selected()
	if len(l) == 0 {
		return nil
	}
	f := l[0]
	out := []view.Block{view.Text{ID: "changes", Text: title + f.Name() + ":", Style: view.Strong}}
	n := len(out)
	for _, w := range f.Warnings {
		out = append(out, view.Text{Text: w, Tone: view.Warning})
	}
	if r := f.row; r != nil {
		for i, c := range r.Changes {
			if i == 40 {
				out = append(out, view.Text{Text: count(len(r.Changes)-i) + " more", Quiet: true})
				break
			}
			out = append(out, view.Text{Text: c})
		}
		if r.Note != "" {
			out = append(out, view.Text{Text: r.Note})
		}
		if r.Error != "" {
			out = append(out, view.Text{Text: r.Error, Tone: view.Problem})
		}
	}
	if f.Error != "" {
		out = append(out, view.Text{Text: f.Error, Tone: view.Problem})
	}
	if len(out) == n {
		if f.row == nil {
			return nil // nothing to say yet
		}
		out = append(out, view.Text{Text: "unchanged", Quiet: true})
	}
	return out
}

// tagsCell is the Tags column (AU-13).
func (f *track) tagsCell() view.Cell {
	t := strings.Join(f.Tags, " · ")
	if t == "" && f.Error == "" {
		t = "no tags"
	}
	if len(f.Warnings) > 0 {
		return view.Cell{Text: t, Tone: view.Warning}
	}
	return view.Cell{Text: t}
}

// --- Clean up tags (5.1) --------------------------------------------------------------------------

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
	p.ran = false
	for _, f := range p.files {
		f.row = nil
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

func (p *tagClean) run() {
	files := slices.DeleteFunc(p.usable(), func(f *track) bool { return f.row == nil || !f.row.Changed })
	o, keep := p.options(), p.keep
	p.change(files, "Cleaning up failed.", func(ctx context.Context, l []*core.Audio, report func(core.Progress)) (core.AudioResult, error) {
		return p.a.core.Clean(ctx, l, o, keep, report)
	}, func(r core.AudioResult, took time.Duration) string {
		return join(" · ", count(r.Changed)+" changed", size(r.Before)+" → "+size(r.After), duration(took))
	}, func() {
		for _, f := range p.usable() { // the others needed nothing
			if f.row == nil && !slices.Contains(files, f) {
				f.row = &core.AudioRow{Done: true}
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
	case !p.ran:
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
	todo := 0
	for _, f := range p.usable() {
		if f.row != nil && f.row.Changed {
			todo++
		}
	}
	title, more := "What Clean up changes in ", count(todo)+" to change"
	if p.ran {
		title, more = "What was changed in ", ""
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
		p.bar(s, p.info(more), view.Button{ID: "run", Text: "Clea&n up", Tip: "Ctrl+S", Primary: true, Do: p.run, Disabled: p.ran || p.stop != nil || todo == 0}))
}

// --- ReplayGain (5.2) --------------------------------------------------------------------------------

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

func (p *replayGain) scan() {
	p.removing = false
	t, skip, keep := p.a.tagOptions(), p.skip, p.keep
	p.change(p.usable(), "Scanning failed.", func(ctx context.Context, l []*core.Audio, report func(core.Progress)) (core.AudioResult, error) {
		return p.a.core.Gain(ctx, l, t, skip, keep, report)
	}, func(r core.AudioResult, took time.Duration) string {
		return count(r.Changed) + " written · " + duration(took)
	}, nil)
}

func (p *replayGain) removeGain() {
	p.removing = true
	t, keep := p.a.tagOptions(), p.keep
	p.change(p.usable(), "Removing ReplayGain failed.", func(ctx context.Context, l []*core.Audio, report func(core.Progress)) (core.AudioResult, error) {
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
	ok, have := p.usable(), 0
	for _, f := range ok {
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
		p.bar(s, p.info(when(have > 0, count(have)+" with ReplayGain")),
			view.Button{ID: "remove-gain", Text: "Remo&ve ReplayGain", Tip: "Deletes the REPLAYGAIN_* fields and the RVA2 and RGAD frames", Do: p.removeGain, Disabled: len(ok) == 0},
			view.Button{ID: "run", Text: "Scan and &write", Tip: "Ctrl+S", Primary: true, Do: p.scan, Disabled: len(ok) == 0})}
}
