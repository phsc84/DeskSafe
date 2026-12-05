//go:build windows

package launch

import (
	"fmt"
	"os/exec"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Open shows url in an Edge app window, or in the default browser when
// Edge isn't installed.
func Open(url string) error {
	if edge := edgePath(); edge != "" {
		cmd := exec.Command(edge, "--app="+url, fmt.Sprintf("--window-size=%d,%d", width, height))
		if err := cmd.Start(); err == nil {
			go cmd.Wait() //nolint:errcheck // reap; Edge may hand off to a running instance and exit
			return nil
		}
	}
	return windows.ShellExecute(0, windows.StringToUTF16Ptr("open"), windows.StringToUTF16Ptr(url), nil, nil, windows.SW_SHOWNORMAL)
}

// edgePath finds msedge.exe through App Paths.
func edgePath() string {
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		k, err := registry.OpenKey(root, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\msedge.exe`, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		p, _, err := k.GetStringValue("")
		k.Close()
		if err == nil && p != "" {
			return p
		}
	}
	return ""
}
