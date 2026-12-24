package app

import (
	"cmp"
	"context"
	"image"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/phsc84/desksafe/internal/audio"
	"github.com/phsc84/desksafe/internal/audiotag"
	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/dialog"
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

	numbering bool // Number tracks is open (ED-5)
	first     string
	total     bool
}

// tagEdit is what the user changed in one file and hasn't saved.
type tagEdit struct {
	fields         map[string][]string // nil values remove a field
	cover          *core.Cover
	removePictures bool
	removeTypes    []uint8
}

func (e *tagEdit) empty() bool {
	return len(e.fields) == 0 && e.cover == nil && !e.removePictures && len(e.removeTypes) == 0
}

const separator = "; " // between several values of one field (ED-2)

// standard are the fields that the panel always has (ED-2); pairs share a line.
var standard = [][]string{{"TITLE"}, {"ARTIST"}, {"ALBUM"}, {"ALBUM ARTIST"}, {"DATE"}, {"TRACKNUMBER", "TOTALTRACKS"}, {"DISCNUMBER", "TOTALDISCS"}, {"GENRE"}, {"COMPOSER"}, {"COMMENT"}}

var fieldNames = map[string]string{"TITLE": "Title", "ARTIST": "Artist", "ALBUM": "Album", "ALBUM ARTIST": "Album artist", "DATE": "Date", "TRACKNUMBER": "Track", "TOTALTRACKS": "Total tracks",
	"DISCNUMBER": "Disc", "TOTALDISCS": "Total discs", "GENRE": "Genre", "COMPOSER": "Composer", "COMMENT": "Comment"}

func fieldLabel(name string) string { return cmp.Or(fieldNames[name], name) }

var pictureTypes = []string{"Other", "File icon", "Other icon", "Front cover", "Back cover", "Leaflet", "Media", "Lead artist", "Artist", "Conductor", "Band", "Composer", "Lyricist",
	"Recording location", "During recording", "During performance", "Screen capture", "Bright coloured fish", "Illustration", "Band logo", "Publisher logo"}

func pictureType(t uint8) string {
	if int(t) < len(pictureTypes) {
		return pictureTypes[t]
	}
	return "Picture type " + strconv.Itoa(int(t))
}

