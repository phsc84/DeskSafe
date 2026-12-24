package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/phsc84/desksafe/internal/core"
	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/guard"
	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/recycle"
)

const (
	cancelAfter = 500 * time.Millisecond // Cancel appears (UI-5b): most jobs are over before
	reportEvery = 60 * time.Millisecond
)

var errNothingSaved = errors.New("Nothing has been saved yet.") //nolint:staticcheck // shown as it is

// job is what a page has done beside the window (section 3).
type job struct {
	text    string // of the result line while it runs
	inPlace bool   // it changes the user's files, so closing the window asks first
	whole   bool   // it can't be cancelled
	run     func(ctx context.Context, report func(core.Progress)) error
	// progress is the result line for a report; nil for "k of n · name".
	progress func(core.Progress) string
	reported func(core.Progress) // more to do with a report, may be nil
	done     func(err error, took time.Duration)
}

type running struct {
	owner      *common
	inPlace    bool
	whole      bool
	cancel     context.CancelFunc
	cancelable bool
	stopping   bool
	ended      chan struct{} // closed when the work is over, before done is called
}

// start runs a job. It returns false when there is one already (API-1) or a file dialog is open.
func (c *common) start(j job) bool {
	a := c.a
	if a.job != nil || a.modal {
		return false
	}
	ctx, cancel := context.WithCancel(a.ctx)
	r := &running{owner: c, inPlace: j.inPlace, whole: j.whole, cancel: cancel, ended: make(chan struct{})}
	a.job = r
	a.busy.Store(true)
	foot := c.running(j.text)
	if j.progress == nil {
		j.progress = ofFiles
	}

	var mu sync.Mutex
	var last core.Progress
	waiting := false
	show := func() {
		mu.Lock()
		p := last
		waiting = false
		mu.Unlock()
		if a.job != r || c.foot != foot {
			return
		}
		if text := j.progress(p); text != "" {
			foot.Text = text
		}
		if foot.Progress = -1; p.Total > 0 {
			foot.Progress = float64(p.Done) / float64(p.Total)
		}
		if j.reported != nil {
			j.reported(p)
		}
		a.front.Render()
	}
	report := func(p core.Progress) {
		mu.Lock()
		defer mu.Unlock()
		if last = p; !waiting {
			waiting = true
			time.AfterFunc(reportEvery, func() { a.front.Post(show) })
		}
	}
	time.AfterFunc(cancelAfter, func() {
		a.front.Post(func() {
			if a.job == r && !r.whole {
				r.cancelable = true
				a.front.Render()
			}
		})
	})
	go func() {
		release := recycle.KeepAwake()
		began := time.Now()
		err := guard.Call(func() error { return j.run(ctx, report) })
		took := time.Since(began)
		release()
		cancel()
		close(r.ended)
		a.front.Post(func() {
			a.job = nil
			a.busy.Store(false)
			c.clear()
			j.done(err, took)
			if a.closing {
				a.front.Close()
			}
			a.front.Render()
		})
	}()
	a.front.Render()
	return true
}

func (a *App) cancel() {
	if j := a.job; j != nil && !j.stopping && !j.whole {
		j.stopping = true
		j.cancel()
		if f := j.owner.foot; f != nil {
			f.Text = "Cancelling…"
		}
		a.front.Render()
	}
}

// ofFiles is "3 of 12 · name.jpg".
func ofFiles(p core.Progress) string {
	if p.Total == 0 {
		return ""
	}
	return join(" · ", count(p.Done)+" of "+count(p.Total), when(p.Done < p.Total, p.Current))
}

func cancelled(err error) bool { return errors.Is(err, context.Canceled) }

// --- what pages have in common ---------------------------------------------------------------------

type common struct {
	a    *App
	tool *tool // nil on the dashboard
	foot *view.Foot
}

func (c *common) shared() *common { return c }

// running, ok, error and clear set the result line (UI-5).
func (c *common) running(text string) *view.Foot {
	c.foot = &view.Foot{Text: text, Running: true, Progress: -1}
	return c.foot
}

func (c *common) clear() { c.foot = nil }

func (c *common) error(text, tip string) {
	c.foot = &view.Foot{Tone: view.Problem, Text: text, Tip: tip}
}

// fail says what didn't work, and why.
func (c *common) fail(text string, err error) {
	message := ""
	if err != nil {
		message = core.Message(err)
	}
	c.error(join(" ", text, short(message)), message)
}

// ok says what was done. out, if any, is the file to show; if it is the only one, it can also be opened and
// used in another tool (UI-5a).
func (c *common) ok(text, tip, out string, only bool) {
	c.foot = &view.Foot{Tone: view.OK, Text: text, Tip: tip}
	if out == "" {
		return
	}
	a, d := c.a, c.a.env.Dialogs
	add := func(id, text string, do func()) {
		c.foot.Buttons = append(c.foot.Buttons, view.Button{ID: id, Text: text, Link: true, Do: do})
	}
	if ext := strings.ToLower(filepath.Ext(out)); only && (ext == ".pdf" || ext == ".jpg" || ext == ".png") {
		add("open-out", "Open", func() {
			a.beside(func() error { return d.OpenFile(out) }, func(err error) {
				if err != nil {
					c.fail("The file couldn't be opened.", err)
				}
			})
		})
		add("use-in", "Use in…", func() { a.useIn(c, out) })
	}
	add("reveal", "Show in Explorer", func() { c.reveal(out) })
}

func (c *common) reveal(path string) {
	c.a.beside(func() error { return c.a.env.Dialogs.Reveal(path) }, func(err error) {
		if err != nil {
			c.fail("The file couldn't be shown.", err)
		}
	})
}

// save asks for the name of a new file and runs a job that writes it.
func (c *common) save(title, suggested, failed string, j job, run func(ctx context.Context, out string, report func(core.Progress)) error, done func(out string, took time.Duration)) {
	c.a.choosePath(c, func(d dialog.Dialogs) (string, error) { return d.Save(title, suggested) }, func(out string) {
		j.run = func(ctx context.Context, report func(core.Progress)) error { return run(ctx, out, report) }
		j.done = func(err error, took time.Duration) {
			switch {
			case cancelled(err):
				c.error("Cancelled. Nothing was written.", "")
			case err != nil:
				c.fail(failed, err)
			default:
				done(out, took)
			}
		}
		c.start(j)
	})
}

// remembered returns the option last used if it is one of those allowed (AR-9), else fallback.
func (c *common) remembered(name, fallback string, allowed ...string) string {
	v := c.a.env.Options[c.tool.id][name]
	for _, x := range allowed {
		if v == x {
			return v
		}
	}
	return fallback
}

// remember saves the options of the tool.
func (c *common) remember(o map[string]string) {
	if save := c.a.env.SaveOptions; save != nil {
		save(c.tool.id, o)
	}
}

// key gives an action of a button a shortcut, too.
func key(s *view.Screen, name string, b view.Button) {
	if !b.Disabled {
		s.Keys[name] = b.Do
	}
}
