package app

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/img"
	"github.com/phsc84/desksafe/internal/pdfa"
)

// The steps of a folder run, all on the page.
const (
	choosing = iota
	confirming
	confirmingPermanent
	converting
	finished
)

// folderMode converts a whole folder on the pages Archive (PDF/A) and Convert (SPEC-folders).
type folderMode struct {
	c       *common
	options func() img.Options // of Convert

	on        bool
	root, out string
	inOut     bool // the output goes to out
	subs      bool // FR-2
	skip      bool // FR-7
	also      bool // FP-2
	all       bool // FC-1
	del       bool // Delete originals; never remembered (FR-8)

	scan     *folderrun.Scan
	scanText string // instead of what a scan found
	stop     context.CancelFunc

	step       int
	understood bool // FR-12a
	progress   core.Progress
	began      time.Time
	deleting   bool // of the run
	rows       []folderrun.Row
	problems   []problem
	err        error
	took       time.Duration
}

type problem struct {
	group string
	row   folderrun.Row
}

func newFolderMode(c *common, options func() img.Options) *folderMode {
	return &folderMode{c: c, options: options, subs: true, skip: true}
}

func (m *folderMode) pictures() bool { return m.options != nil }

// source is the switch between files and a folder (FR-1).
func (m *folderMode) source() view.Block {
	v := "files"
	if m.on {
		v = "folder"
	}
	return view.Row{ID: "source", Items: []view.Item{view.Label{Text: "Source"}, view.Field{ID: "source", Kind: view.Radio, Value: v,
		Set:     func(v string) { m.set(v == "folder") },
		Options: []view.Option{{Value: "files", Text: "Fi&les"}, {Value: "folder", Text: "Fol&der"}}}}}
}

func (m *folderMode) set(on bool) {
	if m.on != on {
		m.on, m.del = on, false
		m.c.clear()
		m.rescan()
	}
}

// opened: Delete originals has to be chosen each time (FR-8), so its questions don't wait for the user either.
func (m *folderMode) opened(bool) {
	if m.del = false; m.step == confirming || m.step == confirmingPermanent {
		m.step = choosing
	}
}

// take switches to the mode that fits what was dropped or handed over.
func (m *folderMode) take(files []found) bool {
	if !slices.ContainsFunc(files, func(f found) bool { return !f.dir }) && len(files) > 1 {
		m.c.error("Drop one folder only.", "")
		return true
	}
	if len(files) == 1 && files[0].dir {
		m.set(true)
		m.step, m.root = choosing, files[0].path
		m.rescan()
		return true
	}
	m.step = choosing
	m.set(false)
	return false
}

func (m *folderMode) moved(moves core.Moves) {
	if m.root != "" {
		m.root = moves.Of(m.root)
	}
	if m.out != "" {
		m.out = moves.Of(m.out)
	}
}

// request is what a scan and a run have in common.
func (m *folderMode) request() (folderrun.Options, folderrun.Tool, error) {
	o := folderrun.Options{Root: m.root, Subfolders: m.subs, SkipExisting: m.skip}
	if m.inOut {
		o.OutDir = m.out
	}
	if !m.pictures() {
		return o, m.c.a.core.ArchiveTool(m.also), nil
	}
	t, err := core.ConvertTool(m.options(), m.all)
	return o, t, err
}

// rescan counts the files again (FR-4); one that is going on is given up.
func (m *folderMode) rescan() {
	m.cancelScan()
	m.scan, m.scanText = nil, ""
	if !m.on || m.root == "" || m.inOut && m.out == "" {
		return
	}
	o, t, err := m.request()
	if err != nil {
		m.c.fail("The folder couldn't be scanned.", err)
		return
	}
	a := m.c.a
	ctx, stop := context.WithCancel(a.ctx)
	mine := func() bool { return ctx.Err() == nil }
	m.stop = stop
	m.scanText = "Scanning… 0 files found"
	var found *folderrun.Scan
	last := time.Now()
	a.beside(func() (err error) {
		found, err = a.core.ScanFolder(ctx, o, t, func(p core.Progress) {
			if time.Since(last) < 2*reportEvery {
				return
			}
			last = time.Now()
			a.front.Post(func() {
				if mine() {
					m.scanText = "Scanning… " + count(p.Done) + " files found"
					a.front.Render()
				}
			})
		})
		return err
	}, func(err error) {
		if !mine() {
			return
		}
		stop()
		m.stop, m.scanText = nil, ""
		if err != nil && found == nil {
			m.scanText = core.Message(err)
			if !errors.Is(err, folderrun.ErrTooMany) { // FR-5
				m.c.fail("The folder couldn't be scanned.", err)
			}
			return
		}
		m.scan = found
	})
}

