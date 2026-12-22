//go:build windows

package launch

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The taskbar icon (AR-2): Chrome builds an app window's icon from a small
// favicon and enlarges it, which looks blurry at 150 % (tested with an SVG, an
// ICO with 16–256 px and a 256 px PNG: all the same). DeskSafe therefore gives
// its window an app ID of its own with the relaunch command, name and icon
// (the exe's icon), through the window's property store: the taskbar then
// shows DeskSafe's icon. Same as TidySafe's PC app (TidySafe C90).

// appID is DeskSafe's app ID on the taskbar.
const appID = "DeskSafe"

// windowTitle is the title of DeskSafe's page (web/index.html).
const windowTitle = "DeskSafe"

var (
	shell32                         = windows.NewLazySystemDLL("shell32.dll")
	ole32                           = windows.NewLazySystemDLL("ole32.dll")
	procEnumWindows                 = user32.NewProc("EnumWindows")
	procIsWindowVisible             = user32.NewProc("IsWindowVisible")
	procIsWindow                    = user32.NewProc("IsWindow")
	procGetForegroundWindow         = user32.NewProc("GetForegroundWindow")
	procGetWindowTextW              = user32.NewProc("GetWindowTextW")
	procSHGetPropertyStoreForWindow = shell32.NewProc("SHGetPropertyStoreForWindow")
	procPropVariantClear            = ole32.NewProc("PropVariantClear")

	iidIPropertyStore  = windows.GUID{Data1: 0x886D8EEB, Data2: 0x8CF2, Data3: 0x4446, Data4: [8]byte{0x8D, 0x02, 0xCD, 0xBA, 0x1D, 0xBD, 0xCF, 0x99}}
	fmtidAppUserModel  = windows.GUID{Data1: 0x9F4C2855, Data2: 0x9F79, Data3: 0x4B39, Data4: [8]byte{0xA8, 0xD0, 0xE1, 0xD4, 0x2D, 0xE1, 0xD5, 0xF3}}
	pkeyAppUserModelID = propertyKey{fmtidAppUserModel, 5}
	pkeyRelaunchCmd    = propertyKey{fmtidAppUserModel, 2}
	pkeyRelaunchIcon   = propertyKey{fmtidAppUserModel, 3}
	pkeyRelaunchName   = propertyKey{fmtidAppUserModel, 4}
)

type propertyKey struct {
	FmtID windows.GUID
	PID   uint32
}

// propVariant is PROPVARIANT for VT_LPWSTR.
type propVariant struct {
	VT  uint16
	_   [3]uint16
	Val unsafe.Pointer
	_   uintptr
}

const vtLPWSTR = 31

