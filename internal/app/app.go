// Package app is what DeskSafe's window shows and does (docs/SPEC-gui.md): the pages with their texts and
// state, the jobs, and the way between the pages. It returns plain values (internal/gui/view) and knows
// nothing of Windows, so all of it is tested without a window.
//
// Everything here runs on the window's thread. Work runs beside it, on files that nobody changes meanwhile,
// and hands its result back with Front.Post (AR-3).
package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/phsc84/desksafe/internal/clipboard"
	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/guard"
	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/settings"
)

// Env is what DeskSafe gets from Windows and its settings.
type Env struct {
	Version string

	Dialogs dialog.Dialogs
	// Clipboard clears copied secrets; nil where that isn't possible.
	Clipboard *clipboard.Guard

	SettingsPath  string                       // settings.json, "" if there is no place for it
	Options       map[string]map[string]string // the options last used, by tool (AR-9)
	SaveOptions   func(tool string, o map[string]string)
	AudioTags     *settings.AudioTags
	SaveAudioTags func(settings.AudioTags)

	TempRoot string // for the temporary folder, "" for the usual place
	Now      func() time.Time
}

// App is all of DeskSafe behind its window; it is the window's view.Source.
type App struct {
	env   Env
	core  *core.Core
	front view.Front

	tools []*tool
	pages map[string]page
	cur   string
	past  []string // the pages before (UI-3)

	job     *running
	modal   bool // a file dialog is open
	closing bool // the window closes when the job has ended
	gone    bool // Closed was called
	busy    atomic.Bool
	besides int             // answers of beside that are still to come
	ctx     context.Context // ends with the window
	end     context.CancelFunc
}

// page is a page of the window.
type page interface {
	// show fills in title, description, blocks, keys and the focus.
	show(s *view.Screen)
	shared() *common
	// take gets files that were dropped or come from another tool. All are of the tool's kind.
	take(files []found)
}

// What pages can do beyond that.
type (
	// opener is told when the page is shown and left.
	opener interface{ opened(shown bool) }
	// starter goes back to the first step of a page that has several (UI-2b).
	starter interface{ toStart() }
	// unsaver says what closing the window would lose, "" for nothing (UI-10b).
	unsaver interface{ unsaved() string }
	// mover learns that files have got other names (Rename).
	mover interface{ moved(core.Moves) }
	// toucher learns that files have changed (audio tools).
	toucher interface{ touched(paths map[string]bool) }
)

// New prepares DeskSafe; Connect starts it.
func New(env Env) (*App, error) {
	if env.Now == nil {
		env.Now = time.Now
	}
	a := &App{env: env, tools: allTools, cur: "home", pages: map[string]page{}}
	a.ctx, a.end = context.WithCancel(context.Background())
	var err error
	if a.core, err = core.New(env.TempRoot, a.busy.Load); err != nil {
		return nil, err
	}
	return a, nil
}

// Connect gives DeskSafe its window.
func (a *App) Connect(f view.Front) view.Source {
	a.front = f
	a.pages["home"] = &home{common: common{a: a}}
	for _, t := range a.tools {
		a.pages[t.id] = newPage(common{a: a, tool: t})
	}
	return a
}

func newPage(c common) page {
	switch c.tool.id {
	case "merge":
		return newMerge(c)
	case "pages":
		return newEditPages(c)
	case "compress":
		return newCompress(c)
	case "pdfa":
		return newArchive(c)
	case "convert", "resize", "imgcompress":
		return newPictures(c)
	case "rename":
		return newRename(c)
	case "passwords":
		return newPasswords(c)
	case core.ToolClean:
		return newTagClean(c)
	case core.ToolGain:
		return newReplayGain(c)
	case core.ToolTags:
		return newEditTags(c)
	}
	panic("no page for " + c.tool.id)
}

// Nav is the sidebar: Home, then the tools under their category (UI-2).
func (a *App) Nav() []view.NavItem {
	items := []view.NavItem{{ID: "home", Text: homeName, Tip: "Alt+0", Glyph: 0xE80F, Do: func() { a.open("home") }}}
	for _, c := range categories {
		head := false
		for _, t := range a.tools {
			if t.category != c.id {
				continue
			}
			if !head {
				items, head = append(items, view.NavItem{Text: c.name}), true
			}
			items = append(items, view.NavItem{ID: t.id, Text: t.name, Tip: join(" · ", t.desc, when(t.key != 0, "Alt+"+string(t.key))),
				Glyph: t.glyph, Do: func() { a.open(t.id) }})
		}
	}
	return items
}

// Foot is the settings file and the version (AR-8).
func (a *App) Foot() []view.Button {
	return []view.Button{
		{ID: "settings", Text: "Settings file", Link: true, Do: a.showSettings, Tip: "Shows settings.json in Explorer. It stores only the window's size and position, " +
			"the options last used in Merge, Compress and the picture tools, and the Tag options of the audio tools."},
		{ID: "version", Text: a.env.Version},
	}
}

