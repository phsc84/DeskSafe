package app

import (
	"cmp"
	"context"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/rename"
)

// renamePage is 6.4.
type renamePage struct {
	common
	sel      []int // rows of shown
	items    []*listed
	shown    []int // the rows' items
	opt      rename.Options
	names    []rename.NewName // of items
	err      error            // of the search
	changes  int
	problems int
	refused  map[string]string // by path: why the last rename didn't rename an item (RN-9)
	only     bool              // Only changed
	vars     bool              // Variables are shown
	examples bool              // examples of regular expressions are shown
	last     []renamed         // of the last rename (RN-10)
	sortCol  int               // -1 for the order they were added in (RN-7a)
	desc     bool
	stale    bool // items have come or changed their names since they were sorted
}

// The columns of the list.
const (
	colName = iota
	colNewName
	colFolder
)

type listed struct {
	*core.Item
	seed uint32
}

// renamed is an item that Undo gives its name back.
type renamed struct{ path, name string }

func newRename(c common) page {
	p := &renamePage{common: c, opt: rename.DefaultOptions, sortCol: -1}
	p.preview()
	return p
}

func (p *renamePage) take(files []found) { p.add(pathsOf(files)) }

// add lists files, and folders with everything inside; what is listed already stays where it is (RN-1).
func (p *renamePage) add(paths []string) {
	foot, items := p.running("Reading…"), []*core.Item(nil)
	p.a.beside(func() (err error) {
		items, err = core.ListItems(paths, rename.MaxItems)
		return err
	}, func(err error) {
		if p.foot == foot {
			p.clear()
		}
		if err != nil {
			p.fail("The items couldn't be listed.", err)
			return
		}
		known := map[string]*listed{}
		for _, it := range p.items {
			known[strings.ToLower(it.Path)] = it
		}
		for _, it := range items {
			if k := known[strings.ToLower(it.Path)]; k != nil {
				k.Item = it
				continue
			}
			l := &listed{it, rand.Uint32()}
			known[strings.ToLower(it.Path)] = l
			p.items = append(p.items, l)
		}
		p.stale = true
		p.preview()
	})
}

// preview works out every new name (RN-7).
func (p *renamePage) preview() {
	selected := p.selected()
	p.refused = nil
	if p.stale {
		p.order()
	}
	l := make([]rename.Listed, len(p.items))
	for i, it := range p.items {
		l[i] = rename.Listed{Entry: it.Entry, Inner: it.Inner, Seed: it.seed}
	}
	p.names, p.err = rename.Plan(l, p.opt)
	p.filter(selected)
}

// sort sorts by a column; a second click reverses (RN-7a).
func (p *renamePage) sort(col int) {
	p.desc = p.sortCol == col && !p.desc
	p.sortCol = col
	if col != colNewName {
		refused := p.refused
		p.stale = true
		p.preview()
		p.refused = refused
	}
	p.filter(p.selected())
}

// order sorts the items by name or folder: counters follow this order. The new names can't change it, as
// they come from it.
func (p *renamePage) order() {
	p.stale = false
	switch p.sortCol {
	case colName:
		p.items = sorted(p.items, p.desc, (*listed).Name, (*listed).Folder)
	case colFolder:
		p.items = sorted(p.items, p.desc, (*listed).Folder, (*listed).Name)
	}
}

// sorted sorts l by a text, equal ones by a second one. Those without a text come last either way.
func sorted[T any](l []T, desc bool, by, then func(T) string) []T {
	type entry struct {
		v    T
		a, b sortKey
	}
	entries := make([]entry, len(l))
	for i, v := range l {
		entries[i] = entry{v, keyOf(by(v)), keyOf(then(v))}
	}
	slices.SortStableFunc(entries, func(x, y entry) int {
		if x.a.text == "" || y.a.text == "" {
			return cmp.Compare(btoi(x.a.text == ""), btoi(y.a.text == ""))
		}
		if desc {
			x, y = y, x
		}
		return cmp.Or(x.a.compare(y.a), x.b.compare(y.b))
	})
	out := make([]T, len(l))
	for i, e := range entries {
		out[i] = e.v
	}
	return out
}

func (p *renamePage) selected() map[*listed]bool {
	out := map[*listed]bool{}
	for _, r := range valid(p.sel, len(p.shown)) {
		out[p.items[p.shown[r]]] = true
	}
	return out
}

