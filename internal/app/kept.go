package app

import (
	"context"
	"slices"
	"time"

	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/gui/view"
)

// keptOriginals is the page Check kept originals (SPEC-folders section 6a): the user compares originals with their
// PDF/A and says which ones can go.
type keptOriginals struct {
	pairs    []folderrun.Pair
	fine     map[string]bool   // by Rel
	stayed   map[string]string // why an original couldn't go just now, by Rel; it can be tried again
	drive    string            // that of the folder, if it has no Recycle Bin
	selected []int
	how      string // move or away
}

func (m *folderMode) checkButton() view.Button {
	return view.Button{ID: "check-kept", Text: "Chec&k kept originals…", Tip: "Compare the originals that are still there with their PDF/A, and let them go. Each is converted once more to check it, so this can take long.", Do: m.checkKept}
}

func (m *folderMode) checkKept() {
	m.cancelScan()
	a, o := m.c.a, m.options()
	var pairs []folderrun.Pair
	var drive string
	m.c.start(job{text: "Looking for originals…",
		run: func(ctx context.Context, report func(core.Progress)) (err error) {
			pairs, drive, err = a.core.FindKept(ctx, o, report)
			return err
		},
		done: func(err error, _ time.Duration) {
			if cancelled(err) {
				return
			}
			if err != nil {
				m.c.fail("The folder couldn't be read.", err)
				return
			}
			m.step = comparing
			m.kept = keptOriginals{pairs: pairs, drive: drive, fine: map[string]bool{}, stayed: map[string]string{}, how: away}
			if m.originals == move {
				m.kept.how = move
			}
			if len(pairs) > 0 {
				m.kept.selected = []int{0}
			}
		}})
}

// chosen are the pairs that the user found fine.
func (k *keptOriginals) chosen() []folderrun.Pair {
	return slices.DeleteFunc(slices.Clone(k.pairs), func(p folderrun.Pair) bool { return !k.fine[p.Rel] })
}

// mark says that the selected originals can go, or not if all of them could already.
func (k *keptOriginals) mark(rows []int) {
	can := slices.DeleteFunc(slices.Clone(rows), func(i int) bool { return k.pairs[i].Problem != "" })
	all := !slices.ContainsFunc(can, func(i int) bool { return !k.fine[k.pairs[i].Rel] })
	for _, i := range can {
		k.fine[k.pairs[i].Rel] = !all
	}
}

func (k *keptOriginals) differs(p folderrun.Pair) string {
	if p.Problem != "" {
		return "Can't be replaced: " + p.Problem
	}
	if why := k.stayed[p.Rel]; why != "" {
		return "Not replaced: " + why
	}
	if p.Differs == "" {
		return "no difference known"
	}
	return p.Differs
}

func (m *folderMode) showKept(s *view.Screen) {
	k := &m.kept
	s.Key += "-kept"
	s.Title, s.Desc, s.Drop = "Check kept originals", "Compare each original with its PDF/A and mark those that are fine. Their originals go, and the PDF/A takes the name.", nil
	back := func() { m.step = choosing; m.c.clear(); m.rescan() }
	s.Keys["Esc"] = back
	s.Blocks = append(s.Blocks, view.Table{ID: "pairs", Name: "Originals with a PDF/A", Count: len(k.pairs), SortCol: -1,
		Selected: k.selected, Select: func(l []int) { k.selected = l }, Open: m.openBoth, Empty: "No original in this folder has its PDF/A beside it.",
		Columns: []view.Column{{Title: "Fine", Width: 50}, {Title: "Original", Width: 240, Grow: 2}, {Title: "Different in the PDF/A", Width: 240, Grow: 3}},
		Row: func(i int) view.Rec {
			p := k.pairs[i]
			tone := view.None
			if p.Problem != "" || k.stayed[p.Rel] != "" {
				tone = view.Problem
			}
			return view.Rec{Tip: p.Rel + "\n" + k.differs(p), Cells: []view.Cell{{Text: when(k.fine[p.Rel], "✓"), Tone: view.OK}, {Text: p.Rel, Path: true}, {Text: k.differs(p), Tone: tone}}}
		}})
	about := view.Text{ID: "details", Text: "Select a file to read its details in full.", Quiet: true}
	if len(k.selected) == 1 {
		p := k.pairs[k.selected[0]]
		about = view.Text{ID: "details", Text: p.Rel + "\n" + k.differs(p)}
	}
	n := len(k.chosen())
	every := make([]int, len(k.pairs))
	for i := range every {
		every[i] = i
	}
	s.Blocks = append(s.Blocks, about, view.Row{ID: "marks", Items: []view.Item{
		view.Button{ID: "both", Text: "Open &both", Tip: "Enter or double click", Disabled: len(k.selected) != 1, Do: func() { m.openBoth(k.selected[0]) }},
		view.Button{ID: "fine", Text: "Mark as &fine", Tip: "Marks the selected files, or takes the mark away", Disabled: len(k.selected) == 0, Do: func() { k.mark(k.selected) }},
		view.Button{ID: "all-fine", Text: "Mark &all as fine", Disabled: len(k.pairs) == 0, Do: func() { k.mark(every) }}}})
	m.showKeptBar(s, n, back)
}

