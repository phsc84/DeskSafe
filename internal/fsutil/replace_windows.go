//go:build windows

package fsutil

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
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
// copies dst's creation time. On failure dst is unchanged and src is removed. In one
// rare failure Windows has already removed dst; the new file is then the only one
// left, so it is never deleted (GoneError). Nor is it when the drive has gone:
// then nobody knows what is on it.
func ReplaceFile(src, dst string) error {
	err := replace(src, dst)
	var gone *GoneError
	var drive *driveGoneError
	switch {
	case errors.As(err, &gone):
	case errors.As(err, &drive):
		return drive.error
	case err != nil:
		os.Remove(src)
	}
	return err
}

// driveGoneError is an error after which the folder can't be reached.
type driveGoneError struct{ error }

func replace(src, dst string) error {
	before, statErr := os.Stat(dst)
	d, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return &os.LinkError{Op: "replace", Old: src, New: dst, Err: err}
	}
	s, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return &os.LinkError{Op: "replace", Old: src, New: dst, Err: err}
	}
	e := replaceFileW(d, s)
	if e == nil {
		return nil
	}
	if errors.Is(e, windows.ERROR_SHARING_VIOLATION) || errors.Is(e, windows.ERROR_LOCK_VIOLATION) ||
		errors.Is(e, windows.ERROR_ACCESS_DENIED) || errors.Is(e, windows.ERROR_USER_MAPPED_FILE) {
		return &os.LinkError{Op: "replace", Old: src, New: dst, Err: e}
	}
	// ERROR_UNABLE_TO_REMOVE_REPLACED, ERROR_UNABLE_TO_MOVE_REPLACEMENT and
	// file systems without ReplaceFile support leave dst as it was.
	if err := moveOver(s, d); err != nil {
		if _, dirErr := os.Stat(filepath.Dir(dst)); dirErr != nil {
			return &driveGoneError{&os.LinkError{Op: "replace", Old: src, New: dst, Err: err}}
		}
		if _, there := os.Lstat(dst); statErr == nil && errors.Is(there, os.ErrNotExist) {
			return rescue(src, dst, err)
		}
		return &os.LinkError{Op: "replace", Old: src, New: dst, Err: err}
	}
	if statErr == nil {
		keepCreation(before, dst)
	}
	return nil
}

// The two calls of Windows; tests let them fail.
var (
	replaceFileW = func(dst, src *uint16) error {
		r, _, e := procReplaceFileW.Call(uintptr(unsafe.Pointer(dst)), uintptr(unsafe.Pointer(src)), 0,
			replacefileIgnoreMergeErrors|replacefileIgnoreACLErrors, 0, 0)
		if r != 0 {
			return nil
		}
		return e
	}
	moveOver = func(src, dst *uint16) error { return windows.MoveFileEx(src, dst, windows.MOVEFILE_REPLACE_EXISTING) }
)

// rescue is for ERROR_UNABLE_TO_MOVE_REPLACEMENT_2: dst is gone and src couldn't take its place, mostly
// because another program (a virus scanner) has it open for a moment. It tries again for a while, then under
// a name that the user sees and SweepTemp leaves alone.
func rescue(src, dst string, cause error) error {
	for range 20 {
		time.Sleep(50 * time.Millisecond)
		if RenameNoReplace(src, dst) == nil {
			return nil
		}
	}
	at := SiblingName(dst, "new")
	if RenameNoReplace(src, at) != nil {
		at = src
	}
	return &GoneError{At: at, Err: cause}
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
