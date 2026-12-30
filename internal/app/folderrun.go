package app

import (
	"cmp"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/gui/view"
)

// run converts the folder (section 5 of the spec). permanently was confirmed for drives without a bin.
func (m *folderMode) run(permanently bool) {
	o, t, err := m.request()
	if err != nil {
		m.step = choosing
		m.c.fail("The folder couldn't be "+m.work.done+".", err)
		return
	}
	a := m.c.a
	originals := m.originals
	var rows []folderrun.Row
	var total core.Progress
	started := m.c.start(job{text: "Looking for files…", inPlace: originals != stay,
		run: func(ctx context.Context, report func(core.Progress)) (err error) {
			rows, total, err = a.core.RunFolder(ctx, folderrun.RunOptions{Options: o, DeleteOriginals: originals == away, DeletePermanently: permanently, MoveOriginals: originals == move}, t, report)
			return err
		},
		progress: func(p core.Progress) string {
			return when(p.Total > 0, count(p.Done)+" of "+count(p.Total)+" · "+percent(p))
		},
		reported: func(p core.Progress) { m.progress = p },
		done: func(err error, took time.Duration) {
			m.step, m.err, m.took, m.rows, m.progress = finished, err, took, rows, total
			m.dontDelete()
			m.results, m.selected = resultsOf(rows, m.work.done), nil
		}})
	if !started {
		return
	}
	m.cancelScan()
	m.step, m.did, m.progress, m.began = converting, originals, core.Progress{}, time.Now()
	m.tick(a.job)
}

// tick keeps the elapsed time going.
func (m *folderMode) tick(r *running) {
	time.AfterFunc(time.Second, func() {
		m.c.a.front.Post(func() {
			if m.c.a.job == r {
				m.c.a.front.Render()
				m.tick(r)
			}
		})
	})
}

func percent(p core.Progress) string {
	if p.Total == 0 {
		return "0 %"
	}
	return count(100*p.Done/p.Total) + " %"
}

// progressLines are the counters and times of a run (FR-15).
func progressLines(p core.Progress, done string, elapsed time.Duration, originals string) (counters, times string) {
	counters = join(" · ", capital(done)+" "+count(p.Converted), "Skipped "+count(p.Skipped), "Failed "+count(p.Failed),
		when(originals == away, "Originals deleted "+count(p.Recycled+p.DeletedPermanently)), when(originals == move, "Originals moved "+count(p.Moved)))
	times = join(" · ", when(p.Converted > 0, size(p.Before)+" → "+size(p.After)), clock(elapsed)+" elapsed",
		when(p.EtaMs > 0, "about "+clock(time.Duration(p.EtaMs)*time.Millisecond)+" left"))
	return counters, times
}

func (m *folderMode) showProgress(s *view.Screen) {
	counters, times := progressLines(m.progress, m.work.done, time.Since(m.began), m.did)
	s.Key += "-run"
	s.Title, s.Drop = m.work.running, nil
	s.Caption = percent(m.progress) // FR-16
	s.Blocks = []view.Block{view.Row{ID: "root", Items: []view.Item{view.Label{ID: "path", Text: view.Escape(m.root), Tip: m.root, Quiet: true, Fill: true}}},
		view.Text{ID: "current", Text: m.progress.Current}, view.Text{ID: "counters", Text: counters, Style: view.Strong}, view.Text{ID: "times", Text: times, Quiet: true}}
}

