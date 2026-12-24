package app

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/phsc84/desksafe/internal/audio"
	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/gui/view"
)

// editTags is 5.3 of SPEC-audio: changes stay on the page until Save (ED-7).
type editTags struct {
	audioPage

	// The panel for the selected files, until the selection changes:
	panel  []*track
	multi  map[string]bool       // fields whose values differed when it was opened
	typed  map[string]string     // fields as they were typed
	before map[string][][]string // what each file had before the typing
	added  []string              // fields added by hand
	name   string                // of a new field
	nameOK bool

	reads     int  // counts how often tags were read, so that only the last reading of a file counts
	numbering bool // Number tracks is open (ED-5)
	first     string
	total     bool
}

func newEditTags(c common) page {
	p := &editTags{audioPage: audioPage{common: c}, first: "1", total: true}
	p.init()
	p.listed = p.load
	p.retag = func() { // what a save writes, and with it the hints, may be different now
		for _, f := range p.files {
			f.tags = nil
		}
		p.load()
	}
	p.isEmpty = func(f *track) bool { return p.sortText(f) == "" }
	p.compare = func(a, b *track) int {
		if p.sortCol == 0 {
			return cmp.Compare(a.pos, b.pos)
		}
		return natural(p.sortText(a), p.sortText(b))
	}
	return p
}

// load reads the tags of files that are new or were changed.
func (p *editTags) load() {
	p.arrange()
	p.close()
	p.reads++
	mine := p.reads
	var files []*track
	var paths []string
	for _, f := range p.files {
		if f.Error == "" && f.tags == nil {
			f.asked = mine
			files, paths = append(files, f), append(paths, f.Path)
		}
	}
	if len(files) == 0 {
		return
	}
	t := p.a.tagOptions()
	tags := make([]*core.Tags, len(paths))
	p.a.beside(func() error {
		for i, path := range paths {
			if p.a.ctx.Err() == nil {
				tags[i] = core.ReadTags(path, t)
			}
		}
		return nil
	}, func(err error) {
		if err != nil {
			p.fail("The tags couldn't be read.", err)
		}
		for i, f := range files {
			if f.asked != mine { // read again since then, after a save or with other options
				continue
			}
			if f.tags = tags[i]; f.tags != nil && f.tags.Error != "" {
				f.row = &core.AudioRow{Error: f.tags.Error}
			}
		}
		p.arrange()
		p.close()
	})
}

// close forgets what belongs to the panel, which is opened anew for the selection.
func (p *editTags) close() { p.panel = nil }

// editable are the selected files whose tags can be changed.
func (p *editTags) editable() []*track {
	return slices.DeleteFunc(p.selected(), func(f *track) bool { return f.Error != "" || f.tags == nil || f.tags.Error != "" })
}

func (p *editTags) unsavedFiles() []*track {
	return slices.DeleteFunc(slices.Clone(p.files), func(f *track) bool { return f.edit == nil })
}

func (p *editTags) unsaved() string {
	switch n := len(p.unsavedFiles()); n {
	case 0:
		return ""
	case 1:
		return "1 file in Edit tags has unsaved changes."
	default:
		return count(n) + " files in Edit tags have unsaved changes."
	}
}

// --- the list ---------------------------------------------------------------------------------------------

func (p *editTags) sortText(f *track) string {
	switch p.sortCol {
	case 0:
		return "#"
	case 1:
		return f.Name()
	case 5:
		return f.trackNumber()
	case 7:
		return f.Folder()
	}
	return f.value(map[int]string{2: "TITLE", 3: "ARTIST", 4: "ALBUM", 6: "DATE"}[p.sortCol])
}

func (p *editTags) row(i int) view.Rec {
	f := p.shown[i]
	name := view.Cell{Text: f.Name()}
	switch {
	case f.Error != "":
		name.Tone = view.Problem
	case f.edit != nil:
		name.Text, name.Strong = "● "+name.Text, true
	}
	tip := f.tip()
	if f.tags != nil && f.tags.Error != "" && !strings.Contains(tip, f.tags.Error) {
		tip += "\n" + f.tags.Error
	}
	return view.Rec{Tip: tip, Cells: []view.Cell{{Text: count(f.pos + 1)}, name, {Text: f.value("TITLE")}, {Text: f.value("ARTIST")}, {Text: f.value("ALBUM")},
		{Text: f.trackNumber()}, {Text: f.value("DATE")}, {Text: f.Folder(), Quiet: true, Path: true}}}
}

func (p *editTags) empty() {
	then := func() {
		for _, f := range p.files {
			f.edit = nil
		}
		p.audioPage.empty()
	}
	k := len(p.unsavedFiles())
	if k == 0 {
		then()
		return
	}
	have := " files have"
	if k == 1 {
		have = " file has"
	}
	p.a.front.Ask(view.Question{Title: "Discard the changes?", Text: count(k) + have + " unsaved changes.", Buttons: []string{"Discard", "Keep editing"}, Default: 1, Warning: true}, func(i int) {
		if i == 0 {
			then()
		}
	})
}

