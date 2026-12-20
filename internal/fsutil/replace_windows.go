//go:build windows

package fsutil

import (
	"errors"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procReplaceFileW = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReplaceFileW")

const (
	replacefileIgnoreMergeErrors = 0x2
	replacefileIgnoreACLErrors   = 0x4
)

// ReplaceFile replaces the file dst with src, which must be in the same
// folder (SPEC-audio AU-6). It uses ReplaceFileW, which keeps dst's
// creation time, attributes, permissions and alternate data streams;
// where that fails (some network shares), it moves src over dst and
// copies dst's creation time. On failure dst is unchanged.
func ReplaceFile(src, dst string) error {
	before, statErr := os.Stat(dst)
	d, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return &os.LinkError{Op: "replace", Old: src, New: dst, Err: err}
	}
	s, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return &os.LinkError{Op: "replace", Old: src, New: dst, Err: err}
	}
	r, _, e := procReplaceFileW.Call(uintptr(unsafe.Pointer(d)), uintptr(unsafe.Pointer(s)), 0,
		replacefileIgnoreMergeErrors|replacefileIgnoreACLErrors, 0, 0)
	if r != 0 {
		return nil
	}
	if errors.Is(e, windows.ERROR_SHARING_VIOLATION) || errors.Is(e, windows.ERROR_LOCK_VIOLATION) ||
		errors.Is(e, windows.ERROR_ACCESS_DENIED) || errors.Is(e, windows.ERROR_USER_MAPPED_FILE) {
		return &os.LinkError{Op: "replace", Old: src, New: dst, Err: e}
	}
	// ERROR_UNABLE_TO_REMOVE_REPLACED, ERROR_UNABLE_TO_MOVE_REPLACEMENT and
	// file systems without ReplaceFile support leave dst as it was.
	if err := windows.MoveFileEx(s, d, windows.MOVEFILE_REPLACE_EXISTING); err != nil {
		return &os.LinkError{Op: "replace", Old: src, New: dst, Err: err}
	}
	if statErr == nil {
		keepCreation(before, dst)
	}
	return nil
}

// keepCreation sets path's creation time to before's, leaving the
// modification time as it is.
func keepCreation(before os.FileInfo, path string) {
	data, ok := before.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return
	}
	created := windows.Filetime(data.CreationTime)
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return
	}
	h, err := windows.CreateFile(name, windows.FILE_WRITE_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return
	}
	defer windows.CloseHandle(h) //nolint:errcheck
	windows.SetFileTime(h, &created, nil, nil)
}

// InUse reports whether err means that another program has the file open.
func InUse(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION) ||
		errors.Is(err, windows.ERROR_USER_MAPPED_FILE)
}
