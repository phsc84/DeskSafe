package app

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/phsc84/desksafe/internal/audiotag"
	"github.com/phsc84/desksafe/internal/core"
)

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

// natural compares as people sort: without case and accents, and 2 before 10.
func natural(a, b string) int { return keyOf(a).compare(keyOf(b)) }

// sortKey is a text prepared for natural, for long lists.
type sortKey struct {
	text   string
	folded []rune
}

func keyOf(s string) sortKey { return sortKey{s, []rune(fold(s))} }

func (k sortKey) compare(l sortKey) int {
	x, y := k.folded, l.folded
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
	return cmp.Or(cmp.Compare(len(x), len(y)), cmp.Compare(k.text, l.text))
}

func digits(r []rune) int {
	if i := slices.IndexFunc(r, func(c rune) bool { return !unicode.IsDigit(c) }); i >= 0 {
		return i
	}
	return len(r)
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
				} else if len(v) == len("YYYY-MM") && f.tags.ID3v2 == 3 { // a whole date has its place there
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
