//go:build windows

package fsutil

import (
	"errors"
	"io/fs"
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

// Hidden reports whether an item has the hidden or the system attribute.
func Hidden(fi fs.FileInfo) bool {
	d, ok := fi.Sys().(*syscall.Win32FileAttributeData)
	return ok && d.FileAttributes&(windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_ATTRIBUTE_SYSTEM) != 0
}

// CopyTimes gives path the creation and modification time of from.
func CopyTimes(from fs.FileInfo, path string) error {
	mod := windows.NsecToFiletime(from.ModTime().UnixNano())
	created := mod
	if d, ok := from.Sys().(*syscall.Win32FileAttributeData); ok {
		created = windows.Filetime(d.CreationTime)
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return &os.PathError{Op: "settime", Path: path, Err: err}
	}
	h, err := windows.CreateFile(name, windows.FILE_WRITE_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return &os.PathError{Op: "settime", Path: path, Err: err}
	}
	defer windows.CloseHandle(h) //nolint:errcheck
	if err := windows.SetFileTime(h, &created, nil, &mod); err != nil {
		return &os.PathError{Op: "settime", Path: path, Err: err}
	}
	return nil
}

// DiskFull reports whether err means that a drive has no space left.
func DiskFull(err error) bool {
	return errors.Is(err, windows.ERROR_DISK_FULL) || errors.Is(err, windows.ERROR_HANDLE_DISK_FULL)
}
