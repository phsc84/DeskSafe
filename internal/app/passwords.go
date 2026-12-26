package app

import (
	"cmp"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/protonpass"
)

const (
	revealFor = 30 * time.Second // PUI-3, PUI-4
	idleFor   = 5 * time.Minute  // PUI-6
	hiddenFor = time.Minute
	oldAfter  = 90 // days, PIN-4
	mask      = "••••••••"
)

// passwords is the viewer for Proton Pass exports (SPEC-passwords). What it has decrypted is only here, and
// only until it is locked.
type passwords struct {
	common
	name string
	msg  []byte // encrypted
	made time.Time

	opening bool // or unlocking
	data    *protonpass.Export
	hay     map[*protonpass.Item]string // what is searched: nothing secret (PUI-2)
	query   string
	vault   string
	trash   bool
	order   []*protonpass.Item // all, as sorted (PUI-2a)
	sortCol int
	desc    bool
	shown   []*protonpass.Item
	item    *protonpass.Item

	revealed  *protonpass.Field
	until     time.Time
	used      time.Time // the last key or click
	hidden    bool
	hideSince time.Time
	ticking   bool
}

func newPasswords(c common) page { return &passwords{common: c} }

// now is by the clock on the wall, so that time in which the PC sleeps counts.
func (p *passwords) now() time.Time { return p.a.env.Now().Round(0) }

func (p *passwords) take(files []found) {
	if len(files) != 1 || files[0].dir {
		p.error("Drop one file only.", "")
		return
	}
	p.open(files[0].path)
}

func (p *passwords) opened(shown bool) {
	if !shown {
		p.lock("") // PW-2
	}
}

func (p *passwords) choose() {
	p.a.choosePath(&p.common, func(d dialog.Dialogs) (string, error) { return d.OpenExport("Open Proton Pass export") }, p.open)
}

// open reads the encrypted message of an export; a file that can't be used changes nothing (PIN-5).
func (p *passwords) open(path string) {
	if p.opening {
		return
	}
	p.opening = true
	foot := p.running("Reading…")
	var msg []byte
	var made time.Time
	p.a.beside(func() (err error) { msg, made, err = core.ReadExport(path); return err }, func(err error) {
		p.opening = false
		if p.foot == foot {
			p.clear()
		}
		if err != nil {
			p.error(core.Message(err), "")
			return
		}
		p.lock("")
		p.name, p.msg, p.made = filepath.Base(path), msg, made
		p.a.front.Focus("passphrase")
	})
}

// unlock decrypts the export with what is typed in the field.
func (p *passwords) unlock() {
	if p.opening || p.msg == nil || p.data != nil {
		return
	}
	phrase := p.a.front.Secret("passphrase")
	if len(phrase) == 0 {
		return
	}
	p.opening = true
	foot, msg := p.running("Unlocking…"), p.msg
	var data *protonpass.Export
	p.a.beside(func() (err error) {
		defer clear(phrase)
		data, err = protonpass.Open(msg, string(phrase))
		return err
	}, func(err error) {
		p.opening = false
		if p.foot == foot {
			p.common.clear()
		}
		if err != nil {
			p.error(core.Message(err), "")
			p.a.front.Focus("passphrase")
			return
		}
		if p.a.cur != p.tool.id || p.a.ctx.Err() != nil { // the page was left meanwhile
			return
		}
		p.data, p.query, p.vault, p.trash, p.item, p.used = data, "", "", false, nil, p.now()
		p.hay = map[*protonpass.Item]string{}
		for i := range data.Items {
			it := &data.Items[i]
			l := append([]string{it.Title, it.Type, it.Vault, it.Folder}, it.Files...)
			for _, f := range it.Fields {
				if l = append(l, f.Name); f.Kind == protonpass.Text {
					l = append(l, f.Value)
				}
			}
			p.hay[it] = fold(strings.Join(l, "\n"))
		}
		p.arrange()
		p.filter()
		p.a.front.Focus("find")
		p.tick()
	})
}

// lock forgets everything that was decrypted (PUI-6); the file stays open.
func (p *passwords) lock(why string) {
	if p.data == nil {
		return
	}
	p.data, p.hay, p.order, p.shown, p.item, p.revealed, p.query, p.vault = nil, nil, nil, nil, nil, nil, "", ""
	if c := p.a.env.Clipboard; c != nil {
		c.Clear()
	}
	p.clear()
	if why != "" {
		p.ok(why, "", "", false)
		p.a.front.Focus("passphrase")
	}
}

