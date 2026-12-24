//go:build windows

package win32

//lint:file-ignore ST1003 names follow the Windows SDK headers, so they match the Win32 documentation

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// WM_DROPFILES comes when files are dropped on a window of AcceptFiles.
const WM_DROPFILES = 0x0233

var (
	shell32Drop         = windows.NewLazySystemDLL("shell32.dll")
	procDragAcceptFiles = shell32Drop.NewProc("DragAcceptFiles")
	procDragQueryFileW  = shell32Drop.NewProc("DragQueryFileW")
	procDragFinish      = shell32Drop.NewProc("DragFinish")
)

// AcceptFiles lets files be dropped on hwnd and its child windows.
func AcceptFiles(hwnd HWND) { procDragAcceptFiles.Call(uintptr(hwnd), 1) }

// DroppedFiles returns the paths of a WM_DROPFILES wparam and releases it.
func DroppedFiles(drop uintptr) []string {
	defer procDragFinish.Call(drop)
	n, _, _ := procDragQueryFileW.Call(drop, 0xFFFFFFFF, 0, 0)
	var out []string
	for i := range n {
		size, _, _ := procDragQueryFileW.Call(drop, i, 0, 0)
		buf := make([]uint16, size+1)
		procDragQueryFileW.Call(drop, i, uintptr(unsafe.Pointer(&buf[0])), size+1)
		out = append(out, windows.UTF16ToString(buf))
	}
	return out
}
