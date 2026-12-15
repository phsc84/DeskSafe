//go:build windows

package launch

import (
	"image"
	"os/exec"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/phsc84/desksafe/internal/settings"
)

// browsers in the order of AR-2, with the name of each one's profile folder.
// TidySafe's PC app has a copy of this file (SPEC-webui decision 13): make
// a change there too.
var browsers = []struct{ exe, profile string }{
	{"chrome.exe", "Chrome"},
	{"msedge.exe", "Edge"},
}

// Open shows url in an app window of Chrome, else Edge, else the default
// browser (AR-2), at the saved window's place when there is one (AR-7).
//
// The window gets its own browser profile in dataDir\Chrome or dataDir\Edge.
// Without one, a running browser takes the window over and ignores the size
// and position arguments; it also keeps the user's extensions out of the page.
func Open(url string, w *settings.Window, dataDir string) error {
	for _, b := range browsers {
		p := appPath(b.exe)
		if p == "" {
			continue
		}
		args := []string{"--app=" + url, "--user-data-dir=" + filepath.Join(dataDir, b.profile), "--no-first-run", "--no-default-browser-check"}
		args = append(args, windowArgs(w, workAreas())...)
		cmd := exec.Command(p, args...)
		if err := cmd.Start(); err == nil {
			go cmd.Wait() //nolint:errcheck // reap; the browser may hand off to a running instance and exit
			return nil
		}
	}
	return windows.ShellExecute(0, windows.StringToUTF16Ptr("open"), windows.StringToUTF16Ptr(url), nil, nil, windows.SW_SHOWNORMAL)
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