func (m *folderMode) cancelScan() {
	if m.stop != nil {
		m.stop()
		m.stop = nil
		m.scanText = "Scan cancelled. Choose the folder again to repeat it."
	}
}

func (m *folderMode) choose() {
	m.c.a.choosePath(m.c, func(d dialog.Dialogs) (string, error) { return d.OpenFolder("Choose the folder to convert") }, func(p string) {
		m.root = p
		m.c.clear()
		m.rescan()
	})
}

func (m *folderMode) chooseOut() {
	m.c.a.choosePath(m.c, func(d dialog.Dialogs) (string, error) { return d.OpenFolder("Choose the output folder") }, func(p string) {
		m.out, m.inOut = p, true
		m.rescan()
	})
}

// scanLine is what a scan found (FR-4).
func scanLine(s *folderrun.Scan) string {
	if s.TooMany {
		return folderrun.ErrTooMany.Error()
	}
	parts := []string{"Nothing to convert"}
	if s.Files > 0 {
		parts = []string{plural(s.Files, "file") + " in " + plural(s.Folders, "folder"), size(s.Bytes)}
	}
	for _, why := range slices.Sorted(maps.Keys(s.Skipped)) {
		parts = append(parts, count(s.Skipped[why])+" "+why)
	}
	return join(" · ", append(parts, unreadableFolders(s.Unreadable))...)
}

func unreadableFolders(n int) string { return when(n > 0, plural(n, "folder")+" can't be read") }

func (m *folderMode) info() string {
	switch {
	case m.root == "":
		return "Choose a folder to see what would be converted."
	case m.inOut && m.out == "":
		return "Choose an output folder."
	case m.scan != nil:
		return scanLine(m.scan)
	}
	return m.scanText
}

func (m *folderMode) show(s *view.Screen) {
	switch m.step {
	case choosing:
		m.showOptions(s)
	case confirming, confirmingPermanent:
		m.showConfirm(s)
	case converting:
		m.showProgress(s)
	case finished:
		m.showSummary(s)
	}
}

func (m *folderMode) check(id, text, tip string, v *bool, scan bool) view.Item {
	return view.Field{ID: id, Kind: view.Check, Text: text, Tip: tip, Value: view.Checked(*v), Set: func(x string) {
		if *v = x == view.On; scan {
			m.rescan()
		}
	}}
}

