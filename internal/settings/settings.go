// Package settings keeps what DeskSafe remembers between runs (SPEC-webui
// AR-7) in %LOCALAPPDATA%\DeskSafe\settings.json. Local, not roaming: a
// window position only makes sense on the PC's own monitors.
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/phsc84/desksafe/internal/fsutil"
)

// Settings is the content of settings.json.
type Settings struct {
	Window *Window `json:"window,omitempty"`
	// AudioTags are the Tag options of the audio tools (SPEC-audio AU-8).
	AudioTags *AudioTags `json:"audioTags,omitempty"`
	// Tools are the options of the other tools as last used (SPEC-webui AR-9),
	// checked by the server.
	Tools map[string]map[string]string `json:"tools,omitempty"`
}

// AudioTags mirrors audio.TagOptions; settings stays free of the tools.
type AudioTags struct {
	ID3v2Version int  `json:"id3v2Version"`
	APE          bool `json:"ape"`
	ID3v1        bool `json:"id3v1"`
	Padding      int  `json:"padding"`
}

// Window is the app window's last normal (not maximized) bounds in DIPs,
// screen coordinates as the browser reports them (screenX, outerWidth, …),
// and whether it was maximized.
type Window struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximized bool `json:"maximized"`
}

// Limits for a plausible window.
const (
	MinWidth, MinHeight = 320, 240
	maxSize             = 16384
	maxCoord            = 100000
)

// Valid reports whether w has a plausible size and position. Whether the
// position is on a monitor that exists now is decided at launch.
func (w Window) Valid() bool {
	in := func(v, lo, hi int) bool { return v >= lo && v <= hi }
	return in(w.Width, MinWidth, maxSize) && in(w.Height, MinHeight, maxSize) &&
		in(w.X, -maxCoord, maxCoord) && in(w.Y, -maxCoord, maxCoord)
}

// Merge returns the window to save when the page reported w and old was
// saved before. Bounds within 2 DIPs of old keep old's: the browser rounds
// sizes at fractional scaling, which would otherwise grow the window by a
// pixel on every start.
func (old Window) Merge(w Window) Window {
	near := func(a, b int) bool { return a-b <= 2 && b-a <= 2 }
	if near(w.X, old.X) && near(w.Y, old.Y) && near(w.Width, old.Width) && near(w.Height, old.Height) {
		old.Maximized = w.Maximized
		return old
	}
	return w
}

// Dir returns DeskSafe's folder for local data: settings.json and the
// browser profile of the app window (Chrome, AR-2).
func Dir() (string, error) {
	dir := os.Getenv("LOCALAPPDATA")
	if dir == "" {
		d, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		dir = d
	}
	return filepath.Join(dir, "DeskSafe"), nil
}

// Load reads the settings. A missing or unreadable file, or invalid values,
// give the defaults: settings are a convenience, never a reason not to start.
func Load(path string) Settings {
	var s Settings
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &s) != nil {
		return Settings{}
	}
	if s.Window != nil && !s.Window.Valid() {
		s.Window = nil
	}
	return s
}

var updateMu sync.Mutex

// Update changes the settings on disk: it reads them, lets change edit them
// and saves them if change returns true. Several instances may run (AR-4),
// each of which would otherwise write back what it read at its own start,
// undoing the others' changes.
func Update(path string, change func(*Settings) bool) error {
	updateMu.Lock()
	defer updateMu.Unlock()
	s := Load(path)
	if !change(&s) {
		return nil
	}
	return Save(path, s)
}

// Save writes the settings atomically, creating the folder if needed.
func Save(path string, s Settings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return fsutil.WriteAtomic(path, func(tmp string) error {
		return os.WriteFile(tmp, append(data, '\n'), 0o644)
	})
}