// filter works out the rows (Only changed) and counts.
func (p *renamePage) filter(selected map[*listed]bool) {
	p.shown, p.sel, p.changes, p.problems = nil, nil, 0, 0
	for i, n := range p.names {
		bad := n.Problem != "" || p.refused[p.items[i].Path] != ""
		if bad {
			p.problems++
		}
		if n.Changed {
			p.changes++
		}
		if !p.only || n.Changed || bad {
			p.shown = append(p.shown, i)
		}
	}
	if p.sortCol == colNewName {
		p.shown = sorted(p.shown, p.desc, func(i int) string { text, _ := p.next(i); return text }, func(i int) string { return p.items[i].Name() })
	}
	for r, i := range p.shown {
		if selected[p.items[i]] {
			p.sel = append(p.sel, r)
		}
	}
}

// next is what New name says about item i, and whether that is a problem; "" if it stays as it is.
func (p *renamePage) next(i int) (text string, problem bool) {
	n := p.names[i]
	if why := cmp.Or(p.refused[p.items[i].Path], n.Problem); why != "" {
		return why, true
	}
	return when(n.Changed, n.Name), false
}

func (p *renamePage) moved(moves core.Moves) {
	for _, it := range p.items {
		if to := moves.Of(it.Path); to != it.Path {
			n := *it.Item
			n.Path, it.Item = to, &n
		}
	}
	for i := range p.last {
		p.last[i].path = moves.Of(p.last[i].path)
	}
	p.stale = true
	p.preview()
}

func (p *renamePage) remove() {
	rows := valid(p.sel, len(p.shown))
	drop := make([]int, len(rows))
	for i, r := range rows {
		drop[i] = p.shown[r]
	}
	p.items, p.shown, p.sel = without(p.items, drop), nil, nil
	p.preview()
}

func (p *renamePage) empty() {
	p.items, p.shown, p.sel, p.last = nil, nil, nil, nil // RN-10
	p.sortCol, p.desc = -1, false
	p.clear()
	p.preview()
}

func (p *renamePage) rename() {
	var ops []rename.Op
	for i, n := range p.names {
		if n.Changed {
			it := p.items[i]
			ops = append(ops, rename.Op{From: it.Path, To: filepath.Join(filepath.Dir(it.Path), n.Name)})
		}
	}
	p.do(ops, false)
}

func (p *renamePage) undo() {
	var ops []rename.Op
	for _, r := range p.last {
		ops = append(ops, rename.Op{From: r.path, To: filepath.Join(filepath.Dir(r.path), r.name)})
	}
	p.do(ops, true)
}

// do renames, or takes a rename back (RN-9, RN-10).
func (p *renamePage) do(ops []rename.Op, undoing bool) {
	text, failure, done := "Renaming…", "The items couldn't be renamed.", "Renamed "
	if undoing {
		text, failure, done = "Undoing…", "The rename couldn't be undone.", "Restored the names of "
	}
	var problems, failed map[string]string
	var moves core.Moves
	p.start(job{text: text, inPlace: true, whole: true,
		run: func(context.Context, func(core.Progress)) error {
			if problems = core.CheckNames(ops); len(problems) == 0 {
				moves, failed = core.Rename(ops)
			}
			return nil
		},
		done: func(err error, took time.Duration) {
			if err != nil {
				p.fail(failure, err)
			}
			if len(problems) > 0 {
				p.refuse(problems)
				p.error("Nothing was renamed: "+plural(len(problems), "problem")+".", reasons(ops, problems))
				return
			}
			var last []renamed
			for _, op := range ops {
				if (failed[op.From] != "") == undoing { // what couldn't be undone can be tried again
					r := renamed{op.From, filepath.Base(op.To)}
					if !undoing {
						r = renamed{moves.Of(op.From), filepath.Base(op.From)}
					}
					last = append(last, r)
				}
			}
			if undoing {
				p.last = last
				p.a.renamed(moves)
			} else {
				p.a.renamed(moves)
				p.last = last
			}
			if err != nil {
				return
			}
			if len(failed) > 0 {
				now := map[string]string{}
				for from, why := range failed {
					now[moves.Of(from)] = why
				}
				p.refuse(now)
				p.error("Renamed "+count(len(ops)-len(failed))+" of "+count(len(ops))+" items; "+count(len(failed))+" failed.", reasons(ops, failed))
				return
			}
			p.ok(done+plural(len(ops), "item")+" · "+duration(took), "", "", false)
		}})
}

// refuse shows in the rows why items weren't renamed.
func (p *renamePage) refuse(why map[string]string) {
	p.refused = why
	p.filter(nil)
}

func reasons(ops []rename.Op, why map[string]string) string {
	var l []string
	for _, op := range ops {
		if w := why[op.From]; w != "" && len(l) < 30 {
			l = append(l, filepath.Base(op.From)+": "+w)
		}
	}
	return lines(l)
}