// showKeptBar has the choice of where the originals go, and the buttons.
func (m *folderMode) showKeptBar(s *view.Screen, n int, back func()) {
	k := &m.kept
	to := m.options().OriginalsDir()
	info := ""
	var err error
	if k.how == move {
		if err = folderrun.CanMove(m.options()); err != nil {
			info = core.Message(err)
		}
	} else if k.drive != "" {
		info = "This drive has no Recycle Bin: you are asked once more."
	}
	replace := view.Button{ID: "replace", Text: "Re&place " + plural(n, "original"), Primary: true, Disabled: n == 0 || err != nil, Do: func() { m.replaceKept(false) }}
	if k.how == away && k.drive != "" {
		replace.Text += "…"
		replace.Do = func() { m.step, m.understood = comparingPermanent, false }
	}
	s.Blocks = append(s.Blocks, view.Row{ID: "originals", Items: []view.Item{view.Label{Text: "O&riginals"},
		view.Field{ID: "originals", Kind: view.Radio, Value: k.how, Set: func(v string) { k.how = v },
			Options: []view.Option{{Value: away, Text: "Delete"}, {Value: move, Text: "Move to this folder:"}}},
		folderLabel("to", to), view.Button{ID: "choose-originals", Text: "C&hoose…", Tip: "Choose the folder for the originals", Do: func() {
			m.chooseFolderFor(func() { k.how = move })
		}}}},
		view.Row{ID: "bar", Items: []view.Item{view.Button{ID: "back", Text: "Bac&k", Tip: "Esc", Do: back}, view.Label{ID: "info", Text: info, Tip: info, Quiet: true, Fill: true}, replace}})
}

func (m *folderMode) showKeptPermanent(s *view.Screen) {
	n := len(m.kept.chosen())
	m.askPermanent(s, &folderrun.Scan{NoRecycleBin: []folderrun.Drive{{Drive: m.kept.drive, Files: n}}}, func() { m.step = comparing },
		view.Button{ID: "delete-now", Text: "&Delete permanently", Do: func() { m.step = comparing; m.replaceKept(true) }, Disabled: !m.understood})
}

// openBoth opens an original and its PDF/A in the PDF program.
func (m *folderMode) openBoth(i int) {
	p, d := m.kept.pairs[i], m.c.a.env.Dialogs
	m.c.a.beside(func() error {
		if err := d.OpenFile(p.Path); err != nil {
			return err
		}
		return d.OpenFile(p.Output)
	}, func(err error) {
		if err != nil {
			m.c.fail("The files couldn't be opened.", err)
		}
	})
}

// replaceKept lets the originals go. Those that stay are still listed, with the reason.
func (m *folderMode) replaceKept(permanently bool) {
	k, a := &m.kept, m.c.a
	o := folderrun.RunOptions{Options: m.options(), DeleteOriginals: k.how == away, DeletePermanently: permanently, MoveOriginals: k.how == move}
	pairs := k.chosen()
	var rows []folderrun.Row
	var total core.Progress
	m.c.start(job{text: "Replacing originals…", inPlace: true,
		run: func(ctx context.Context, report func(core.Progress)) (err error) {
			rows, total, err = a.core.ReplaceKept(ctx, o, pairs, report)
			return err
		},
		done: func(err error, _ time.Duration) {
			notes := k.settle(rows)
			gone := total.Recycled + total.DeletedPermanently + total.Moved
			text := join(" · ", when(cancelled(err), "Cancelled"), plural(gone, "original")+" replaced", when(total.Kept > 0, count(total.Kept)+" kept, see the list"))
			switch {
			case err != nil && !cancelled(err):
				m.c.fail("The originals couldn't be replaced.", err)
			case total.Kept > 0 || len(notes) > 0:
				m.c.error(join(" · ", text, join("; ", notes...)), lines(notes))
			default:
				m.c.ok(text, "", m.outDir(), false)
			}
		}})
}

// settle takes the replaced originals off the list and returns what is to say about their PDF/A.
func (k *keptOriginals) settle(rows []folderrun.Row) (notes []string) {
	gone := map[string]bool{}
	for _, r := range rows {
		if gone[r.Path] = r.Original != folderrun.Kept; gone[r.Path] {
			for _, w := range r.Warnings {
				notes = append(notes, r.Path+": "+w)
			}
			continue
		}
		k.stayed[r.Path] = r.Reason
	}
	k.pairs = slices.DeleteFunc(k.pairs, func(p folderrun.Pair) bool { return gone[p.Rel] })
	k.selected = nil
	return notes
}