// forget is lock for the end of DeskSafe.
func (p *passwords) forget() {
	p.lock("")
	if c := p.a.env.Clipboard; c != nil {
		c.Clear()
	}
}

func (p *passwords) hide(hidden bool) {
	p.check()
	if p.hidden != hidden {
		p.hidden, p.hideSince = hidden, p.now()
	}
}

// check locks when it is time to, and hides what was revealed.
func (p *passwords) check() {
	if p.data == nil {
		return
	}
	now := p.now()
	switch {
	case p.hidden && now.Sub(p.hideSince) >= hiddenFor:
		p.lock("Locked because the window was hidden.")
	case now.Sub(p.used.Round(0)) >= idleFor:
		p.lock("Locked after 5 minutes without input.")
	case p.revealed != nil && !now.Before(p.until):
		p.revealed = nil
	}
}

// tick checks four times a second while the export is unlocked.
func (p *passwords) tick() {
	if p.ticking || p.data == nil || p.a.ctx.Err() != nil {
		return
	}
	p.ticking = true
	time.AfterFunc(250*time.Millisecond, func() {
		p.a.front.Post(func() {
			p.ticking = false
			had, unlocked := p.revealed, p.data != nil
			p.check()
			if had != nil || unlocked != (p.data != nil) {
				p.a.front.Render()
			}
			p.tick()
		})
	})
}

// itemColumns are the columns of the list with what they are sorted by.
var itemColumns = []struct {
	view.Column
	text func(*protonpass.Item) string
}{
	{view.Column{Title: "Title", Width: 110, Grow: 2, Sort: true}, func(it *protonpass.Item) string { return it.Title }},
	{view.Column{Title: "Username / email", Width: 136, Grow: 2, Sort: true}, func(it *protonpass.Item) string { return it.Subtitle }},
	{view.Column{Title: "Type", Width: 78, Sort: true}, func(it *protonpass.Item) string { return it.Type }},
	{view.Column{Title: "Vault", Width: 70, Sort: true}, func(it *protonpass.Item) string { return it.Vault }},
}

// arrange sorts the vaults by name and the items by the chosen column, equal ones by title (PUI-2a).
func (p *passwords) arrange() {
	slices.SortStableFunc(p.data.Vaults, natural)
	p.order = make([]*protonpass.Item, len(p.data.Items))
	for i := range p.data.Items {
		p.order[i] = &p.data.Items[i]
	}
	text := itemColumns[p.sortCol].text
	slices.SortStableFunc(p.order, func(a, b *protonpass.Item) int {
		x, y := text(a), text(b)
		if x == "" || y == "" { // those without a value come last either way
			return cmp.Or(cmp.Compare(btoi(x == ""), btoi(y == "")), natural(a.Title, b.Title))
		}
		c := natural(x, y)
		if p.desc {
			c = -c
		}
		return cmp.Or(c, natural(a.Title, b.Title))
	})
}

// sort sorts by a column; a second click reverses.
func (p *passwords) sort(col int) {
	p.desc = p.sortCol == col && !p.desc
	p.sortCol = col
	p.arrange()
	p.filter()
}

func (p *passwords) filter() {
	p.shown = nil
	for _, it := range p.order {
		if (p.trash || !it.Trashed) && (p.vault == "" || it.Vault == p.vault) && matches(p.query, p.hay[it]) {
			p.shown = append(p.shown, it)
		}
	}
	it := p.item
	if !slices.Contains(p.shown, it) {
		if it = nil; strings.TrimSpace(p.query) != "" && len(p.shown) > 0 {
			it = p.shown[0]
		}
	}
	p.pick(it)
}

func (p *passwords) pick(it *protonpass.Item) {
	if it != p.item {
		p.item, p.revealed = it, nil
	}
}

const badKey = "The 2FA key isn't valid."

// text is a field as it is shown.
func (p *passwords) text(f *protonpass.Field) string {
	switch {
	case f.Kind == protonpass.Text:
		return f.Value
	case p.revealed != f:
		return mask
	case f.Kind == protonpass.TOTP:
		code, left, err := p.data.Code(f.ID, p.now())
		if err != nil {
			return badKey
		}
		return spaced(code) + "  (" + strconv.Itoa(left) + " s)"
	}
	v, _ := p.data.Reveal(f.ID)
	return v
}

