package app

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/gui/view"
)

// dialog shows a file dialog; done is called unless it was closed or failed. One at a time (DLG-1).
func (a *App) dialog(c *common, show func(d dialog.Dialogs) (chosen bool, err error), done func()) {
	if a.modal || a.job != nil {
		return
	}
	a.modal = true
	chosen := false
	a.beside(func() (err error) {
		chosen, err = show(a.env.Dialogs)
		return err
	}, func(err error) {
		a.modal = false
		switch {
		case err != nil:
			c.fail("The file dialog couldn't be shown.", err)
		case chosen && a.ctx.Err() == nil:
			done()
		}
	})
}

// openFiles shows a dialog that returns paths.
func (a *App) openFiles(c *common, show func(d dialog.Dialogs) ([]string, error), done func(paths []string)) {
	var paths []string
	a.dialog(c, func(d dialog.Dialogs) (_ bool, err error) {
		paths, err = show(d)
		return len(paths) > 0, err
	}, func() { done(paths) })
}

// choosePath shows a dialog that returns one path.
func (a *App) choosePath(c *common, show func(d dialog.Dialogs) (string, error), done func(path string)) {
	a.openFiles(c, func(d dialog.Dialogs) ([]string, error) {
		p, err := show(d)
		if p == "" {
			return nil, err
		}
		return []string{p}, err
	}, func(p []string) { done(p[0]) })
}

// drop takes files dropped on the window (DND-1).
func (a *App) drop(paths []string) {
	c := a.page().shared()
	if len(paths) == 0 {
		return
	}
	if a.job != nil || a.modal {
		return
	}
	id := a.cur
	var files []found
	a.beside(func() error { files = lookAt(paths); return nil }, func(error) {
		switch {
		case a.job != nil || a.modal || a.cur != id:
		case c.tool == nil:
			a.askTool(files)
		default:
			a.give(c, files)
		}
	})
}

// give hands files to a page, or says why it doesn't take them.
func (a *App) give(c *common, files []found) {
	t := c.tool
	ok := slices.DeleteFunc(slices.Clone(files), func(f found) bool { return f.dir && !t.folders || !f.dir && !t.takes.has(f.path) })
	if len(ok) == 0 {
		text := map[kind]string{pdfs: "Only PDF files can be dropped here.", pictures: "Only pictures can be dropped here.",
			music: "Only MP3 and FLAC files, or folders with them, can be dropped here.", export: "Drop one file only."}[t.takes]
		if files[0].dir && !t.folders {
			text = "Folders can't be dropped here."
		}
		c.error(text, "")
		return
	}
	c.clear()
	a.pages[t.id].take(ok)
}

// askTool asks what to do with files that were dropped on the dashboard (DB-4).
func (a *App) askTool(files []found) {
	c := a.page().shared()
	var fit []*tool
	var names, notes []string
	for _, t := range a.tools {
		if t.takesAll(files, false) {
			name := t.name
			if t.category == "images" {
				name += " pictures"
			}
			fit, names, notes = append(fit, t), append(names, name), append(notes, t.desc)
		}
	}
	if len(fit) == 0 {
		c.error("No tool takes these files together.", "")
		return
	}
	what := filepath.Base(files[0].path)
	if len(files) > 1 {
		what = "these " + count(len(files)) + " files"
	}
	c.clear()
	a.front.Ask(view.Question{Title: "What do you want to do with " + what + "?", Buttons: names, Notes: notes, Cancel: "Cancel"}, func(i int) {
		if i >= 0 && a.job == nil {
			a.open(fit[i].id)
			a.give(a.page().shared(), files)
		}
	})
}

// useIn opens another tool with an output (UI-5a).
func (a *App) useIn(c *common, path string) {
	files := []found{{path: path}}
	var fit []*tool
	var names []string
	for _, t := range a.tools {
		if t != c.tool && t.takes != anything && t.takesAll(files, true) {
			fit, names = append(fit, t), append(names, t.name)
		}
	}
	a.front.Menu("use-in", names, func(i int) {
		a.beside(func() error { _, err := os.Stat(path); return err }, func(err error) {
			switch {
			case a.job != nil || a.modal:
			case err != nil:
				c.error("The file isn't there any more.", path)
			default:
				a.open(fit[i].id)
				a.give(a.page().shared(), files)
			}
		})
	})
}

// renamed tells the pages the new names of files (RN-9).
func (a *App) renamed(moves core.Moves) {
	if len(moves) == 0 {
		return
	}
	a.core.Renamed(moves)
	for _, p := range a.pages {
		if m, ok := p.(mover); ok {
			m.moved(moves)
		}
	}
}

// changed tells the other pages that files were changed.
func (a *App) changed(by *common, paths map[string]bool) {
	for _, p := range a.pages {
		if t, ok := p.(toucher); ok && p.shared() != by {
			t.touched(paths)
		}
	}
}
