package app

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/folderrun"
	"github.com/phsc84/desksafe/internal/gui/view"
)

// The steps of a folder run, all on the page.
const (
	choosing = iota
	confirming
	confirmingPermanent
	converting
	finished
	comparing          // originals with their PDF/A (section 6a)
	comparingPermanent // the question before deleting for good there
)

// folderWork is what a page does with a folder, and what it calls that.
type folderWork struct {
	do, done, button, running string
	deletes                   bool // offers to delete originals (FS-3)
	heic                      bool // offers HEIC only (FC-1)
	archives                  bool // PDF/A
}

var (
	convertWork     = folderWork{do: "convert", done: "converted", button: "Con&vert", running: "Converting pictures", deletes: true, heic: true}
	archiveWork     = folderWork{do: "convert", done: "converted", button: "Con&vert", running: "Converting to PDF/A", deletes: true, archives: true}
	resizeWork      = folderWork{do: "resize", done: "resized", button: "Re&size", running: "Resizing pictures"}
	compressWork    = folderWork{do: "compress", done: "compressed", button: "Co&mpress", running: "Compressing pictures"}
	compressPDFWork = folderWork{do: "compress", done: "compressed", button: "Co&mpress", running: "Compressing PDFs"}
)

// What becomes of the originals of a folder run.
const (
	stay = "stay"
	move = "move"   // FM-1
	away = "delete" // FR-8
)

// folderMode works through a whole folder, on all pages that make one new file of each (SPEC-folders).
type folderMode struct {
	c     *common
	work  folderWork
	tool  func(*folderMode) (folderrun.Tool, error)
	ready func() bool // the options are valid

	on        bool
	root, out string
	inOut     bool   // the output goes to out
	subs      bool   // FR-2
	skip      bool   // FR-7
	also      bool   // FP-2
	all       bool   // FC-1
	originals string // stay, move or away (FR-8)
	moveTo    string // the folder chosen for moved originals, "" for the one beside root (FM-1)

	scan     *folderrun.Scan
	scanText string // instead of what a scan found
	stop     context.CancelFunc

	step       int
	understood bool // FR-12a
	progress   core.Progress
	began      time.Time
	did        string // originals, of the run
	rows       []folderrun.Row
	results    []result
	selected   []int // of results
	kept       keptOriginals
	err        error
	took       time.Duration
}

type result struct {
	group string
	row   folderrun.Row
}

func newFolderMode(c *common, work folderWork, tool func(*folderMode) (folderrun.Tool, error)) *folderMode {
	return &folderMode{c: c, work: work, tool: tool, ready: func() bool { return true }, originals: stay, subs: true, skip: true}
}

// originalsStay ends the description of a page as long as it is true.
func originalsStay(m *folderMode) string { return when(!m.on, " The originals stay as they are.") }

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
		m.on = on
		m.dontDelete()
		m.c.clear()
		m.rescan()
	}
}

// dontDelete: deleting originals has to be chosen for each run, everything else stays as it is (FR-8).
func (m *folderMode) dontDelete() {
	if m.originals == away {
		m.originals = stay
	}
}

// opened: the questions before deleting don't wait for the user either.
func (m *folderMode) opened(bool) {
	switch m.dontDelete(); m.step {
	case confirming, confirmingPermanent:
		m.step = choosing
	case comparingPermanent:
		m.step = comparing
	}
}