// showOptions adds the options of a folder run to the page.
func (m *folderMode) showOptions(s *view.Screen) {
	row := func(id string, items ...view.Item) { s.Blocks = append(s.Blocks, view.Row{ID: id, Items: items}) }
	choose := view.Button{ID: "choose", Text: "Ch&oose folder…", Tip: "Ctrl+O", Do: m.choose}
	path := m.root
	if path == "" {
		path = "No folder chosen"
	}
	row("folder", view.Label{Text: "Folder to convert"}, view.Label{ID: "root", Text: view.Escape(path), Tip: m.root, Strong: m.root != "", Quiet: m.root == "", Fill: true}, choose)
	if m.pictures() {
		v := "heic"
		if m.all {
			v = "all"
		}
		row("filter", view.Label{Text: "Pictures"}, view.Field{ID: "filter", Kind: view.Radio, Value: v, Set: func(v string) { m.all = v == "all"; m.rescan() },
			Options: []view.Option{{Value: "heic", Text: "H&EIC only"}, {Value: "all", Text: "&All supported pictures"}}})
	}
	row("subs", m.check("subs", "Include sub&folders", "", &m.subs, true))
	row("skip", m.check("skip", "S&kip files that are already converted",
		"Skips a file when its output already exists, so a second run continues where the first one stopped.", &m.skip, true))
	if !m.pictures() {
		row("also", m.check("also", "Al&so convert files already marked PDF/A", "", &m.also, true))
	}
	s.Blocks = append(s.Blocks, output(m.inOut, m.out, "In t&his folder:", "&Choose…", func(in bool) { m.inOut = in; m.rescan() }, m.chooseOut))
	if m.c.a.env.Delete { // FR-8a
		row("delete", m.check("delete", "Dele&te originals after successful conversion", "", &m.del, false))
	}
	if !m.pictures() {
		s.Blocks = append(s.Blocks, view.Text{ID: "slow", Text: slowNote, Quiet: true})
	}
	run := view.Button{ID: "run", Text: "Con&vert", Tip: "Ctrl+S", Primary: true, Disabled: m.scan == nil || m.scan.TooMany || m.scan.Files == 0, Do: func() { m.run(false) }}
	if m.del { // FR-12
		run.Text = "Con&vert and delete originals…"
		run.Do = func() { m.step, m.understood = confirming, false; m.c.clear() }
	}
	items := []view.Item{view.Label{ID: "info", Text: m.info(), Tip: m.info(), Quiet: true, Fill: true}}
	if m.stop != nil {
		items = append(items, view.Button{ID: "stop-scan", Text: "Sto&p", Do: m.cancelScan})
	}
	row("bar", append(items, run)...)
	key(s, "Ctrl+O", choose)
	key(s, "Ctrl+S", run)
}

const slowNote = "PDF/A converts one file at a time, up to half a second per page: large folders can take hours."

// confirmText are the paragraphs of the first confirmation (FR-12).
func confirmText(pictures bool, scan *folderrun.Scan) []string {
	n := plural(scan.Files, "original")
	first := n + " will be moved to the Recycle Bin, each after its conversion has been checked."
	if len(scan.NoRecycleBin) > 0 {
		first = n + " will be deleted, each after its conversion has been checked. The drive has no Recycle Bin, so you are asked once more."
	}
	out := []string{first, "An original stays if its conversion fails or loses something. The summary lists the reasons."}
	if pictures {
		return append(out, "Losing something means: metadata, transparency, or an animation.",
			"HDR and depth information from iPhone photos is not kept, and doesn't keep the original.")
	}
	return append(out, "Losing something means: attachments, form fields, digital signatures, fonts that aren't embedded, or a damaged file that had to be repaired.",
		"The converted file takes the original's name.", slowNote)
}

// permanentText is the second one (FR-12a), "" when every drive has a Recycle Bin.
func permanentText(scan *folderrun.Scan) string {
	n, drives := 0, []string(nil)
	for _, d := range scan.NoRecycleBin {
		n, drives = n+d.Files, append(drives, d.Drive)
	}
	if n == 0 {
		return ""
	}
	where := " on a drive without a Recycle Bin (" + join(", ", drives...) + "). "
	if n == 1 {
		return "1 original is" + where + "It will be deleted permanently and can't be restored."
	}
	return plural(n, "original") + " are" + where + "They will be deleted permanently and can't be restored."
}

