//go:build !windows

package launch

import (
	"os/exec"
	"runtime"

	"github.com/phsc84/desksafe/internal/settings"
)

// Open shows url in the default browser. The saved window and the data
// folder are ignored: a browser tab has no window of its own to place.
func Open(url string, _ *settings.Window, _ string) error {
	cmd := "xdg-open"
	if runtime.GOOS == "darwin" {
		cmd = "open"
	}
	return exec.Command(cmd, url).Start()
}

// ForcedExtensions reports false: only Windows has the policies.
func ForcedExtensions() bool { return false }

// Window returns 0: only Windows needs an owner for its dialogs.
func Window() uintptr { return 0 }
