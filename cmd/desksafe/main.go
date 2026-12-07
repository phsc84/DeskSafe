// Command desksafe serves the DeskSafe web interface on 127.0.0.1 and
// opens it in an Edge app window (docs/SPEC-webui.md).
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/launch"
	"github.com/phsc84/desksafe/internal/server"
	"github.com/phsc84/desksafe/internal/settings"
	"github.com/phsc84/desksafe/web"
)

var version = "dev" // set via -ldflags "-X main.version=..."

func main() {
	noBrowser := flag.Bool("no-browser", false, "print the URL instead of opening a browser (development)")
	flag.Parse()

	s, err := server.New(server.Options{Dialogs: dialog.New(), Assets: web.Assets, Version: version})
	if err != nil {
		dialog.ShowError("DeskSafe", err.Error())
		os.Exit(1)
	}
	dataDir, pathErr := settings.Dir()
	settingsPath := filepath.Join(dataDir, "settings.json")
	var st settings.Settings
	if pathErr == nil {
		st = settings.Load(settingsPath)
	}
	if *noBrowser {
		fmt.Println(s.URL())
	} else if err := launch.Open(s.URL(), st.Window, dataDir); err != nil {
		dialog.ShowError("DeskSafe", "The browser couldn't be opened: "+err.Error())
		s.Stop()
	}
	if err := s.Serve(); err != nil {
		dialog.ShowError("DeskSafe", err.Error())
		os.Exit(1)
	}
	// Remember the window for the next start (AR-7). Not in development
	// mode: there the page runs in whatever browser the URL was opened in.
	if w, ok := s.Window(); ok && !*noBrowser && pathErr == nil {
		if st.Window != nil {
			w = st.Window.Merge(w)
		}
		st.Window = &w
		settings.Save(settingsPath, st) //nolint:errcheck // a convenience; nothing to tell the user after the window closed
	}
}