func (p *renamePage) row(r int) view.Rec {
	i := p.shown[r]
	it := p.items[i]
	mark := when(it.Dir, "📁 ")
	name := view.Cell{Text: mark + it.Name()}
	next := view.Cell{}
	if text, problem := p.next(i); problem {
		next = view.Cell{Text: text, Tone: view.Problem}
	} else if text != "" {
		next = view.Cell{Text: mark + text, Strong: true}
	}
	return view.Rec{Tip: it.Path, Cells: []view.Cell{name, next, {Text: it.Folder(), Quiet: true, Path: true}}}
}

// variables are what "Replace with" can have (RN-5).
var variables = []view.Fact{
	{Name: "year", Text: "$YYYY  $YY"},
	{Name: "month: name, short, 2 digits, number", Text: "$MMMM  $MMM  $MM  $M"},
	{Name: "day: weekday, short, 2 digits, number", Text: "$DDDD  $DDD  $DD  $D"},
	{Name: "hour (24 h), minute, second, milliseconds", Text: "$hh  $h  ·  $mm  $m  ·  $ss  $s  ·  $fff"},
	{Name: "counter (Enumerate items)", Text: "${}  ${start=1,increment=1,padding=3}"},
	{Name: "random (Random values)", Text: "${rstringalnum=8}  ${rstringalpha=8}  ${rstringdigit=8}  ${uuid}"},
	{Name: "match and groups (regular expressions)", Text: "$&  $1 … $99  $<name>"},
	{Name: "a literal $", Text: "$$"},
}

const replaceWith = "  →  "

// expressions are examples of regular expressions (RN-4): the signs first, then whole ones.
var expressions = []view.Fact{
	{Name: "a digit, several, 4", Text: `\d   \d+   \d{4}`},
	{Name: "any character, text", Text: `.   .*`},
	{Name: "a, b or c; others", Text: `[abc]   [^abc]`},
	{Name: "either word", Text: `cat|dog`},
	{Name: "start, end", Text: `^   $`},
	{Name: "real dot, brackets", Text: `\.   \(   \)`},
	{Name: "remove IMG_ at start", Text: `^IMG_` + replaceWith + `nothing`},
	{Name: "remove (1) at the end", Text: `\s*\(\d+\)$` + replaceWith + `nothing`},
	{Name: "date as 27.12.2026", Text: `(\d{4})-(\d{2})-(\d{2})` + replaceWith + `$3.$2.$1`},
	{Name: "swap Artist - Title", Text: `^(.+) - (.+)$` + replaceWith + `$2 - $1`},
}