// --- the panel (ED-2 to ED-6) ---------------------------------------------------------------------------

// number numbers the selected files in the order of the rows (ED-5).
func (p *editTags) number() {
	start, err := strconv.Atoi(strings.TrimSpace(p.first))
	if err != nil || start < 0 {
		start = 1
	}
	files := p.editable()
	for i, f := range files {
		f.set("TRACKNUMBER", []string{strconv.Itoa(start + i)})
		if p.total {
			f.set("TOTALTRACKS", []string{strconv.Itoa(len(files))})
		}
	}
	p.numbering = false
	p.close()
}

// --- Save ------------------------------------------------------------------------------------------------

func (p *editTags) save() {
	files := p.unsavedFiles()
	edits := make([]audio.Edit, len(files))
	for i, f := range files {
		e := f.edit
		edits[i] = audio.Edit{RemovePictures: e.removePictures, RemoveTypes: e.removeTypes}
		if e.cover != nil {
			edits[i].Cover = e.cover.Picture
		}
		for name, v := range e.fields {
			edits[i].Fields = append(edits[i].Fields, audio.FieldEdit{Name: name, Values: v})
		}
		slices.SortFunc(edits[i].Fields, func(a, b audio.FieldEdit) int { return cmp.Compare(a.Name, b.Name) })
	}
	t, keep := p.a.tagOptions(), p.keep
	p.change(files, "Saving failed.", func(ctx context.Context, l []*core.Audio, report func(core.Progress)) (core.AudioResult, error) {
		return p.a.core.SaveTags(ctx, l, edits, t, keep, report)
	}, func(r core.AudioResult, took time.Duration) string {
		return count(r.Changed) + " saved · " + duration(took)
	}, func() {
		for _, f := range files {
			// Files that failed keep their edit, so nothing typed is lost.
			if f.row != nil && f.row.Error == "" {
				f.edit = nil
			}
			f.tags = nil
		}
		p.load()
	})
}

func (p *editTags) show(s *view.Screen) {
	s.Title = "Edit tags"
	s.Desc = "Show and change the tags of one or many MP3 and FLAC files, including cover art. Select several files to change them together. The audio is never changed. Nothing is written until you press Save."
	files := p.editable()
	p.openPanel(files)
	k := len(p.unsavedFiles())
	col := func(title string, width, grow int, right bool) view.Column {
		return view.Column{Title: title, Width: width, Grow: grow, Right: right, Sort: true}
	}
	main := []view.Block{p.table(view.Table{Row: p.row, Rows: 7,
		Columns: []view.Column{col("#", 40, 0, true), col("File", 110, 2, false), col("Title", 100, 2, false), col("Artist", 84, 1, false), col("Album", 84, 1, false),
			col("Track", 50, 0, true), col("Date", 76, 0, false), col("Folder", 56, 1, false)}})}
	side := p.side(s, "Puts the files of the last save back as they were", p.canUndo() && k == 0,
		view.Button{ID: "number", Text: "&Number tracks…", Tip: "Numbers the selected files 1, 2, … in the order of the list", Disabled: len(files) < 2, Do: func() { p.numbering = true; p.a.front.Focus("first") }})
	// Clear asks here, before the shared one.
	for _, r := range side[0].(view.Buttons).Rows {
		for i := range r {
			if r[i].ID == "clear" {
				r[i].Do = p.empty
			}
		}
	}
	s.Blocks = []view.Block{p.tagOptions(onlyNewTags), view.Beside{Main: main, Side: side}}
	if p.numbering {
		shut := func() { p.numbering = false }
		s.Blocks = append(s.Blocks, view.Box{ID: "numbering", Blocks: []view.Block{view.Text{ID: "number-about", Text: count(len(files)) + " selected files, numbered in the order of the list."},
			view.Row{ID: "number", Items: []view.Item{view.Label{Text: "Start at"}, view.Field{ID: "first", Kind: view.Edit, Value: p.first, Width: 60, Set: func(v string) { p.first = v }, Enter: p.number},
				view.Field{ID: "total", Kind: view.Check, Text: "Set total tracks to the number of files", Value: view.Checked(p.total), Set: func(v string) { p.total = v == view.On }}, view.Space{},
				view.Button{ID: "number-cancel", Text: "Cancel", Do: shut}, view.Button{ID: "number-go", Text: "Number", Do: p.number}}}}})
		s.Keys["Esc"] = shut
	}
	if len(files) > 0 {
		s.Blocks = append(s.Blocks, p.editor(files))
	} else if len(p.sel) > 0 {
		s.Blocks = append(s.Blocks, p.changes("Tags of ")...)
	}
	s.Blocks = append(s.Blocks, p.bar(s, p.info(when(k > 0, count(k)+" changed, not saved")),
		view.Button{ID: "run", Text: "&Save", Tip: "Ctrl+S", Primary: true, Do: p.save, Disabled: k == 0}))
}
