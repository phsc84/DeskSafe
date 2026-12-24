// Command desksafe shows the DeskSafe window (docs/SPEC-gui.md).
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"

	"github.com/phsc84/desksafe/internal/app"
	"github.com/phsc84/desksafe/internal/clipboard"
	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/ghostscript"
	"github.com/phsc84/desksafe/internal/guard"
	"github.com/phsc84/desksafe/internal/gui"
	"github.com/phsc84/desksafe/internal/gui/view"
	"github.com/phsc84/desksafe/internal/settings"
)

var version = "dev" // set via -ldflags "-X main.version=..."

func main() {
	experimental := flag.Bool("experimental", os.Getenv("DESKSAFE_EXPERIMENTAL") == "1",
		"show tools that aren't released yet: Archive (PDF/A), images, audio, Proton Pass export (also DESKSAFE_EXPERIMENTAL=1)")
	experimentalDelete := flag.Bool("experimental-delete", os.Getenv("DESKSAFE_EXPERIMENTAL_DELETE") == "1",
		"as -experimental, and offer Delete originals in folder runs (also DESKSAFE_EXPERIMENTAL_DELETE=1)")
	flag.Parse()
	if err := run(*experimental || *experimentalDelete, *experimentalDelete); err != nil {
		show(err)
		os.Exit(1)
	}
}

// show shows an error on another thread than the one the window was on: after a panic, no message may reach
// what is left of it.
func show(err error) {
	runtime.LockOSThread()
	done := make(chan struct{})
	go func() {
		dialog.ShowError("DeskSafe", err.Error())
		close(done)
	}()
	<-done
}

func run(experimental, del bool) error {
	var window atomic.Uintptr // the owner of the dialogs
	env := app.Env{Version: version, Experimental: experimental, Delete: del,
		Dialogs: dialog.New(window.Load), Clipboard: clipboard.NewGuard(clipboard.New())}
	opt := gui.Options{Handle: window.Store}
	if dir, err := settings.Dir(); err == nil {
		remember(filepath.Join(dir, "settings.json"), &env, &opt)
	}
	if experimental {
		go ghostscript.Prepare() //nolint:errcheck // compile Ghostscript now, not at the first conversion; errors show there
	}
	a, err := app.New(env)
	if err != nil {
		return fmt.Errorf("DeskSafe couldn't be started: %w", err)
	}
	opt.Source = func(f view.Front) view.Source { return a.Connect(f) }
	defer a.Closed() // also when there was no window, or a page panicked
	err = guard.Call(func() error { return gui.Run(opt) })
	if at := place(guard.Stack(err)); at != "" {
		err = fmt.Errorf("DeskSafe has to close, sorry.\n\n%w\n%s", err, at)
	}
	return err
}

// place is the line of DeskSafe where a panic happened, for a report.
func place(stack []byte) string {
	for line := range strings.Lines(string(stack)) {
		if _, at, ok := strings.Cut(line, "desksafe/internal/"); ok && strings.Contains(at, ".go:") && !strings.HasPrefix(at, "guard/") {
			at, _, _ = strings.Cut(at, " +0x")
			return strings.TrimSpace(at)
		}
	}
	return ""
}

// remember reads the settings and saves what changes (AR-7 to AR-9). They are a convenience: that they
// can't be saved is no reason to disturb anyone.
func remember(path string, env *app.Env, opt *gui.Options) {
	st := settings.Load(path)
	env.SettingsPath, env.Options, env.AudioTags = path, st.Tools, st.AudioTags
	save := func(change func(*settings.Settings)) {
		settings.Update(path, func(st *settings.Settings) bool { change(st); return true }) //nolint:errcheck
	}
	env.SaveOptions = func(tool string, o map[string]string) {
		save(func(st *settings.Settings) {
			if st.Tools == nil {
				st.Tools = map[string]map[string]string{}
			}
			st.Tools[tool] = o
		})
	}
	env.SaveAudioTags = func(t settings.AudioTags) { save(func(st *settings.Settings) { st.AudioTags = &t }) }
	if w := st.Window; w != nil {
		p := gui.Place(*w)
		opt.Place = &p
	}
	opt.SavePlace = func(p gui.Place) {
		w := settings.Window(p)
		save(func(st *settings.Settings) { st.Window = &w })
	}
}