func (p *renamePage) show(s *view.Screen) {
	hint := expressions
	if p.examples { // they are on the page
		hint = nil
	}
	s.Title, s.Desc, s.Focus = "Rename files", "Rename many files and folders at once. The preview shows every new name before anything changes.", "search"
	o := &p.opt
	text := func(id string, v *string) view.Item {
		return view.Field{ID: id, Kind: view.Edit, Value: *v, Width: 260, Set: func(x string) { *v = x; p.preview() }}
	}
	check := func(id, label, tip string, v *bool) view.Item {
		return view.Field{ID: id, Kind: view.Check, Text: label, Tip: tip, Value: view.Checked(*v), Set: func(x string) { *v = x == view.On; p.preview() }}
	}
	beside := func(it view.Item) view.Item {
		f := it.(view.Field)
		f.Stay = true
		return f
	}
	choice := func(id string, v *string, options ...view.Option) view.Item {
		return view.Field{ID: id, Kind: view.Choice, Value: *v, Width: 150, Options: options, Set: func(x string) { *v = x; p.preview() }}
	}
	s.Blocks = []view.Block{
		view.Form{ID: "texts", Label: 84, Lines: []view.Line{
			{Label: "&Search for", Items: []view.Item{text("search", &o.Search), check("regex", "Use regular e&xpressions", "", &o.Regex),
				view.Button{ID: "examples", Text: "?", Name: "Examples of regular expressions", Help: true, Hint: hint, Do: func() { p.examples = !p.examples }},
				check("all", "Matc&h all occurrences", "", &o.MatchAll), check("case", "Case sens&itive", "", &o.CaseSensitive)}},
			{Label: "Replace &with", Items: []view.Item{text("replace", &o.Replace), check("enumerate", "&Enumerate items", "${} counters, e.g. ${start=1,padding=3}", &o.Enumerate),
				check("random", "Random &values", "${rstringalnum=N}, ${rstringalpha=N}, ${rstringdigit=N}, ${uuid}", &o.Random),
				view.Button{ID: "vars", Text: "Varia&bles", Link: true, Do: func() { p.vars = !p.vars }}}}}},
		view.Row{ID: "how", Items: []view.Item{
			view.Label{Text: "Apply &to"}, choice("apply", &o.ApplyTo, view.Option{Value: rename.ToName, Text: "Name only"}, view.Option{Value: rename.ToExt, Text: "Extension only"}, view.Option{Value: rename.ToBoth, Text: "Name and extension"}),
			view.Label{Text: "Capitali&zation"}, choice("case-of", &o.Capitalization, view.Option{Value: rename.AsIs, Text: "Unchanged"}, view.Option{Value: rename.Lower, Text: "lowercase"},
				view.Option{Value: rename.Upper, Text: "UPPERCASE"}, view.Option{Value: rename.Title, Text: "Title case"}, view.Option{Value: rename.Words, Text: "Capitalize Each Word"}),
			view.Label{Text: "&Date/time from"}, choice("date", &o.DateFrom, view.Option{Value: rename.Created, Text: "Created"}, view.Option{Value: rename.Modified, Text: "Modified"}),
			view.Label{Text: "Include"}, check("files", "&Files", "", &o.Files), beside(check("folders", "Fo&lders", "", &o.Folders)),
			beside(check("inner", "Items i&nside folders", "Everything inside added folders, at all levels", &o.Inner))}},
	}
	if p.examples {
		s.Blocks = append(s.Blocks, view.Facts{ID: "expressions", Items: expressions, Wide: 360})
	}
	if p.vars {
		s.Blocks = append(s.Blocks, view.Facts{ID: "variables", Items: variables, Wide: 480})
	}
	some := len(p.sel) > 0
	add := view.Button{ID: "add", Text: "&Add files…", Tip: "Ctrl+O", Do: func() {
		p.a.openFiles(&p.common, func(d dialog.Dialogs) ([]string, error) { return d.OpenAny("Add files to rename") }, p.add)
	}}
	addFolder := view.Button{ID: "add-folder", Text: "Add f&older…", Do: func() {
		p.a.openFiles(&p.common, func(d dialog.Dialogs) ([]string, error) { return d.OpenFolders("Add folders to rename") }, p.add)
	}}
	remove := view.Button{ID: "remove", Text: "Re&move", Tip: "Del", Do: p.remove, Disabled: !some}
	run := view.Button{ID: "run", Text: "&Rename", Tip: "Ctrl+S", Primary: true, Do: p.rename, Disabled: p.err != nil || p.changes == 0 || p.problems > 0} // RN-9
	info, tip := "", ""
	switch { // RN-8
	case p.err != nil:
		info, tip = "Search: "+p.err.Error(), p.err.Error()
	case len(p.items) > 0:
		info = join(" · ", plural(len(p.items), "item"), count(p.changes)+" to rename", when(p.problems > 0, plural(p.problems, "problem")))
		tip = info
	}
	tone := view.None
	if p.err != nil || p.problems > 0 {
		tone = view.Problem
	}
	s.Blocks = append(s.Blocks, view.Beside{
		Main: []view.Block{view.Table{ID: "list", Name: "Items to rename", Count: len(p.shown), Row: p.row, Sort: p.sort, SortCol: p.sortCol, Desc: p.desc, Selected: p.sel, Select: func(sel []int) { p.sel = slices.Clone(sel) },
			Empty:   "Drop files or folders here, or click Add files…",
			Columns: []view.Column{{Title: "Name", Width: 180, Grow: 2, Sort: true}, {Title: "New name", Width: 180, Grow: 2, Sort: true}, {Title: "Folder", Width: 120, Grow: 1, Sort: true}}}},
		Side: []view.Block{view.Buttons{Rows: [][]view.Button{{add}, {addFolder}, {}, {remove}, {{ID: "clear", Text: "&Clear", Do: p.empty, Disabled: len(p.items) == 0}}, {},
			{{ID: "undo", Text: "&Undo", Tip: "Gives the items of the last rename their previous names", Do: p.undo, Disabled: len(p.last) == 0}}}}}},
		view.Row{ID: "bar", Items: []view.Item{view.Label{ID: "info", Text: view.Escape(info), Tip: tip, Tone: tone, Quiet: tone == view.None, Fill: true},
			view.Field{ID: "only", Kind: view.Check, Text: "Only chan&ged", Value: view.Checked(p.only), Set: func(x string) { p.only = x == view.On; p.filter(p.selected()) }}, run}})
	key(s, "Ctrl+O", add)
	key(s, "Ctrl+S", run)
	key(s, "Del", remove)
}