func imageKind(mime string) string {
	return strings.Replace(strings.ToUpper(strings.TrimPrefix(mime, "image/")), "JPG", "JPEG", 1)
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
	var files []*track
	var paths []string
	for _, f := range p.files {
		if f.Error == "" && f.tags == nil {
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

// --- values ------------------------------------------------------------------------------------------

func (f *track) saved(name string) []string {
	if f.tags != nil {
		for _, x := range f.tags.Fields {
			if strings.EqualFold(x.Name, name) {
				return x.Values
			}
		}
	}
	return nil
}

func (f *track) values(name string) []string {
	if f.edit != nil {
		if v, ok := f.edit.fields[name]; ok {
			return v
		}
	}
	return f.saved(name)
}

func (f *track) value(name string) string { return strings.Join(f.values(name), separator) }

func (f *track) change() *tagEdit {
	if f.edit == nil {
		f.edit = &tagEdit{fields: map[string][]string{}}
	}
	return f.edit
}

// tidy forgets an edit that changes nothing.
func (f *track) tidy() {
	if f.edit != nil && f.edit.empty() {
		f.edit = nil
	}
}

func (f *track) set(name string, values []string) {
	e := f.change()
	if e.fields[name] = values; slices.Equal(values, f.saved(name)) {
		delete(e.fields, name)
	}
	f.tidy()
}

// shownPicture is a picture of a file with the changes that aren't saved.
type shownPicture struct {
	core.TagPicture
	cover *core.Cover // chosen and not saved yet
}

func (f *track) pictures() []shownPicture {
	var out []shownPicture
	e := f.edit
	if e == nil {
		e = &tagEdit{}
	}
	if e.cover != nil {
		out = append(out, shownPicture{e.cover.Info, e.cover})
		out[0].Type = audiotag.PictureFront
	}
	if e.removePictures || f.tags == nil {
		return out
	}
	for _, x := range f.tags.Pictures {
		if !slices.Contains(e.removeTypes, x.Type) && (e.cover == nil || x.Type != audiotag.PictureFront) {
			out = append(out, shownPicture{x, nil})
		}
	}
	return out
}

func splitValues(v string) []string {
	var out []string
	for _, s := range strings.Split(v, ";") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (f *track) trackNumber() string {
	n, t := f.value("TRACKNUMBER"), f.value("TOTALTRACKS")
	if n != "" && t != "" {
		return n + "/" + t
	}
	return n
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

// natural compares as people sort: without case and accents, and 2 before 10.
func natural(a, b string) int {
	x, y := []rune(fold(a)), []rune(fold(b))
	for len(x) > 0 && len(y) > 0 {
		if unicode.IsDigit(x[0]) && unicode.IsDigit(y[0]) {
			i, j := digits(x), digits(y)
			m, n := strings.TrimLeft(string(x[:i]), "0"), strings.TrimLeft(string(y[:j]), "0")
			if c := cmp.Or(cmp.Compare(len(m), len(n)), cmp.Compare(m, n)); c != 0 {
				return c
			}
			x, y = x[i:], y[j:]
			continue
		}
		if x[0] != y[0] {
			return cmp.Compare(x[0], y[0])
		}
		x, y = x[1:], y[1:]
	}
	return cmp.Or(cmp.Compare(len(x), len(y)), cmp.Compare(a, b))
}

func digits(r []rune) int {
	if i := slices.IndexFunc(r, func(c rune) bool { return !unicode.IsDigit(c) }); i >= 0 {
		return i
	}
	return len(r)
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

func (p *editTags) openPanel(files []*track) {
	if slices.Equal(files, p.panel) {
		return
	}
	p.panel, p.typed, p.before, p.added, p.name, p.nameOK, p.multi = files, map[string]string{}, map[string][][]string{}, nil, "", true, map[string]bool{}
	if len(files) < 2 {
		p.numbering = false
	}
	for _, f := range files {
		for _, name := range p.fieldsOf(files) {
			if f.value(name) != files[0].value(name) {
				p.multi[name] = true
			}
		}
	}
}

// fieldsOf are the fields of the files: the standard ones, then the others by name, then those just added.
func (p *editTags) fieldsOf(files []*track) []string {
	var out, others []string
	for _, l := range standard {
		out = append(out, l...)
	}
	add := func(name string) {
		if name = strings.ToUpper(name); !slices.Contains(out, name) && !slices.Contains(others, name) {
			others = append(others, name)
		}
	}
	for _, f := range files {
		for _, x := range f.tags.Fields {
			if len(f.values(strings.ToUpper(x.Name))) > 0 {
				add(x.Name)
			}
		}
		if f.edit != nil {
			for name, v := range f.edit.fields {
				if len(v) > 0 {
					add(name)
				}
			}
		}
	}
	slices.Sort(others)
	for _, name := range p.added {
		add(name)
	}
	return append(out, others...)
}

func (p *editTags) typeIn(files []*track, name, v string) {
	if _, ok := p.typed[name]; !ok {
		before := make([][]string, len(files))
		for i, f := range files {
			before[i] = f.values(name)
		}
		p.before[name] = before
	}
	p.typed[name] = v
	for i, f := range files {
		if p.multi[name] && v == "" { // untouched again: each file keeps its own value
			f.set(name, p.before[name][i])
		} else {
			f.set(name, splitValues(v))
		}
	}
}

func (p *editTags) field(files []*track, name string, width int) view.Item {
	f := view.Field{ID: "tag-" + name, Kind: view.Edit, Name: fieldLabel(name), Width: width, Set: func(v string) { p.typeIn(files, name, v) }}
	v, typed := p.typed[name]
	switch {
	case typed:
		f.Value = v
	case !p.multi[name]:
		f.Value = files[0].value(name)
	}
	if p.multi[name] {
		f.Cue = "‹multiple values›"
	}
	return f
}

var (
	dateRE     = regexp.MustCompile(`^\d{4}(-\d{2}(-\d{2})?)?$`)
	numberRE   = regexp.MustCompile(`^\d+$`)
	newFieldRE = regexp.MustCompile(`^[A-Z0-9 _]{1,64}$`)
)

// hints never keep anyone from saving (ED-4).
func hints(files []*track, names []string) string {
	var out []string
	add := func(s string) {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	for _, name := range names {
		for _, f := range files {
			v := f.value(name)
			if v == "" {
				continue
			}
			switch name {
			case "DATE":
				if !dateRE.MatchString(v) {
					add("Use YYYY, YYYY-MM or YYYY-MM-DD.")
				} else if len(v) > 4 && f.tags.ID3v2 == 3 {
					add("ID3v2.3 keeps only the year.")
				}
			case "TRACKNUMBER", "TOTALTRACKS", "DISCNUMBER", "TOTALDISCS":
				if !numberRE.MatchString(v) {
					add("Not a number.")
				}
			case "TITLE", "ARTIST", "ALBUM", "COMMENT":
				if n := map[string]int{"COMMENT": 28}[name]; f.tags.ID3v1 && len(v) > cmp.Or(n, 30) {
					add("ID3v1 keeps only the first " + strconv.Itoa(cmp.Or(n, 30)) + " bytes.")
				}
			}
		}
	}
	return strings.Join(out, " ")
}

func (p *editTags) editor(files []*track) view.Block {
	head := count(len(files)) + " files selected"
	if len(files) == 1 {
		head = "Tags of " + files[0].Name()
	}
	var rows []view.Line
	line := func(names []string) {
		var items []view.Item
		for i, name := range names {
			if width := 0; len(names) > 1 {
				if width = 64; i > 0 {
					items = append(items, view.Label{Text: "of"})
				}
				items = append(items, p.field(files, name, width))
			} else {
				items = append(items, p.field(files, name, 0))
			}
		}
		about := "Remove " + fieldLabel(names[0]) + " from the selected files"
		items = append(items, view.Button{ID: "drop-" + names[0], Text: "✕", Name: about, Tip: about, Do: func() {
			for _, name := range names {
				p.added = slices.DeleteFunc(p.added, func(n string) bool { return n == name })
				delete(p.typed, name)
				delete(p.multi, name)
				for _, f := range files {
					f.set(name, nil)
				}
			}
		}})
		rows = append(rows, view.Line{Label: view.Escape(fieldLabel(names[0])), Items: items, Note: hints(files, names), Tone: view.Info})
	}
	for _, names := range standard {
		line(names)
	}
	n := 0
	for _, l := range standard {
		n += len(l)
	}
	for _, name := range p.fieldsOf(files)[n:] {
		line([]string{name})
	}
	note := ""
	if !p.nameOK {
		note = "Use letters, digits, spaces and _ (at most 64)."
	}
	rows = append(rows, view.Line{Label: "New field", Note: note, Tone: view.Warning, Items: []view.Item{
		view.Field{ID: "new-field", Kind: view.Edit, Name: "New field name", Cue: "New field name", Value: p.name, Width: 180, Set: func(v string) { p.name, p.nameOK = v, true }, Enter: p.addField},
		view.Button{ID: "add-field", Text: "Add field", Do: p.addField}}})
	return view.Beside{Width: 190, Main: []view.Block{view.Text{ID: "of", Text: head, Style: view.Strong}, view.Form{ID: "fields", Label: 96, Lines: rows}}, Side: p.cover(files)}
}

func (p *editTags) addField() {
	name := strings.ToUpper(strings.TrimSpace(p.name))
	if p.nameOK = newFieldRE.MatchString(name); !p.nameOK {
		return
	}
	if !slices.Contains(p.fieldsOf(p.panel), name) {
		p.added = append(p.added, name)
	}
	p.name = ""
	p.a.front.Focus("tag-" + name)
}

// cover is the picture of the selection (ED-6).
func (p *editTags) cover(files []*track) []view.Block {
	var first []*shownPicture
	types := map[uint8]core.TagPicture{}
	any, same := false, true
	for i, f := range files {
		l := f.pictures()
		var x *shownPicture
		for j := range l {
			any = true
			if l[j].Type != audiotag.PictureFront {
				types[l[j].Type] = l[j].TagPicture
			}
			if x == nil || l[j].Type == audiotag.PictureFront && x.Type != audiotag.PictureFront {
				x = &l[j]
			}
		}
		first = append(first, x)
		if i > 0 && ((x == nil) != (first[0] == nil) || x != nil && x.Hash != first[0].Hash) {
			same = false
		}
	}
	pic, caption := view.Picture{ID: "cover", Name: "Cover", Height: 160}, ""
	x := first[0]
	switch {
	case !same:
		pic.Text = "‹multiple values›"
	case x == nil:
		pic.Text = "No picture"
	default:
		path := files[0].Path
		pic.Name, pic.Key = pictureType(x.Type), "tag-"+x.Hash
		pic.Load = func(context.Context) (image.Image, error) {
			if x.cover != nil {
				return core.DecodePicture(x.cover.Picture.Data)
			}
			data, err := core.TagPictureData(path, x.Index)
			if err != nil {
				return nil, err
			}
			return core.DecodePicture(data.Data)
		}
		caption = join(" · ", pictureType(x.Type), join(" ", when(x.Width > 0 && x.Height > 0, strconv.Itoa(x.Width)+"×"+strconv.Itoa(x.Height)), imageKind(x.MIME)))
	}
	rows := [][]view.Button{{{ID: "cover-replace", Text: "Replace…", Name: "Replace the cover", Do: func() { p.replaceCover(files) }}},
		{{ID: "cover-remove", Text: "Remove", Name: "Remove the pictures", Disabled: !any, Do: func() {
			for _, f := range files {
				e := f.change()
				e.cover, e.removeTypes, e.removePictures = nil, nil, len(f.tags.Pictures) > 0
				f.tidy()
			}
		}}},
		{{ID: "cover-save", Text: "Save as…", Name: "Save the picture as a file", Disabled: !same || x == nil || x.cover != nil, Do: func() { p.savePicture(files[0].Path, x.Index) }}}}
	out := []view.Block{pic, view.Text{ID: "cover-about", Text: caption, Style: view.Small}, view.Buttons{Rows: rows}}
	var others []uint8
	for t := range types {
		others = append(others, t)
	}
	slices.Sort(others)
	for _, t := range others { // the other pictures can be removed one by one
		about := "Remove " + pictureType(t) + " from the selected files"
		out = append(out, view.Row{ID: "type-" + strconv.Itoa(int(t)), Items: []view.Item{view.Label{Text: pictureType(t) + " · " + imageKind(types[t].MIME), Quiet: true},
			view.Button{ID: "drop-type-" + strconv.Itoa(int(t)), Text: "✕", Name: about, Tip: about, Do: func() {
				for _, f := range files {
					if slices.ContainsFunc(f.tags.Pictures, func(x core.TagPicture) bool { return x.Type == t }) {
						f.change().removeTypes = append(f.change().removeTypes, t)
					}
				}
			}}}})
	}
	return out
}

func (p *editTags) replaceCover(files []*track) {
	p.a.choosePath(&p.common, func(d dialog.Dialogs) (string, error) { return d.OpenCover("Choose a front cover (JPEG or PNG)") }, func(path string) {
		var c *core.Cover
		p.a.beside(func() (err error) { c, err = core.OpenCover(path); return err }, func(err error) {
			if err != nil {
				p.fail(filepath.Base(path)+" can't be used.", err)
				return
			}
			for _, f := range files {
				if f.tags != nil {
					f.change().cover = c
				}
			}
		})
	})
}

func (p *editTags) savePicture(path string, index int) {
	var pic *audio.Picture
	p.a.choosePath(&p.common, func(d dialog.Dialogs) (string, error) {
		var err error
		if pic, err = core.TagPictureData(path, index); err != nil {
			return "", err
		}
		name, ext, err := core.PictureName(path, pic)
		if err != nil {
			return "", err
		}
		return d.SavePicture("Save picture", name, ext)
	}, func(out string) {
		p.a.beside(func() error { return core.SavePicture(out, pic) }, func(err error) {
			if err != nil {
				p.fail("The picture couldn't be saved.", err)
				return
			}
			p.ok("Saved as "+filepath.Base(out)+".", "", out, false)
		})
	})
}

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
		Columns: []view.Column{col("#", 48, 0, true), col("File", 150, 2, false), col("Title", 130, 2, false), col("Artist", 110, 1, false), col("Album", 110, 1, false),
			col("Track", 60, 0, true), col("Date", 84, 0, false), col("Folder", 80, 1, false)}})}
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