// capital starts a word with a capital letter.
func capital(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

// resultsOf are the files the summary lists (FR-22): failed, original kept, skipped, each by reason, then the
// others. A kept original is no failure: its new file is there (SF-129).
func resultsOf(rows []folderrun.Row, done string) []result {
	done = capital(done)
	kept := done + originalKept
	order := map[string]int{"Failed": 0, kept: 1, "Skipped": 2, done: 3}
	var out []result
	for _, r := range rows {
		switch {
		case r.Outcome == folderrun.Failed:
			out = append(out, result{"Failed", r})
		case r.Original == folderrun.Kept:
			out = append(out, result{kept, r})
		case r.Outcome == folderrun.Skipped:
			out = append(out, result{"Skipped", r})
		default:
			notes := make([]string, len(r.Warnings))
			for i, w := range r.Warnings {
				notes[i] = strings.TrimSuffix(w, ".")
			}
			r.Reason = join(" · ", size(r.Before)+" → "+size(r.After), strings.Join(notes, "; "))
			out = append(out, result{done, r})
		}
	}
	slices.SortStableFunc(out, func(a, b result) int {
		if c := cmp.Compare(order[a.group], order[b.group]); c != 0 || a.group == done {
			return c
		}
		return cmp.Compare(a.row.Reason, b.row.Reason)
	})
	return out
}

const originalKept = ", original kept"

// heading is that of the summary (FR-20).
func (m *folderMode) heading() string {
	switch {
	case cancelled(m.err):
		return "Cancelled"
	case m.err != nil:
		return "Failed"
	case m.progress.Failed > 0:
		return "Done with problems"
	case m.progress.Kept > 0:
		return "Done – please check " + plural(m.progress.Kept, "file")
	}
	return "Done"
}

// totals are the lines of the summary (FR-21).
func (m *folderMode) totals() []string {
	p, took := m.progress, duration(m.took)
	if m.took >= time.Minute {
		took = clock(m.took)
	}
	out := []string{join(" · ", count(p.Converted)+" "+m.work.done, count(p.Skipped)+" skipped", count(p.Failed)+" failed", took)}
	if p.Converted > 0 {
		out = append(out, size(p.Before)+" → "+size(p.After))
		switch m.did {
		case move:
			out = append(out, "Originals: "+count(p.Moved)+" moved to "+m.options().OriginalsDir()+" · "+count(p.Kept)+" kept")
		case away:
			out = append(out, "Originals: "+join(" · ", when(p.Recycled > 0 || p.DeletedPermanently == 0, count(p.Recycled)+" moved to the Recycle Bin"),
				when(p.DeletedPermanently > 0, count(p.DeletedPermanently)+" deleted permanently"), count(p.Kept)+" kept"))
		}
	}
	return out
}

// shut closes the summary.
func (m *folderMode) shut() {
	m.step = choosing
	m.c.clear()
	text := m.heading() + ": " + join(" · ", m.totals()...) // FR-23
	if m.err == nil && (m.progress.Converted > 0 || m.progress.Failed == 0) {
		m.c.ok(text, "", m.outDir(), false)
	} else {
		m.c.error(text, "")
	}
	m.rescan() // what is left now
}

func (m *folderMode) showSummary(s *view.Screen) {
	s.Key += "-summary"
	s.Title, s.Focus = m.heading(), "close"
	s.Drop = nil
	if s.Title == "Failed" {
		s.Blocks = append(s.Blocks, view.Text{ID: "error", Text: core.Message(m.err), Tone: view.Problem})
	}
	for i, t := range m.totals() {
		s.Blocks = append(s.Blocks, view.Text{ID: "total-" + count(i), Text: t})
	}
	if len(m.results) > 0 {
		tones := map[string]view.Tone{"Failed": view.Problem, capital(m.work.done) + originalKept: view.Warning}
		s.Blocks = append(s.Blocks, view.Table{ID: "results", Name: "Files of this run", Count: len(m.results), SortCol: -1,
			Single: true, Selected: m.selected, Select: func(l []int) { m.selected = l },
			Columns: []view.Column{{Title: "Outcome", Width: 190}, {Title: "File", Width: 240, Grow: 2}, {Title: "Details", Width: 240, Grow: 2}},
			Row: func(i int) view.Rec {
				p := m.results[i]
				return view.Rec{Tip: p.row.Path + "\n" + p.row.Reason, Cells: []view.Cell{{Text: p.group, Tone: tones[p.group]}, {Text: p.row.Path, Path: true}, {Text: p.row.Reason}}}
			}}, m.details())
	}
	s.Keys["Esc"] = m.shut
	buttons := []view.Item{view.Button{ID: "show", Text: "Show in &Explorer", Do: func() { m.c.reveal(m.outDir()) }},
		view.Button{ID: "report", Text: "Save &report…", Do: m.report}}
	if m.work.archives && m.progress.Kept > 0 {
		buttons = append(buttons, m.checkButton())
	}
	s.Blocks = append(s.Blocks, view.Row{ID: "bar", Items: append(buttons, view.Space{}, view.Button{ID: "close", Text: "&Close", Tip: "Esc", Primary: true, Do: m.shut})})
}

// details is the selected row in full, as the table has only one line for it (SF-131).
func (m *folderMode) details() view.Block {
	if len(m.selected) == 0 {
		return view.Text{ID: "details", Text: "Select a file to read its details in full.", Quiet: true}
	}
	r := m.results[m.selected[0]]
	return view.Text{ID: "details", Text: r.row.Path + "\n" + r.group + ": " + r.row.Reason}
}

func (m *folderMode) outDir() string {
	if m.inOut {
		return m.out
	}
	return m.root
}

// report saves the results of the run (FR-23, FR-24).
func (m *folderMode) report() {
	a, rows := m.c.a, m.rows
	home, _ := os.UserHomeDir()
	name := "DeskSafe-" + m.c.tool.id + "-" + a.env.Now().Format("2006-01-02-1504") + ".csv"
	a.choosePath(m.c, func(d dialog.Dialogs) (string, error) {
		return d.SaveReport("Save report", filepath.Join(home, "Documents", name))
	}, func(out string) {
		a.beside(func() error { return core.WriteReport(out, rows) }, func(err error) {
			if err != nil {
				m.c.fail("The report couldn't be saved.", err)
				return
			}
			m.c.ok("Saved "+filepath.Base(out), "", out, false)
		})
	})
}
