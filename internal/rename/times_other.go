//go:build !windows

package rename

import (
	"io/fs"
	"time"
)

// created is the modification time: not every file system records a
// creation time, and Windows is the target platform.
func created(fi fs.FileInfo) time.Time { return fi.ModTime() }
