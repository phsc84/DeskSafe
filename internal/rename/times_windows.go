//go:build windows

package rename

import (
	"io/fs"
	"syscall"
	"time"
)

// created is the item's creation time (RN-5).
func created(fi fs.FileInfo) time.Time {
	if d, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		return time.Unix(0, d.CreationTime.Nanoseconds())
	}
	return fi.ModTime()
}