// spaced is "123 456".
func spaced(code string) string {
	half := (utf8.RuneCountInString(code) + 1) / 2
	return code[:half] + " " + code[half:]
}

func (p *passwords) copy(f *protonpass.Field) { // PUI-4
	v, secret := f.Value, f.Kind != protonpass.Text
	switch f.Kind {
	case protonpass.TOTP:
		code, _, err := p.data.Code(f.ID, p.now())
		if err != nil {
			p.error(badKey, "")
			return
		}
		v = code
	case protonpass.Secret:
		v, _ = p.data.Reveal(f.ID)
	}
	if !p.a.front.Copy(v, secret) {
		p.error("The clipboard can't be used right now.", "")
		return
	}
	text := "Copied."
	if c := p.a.env.Clipboard; secret && c != nil {
		c.Copied(revealFor)
		text = "Copied. The clipboard is cleared in 30 s."
	}
	p.ok(text, "", "", false)
}

// age is how many whole days ago t was; 0 for today, or if a clock is wrong.
func age(t, now time.Time) int { return max(0, int(now.Sub(t).Hours()/24)) }

func (p *passwords) banners() []view.Block { // PUI-7
	var out []view.Block
	if p.msg != nil && !p.made.IsZero() && age(p.made, p.now()) >= oldAfter {
		out = append(out, view.Text{ID: "old", Tone: view.Warning, Text: "This export is old. Passwords changed since then are missing."})
	}
	if p.data != nil && !strings.HasPrefix(p.data.Version, "1.") {
		out = append(out, view.Text{ID: "version", Tone: view.Warning, Text: "This export has an unknown version (" + p.data.Version + "). Something may be missing here."})
	}
	return out
}

func (p *passwords) show(s *view.Screen) {
	p.check()
	s.Title, s.Desc = "Proton Pass viewer", "Read an encrypted Proton Pass export offline. Nothing that is decrypted leaves this window."
	name, about := "No file open.", ""
	if p.msg != nil {
		name, about = p.name, ""
		if !p.made.IsZero() {
			ago := "today"
			if n := age(p.made, p.now()); n == 1 {
				ago = "1 day ago"
			} else if n > 1 {
				ago = count(n) + " days ago"
			}
			about = "Exported " + day(p.made) + " (" + ago + ")"
		}
	}
	open := view.Button{ID: "open", Text: "&Open export…", Tip: "Ctrl+O", Do: p.choose, Disabled: p.opening}
	key(s, "Ctrl+O", open)
	s.Blocks = append(p.banners(), view.Row{ID: "file", Items: []view.Item{view.Label{ID: "name", Text: view.Escape(name), Tip: name, Strong: true, Fill: true}, open}},
		view.Text{ID: "about", Text: about, Quiet: true})
	if p.msg == nil {
		s.Blocks = append(s.Blocks, view.Drop{ID: "drop", Text: "Drop a Proton Pass export here", Note: "The encrypted .zip or .pgp file, or click Open export…"}) // PIN-1
		return
	}
	if p.data == nil {
		s.Focus = "passphrase"
		s.Blocks = append(s.Blocks, view.Row{ID: "unlock", Items: []view.Item{view.Label{Text: "&Passphrase"},
			view.Field{ID: "passphrase", Kind: view.Secret, Name: "Passphrase", Width: 360, Enter: p.unlock, Disabled: p.opening},
			view.Button{ID: "unlock", Text: "&Unlock", Primary: true, Do: p.unlock, Disabled: p.opening}}})
		return
	}
	s.Focus = "find"
	s.Keys["/"] = func() { p.a.front.Focus("find"); p.a.front.Render() }
	items := []view.Item{view.Field{ID: "find", Kind: view.Edit, Name: "Search", Cue: "Search titles, names, websites", Tip: "/", Value: p.query, Width: 240,
		Set: func(v string) { p.query = v; p.filter() }, Enter: func() { p.a.front.Focus("list") }}}
	if len(p.data.Vaults) > 1 {
		vaults := []view.Option{{Value: "", Text: "All"}}
		for _, v := range p.data.Vaults {
			vaults = append(vaults, view.Option{Value: v, Text: v})
		}
		items = append(items, view.Label{Text: "&Vault"}, view.Field{ID: "vault", Kind: view.Choice, Value: p.vault, Options: vaults, Width: 150, Set: func(v string) { p.vault = v; p.filter() }})
	}
	items = append(items, view.Field{ID: "trash", Kind: view.Check, Text: "Show &trash", Value: view.Checked(p.trash), Set: func(v string) { p.trash = v == view.On; p.filter() }},
		view.Space{}, view.Button{ID: "lock", Text: "&Lock", Do: func() { p.lock("Locked.") }})
	var sel []int
	if i := slices.Index(p.shown, p.item); i >= 0 {
		sel = []int{i}
	}
	shown := p.shown
	var columns []view.Column
	for _, c := range itemColumns {
		columns = append(columns, c.Column)
	}
	list := view.Table{ID: "list", Name: "Items", Single: true, Count: len(shown), Selected: sel, Columns: columns, Sort: p.sort, SortCol: p.sortCol, Desc: p.desc, Empty: "No matches.",
		Row: func(i int) view.Rec {
			it := shown[i]
			return view.Rec{Cells: []view.Cell{{Text: it.Title + when(it.Trashed, " (in trash)")}, {Text: it.Subtitle, Quiet: true}, {Text: it.Type, Quiet: true}, {Text: it.Vault, Quiet: true}}}
		},
		Select: func(sel []int) {
			var it *protonpass.Item
			if len(sel) > 0 && sel[0] < len(shown) {
				it = shown[sel[0]]
			}
			p.pick(it)
		},
		Open: func(int) { p.a.front.Focus("copy-0") }}
	all := 0
	for i := range p.data.Items {
		if p.trash || !p.data.Items[i].Trashed {
			all++
		}
	}
	number := plural(all, "item")
	if len(shown) != all {
		number = count(len(shown)) + " of " + number
	}
	s.Blocks = append(s.Blocks, view.Row{ID: "tools", Items: items}, view.Beside{Width: 360, Main: []view.Block{list}, Side: p.details()},
		view.Text{ID: "count", Text: number + " · " + plural(len(p.data.Vaults), "vault"), Quiet: true})
}

