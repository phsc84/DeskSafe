//go:build windows

package launch

import (
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/phsc84/desksafe/internal/settings"
)

// Chrome only (AR-2, decision 3): its exe and the name of the window's profile
// folder. TidySafe's PC app has a copy of this file (SPEC-webui decision 13):
// make a change there too.
const chromeExe, chromeProfile = "chrome.exe", "Chrome"

// launcher is what Open needs from Windows; tests replace it.
type launcher struct {
	find  func(exe string) string // App Paths lookup, "" if not installed
	start func(path string, args []string) error
	// shown runs after the start: it brands the window when it appears (brand_windows.go).
	shown func()
}

var system = launcher{find: appPath, start: startReaped,
	shown: func() {
		brandWhenShown(visibleWindows,
			func(h windows.HWND) bool { return windowAppID(h) == appID },
			func(h windows.HWND) { ours.Store(uintptr(h)); brandWindow(h) },
			time.Minute, 250*time.Millisecond)
	}}

// Open shows url in an app window of Chrome (AR-2), at the saved window's
// place when there is one (AR-7). Without Chrome it returns ErrNoChrome and
// starts nothing.
//
// The window gets its own browser profile in dataDir\Chrome. Without one, a
// running browser takes the window over and ignores the size and position
// arguments; it also keeps the user's extensions out of the page, and
// --disable-extensions those installed into this profile later (SPEC-passwords
// PSEC-5).
func Open(url string, w *settings.Window, dataDir string) error {
	go os.RemoveAll(filepath.Join(dataDir, "Edge")) //nolint:errcheck // the profile from before decision 3
	return system.open(url, dataDir, windowArgs(w, workAreas()))
}

func (l launcher) open(url, dataDir string, window []string) error {
	p := l.find(chromeExe)
	if p == "" {
		return ErrNoChrome
	}
	args := []string{"--app=" + url, "--user-data-dir=" + filepath.Join(dataDir, chromeProfile), "--no-first-run", "--no-default-browser-check", "--disable-extensions"}
	if err := l.start(p, append(args, window...)); err != nil {
		return err
	}
	if l.shown != nil {
		go l.shown()
	}
	return nil
}

func startReaped(path string, args []string) error {
	cmd := exec.Command(path, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() //nolint:errcheck // reap; the browser may hand off to a running instance and exit
	return nil
}

// appPath finds exe through App Paths (machine-wide first, then per user).
func appPath(exe string) string {
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		k, err := registry.OpenKey(root, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`+exe, registry.QUERY_VALUE)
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

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	shcore                  = windows.NewLazySystemDLL("shcore.dll")
	procEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW     = user32.NewProc("GetMonitorInfoW")
	procGetDpiForMonitor    = shcore.NewProc("GetDpiForMonitor")
)

type monitorInfo struct {
	size          uint32
	monitor, work windows.Rect
	flags         uint32
}

// workAreas returns the work area (screen without taskbar) of each monitor,
// converted from physical pixels (the exe is per-monitor DPI aware) to DIPs
// by the monitor's scale. That matches the coordinates the browser reports
// closely enough to tell whether a saved position is still on a monitor.
func workAreas() []image.Rectangle {
	var areas []image.Rectangle
	cb := windows.NewCallback(func(h windows.Handle, _ windows.Handle, _ *windows.Rect, _ uintptr) uintptr {
		mi := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
		if ok, _, _ := procGetMonitorInfoW.Call(uintptr(h), uintptr(unsafe.Pointer(&mi))); ok == 0 {
			return 1
		}
		dpiX, dpiY := uint32(96), uint32(96)
		if procGetDpiForMonitor.Find() == nil {
			const mdtEffectiveDPI = 0
			procGetDpiForMonitor.Call(uintptr(h), mdtEffectiveDPI, uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY)))
		}
		if dpiX == 0 {
			dpiX = 96
		}
		dip := func(v int32) int { return int(v) * 96 / int(dpiX) }
		areas = append(areas, image.Rect(dip(mi.work.Left), dip(mi.work.Top), dip(mi.work.Right), dip(mi.work.Bottom)))
		return 1 // continue
	})
	procEnumDisplayMonitors.Call(0, 0, cb, 0)
	return areas
}
