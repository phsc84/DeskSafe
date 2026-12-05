// Command desksafe serves the DeskSafe web interface on 127.0.0.1 and
// opens it in an Edge app window (docs/SPEC-webui.md).
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/phsc84/desksafe/internal/dialog"
	"github.com/phsc84/desksafe/internal/launch"
	"github.com/phsc84/desksafe/internal/server"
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
	if *noBrowser {
		fmt.Println(s.URL())
	} else if err := launch.Open(s.URL()); err != nil {
		dialog.ShowError("DeskSafe", "The browser couldn't be opened: "+err.Error())
		s.Stop()
	}
	if err := s.Serve(); err != nil {
		dialog.ShowError("DeskSafe", err.Error())
		os.Exit(1)
	}
}