func (p *passwords) details() []view.Block {
	it := p.item
	if it == nil {
		return []view.Block{view.Text{ID: "choose", Text: "Select an item to see its details.", Quiet: true}}
	}
	where := join(" · ", it.Type+when(it.Trashed, ", in trash"), it.Vault, it.Folder, when(it.Modified != 0, "changed "+day(time.Unix(it.Modified, 0))))
	out := []view.Block{view.Text{ID: "title", Text: it.Title, Style: view.Strong}, view.Text{ID: "where", Text: where, Quiet: true}}
	section, facts := "", []view.Fact(nil)
	flush := func() {
		if len(facts) > 0 {
			out = append(out, view.Facts{ID: "facts-" + strconv.Itoa(len(out)), Items: facts})
			facts = nil
		}
	}
	for i, f := range it.Fields {
		if f.Section != section {
			flush()
			if section = f.Section; section != "" {
				out = append(out, view.Text{Text: section, Style: view.Strong})
			}
		}
		fact := view.Fact{Name: f.Name, Text: p.text(f), Mono: f.Kind != protonpass.Text}
		if f.Kind != protonpass.Text {
			b := view.Button{ID: "reveal-" + strconv.Itoa(i), Text: "Reveal", Name: "Reveal " + f.Name, Link: true, Do: func() { p.revealed, p.until = f, p.now().Add(revealFor) }}
			if p.revealed == f {
				b.Text, b.Name, b.Do = "Hide", "Hide "+f.Name, func() { p.revealed = nil }
			}
			fact.Buttons = append(fact.Buttons, b)
		}
		fact.Buttons = append(fact.Buttons, view.Button{ID: "copy-" + strconv.Itoa(i), Text: "Copy", Name: "Copy " + f.Name, Link: true, Do: func() { p.copy(f) }})
		facts = append(facts, fact)
	}
	flush()
	if len(it.Files) > 0 {
		out = append(out, view.Text{Text: "Attached files", Style: view.Strong}, view.Text{Text: strings.Join(it.Files, "\n")},
			view.Text{Text: "They are in the ZIP file, and aren't shown here.", Quiet: true})
	}
	return out
}
