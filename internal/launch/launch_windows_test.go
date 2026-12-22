//go:build windows

package launch

import (
	"errors"
	"slices"
	"testing"
)

// Chrome only (AR-2, decision 3): found, it is started with its own profile;
// missing, nothing is started and Open returns ErrNoChrome.
func TestLauncherChromeOnly(t *testing.T) {
	const chrome = `C:\Program Files\Google\Chrome\Application\chrome.exe`
	var started []string
	l := launcher{
		find:  func(exe string) string { return map[string]string{chromeExe: chrome}[exe] },
		start: func(p string, a []string) error { started = append([]string{p}, a...); return nil },
	}
	if err := l.open("http://127.0.0.1:1234/", `C:\data`, []string{"--window-size=1000,720"}); err != nil {
		t.Fatal(err)
	}
	want := []string{chrome, "--app=http://127.0.0.1:1234/", `--user-data-dir=C:\data\Chrome`, "--no-first-run", "--no-default-browser-check", "--disable-extensions", "--window-size=1000,720"}
	if !slices.Equal(started, want) {
		t.Errorf("started %q\nwant    %q", started, want)
	}
	started = nil
	l.find = func(string) string { return "" } // Edge alone does not count
	if err := l.open("http://127.0.0.1:1234/", `C:\data`, nil); !errors.Is(err, ErrNoChrome) || started != nil {
		t.Errorf("no Chrome: %v, started %q", err, started)
	}
}
