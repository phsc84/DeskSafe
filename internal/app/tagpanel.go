package app

import (
	"context"
	"image"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/phsc84/desksafe/internal/audio"
	"github.com/phsc84/desksafe/internal/audiotag"
	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/gui/view"
)

func (p *editTags) openPanel(files []*track) {
	if slices.Equal(files, p.panel) {
		return
	}
	p.panel, p.typed, p.before, p.added, p.name, p.nameOK, p.multi = files, map[string]string{}, map[string][][]string{}, nil, "", true, map[string]bool{}
	if len(files) < 2 {
		p.numbering = false
	}
	if len(files) == 0 { // deselected, or only files that can't be read
		return
	}
	for _, name := range p.fieldsOf(files) {
		first := files[0].value(name)
		p.multi[name] = slices.ContainsFunc(files, func(f *track) bool { return f.value(name) != first })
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
	x, same, others := selectedPictures(files)
	pic, caption := view.Picture{ID: "cover", Name: "Cover", Height: 160}, ""
	switch {
	case !same:
		pic.Text = "‹multiple values›"
	case x == nil:
		pic.Text = "No picture"
	default:
		path := files[0].Path
		pic.Name, pic.Key = pictureType(x.Type), "tag-"+x.Hash
		pic.Load = func(context.Context) (image.Image, error) { return x.load(path) }
		caption = join(" · ", pictureType(x.Type), join(" ", when(x.Width > 0 && x.Height > 0, strconv.Itoa(x.Width)+"×"+strconv.Itoa(x.Height)), imageKind(x.MIME)))
	}
	none := same && x == nil
	rows := [][]view.Button{{{ID: "cover-replace", Text: "Replace…", Name: "Replace the cover", Do: func() { p.replaceCover(files) }}},
		{{ID: "cover-remove", Text: "Remove", Name: "Remove the pictures", Disabled: none, Do: func() {
			for _, f := range files {
				e := f.change()
				e.cover, e.removeTypes, e.removePictures = nil, nil, len(f.tags.Pictures) > 0
				f.tidy()
			}
		}}},
		{{ID: "cover-save", Text: "Save as…", Name: "Save the picture as a file", Disabled: !same || x == nil || x.cover != nil, Do: func() { p.savePicture(files[0].Path, x.Index) }}}}
	out := []view.Block{pic, view.Text{ID: "cover-about", Text: caption, Style: view.Small}, view.Buttons{Rows: rows}}
	for _, t := range slices.Sorted(maps.Keys(others)) {
		out = append(out, otherPicture(files, t, others[t].MIME))
	}
	return out
}

// selectedPictures looks through the pictures of the files: the one that the first file shows, whether all
// show the same, and an example of each type that isn't a front cover.
func selectedPictures(files []*track) (shown *shownPicture, same bool, others map[uint8]core.TagPicture) {
	same, others = true, map[uint8]core.TagPicture{}
	for i, f := range files {
		l := f.pictures()
		var x *shownPicture // the front cover, or else the first one
		for j := range l {
			if l[j].Type != audiotag.PictureFront {
				others[l[j].Type] = l[j].TagPicture
			}
			if x == nil || l[j].Type == audiotag.PictureFront && x.Type != audiotag.PictureFront {
				x = &l[j]
			}
		}
		if i == 0 {
			shown = x
		} else if (x == nil) != (shown == nil) || x != nil && x.Hash != shown.Hash {
			same = false
		}
	}
	return shown, same, others
}

// load reads the picture, from the file at path unless it is a new one.
func (x *shownPicture) load(path string) (image.Image, error) {
	if x.cover != nil {
		return core.DecodePicture(x.cover.Picture.Data)
	}
	data, err := core.TagPictureData(path, x.Index)
	if err != nil {
		return nil, err
	}
	return core.DecodePicture(data.Data)
}

// otherPicture is the row of a type of picture that isn't the cover; it can be removed by itself.
func otherPicture(files []*track, t uint8, mime string) view.Block {
	about := "Remove " + pictureType(t) + " from the selected files"
	return view.Row{ID: "type-" + strconv.Itoa(int(t)), Items: []view.Item{view.Label{Text: pictureType(t) + " · " + imageKind(mime), Quiet: true},
		view.Button{ID: "drop-type-" + strconv.Itoa(int(t)), Text: "✕", Name: about, Tip: about, Do: func() {
			for _, f := range files {
				if slices.ContainsFunc(f.tags.Pictures, func(x core.TagPicture) bool { return x.Type == t }) {
					f.change().removeTypes = append(f.change().removeTypes, t)
				}
			}
		}}}}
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
