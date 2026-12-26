package app

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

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
	pos   int            // in the list
	row   *core.AudioRow // of the last preview or run
	ran   bool           // row is from a run, not a preview
	tags  *core.Tags     // on Edit tags, nil until they are read
	edit  *tagEdit       // on Edit tags, what isn't saved yet
	asked int            // on Edit tags, the last reading of its tags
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
		p.listed()
	})
}

func (p *audioPage) usable() []*track {
	return slices.DeleteFunc(slices.Clone(p.files), func(f *track) bool { return f.Error != "" })
}

func (p *audioPage) selected() []*track { return pick(p.shown, p.sel) }

// targets are the files a run changes: the selected ones, or all if none is selected (CL-7, RG-1a).
func (p *audioPage) targets() []*track {
	if len(p.sel) == 0 {
		return p.usable()
	}
	return slices.DeleteFunc(p.selected(), func(f *track) bool { return f.Error != "" })
}

// onlySelected says below the list that a run leaves out the others.
func (p *audioPage) onlySelected() string {
	return when(len(p.sel) > 0, "only the "+count(len(p.sel))+" selected")
}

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
	p.sel = nil
	p.listed()
}

func (p *audioPage) empty() {
	p.files, p.sel, p.cleared = nil, nil, true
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
		p.listed()
	})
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