// toStart goes back to the options from any later step, except while a run goes on (UI-2b).
func (m *folderMode) toStart() {
	switch m.step {
	case confirming, confirmingPermanent:
		m.step = choosing
	case finished:
		m.shut()
	case comparing, comparingPermanent:
		m.step = choosing
		m.c.clear()
		m.rescan()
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
	if m.moveTo != "" {
		m.moveTo = moves.Of(m.moveTo)
	}
}

func (m *folderMode) options() folderrun.Options {
	o := folderrun.Options{Root: m.root, Subfolders: m.subs, SkipExisting: m.skip, MoveTo: m.moveTo}
	if m.inOut {
		o.OutDir = m.out
	}
	return o
}

// request is what a scan and a run have in common.
func (m *folderMode) request() (folderrun.Options, folderrun.Tool, error) {
	t, err := m.tool(m)
	return m.options(), t, err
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
	m.c.a.choosePath(m.c, func(d dialog.Dialogs) (string, error) { return d.OpenFolder("Choose the folder to " + m.work.do) }, func(p string) {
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

func (m *folderMode) chooseOriginals() { m.chooseFolderFor(func() { m.originals = move }) }

// chooseFolderFor asks for the folder of moved originals.
func (m *folderMode) chooseFolderFor(chosen func()) {
	m.c.a.choosePath(m.c, func(d dialog.Dialogs) (string, error) { return d.OpenFolder("Choose the folder for the originals") }, func(p string) {
		m.moveTo = p
		chosen()
	})
}

// scanLine is what a scan found (FR-4).
func scanLine(s *folderrun.Scan, do string) string {
	if s.TooMany {
		return folderrun.ErrTooMany.Error()
	}
	parts := []string{"Nothing to " + do}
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
		return "Choose a folder to see what would be " + m.work.done + "."
	case m.inOut && m.out == "":
		return "Choose an output folder."
	case m.cantMove() != nil:
		return core.Message(m.cantMove())
	case m.scan != nil:
		return scanLine(m.scan, m.work.do)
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
	case comparing:
		m.showKept(s)
	case comparingPermanent:
		m.showKeptPermanent(s)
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
	choose := view.Button{ID: "choose", Text: "Ch&oose…", Tip: "Ctrl+O", Do: m.choose}
	root := folderLabel("root", m.root)
	root.Strong, root.Quiet = m.root != "", m.root == ""
	row("folder", view.Label{Text: "Folder to " + m.work.do + ":"}, root, choose)
	if m.work.heic {
		v := "heic"
		if m.all {
			v = "all"
		}
		row("filter", view.Label{Text: "Pictures"}, view.Field{ID: "filter", Kind: view.Radio, Value: v, Set: func(v string) { m.all = v == "all"; m.rescan() },
			Options: []view.Option{{Value: "heic", Text: "H&EIC only"}, {Value: "all", Text: "&All supported pictures"}}})
	}
	row("subs", m.check("subs", "Include sub&folders", "", &m.subs, true))
	row("skip", m.check("skip", "Skip files that are alread&y "+m.work.done,
		"Skips a file when its output already exists, so a second run continues where the first one stopped.", &m.skip, true))
	if m.work.archives {
		row("also", m.check("also", "Al&so convert files already marked PDF/A", "", &m.also, true))
	}
	s.Blocks = append(s.Blocks, output(m.inOut, m.out, "In &this folder:", "&Choose…", func(in bool) { m.inOut = in; m.rescan() }, m.chooseOut))
	m.showOriginals(s)
	if m.work.archives {
		check, note := m.checkButton(), "From earlier runs: compare originals with their PDF/A, then replace those that are fine"
		check.Disabled = m.scan == nil || m.skip && m.scan.Skipped[folderrun.PDFA{}.Done()] == 0
		s.Blocks = append(s.Blocks, view.Text{ID: "slow", Text: slowNote, Quiet: true})
		row("kept", check, view.Label{ID: "kept-note", Text: note, Tip: note, Quiet: true, Fill: true})
	}
	run := view.Button{ID: "run", Text: m.work.button, Tip: "Ctrl+S", Primary: true, Disabled: !m.ready() || m.cantMove() != nil || m.scan == nil || m.scan.TooMany || m.scan.Files == 0, Do: func() { m.run(false) }}
	switch m.originals {
	case move:
		run.Text += " and move originals"
	case away: // FR-12
		run.Text += " and delete originals…"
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

// showOriginals is the choice of what becomes of the originals (FM-1, FR-8).
func (m *folderMode) showOriginals(s *view.Screen) {
	options := []view.Option{{Value: stay, Text: "Leave where they are"}}
	if m.work.deletes {
		options = append(options, view.Option{Value: away, Text: "Delete", Tip: "Each after its new file has been checked."})
	}
	options = append(options, view.Option{Value: move, Text: "Move to this folder:", // the last one, so that the folder follows it
		Tip: "Each after its new file has been checked. Once you are happy with the result, delete that folder."})
	to := m.moveTo
	if to == "" && m.root != "" {
		to = m.options().OriginalsDir()
	}
	s.Blocks = append(s.Blocks, view.Row{ID: "originals", Items: []view.Item{view.Label{Text: "O&riginals"},
		view.Field{ID: "originals", Kind: view.Radio, Value: m.originals, Options: options, Set: func(v string) { m.originals = v }},
		folderLabel("to", to),
		view.Button{ID: "choose-originals", Text: "C&hoose…", Tip: "Choose the folder for the originals", Do: m.chooseOriginals}}})
}

// cantMove is the reason why the originals can't be moved as chosen (FM-2).
func (m *folderMode) cantMove() error {
	if m.originals != move || m.root == "" {
		return nil
	}
	return folderrun.CanMove(m.options())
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
		return append(out, "Losing something means: metadata, transparency, further pictures or other data in the file, or a damaged picture.",
			"HDR and depth information from iPhone photos is not kept, and doesn't keep the original.")
	}
	return append(out, "Losing something means: attachments, form fields, digital signatures, notes or links that aren't printed, document properties such as a copyright, fonts that aren't embedded, or a damaged file that had to be repaired.",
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
		for _, t := range confirmText(!m.work.archives, m.scan) {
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
	m.askPermanent(s, m.scan, func() { m.step = confirming },
		view.Button{ID: "delete-now", Text: "&Delete permanently", Do: func() { m.run(true) }, Disabled: !m.understood},
		view.Button{ID: "keep", Text: "&Keep these originals", Primary: true, Do: func() { m.run(false) }})
	s.Focus = "keep"
}

// askPermanent is the question before originals are deleted for good (FR-12a).
func (m *folderMode) askPermanent(s *view.Screen, scan *folderrun.Scan, back func(), buttons ...view.Item) {
	s.Key += "-permanent"
	s.Title, s.Focus, s.Drop = "Delete permanently?", "back", nil
	s.Keys["Esc"] = back
	s.Blocks = []view.Block{view.Text{Text: permanentText(scan), Tone: view.Warning},
		view.Row{ID: "understood", Items: []view.Item{m.check("understood", "&I understand that these files can't be restored", "", &m.understood, false)}},
		view.Row{ID: "bar", Items: append([]view.Item{view.Button{ID: "back", Text: "&Back", Tip: "Esc", Do: back}, view.Space{}}, buttons...)}}
}
