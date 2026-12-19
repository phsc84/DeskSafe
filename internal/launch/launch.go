// Package launch opens the web interface in a browser (SPEC-webui AR-2).
package launch

import (
	"errors"
	"fmt"
	"image"

	"github.com/phsc84/desksafe/internal/settings"
)

// ErrNoChrome: Google Chrome is not installed; the window opens in Chrome only
// (AR-2, decision 3).
var ErrNoChrome = errors.New("chrome.exe not found in App Paths")

// NoChromeText is the start error without Chrome (AR-2, AR-6).
const NoChromeText = "DeskSafe needs Google Chrome: install it from google.com/chrome"

// Default window size of the app window in DIPs.
const width, height = 1000, 720

// windowArgs returns the browser's window arguments for the saved window w (nil:
// none saved) given the monitors' work areas in DIPs (AR-7). The saved size
// is used when valid; the saved position only when the top of the window
// (where the title bar is) lies on one of the monitors, so a window from a
// monitor that is gone doesn't open off-screen. Without a usable position
// the browser places the window itself.
//
// A maximized window gets --start-maximized alone: Chrome ignores it next to a
// size or position (tested at version 158, 2026-12).
// Un-maximizing then gives the browser's default bounds, and the browser
// picks the monitor.
func windowArgs(w *settings.Window, areas []image.Rectangle) []string {
	if w == nil || !w.Valid() {
		return []string{fmt.Sprintf("--window-size=%d,%d", width, height)}
	}
	if w.Maximized {
		return []string{"--start-maximized"}
	}
	args := []string{fmt.Sprintf("--window-size=%d,%d", w.Width, w.Height)}
	grip := image.Pt(w.X+min(w.Width/2, 200), w.Y+10) // a point on the title bar
	for _, a := range areas {
		if grip.In(a) {
			args = append(args, fmt.Sprintf("--window-position=%d,%d", w.X, w.Y))
			break
		}
	}
	return args
}
