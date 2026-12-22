// Command desksafe serves the DeskSafe web interface on 127.0.0.1 and
// opens it in a Chrome app window (docs/SPEC-webui.md).
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/phsc84/desksafe/internal/clipboard"
	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/ghostscript"
	"github.com/phsc84/desksafe/internal/launch"
	"github.com/phsc84/desksafe/internal/server"
	"github.com/phsc84/desksafe/internal/settings"
	"github.com/phsc84/desksafe/web"
)

var version = "dev" // set via -ldflags "-X main.version=..."

func main() {
	noBrowser := flag.Bool("no-browser", false, "print the URL instead of opening a browser (development)")
	experimental := flag.Bool("experimental", os.Getenv("DESKSAFE_EXPERIMENTAL") == "1",
		"show tools that aren't released yet: Archive (PDF/A), images, audio, Proton Pass export (also DESKSAFE_EXPERIMENTAL=1)")
	experimentalDelete := flag.Bool("experimental-delete", os.Getenv("DESKSAFE_EXPERIMENTAL_DELETE") == "1",
		"as -experimental, and offer Delete originals in folder runs (also DESKSAFE_EXPERIMENTAL_DELETE=1)")
	flag.Parse()
	if *experimentalDelete {
		*experimental = true
	}

	dataDir, pathErr := settings.Dir()
	settingsPath := filepath.Join(dataDir, "settings.json")
	var st settings.Settings
	if pathErr == nil {
		st = settings.Load(settingsPath)
	}
	opts := server.Options{Dialogs: dialog.New(launch.Window), Assets: web.Assets, Version: version, Experimental: *experimental, ExperimentalDelete: *experimentalDelete}
	opts.Clipboard = clipboard.New()
	opts.PasswordsEnv = func() server.PasswordsEnv {
		return server.PasswordsEnv{AppWindow: !*noBrowser, ForcedExtensions: launch.ForcedExtensions(), ClipboardHistory: clipboard.History()}
	}
	if *experimental {
		go ghostscript.Prepare() //nolint:errcheck // compile Ghostscript now, not at the first conversion; errors show there
	}
	if pathErr == nil {
		opts.SettingsPath = settingsPath // AR-8
		opts.AudioTags = st.AudioTags
		opts.ToolOptions = st.Tools
		opts.SaveToolOptions = func(tool string, o map[string]string) { // AR-9
			settings.Update(settingsPath, func(st *settings.Settings) bool { //nolint:errcheck // a convenience, as the window place
				if st.Tools == nil {
					st.Tools = map[string]map[string]string{}
				}
				st.Tools[tool] = o
				return true
			})
		}
		opts.SaveAudioTags = func(t settings.AudioTags) { // SPEC-audio AU-8
			settings.Update(settingsPath, func(st *settings.Settings) bool { //nolint:errcheck // a convenience, as the window place
				st.AudioTags = &t
				return true
			})
		}
	}
	// Remember the window for the next start (AR-7), saved on every change
	// rather than on exit: the exe lingers after the window closes (AR-5).
	// Not in development mode: there the page runs in whatever browser the
	// URL was opened in.
	if !*noBrowser && pathErr == nil {
		opts.OnWindow = func(w settings.Window) {
			settings.Update(settingsPath, func(st *settings.Settings) bool { //nolint:errcheck // a convenience; nothing useful to tell the user
				if st.Window != nil {
					w = st.Window.Merge(w)
					if w == *st.Window {
						return false
					}
				}
				st.Window = &w
				return true
			})
		}
	}
	s, err := server.New(opts)
	if err != nil {
		dialog.ShowError("DeskSafe", err.Error())
		os.Exit(1)
	}
	if *noBrowser {
		fmt.Println(s.URL())
	} else if err := launch.Open(s.URL(), st.Window, dataDir); errors.Is(err, launch.ErrNoChrome) {
		dialog.ShowError("DeskSafe", launch.NoChromeText)
		s.Stop()
	} else if err != nil {
		dialog.ShowError("DeskSafe", "The browser couldn't be opened: "+err.Error())
		s.Stop()
	}
	if err := s.Serve(); err != nil {
		dialog.ShowError("DeskSafe", err.Error())
		os.Exit(1)
	}
}
