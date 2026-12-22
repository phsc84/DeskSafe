//go:build windows

package clipboard

import (
	"fmt"
	"runtime"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32                         = windows.NewLazySystemDLL("user32.dll")
	procGetClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procEmptyClipboard             = user32.NewProc("EmptyClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
)

type system struct{}

// New returns the Windows clipboard.
func New() System { return system{} }

func (system) Sequence() uint32 {
	n, _, _ := procGetClipboardSequenceNumber.Call()
	return uint32(n)
}

func (system) Clear() error {
	runtime.LockOSThread() // the clipboard is opened by a thread
	defer runtime.UnlockOSThread()
	var err error
	for range 20 { // another program may have it open for a moment
		var ok uintptr
		if ok, _, err = procOpenClipboard.Call(0); ok != 0 {
			defer procCloseClipboard.Call()
			if ok, _, err = procEmptyClipboard.Call(); ok != 0 {
				return nil
			}
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("clearing the clipboard failed: %w", err)
}

// History reports whether Windows keeps a clipboard history (Win+V). What is
// in it can't be removed by clearing the clipboard.
func History() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Clipboard`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	n, _, err := k.GetIntegerValue("EnableClipboardHistory")
	return err == nil && n != 0
}
