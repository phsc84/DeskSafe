//go:build windows

package fsutil

import (
	"os"

	"golang.org/x/sys/windows"
)

// RenameNoReplace renames from to to in the same volume and fails if to
// exists, unlike os.Rename, which replaces it on Windows. A rename that
// only changes the case of the name works (it is the same item).
func RenameNoReplace(from, to string) error {
	f, err := windows.UTF16PtrFromString(from)
	if err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	t, err := windows.UTF16PtrFromString(to)
	if err != nil {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	if err := windows.MoveFileEx(f, t, 0); err != nil { // no MOVEFILE_REPLACE_EXISTING
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
	}
	return nil
}