func (a *App) showSettings() {
	p, c := a.env.SettingsPath, a.page().shared()
	if p == "" {
		c.fail("The settings file couldn't be shown.", nil)
		return
	}
	a.beside(func() error {
		if _, err := os.Stat(p); err != nil {
			if p = filepath.Dir(p); !isDir(p) {
				return errNothingSaved
			}
		}
		return a.env.Dialogs.Reveal(p)
	}, func(err error) {
		if err != nil {
			c.fail("The settings file couldn't be shown.", err)
		}
	})
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

func (a *App) page() page { return a.pages[a.cur] }

// Screen is what the window shows now.
func (a *App) Screen() view.Screen {
	p := a.page()
	c := p.shared()
	s := view.Screen{Key: a.cur, Nav: a.cur, Busy: a.job != nil, Keys: map[string]func(){}, Drop: a.drop}
	if t := c.tool; t != nil {
		s.Caption = t.name
		s.Crumbs = []view.Crumb{{Text: homeName, Do: func() { a.open("home") }}, {Text: t.categoryName(), Do: func() { a.open("home") }}}
	}
	p.show(&s)
	if c.foot != nil {
		f := *c.foot
		f.Buttons = slices.Clone(f.Buttons)
		if j := a.job; j != nil && j.owner == c && j.cancelable {
			f.Buttons = append(f.Buttons, view.Button{ID: "cancel", Text: "Cancel", Do: a.cancel, Disabled: j.stopping})
		}
		s.Foot = &f
	}
	a.keys(&s)
	return s
}

// keys adds the shortcuts that work everywhere (UI-3). Those of the page rest while a job runs (API-1).
func (a *App) keys(s *view.Screen) {
	for k, f := range s.Keys {
		s.Keys[k] = func() {
			if a.job == nil && !a.modal {
				f()
			}
		}
	}
	if a.job != nil {
		s.Keys["Esc"] = a.cancel
	}
	s.Keys["Alt+0"] = func() { a.open("home") }
	for _, t := range a.tools {
		if t.key != 0 {
			s.Keys["Alt+"+string(t.key)] = func() { a.open(t.id) }
		}
	}
	search := func() {
		a.open("home")
		a.front.Focus("search")
	}
	s.Keys["Ctrl+K"] = search
	if s.Keys["/"] == nil {
		s.Keys["/"] = search
	}
	s.Keys["Back"] = a.back
	if s.Keys["Alt+Left"] == nil {
		s.Keys["Alt+Left"] = a.back
	}
}

// open shows a page (UI-2), or the first step of the one that is shown (UI-2b).
func (a *App) open(id string) {
	if a.pages[id] == nil || id == a.cur {
		if p, ok := a.page().(starter); ok && id == a.cur && a.job == nil && !a.modal {
			p.toStart()
		}
		a.front.Render()
		return
	}
	if a.past = append(a.past, a.cur); len(a.past) > 50 {
		a.past = a.past[1:]
	}
	a.switchTo(id)
}

func (a *App) back() {
	if n := len(a.past) - 1; n >= 0 {
		id := a.past[n]
		a.past = a.past[:n]
		a.switchTo(id)
	}
}

func (a *App) switchTo(id string) {
	if o, ok := a.page().(opener); ok {
		o.opened(false)
	}
	a.cur = id
	if o, ok := a.page().(opener); ok {
		o.opened(true)
	}
	a.front.Render()
}

// --- work ----------------------------------------------------------------------------------

// beside runs f beside the window's thread and then done on it. It is for small things that don't block
// other tools (API-5); f must not touch the state of a page.
func (a *App) beside(f func() error, done func(error)) {
	a.besides++
	go func() {
		err := guard.Call(f)
		a.front.Post(func() {
			done(err)
			a.besides--
			a.front.Render()
		})
	}()
}

// --- the end -----------------------------------------------------------------------------------

// Closing asks before work is lost (UI-10b, AR-5).
func (a *App) Closing() {
	if a.closing {
		return
	}
	var lines []string
	if a.job != nil && a.job.inPlace {
		lines = append(lines, "DeskSafe is still working on your files. It would finish the file it is at and stop.")
	}
	for _, t := range a.tools {
		if u, ok := a.pages[t.id].(unsaver); ok {
			if text := u.unsaved(); text != "" {
				lines = append(lines, text)
			}
		}
	}
	if len(lines) == 0 {
		a.leave()
		return
	}
	a.front.Ask(view.Question{Title: "Close DeskSafe?", Text: strings.Join(lines, "\n\n"), Buttons: []string{"Close DeskSafe", "Keep it open"}, Default: 1, Warning: true}, func(i int) {
		if i == 0 {
			a.leave()
		}
	})
}

// leave closes the window, once a job has stopped.
func (a *App) leave() {
	a.closing = true
	if a.job != nil {
		a.cancel()
		return
	}
	a.front.Close()
}

// Closed is called when the window is gone. At the end of the Windows session there is no time for
// questions: the job gets a moment to stop. Calling it again does nothing.
func (a *App) Closed() {
	if a.gone {
		return
	}
	a.gone = true
	if j := a.job; j != nil {
		j.cancel()
		select {
		case <-j.ended:
		case <-time.After(4 * time.Second):
		}
	}
	a.end()
	if p, ok := a.pages["passwords"].(*passwords); ok {
		p.forget()
	}
	a.core.Close()
}

// Used and Hidden are for locking the Proton Pass export (SPEC-passwords PUI-6).
func (a *App) Used() {
	if p, ok := a.pages["passwords"].(*passwords); ok {
		p.used = a.env.Now()
	}
}

// Hidden tells the pages that the window is hidden or shown again; see Used.
func (a *App) Hidden(hidden bool) {
	if p, ok := a.pages["passwords"].(*passwords); ok {
		p.hide(hidden)
	}
}