func (m *folderMode) showConfirm(s *view.Screen) {
	back := func() { m.step = choosing }
	s.Drop = nil
	s.Keys["Esc"] = back
	if m.step == confirming {
		s.Key += "-confirm"
		s.Title, s.Focus = "Delete originals after the conversion?", "back"
		for _, t := range confirmText(m.pictures(), m.scan) {
			s.Blocks = append(s.Blocks, view.Text{Text: t})
		}
		s.Blocks = append(s.Blocks, view.Row{ID: "bar", Items: []view.Item{view.Button{ID: "back", Text: "&Back", Tip: "Esc", Do: back}, view.Space{},
			view.Button{ID: "go", Text: "&Continue", Primary: true, Do: func() {
				if permanentText(m.scan) == "" {
					m.run(false)
				} else {
					m.step = confirmingPermanent
				}
			}}}})
		return
	}
	s.Key += "-permanent"
	s.Title, s.Focus = "Delete permanently?", "keep"
	s.Keys["Esc"] = func() { m.step = confirming }
	s.Blocks = []view.Block{view.Text{Text: permanentText(m.scan), Tone: view.Warning},
		view.Row{ID: "understood", Items: []view.Item{m.check("understood", "&I understand that these files can't be restored", "", &m.understood, false)}},
		view.Row{ID: "bar", Items: []view.Item{view.Button{ID: "back", Text: "&Back", Tip: "Esc", Do: func() { m.step = confirming }}, view.Space{},
			view.Button{ID: "delete-now", Text: "&Delete permanently", Do: func() { m.run(true) }, Disabled: !m.understood},
			view.Button{ID: "keep", Text: "&Keep these originals", Primary: true, Do: func() { m.run(false) }}}}}
}

