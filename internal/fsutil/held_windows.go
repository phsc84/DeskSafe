//go:build windows

package fsutil

import (
	"os"

	"golang.org/x/sys/windows"
)

// OpenHeld opens a file for reading and lets no other program write to it, rename or delete it until it is
// closed; it fails (InUse) when one has it open for that. Size and time don't show every change: FAT and exFAT
// keep the time in steps, and leave it as it is while a program has the file open; and some programs set it back
// on purpose.
func OpenHeld(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}