// comCall calls method i of a COM object. uintptrescapes keeps what callers
// pass as uintptr(unsafe.Pointer(&x)) in place until it returns; without it,
// a growing stack may move x during the call.
//
//go:uintptrescapes
func comCall(obj unsafe.Pointer, i int, args ...uintptr) uintptr {
	vt := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vt, uintptr(i)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

// window is a visible top-level window: handle, title, program.
type window struct {
	hwnd  windows.HWND
	title string
	exe   string
}

// ours is the window that was branded (0: none yet).
var ours atomic.Uintptr

// Window returns DeskSafe's window as the owner of its dialogs (DLG-2): the
// one branded at the start, or else the one in front, if it is DeskSafe's.
// Never the window of another program: the dialog would block it. 0: none.
func Window() uintptr {
	if h := ours.Load(); h != 0 {
		if ok, _, _ := procIsWindow.Call(h); ok != 0 {
			return h
		}
	}
	if h, _, _ := procGetForegroundWindow.Call(); h != 0 && windowAppID(windows.HWND(h)) == appID {
		return h
	}
	return 0
}

// pickWindow finds the window of this instance: a visible chrome.exe window
// titled "DeskSafe" that isn't branded yet. One that is belongs to another
// instance.
func pickWindow(ws []window, branded func(windows.HWND) bool) (windows.HWND, bool) {
	for _, w := range ws {
		if w.title == windowTitle && strings.EqualFold(filepath.Base(w.exe), chromeExe) && !branded(w.hwnd) {
			return w.hwnd, true
		}
	}
	return 0, false
}

// brandWhenShown waits up to wait for the window Chrome is opening and brands it.
func brandWhenShown(list func() []window, branded func(windows.HWND) bool, brand func(windows.HWND), wait, every time.Duration) {
	for waited := time.Duration(0); waited < wait; waited += every {
		if h, ok := pickWindow(list(), branded); ok {
			brand(h)
			return
		}
		time.Sleep(every)
	}
}

var (
	enumMu       = make(chan struct{}, 1)
	enumFound    []window
	enumCallback = syscall.NewCallback(func(hwnd windows.HWND, _ uintptr) uintptr {
		r, _, _ := procIsWindowVisible.Call(uintptr(hwnd))
		if r == 0 {
			return 1
		}
		var buf [256]uint16
		n, _, _ := procGetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		enumFound = append(enumFound, window{hwnd: hwnd, title: windows.UTF16ToString(buf[:n]), exe: windowExe(hwnd)})
		return 1
	})
)

// visibleWindows lists the visible top-level windows of this session.
func visibleWindows() []window {
	enumMu <- struct{}{}
	defer func() { <-enumMu }()
	enumFound = nil
	procEnumWindows.Call(enumCallback, 0)
	ws := enumFound
	enumFound = nil
	return ws
}

func windowExe(hwnd windows.HWND) string {
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(hwnd, &pid); err != nil || pid == 0 {
		return ""
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	var buf [windows.MAX_LONG_PATH]uint16
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

// withStore runs fn with the window's property store on a thread with COM.
func withStore(hwnd windows.HWND, fn func(ps unsafe.Pointer)) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil || err == windows.Errno(1) {
		defer windows.CoUninitialize()
	}
	var ps unsafe.Pointer
	r, _, _ := procSHGetPropertyStoreForWindow.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&iidIPropertyStore)), uintptr(unsafe.Pointer(&ps)))
	if r != 0 || ps == nil {
		return
	}
	defer comCall(ps, 2) // Release
	fn(ps)
}

// brandWindow sets the relaunch command, name and icon, then the app ID (the
// order Windows requires).
func brandWindow(hwnd windows.HWND) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	withStore(hwnd, func(ps unsafe.Pointer) {
		for _, p := range []struct {
			key *propertyKey
			val string
		}{
			{&pkeyRelaunchCmd, `"` + exe + `"`},
			{&pkeyRelaunchName, "DeskSafe"},
			{&pkeyRelaunchIcon, exe + ",0"},
			{&pkeyAppUserModelID, appID},
		} {
			s, _ := windows.UTF16PtrFromString(p.val)
			pv := propVariant{VT: vtLPWSTR, Val: unsafe.Pointer(s)}
			comCall(ps, 6, uintptr(unsafe.Pointer(p.key)), uintptr(unsafe.Pointer(&pv))) // SetValue
			runtime.KeepAlive(s)
		}
		comCall(ps, 7) // Commit
	})
}

// windowAppID reads a window's app ID ("" if none).
func windowAppID(hwnd windows.HWND) string {
	var id string
	withStore(hwnd, func(ps unsafe.Pointer) {
		var pv propVariant
		if comCall(ps, 5, uintptr(unsafe.Pointer(&pkeyAppUserModelID)), uintptr(unsafe.Pointer(&pv))) == 0 && pv.VT == vtLPWSTR && pv.Val != nil {
			id = windows.UTF16PtrToString((*uint16)(pv.Val))
		}
		procPropVariantClear.Call(uintptr(unsafe.Pointer(&pv)))
	})
	return id
}