// run converts the folder (section 5 of the spec). permanently was confirmed for drives without a bin.
func (m *folderMode) run(permanently bool) {
	o, t, err := m.request()
	if err != nil {
		m.step = choosing
		m.c.fail("The folder couldn't be converted.", err)
		return
	}
	a := m.c.a
	del := m.del
	var rows []folderrun.Row
	var total core.Progress
	started := m.c.start(job{text: "Looking for files…", inPlace: del,
		run: func(ctx context.Context, report func(core.Progress)) (err error) {
			rows, total, err = a.core.RunFolder(ctx, folderrun.RunOptions{Options: o, DeleteOriginals: del, DeletePermanently: permanently}, t, report)
			return err
		},
		progress: func(p core.Progress) string {
			return when(p.Total > 0, count(p.Done)+" of "+count(p.Total)+" · "+percent(p))
		},
		reported: func(p core.Progress) { m.progress = p },
		done: func(err error, took time.Duration) {
			m.step, m.err, m.took, m.rows, m.progress, m.del = finished, err, took, rows, total, false
			m.problems = problemsOf(rows)
		}})
	if !started {
		return
	}
	m.cancelScan()
	m.step, m.deleting, m.progress, m.began = converting, del, core.Progress{}, time.Now()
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

func (m *folderMode) runTitle() string {
	if m.pictures() {
		return "Converting pictures"
	}
	return "Converting to PDF/A"
}

// progressLines are the counters and times of a run (FR-15).
func progressLines(p core.Progress, elapsed time.Duration, deleting bool) (counters, times string) {
	counters = join(" · ", "Converted "+count(p.Converted), "Skipped "+count(p.Skipped), "Failed "+count(p.Failed),
		when(deleting, "Originals deleted "+count(p.Recycled+p.DeletedPermanently)))
	times = join(" · ", when(p.Converted > 0, size(p.Before)+" → "+size(p.After)), clock(elapsed)+" elapsed",
		when(p.EtaMs > 0, "about "+clock(time.Duration(p.EtaMs)*time.Millisecond)+" left"))
	return counters, times
}

func (m *folderMode) showProgress(s *view.Screen) {
	counters, times := progressLines(m.progress, time.Since(m.began), m.deleting)
	s.Key += "-run"
	s.Title, s.Drop = m.runTitle(), nil
	s.Caption = percent(m.progress) // FR-16
	s.Blocks = []view.Block{view.Row{ID: "root", Items: []view.Item{view.Label{ID: "path", Text: view.Escape(m.root), Tip: m.root, Quiet: true, Fill: true}}},
		view.Text{ID: "current", Text: m.progress.Current}, view.Text{ID: "counters", Text: counters, Style: view.Strong}, view.Text{ID: "times", Text: times, Quiet: true}}
}

// problemsOf are the files the summary lists (FR-22): failed, original kept, skipped, each by reason.
func problemsOf(rows []folderrun.Row) []problem {
	order := map[string]int{"Failed": 0, "Original kept": 1, "Skipped": 2}
	var out []problem
	for _, r := range rows {
		switch {
		case r.Outcome == folderrun.Failed:
			out = append(out, problem{"Failed", r})
		case r.Original == folderrun.Kept:
			out = append(out, problem{"Original kept", r})
		case r.Outcome == folderrun.Skipped:
			out = append(out, problem{"Skipped", r})
		}
	}
	slices.SortStableFunc(out, func(a, b problem) int {
		return cmp.Or(cmp.Compare(order[a.group], order[b.group]), cmp.Compare(a.row.Reason, b.row.Reason))
	})
	return out
}

// heading is that of the summary (FR-20).
func (m *folderMode) heading() string {
	switch {
	case cancelled(m.err):
		return "Cancelled"
	case m.err != nil:
		return "Failed"
	case m.progress.Failed > 0 || m.progress.Kept > 0:
		return "Done with problems"
	}
	return "Done"
}

// totals are the lines of the summary (FR-21).
func (m *folderMode) totals() []string {
	p, took := m.progress, duration(m.took)
	if m.took >= time.Minute {
		took = clock(m.took)
	}
	out := []string{join(" · ", count(p.Converted)+" converted", count(p.Skipped)+" skipped", count(p.Failed)+" failed", took)}
	if p.Converted > 0 {
		out = append(out, size(p.Before)+" → "+size(p.After))
		if m.deleting {
			out = append(out, "Originals: "+join(" · ", when(p.Recycled > 0 || p.DeletedPermanently == 0, count(p.Recycled)+" moved to the Recycle Bin"),
				when(p.DeletedPermanently > 0, count(p.DeletedPermanently)+" deleted permanently"), count(p.Kept)+" kept"))
		}
	}
	return out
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
	if len(m.problems) > 0 {
		tones := map[string]view.Tone{"Failed": view.Problem, "Original kept": view.Warning}
		s.Blocks = append(s.Blocks, view.Table{ID: "problems", Name: "Files that failed, were kept or skipped", Count: len(m.problems), SortCol: -1,
			Columns: []view.Column{{Title: "Outcome", Width: 120}, {Title: "File", Width: 240, Grow: 2}, {Title: "Reason", Width: 240, Grow: 2}},
			Row: func(i int) view.Rec {
				p := m.problems[i]
				return view.Rec{Tip: p.row.Path + "\n" + p.row.Reason, Cells: []view.Cell{{Text: p.group, Tone: tones[p.group]}, {Text: p.row.Path, Path: true}, {Text: p.row.Reason}}}
			}})
	}
	shut := func() {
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
	s.Keys["Esc"] = shut
	s.Blocks = append(s.Blocks, view.Row{ID: "bar", Items: []view.Item{view.Button{ID: "show", Text: "Show in &Explorer", Do: func() { m.c.reveal(m.outDir()) }},
		view.Button{ID: "report", Text: "Save &report…", Do: m.report}, view.Space{}, view.Button{ID: "close", Text: "&Close", Tip: "Esc", Primary: true, Do: shut}}})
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

// --- Archive (PDF/A) ------------------------------------------------------------------------------------

// archive is SPEC-pdfa section 7.
type archive struct {
	common
	file     *core.PDF
	analysis *pdfa.Analysis
	folder   *folderMode
	hidden   bool // the note about PDF versions (PU-6)
	asked    int  // counts the files opened, so that only the last one is shown
}

func newArchive(c common) page {
	p := &archive{common: c}
	p.folder = newFolderMode(&p.common, nil)
	return p
}

func (p *archive) opened(shown bool) { p.folder.opened(shown) }
func (p *archive) moved(moves core.Moves) {
	p.folder.moved(moves)
	if p.file != nil {
		f := *p.file
		f.Path = moves.Of(f.Path)
		p.file = &f
	}
}

func (p *archive) take(files []found) {
	if !p.folder.take(files) {
		if i := slices.IndexFunc(files, func(f found) bool { return !f.dir }); i >= 0 {
			p.open(files[i].path)
		}
	}
}

func (p *archive) choose() {
	p.a.openFiles(&p.common, func(d dialog.Dialogs) ([]string, error) { return d.Open("Open PDF", false) }, func(paths []string) { p.open(paths[0]) })
}

// open analyzes a file. One that pdfcpu can't read is still offered: Ghostscript repairs many (AN-2).
func (p *archive) open(path string) {
	p.asked++
	mine := p.asked
	foot := p.running("Reading the file structure…")
	var f *core.PDF
	var an *pdfa.Analysis
	p.a.beside(func() (err error) {
		f = p.a.core.OpenPDF(p.a.ctx, path)
		an, err = p.a.core.Analyze(p.a.ctx, f)
		return err
	}, func(err error) {
		if p.asked != mine {
			return
		}
		if p.foot == foot {
			p.clear()
		}
		if err != nil {
			p.fail("The PDF couldn't be read.", err)
			return
		}
		p.file, p.analysis = f, an
	})
}

func (p *archive) show(s *view.Screen) {
	if p.folder.step != choosing {
		p.folder.show(s)
		return
	}
	s.Title, s.Desc = "Archive (PDF/A)", "Convert a PDF to PDF/A-2b for long-term storage."+when(!p.folder.on, " The original stays as it is.")
	if !p.hidden {
		s.Blocks = append(s.Blocks, view.Text{ID: "why", Quiet: true,
			Text: "A newer PDF version alone doesn't make files more durable. PDF/A does, by embedding everything needed to display the file."},
			view.Row{ID: "hide", Items: []view.Item{view.Button{ID: "hide", Text: "Hide this &note", Link: true, Do: func() { p.hidden = true }}}})
	}
	s.Blocks = append(s.Blocks, p.folder.source())
	if p.folder.on {
		p.folder.show(s)
		return
	}
	open := view.Button{ID: "open", Text: "&Open PDF…", Tip: "Ctrl+O", Do: p.choose}
	name, path, about, notes, tone := "No file open. Drop a PDF here, or click Open PDF…", "", "", []string(nil), view.Warning
	if a := p.analysis; a != nil {
		name, path = join(" · ", p.file.Name(), plural(max(a.Pages, len(p.file.Pages)), "page"), size(p.file.Size)), p.file.Path
		version, claim := a.Version, "not PDF/A"
		if version == "" {
			version = "?"
		}
		if a.PDFA != nil {
			claim = a.PDFA.String()
		}
		about, notes = "PDF "+version+" · "+claim, a.Warnings
		if len(a.Blocking) > 0 {
			notes, tone = a.Blocking, view.Problem
		}
	}
	main := []view.Block{view.Text{ID: "file", Text: name, Style: view.Strong}, view.Text{ID: "path", Text: path, Quiet: true}, view.Text{ID: "about", Text: about}}
	for _, n := range notes { // PU-2
		main = append(main, view.Text{Text: n, Tone: tone})
	}
	run := view.Button{ID: "run", Text: "&Convert…", Tip: "Ctrl+S", Primary: true, Do: p.convert, Disabled: p.analysis == nil || len(p.analysis.Blocking) > 0}
	info := "Colours become RGB; scripts, attachments and non-printing annotations are removed."
	s.Blocks = append(s.Blocks, view.Beside{Main: main, Side: []view.Block{view.Buttons{Rows: [][]view.Button{{open}}}}},
		view.Row{ID: "bar", Items: []view.Item{view.Label{ID: "info", Text: info, Tip: info, Quiet: true, Fill: true}, run}})
	key(s, "Ctrl+O", open)
	key(s, "Ctrl+S", run)
}

func (p *archive) convert() {
	f := p.file
	var r core.Archived
	p.save("Save PDF/A", core.Suggest(f.Path, "pdfa"), "The PDF couldn't be converted.", job{text: "Converting…"}, // PU-3, PU-4
		func(ctx context.Context, out string, _ func(core.Progress)) (err error) {
			r, err = p.a.core.Archive(ctx, f, out)
			return err
		},
		func(out string, took time.Duration) { // PU-5, CK-2
			checks := "basic checks passed"
			if len(r.Failed) > 0 {
				checks = "check failed: " + join(", ", r.Failed...)
			}
			p.ok(join(" · ", size(r.Before)+" → "+size(r.After), plural(r.Pages, "page"), duration(took), "PDF/A-2b", checks), "", out, true)
		})
}
