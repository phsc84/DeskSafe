//go:build windows

package launch

import (
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// DeskSafe's window is found by its title and program and branded when it
// appears; other windows are ignored (AR-2, taskbar icon).
func TestBrandWhenShown(t *testing.T) {
	const chrome = `C:\Program Files\Google\Chrome\Application\chrome.exe`
	calls := 0
	var got windows.HWND
	list := func() []window {
		calls++
		ws := []window{{hwnd: 1, title: "DeskSafe", exe: `C:\Windows\notepad.exe`}, {hwnd: 2, title: "DeskSafe - Google Chrome", exe: chrome}}
		if calls >= 3 {
			ws = append(ws, window{hwnd: 6, title: "DeskSafe", exe: chrome}, window{hwnd: 7, title: "DeskSafe", exe: chrome})
		}
		return ws
	}
	branded := func(h windows.HWND) bool { return h == 6 } // another instance's
	brandWhenShown(list, branded, func(h windows.HWND) { got = h }, time.Second, time.Millisecond)
	if got != 7 {
		t.Errorf("branded %v, want 7", got)
	}
	got = 0
	brandWhenShown(func() []window { return nil }, branded, func(h windows.HWND) { got = h }, 5*time.Millisecond, time.Millisecond)
	if got != 0 {
		t.Error("branded without a window")
	}
}

// The window gets DeskSafe's app ID, read back from a test window.
func TestBrandWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	create := user32.NewProc("CreateWindowExW")
	destroy := user32.NewProc("DestroyWindow")
	cls, _ := windows.UTF16PtrFromString("STATIC")
	title, _ := windows.UTF16PtrFromString("DeskSafe test")
	h, _, _ := create.Call(0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title)), 0, 0, 0, 100, 100, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal("CreateWindowExW failed")
	}
	defer destroy.Call(h)
	if id := windowAppID(windows.HWND(h)); id != "" {
		t.Fatalf("new window has app ID %q", id)
	}
	brandWindow(windows.HWND(h))
	if id := windowAppID(windows.HWND(h)); id != appID {
		t.Errorf("app ID %q, want %q", id, appID)
	}
	// The dialogs' owner is this window as long as it exists (DLG-2).
	ours.Store(h)
	defer ours.Store(0)
	if w := Window(); w != h {
		t.Errorf("owner %x, want %x", w, h)
	}
	destroy.Call(h)
	if w := Window(); w == h {
		t.Error("the owner is a window that is gone")
	}
}
