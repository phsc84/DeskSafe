//go:build !windows

package fsutil

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

// Hidden is only about Windows attributes.
func Hidden(fs.FileInfo) bool { return false }

// CopyTimes gives path the modification time of from (not every file system
// records a creation time; Windows is the target platform).
func CopyTimes(from fs.FileInfo, path string) error {
	return os.Chtimes(path, from.ModTime(), from.ModTime())
}

// DiskFull reports whether err means that a drive has no space left.
func DiskFull(err error) bool { return errors.Is(err, syscall.ENOSPC) }

// systemReason is only about Windows errors.
func systemReason(error) string { return "" }
