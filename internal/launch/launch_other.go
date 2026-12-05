//go:build !windows

package launch

import (
	"os/exec"
	"runtime"
)

// Open shows url in the default browser.
func Open(url string) error {
	cmd := "xdg-open"
	if runtime.GOOS == "darwin" {
		cmd = "open"
	}
	return exec.Command(cmd, url).Start()
}
